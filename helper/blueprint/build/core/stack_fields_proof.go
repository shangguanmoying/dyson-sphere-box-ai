package build

// 文件职责：从最终塔槽、接驳带和机器分拣器复核独立纯料输入。

import (
	"fmt"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/stationfeed"
	"DysonSphereBox/utils/exact"
)

type stackFieldProof struct {
	limit materialRate
	belts []int
}

func (b *builder) verifyStackFieldLinks(records []blueprint.Building, indices map[*placed]int) (map[*stationTransportLink]stackFieldProof, error) {
	if !hasStackFieldLink(b.stationLinks) {
		return nil, nil
	}
	if b.setting.StationInputPilerLevel <= 1 || len(records) != len(indices) {
		return nil, stackFieldError("缺少真实集装场景或最终实体")
	}
	links := make([]*stationTransportLink, 0)
	feeds := make([]stationfeed.FeedRat, 0)
	byIndex := make(map[int32]int, len(records))
	for i, r := range records {
		byIndex[r.Index] = i
	}
	for i := range b.stationLinks {
		link := &b.stationLinks[i]
		if link.stackFieldLine == nil {
			continue
		}
		feed, err := stackFieldFeed(link, indices, records)
		if err != nil {
			return nil, err
		}
		feeds = append(feeds, feed)
		links = append(links, link)
	}

	// 早期机器注解允许过单层的，只能是这批独占入料头。
	approved := make(map[*placed]bool, len(links))
	for _, link := range links {
		approved[link.head] = true
	}
	for _, l := range b.machineLines {
		for j, item := range l.recipe.Items {
			full, err := configuredRoleInputRate(l.info, l.recipe, item, recipeInputRole)
			if err != nil {
				return nil, err
			}
			full = exact.Mul(full, exact.Frac(int64(len(l.machines)), int64(l.info.MachineCount)))
			if exact.Cmp(full, b.logistics.beltCapacity) <= 0 {
				continue
			}
			if j >= len(l.inputs) || len(l.inputs[j]) == 0 || !approved[l.inputs[j][0]] {
				return nil, stackFieldError("超过单层的原料头没有最终独占塔口证明")
			}
		}
	}
	scenario := stationfeed.Scenario{StationPilerLevel: b.setting.StationInputPilerLevel}
	checked, err := stationfeed.VerifyDirectFeedsRat(records, &scenario, feeds)
	if err != nil {
		return nil, stackFieldError(err.Error())
	}
	proof := make(map[*stationTransportLink]stackFieldProof, len(links))
	occupied := map[int]bool{}
	for i, result := range checked {
		var cap materialRate
		belts := make([]int, 0, len(result.Belts))
		for _, belt := range result.Belts {
			index := byIndex[belt.Index]
			if occupied[index] {
				return nil, stackFieldError("实体带有多个集装额度")
			}
			occupied[index] = true
			belts = append(belts, index)
			if exact.IsPositive(belt.ItemsPerMinute) {
				cap = exact.MinCap(cap, exact.MustQuo(exact.Mul(belt.RatedItemsPerMinute, feeds[i].TotalItemsPerMinute), belt.ItemsPerMinute))
			}
		}
		if !exact.IsPositive(cap) || exact.Cmp(links[i].rate, cap) > 0 {
			return nil, stackFieldError("单口规范流超出最终额度")
		}
		proof[links[i]] = stackFieldProof{cap, belts}
	}
	return proof, nil
}

func stackFieldFeed(link *stationTransportLink, indices map[*placed]int, records []blueprint.Building) (stationfeed.FeedRat, error) {
	l := link.stackFieldLine
	port, ok := indices[link.tower]
	j := slices.Index(l.recipe.Items, link.item)
	if !ok || link.output || link.sprayRecycle != nil || j < 0 || j >= len(l.inputs) ||
		len(l.inputs[j]) == 0 || link.head != l.inputs[j][0] || len(l.machines) == 0 ||
		link.item == productionSprayItem(l.info) || !exact.IsPositive(link.rate) {
		return stationfeed.FeedRat{}, stackFieldError("额度未绑定实际独立消费行")
	}
	full, err := configuredRoleInputRate(l.info, l.recipe, link.item, recipeInputRole)
	if err != nil {
		return stationfeed.FeedRat{}, err
	}
	perMachine := exact.MustQuo(full, exact.Int(int64(l.info.MachineCount)))
	full = exact.Mul(perMachine, exact.Int(int64(len(l.machines))))
	if !exact.IsPositive(full) || exact.Cmp(link.rate, full) > 0 {
		return stationfeed.FeedRat{}, stackFieldError("配置毛流无效")
	}
	beltSet := make(map[*placed]bool, len(l.inputs[j]))
	for _, p := range l.inputs[j] {
		beltSet[p] = true
	}
	machines := make(map[*placed]bool, len(l.machines))
	for _, p := range l.machines {
		machines[p] = true
	}
	feed := stationfeed.FeedRat{StationIndex: records[port].Index, Port: link.slot, ItemID: link.item, TotalItemsPerMinute: full}
	for _, arm := range l.all {
		if !machines[arm.output] || !beltSet[arm.input] || arm.record.ItemID < 2011 || arm.record.ItemID > 2014 {
			continue
		}
		a, aok := indices[arm]
		c, cok := indices[arm.output]
		if !aok || !cok {
			return stationfeed.FeedRat{}, stackFieldError("分拣器或消费者不在最终记录")
		}
		feed.Taps = append(feed.Taps, stationfeed.TapRat{SorterIndex: records[a].Index, MachineIndex: records[c].Index, ItemsPerMinute: perMachine})
	}
	if len(feed.Taps) != len(l.machines) {
		return stationfeed.FeedRat{}, stackFieldError(fmt.Sprintf("物品 %d 期待每台一个实际消费臂，得到 %d/%d", link.item, len(feed.Taps), len(l.machines)))
	}
	return feed, nil
}

// appendStackFieldLaneBelts 保留原供货边的顺序并补齐真实输入链。
func appendStackFieldLaneBelts(indices, belts []int) []int {
	seen := make(map[int]bool, len(indices)+len(belts))
	for _, i := range indices {
		seen[i] = true
	}
	for _, i := range belts {
		if !seen[i] {
			indices = append(indices, i)
			seen[i] = true
		}
	}
	return indices
}
