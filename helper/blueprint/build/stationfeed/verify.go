package stationfeed

import (
	"fmt"
	"math/big"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// TapRat 职责：绑定一个可信计划消费份额到已放置的入料爪及生产机。
// 边界：速率来自调用方的规范流图或配置毛流校验，蓝图带标记不提供该速率。
type TapRat struct {
	SorterIndex    int32    `json:"sorterIndex"`
	MachineIndex   int32    `json:"machineIndex"`
	ItemsPerMinute *big.Rat `json:"itemsPerMinute"`
}

// FeedRat 职责：绑定单口物料和机器端消费份额。边界：塔和实体索引用对象编号，
// 同一口只允许登记一次，额定预算不适用于任意机器输出或再转运带。
type FeedRat struct {
	StationIndex        int32    `json:"stationIndex"`
	Port                int      `json:"port"`
	ItemID              int      `json:"itemId"`
	TotalItemsPerMinute *big.Rat `json:"totalItemsPerMinute"`
	Taps                []TapRat `json:"taps"`
}

// BeltProofRat 职责：记录最终带节点实际承载的余量。边界：份额已经扣除上游取料。
type BeltProofRat struct {
	Index                 int32    `json:"index"`
	BeltGrade             int      `json:"beltGrade"`
	ItemsPerMinute        *big.Rat `json:"itemsPerMinute"`
	PacketsPerMinute      *big.Rat `json:"packetsPerMinute"`
	RatedPacketsPerMinute *big.Rat `json:"ratedPacketsPerMinute"`
	RatedItemsPerMinute   *big.Rat `json:"ratedItemsPerMinute"`
	ConsumerTaps          []TapRat `json:"consumerTaps,omitempty"`
}

// ProofRat 职责：回报重新解析的塔口及带链容量。边界：装配及运行几何另验。
type ProofRat struct {
	PortBudget PortBudget     `json:"portBudget"`
	Belts      []BeltProofRat `json:"belts"`
}

type links struct {
	records map[int32]blueprint.Building
	in, out map[int32][]int32
}

func indexLinks(records []blueprint.Building) (links, error) {
	g := links{make(map[int32]blueprint.Building, len(records)), map[int32][]int32{}, map[int32][]int32{}}
	for _, r := range records {
		if _, exists := g.records[r.Index]; r.Index < 0 || exists {
			return links{}, fmt.Errorf("%w：重复或无效实体 %d", ErrNotDirect, r.Index)
		}
		g.records[r.Index] = r
	}
	seen := make(map[[2]int32]bool, len(records))
	attach := func(from, to int32) {
		key := [2]int32{from, to}
		if !seen[key] {
			seen[key] = true
			g.out[from] = append(g.out[from], to)
			g.in[to] = append(g.in[to], from)
		}
	}
	for _, r := range records {
		// 保留指向蓝图外的声明，让被审计路线阻断。其它部分由原终检负责。
		if r.InputObjIdx >= 0 {
			attach(r.InputObjIdx, r.Index)
		}
		if r.OutputObjIdx >= 0 {
			attach(r.Index, r.OutputObjIdx)
		}
	}
	return g, nil
}

func belt(id int16) bool   { return id >= 2001 && id <= 2003 }
func sorter(id int16) bool { return id >= 2011 && id <= 2014 }

// VerifyDirectFeedsRat 职责：在最终编号后从真实记录独立追踪并复核所有获准直供口。
// 使用：供料组经规范边和机器能力校验后传入份额。边界：只支持一条无汇流
// 专用带，带上可直接接多个消费爪；普通分拣、汇流和机出均不取得集装额度。
func VerifyDirectFeedsRat(records []blueprint.Building, scenario *Scenario, feeds []FeedRat) ([]ProofRat, error) {
	if len(feeds) == 0 {
		return []ProofRat{}, nil
	}
	g, err := indexLinks(records)
	if err != nil {
		return nil, err
	}
	dataset, err := quant.LoadDataset("Vanilla")
	if err != nil {
		return nil, err
	}
	proofs := make([]ProofRat, 0, len(feeds))
	ports := map[[2]int32]bool{}
	for _, feed := range feeds {
		key := [2]int32{feed.StationIndex, int32(feed.Port)}
		if ports[key] {
			return nil, fmt.Errorf("%w：塔 %d 口 %d 重复占用", ErrPort, feed.StationIndex, feed.Port)
		}
		ports[key] = true
		p, err := g.verify(dataset, scenario, feed)
		if err != nil {
			return nil, err
		}
		proofs = append(proofs, p)
	}
	return proofs, nil
}

func (g links) verify(dataset *quant.Dataset, scenario *Scenario, feed FeedRat) (ProofRat, error) {
	source, ok := g.records[feed.StationIndex]
	if !ok {
		return ProofRat{}, fmt.Errorf("%w：塔 %d 不存在", ErrPort, feed.StationIndex)
	}
	budget, err := InspectPort(source, feed.Port, feed.ItemID, scenario)
	if err != nil {
		return ProofRat{}, err
	}
	head := int32(-1)
	for _, index := range g.out[source.Index] {
		first := g.records[index]
		if first.InputObjIdx != source.Index || int(first.InputFromSlot) != feed.Port {
			continue
		}
		if !belt(first.ItemID) || head != -1 {
			return ProofRat{}, fmt.Errorf("%w：塔 %d 口 %d 有非带或多个带首", ErrPort, source.Index, feed.Port)
		}
		head = index
	}
	if head == -1 || (source.OutputObjIdx >= 0 && int(source.OutputFromSlot) == feed.Port && source.OutputObjIdx != head) {
		return ProofRat{}, fmt.Errorf("%w：塔 %d 口 %d 缺少一致的带首", ErrNotDirect, source.Index, feed.Port)
	}
	taps := make(map[int32]TapRat, len(feed.Taps))
	machines := make(map[int32]bool, len(feed.Taps))
	total := exact.Zero()
	for _, tap := range feed.Taps {
		if _, exists := taps[tap.SorterIndex]; tap.SorterIndex < 0 || tap.MachineIndex < 0 || exists ||
			machines[tap.MachineIndex] || !exact.IsPositive(tap.ItemsPerMinute) {
			return ProofRat{}, fmt.Errorf("%w：无效或重复消费者 %d", ErrFlow, tap.MachineIndex)
		}
		taps[tap.SorterIndex] = tap
		machines[tap.MachineIndex] = true
		total = exact.Add(total, tap.ItemsPerMinute)
	}
	if !exact.IsPositive(total) || !exact.IsPositive(feed.TotalItemsPerMinute) ||
		!exact.Equal(total, feed.TotalItemsPerMinute) {
		return ProofRat{}, fmt.Errorf("%w：塔口要求 %s 件/min，消费者合计 %s 件/min", ErrFlow, feed.TotalItemsPerMinute, total)
	}
	visited := map[int32]bool{}
	remaining := total
	proof := ProofRat{PortBudget: budget}
	for previous, current := source.Index, head; current != -1; {
		r, exists := g.records[current]
		if !exists || !belt(r.ItemID) || visited[current] ||
			len(g.in[current]) != 1 || g.in[current][0] != previous {
			return ProofRat{}, fmt.Errorf("%w：带 %d 断链、有多个入口或形成环", ErrNotDirect, current)
		}
		if r.ModelIndex != r.ItemID-1966 {
			return ProofRat{}, fmt.Errorf("%w：带 %d 的原型与模型不匹配", ErrNotDirect, current)
		}
		if len(r.Parameters) > 0 && r.Parameters[0] != 0 && int(r.Parameters[0]) != feed.ItemID {
			return ProofRat{}, fmt.Errorf("%w：带 %d 物料标记与塔口不同", ErrNotDirect, current)
		}
		visited[current] = true
		rate := remaining
		next := int32(-1)
		var consumers []TapRat
		for _, child := range g.out[current] {
			other, exists := g.records[child]
			if !exists {
				return ProofRat{}, fmt.Errorf("%w：带 %d 指向不存在的实体 %d", ErrNotDirect, current, child)
			}
			if belt(other.ItemID) {
				if next != -1 {
					return ProofRat{}, fmt.Errorf("%w：带 %d 有多个分支", ErrNotDirect, current)
				}
				next = child
				continue
			}
			tap, registered := taps[child]
			if !registered {
				return ProofRat{}, fmt.Errorf("%w：带 %d 接到未登记的设备 %d", ErrNotDirect, current, child)
			}
			if err := g.verifyConsumer(dataset, r, other, tap, feed.ItemID); err != nil {
				return ProofRat{}, err
			}
			delete(taps, child)
			consumers = append(consumers, tap)
			remaining = exact.Sub(remaining, tap.ItemsPerMinute)
			if exact.Sign(remaining) < 0 {
				return ProofRat{}, fmt.Errorf("%w：逐带取料超过余量", ErrFlow)
			}
		}
		grade := int(r.ItemID) - 2000
		packets, limit, err := budget.BeltLoadRat(grade, rate)
		if err != nil {
			return ProofRat{}, fmt.Errorf("带 %d：%w", current, err)
		}
		proof.Belts = append(proof.Belts, BeltProofRat{
			Index: current, BeltGrade: grade, ItemsPerMinute: rate, PacketsPerMinute: packets,
			RatedPacketsPerMinute: limit, RatedItemsPerMinute: exact.Mul(limit, exact.Int(int64(budget.ItemsPerCargo))),
			ConsumerTaps: consumers,
		})
		previous, current = current, next
	}
	if len(taps) != 0 || exact.Sign(remaining) != 0 {
		return ProofRat{}, fmt.Errorf("%w：%d 个登记者没有收到塔直供", ErrNotDirect, len(taps))
	}
	return proof, nil
}

func (g links) verifyConsumer(dataset *quant.Dataset, r, arm blueprint.Building, tap TapRat, itemID int) error {
	if !sorter(arm.ItemID) || arm.InputObjIdx != r.Index || arm.OutputObjIdx != tap.MachineIndex ||
		len(g.in[arm.Index]) != 1 || len(g.out[arm.Index]) != 1 {
		return fmt.Errorf("%w：分拣器 %d 未直接连接带与指定生产机", ErrNotDirect, arm.Index)
	}
	if arm.FilterID != 0 && int(arm.FilterID) != itemID {
		return fmt.Errorf("%w：分拣器 %d 的过滤物料不同", ErrNotDirect, arm.Index)
	}
	machine, exists := g.records[tap.MachineIndex]
	recipeIndex, known := dataset.RecipeByID[int(machine.RecipeID)]
	kind, _ := quant.MachineKind(int(machine.ItemID))
	if !exists || !known || kind < 0 {
		return fmt.Errorf("%w：消费者 %d 无受支持的真实配方", ErrNotDirect, tap.MachineIndex)
	}
	recipe := dataset.Recipes[recipeIndex]
	supports := false
	for _, id := range recipe.Factories {
		if id == int(machine.ItemID) {
			supports = true
			break
		}
	}
	accepts := false
	for _, id := range recipe.Items {
		if id == itemID {
			accepts = true
			break
		}
	}
	if !supports || !accepts {
		return fmt.Errorf("%w：消费者 %d 的机型或原料不匹配", ErrNotDirect, tap.MachineIndex)
	}
	if len(arm.Parameters) == 0 {
		return fmt.Errorf("%w：分拣器 %d 缺少跨度", ErrNotDirect, arm.Index)
	}
	// 塔集装倍率不会传到爪。首版按现有零科技额定值保守复核。
	capacity, err := transport.InserterCapacityRat(int(arm.ItemID)-2010, int(arm.Parameters[0]))
	if err != nil {
		return err
	}
	if exact.Cmp(tap.ItemsPerMinute, capacity) > 0 {
		return fmt.Errorf("%w：分拣器 %d 需要 %s 件/min，单层额定 %s", ErrCapacity, arm.Index, tap.ItemsPerMinute, capacity)
	}
	return nil
}
