package build

// 文件职责：复用同一请求内直连和星际塔街道已验收的本地装配。
// 使用：独立厂区候选建立街道核心及附件；边界：厂界、全场落位、路由及最终规则均执行原流程。

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"math/big"

	"DysonSphereBox/helper/quant"
)

// denseStreetInputs 职责：记录本地参考街道的物理输入；使用：请求内比较；
// 边界：喷涂和监测由原路径装配，厂区换位与输入匹配发生在街道装配之后。
type denseStreetInputs struct {
	Production                                quant.Production
	Facts                                     *quant.ProductionFacts
	ExpectedInputs, ExpectedOutputs           map[int]*big.Rat
	Recipe                                    quant.Recipe
	Settings                                  Setting
	Counts                                    []int
	Owner, Groups                             int
	Clearance                                 float64
	HasClearance                              bool
	Zone                                      string
	Paired, Polar, Footprints, StackFields    bool
	SeparateBelts, ConnectedRoutes, Quadrants bool
}

// memoDenseStreet 职责：合并相同物理输入的在途试摆，向每个叶返回独占实体图；
// 使用：短带换位与原搜索共享街道子装配；边界：缓存量有限，失败和取消不保留，完整终检继续独立执行。
func (b *builder) memoDenseStreet(ctx context.Context, p productionLine, r quant.Recipe, counts []int, groups int, attachments bool) (*denseStreet, error) {
	work := func() (*denseStreet, error) { return b.buildDenseStreetRows(ctx, p, r, counts, groups, attachments) }
	if ctx == nil || !attachments {
		return work()
	}
	registry, _ := ctx.Value(candidateRegistryKey{}).(*candidateRegistry)
	if registry == nil || b.policy == nil || b.policy.density != densityDense ||
		p.IncreasePoints != 0 || b.setting.EnableFlowMonitor || len(r.Results) != 1 ||
		p.MachineCount > 128 {
		return work()
	}
	memo := registry.stationStreets
	switch b.policy.mode {
	case 1:
		if (p.MachineType != 1 && p.MachineType != 2) || len(r.Items) < 1 || len(r.Items) > 2 {
			return work()
		}
		memo = registry.connectedStreets
	case 4:
		if len(r.Items) != 1 {
			return work()
		}
	default:
		return work()
	}
	if _, bulk := stationBulkProcessPlanFrom(ctx); bulk {
		return work()
	}
	zone, _ := ctx.Value(densityLatitudeKey{}).(string)
	clearance, hasClearance := ctx.Value(denseStreetFoldClearanceKey{}).(float64)
	polar, _ := ctx.Value(densityPolarRootKey{}).(bool)
	footprints, _ := ctx.Value(densityPrototypeFootprintKey{}).(bool)
	_, quadrants := ctx.Value(quadrantPlanKey{}).(*quadrantPlan)
	if !polar && p.MachineType != 4 && (p.MachineType != 2 || len(r.Items) != 2) {
		zone = ""
	}
	// 工作街道的局部适配器固定反向出货、低轨接头和断电。原生根/区域决定共轨与实物盒。
	inputs := denseStreetInputs{
		Production: p.Production, Facts: p.facts, ExpectedInputs: p.netInputs, ExpectedOutputs: p.netOutputs,
		Recipe: r, Settings: b.setting, Counts: counts, Owner: b.owner, Groups: groups,
		Clearance: clearance, HasClearance: hasClearance, Zone: zone,
		Paired: productionPackingOptions(ctx).PairedRows, Polar: polar, Footprints: footprints,
		StackFields: stackFieldsEnabled(ctx), SeparateBelts: b.policy.separateBelts,
		ConnectedRoutes: b.policy.logistics.validateConnectedRoutes, Quadrants: quadrants,
	}
	state, err := json.Marshal(inputs)
	if err != nil {
		return work()
	}
	street, err := memo.DoRetaining(ctx, sha256.Sum256(state), work,
		func(street *denseStreet) bool { return len(street.all) <= 2048 })
	if err != nil {
		return nil, err
	}
	return copyDenseStreet(street), nil
}

// copyDenseStreet 职责：复制街道的实体及端口关系；使用：从封闭子装配进入可写全厂装配；
// 边界：共享身份仅限同一候选内，任何候选均不持有缓存图的可写引用。
func copyDenseStreet(street *denseStreet) *denseStreet {
	cloner := newFinalizationCloner()
	cloner.seedPlacedGraph(street.all)
	return copyFinalizationPointer(cloner, street, cloner.buildDenseStreet)
}
