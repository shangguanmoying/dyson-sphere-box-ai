package quant

// 文件职责：为蓝图生成、统计分析与跨包验证提供一次性核验、只读消费的精确产线事实 ProductionFacts。
// 使用：由 helper/blueprint/build/core 与 helper/quant/statistics 在入口调用 ValidatedProductionFacts，替代各模块自行用浮点反推单机毛流、拆行比例或配方/供剂角色。
// 边界：所有导出方法均返回新克隆的 *big.Rat，绝不暴露可变共享引用；不修改输入 Production，纯旧快照保留兼容精度身份。

import (
	"fmt"
	"math/big"

	"DysonSphereBox/utils/exact"
)

// ProductionFacts 职责：保存一条已通过原版配方与能力复核的产线全套精确有理数事实（运行次数、台数、余量、利用率、单机/全线满负荷毛净流、期望毛净流、同线回流与纯配方/供剂角色拆账）；使用：蓝图生成与统计只读消费；边界：构造后视为只读，需要隔离副本时调用 Clone。
type ProductionFacts struct {
	// RecipeID 职责：标识原型配方编号；使用：索引与诊断；边界：有效配方 ID。
	RecipeID int
	// MainItemID 职责：标识主产物物品编号；使用：速率对齐；边界：净产出严格为正。
	MainItemID int
	// MachineID 职责：标识制造设备原型编号；使用：设施校验；边界：属于配方允许设施。
	MachineID int
	// MachineCount 职责：保存向上取整后的整数设备台数 N；使用：满负荷与行份额分母；边界：正整数。
	MachineCount int
	// StrictExact 职责：标识该产线来自完整精确快照（true）或纯历史浮点快照（false）；使用：区分零容差与旧快照兼容路径；边界：不凭单条流边推断。
	StrictExact bool
	// SprayItemID 职责：保存启用的增产剂物品编号（0 表示未喷涂，1141/1142/1143 对应 1/2/4 点）；使用：分离机器配方槽与供剂口；边界：由原版喷涂配置决定。
	SprayItemID int

	// RunsPerMinute 职责：整线期望每分钟精确配方执行次数 R；使用：按次乘算毛/净流与非均匀分配；边界：严格为正。
	RunsPerMinute *big.Rat
	// CyclesPerMinute 职责：单台设备满负荷每分钟精确配方执行次数 ρ；使用：单机上限与满负荷计算；边界：严格为正。
	CyclesPerMinute *big.Rat
	// ExactMachineCount 职责：精确设备台数 M = R / ρ；使用：能力与余量核对；边界：0 < M <= N。
	ExactMachineCount *big.Rat
	// RoundingMargin 职责：精确取整余量 N - M；使用：诊断与一致性核对；边界：非负。
	RoundingMargin *big.Rat
	// Utilization 职责：期望平均负载率 U = M / N；使用：满负荷毛流到期望毛流折算；边界：范围 (0, 1]。
	Utilization *big.Rat
	// OutputPerMinute 职责：主产物期望每分钟净产出；使用：主产物核对；边界：严格为正。
	OutputPerMinute *big.Rat
	// FullOutputPerMinute 职责：N 台满负荷主产物每分钟净产出；使用：满负荷能力核对；边界：严格为正。
	FullOutputPerMinute *big.Rat
	// SingleMachineOutput 职责：单台满负荷主产物每分钟净产出；使用：单机能力核对；边界：严格为正。
	SingleMachineOutput *big.Rat
	// PowerMW 职责：期望制造工作功耗 MW；使用：功耗核对；边界：非负。
	PowerMW *big.Rat
	// FullPowerMW 职责：N 台满负荷制造工作功耗 MW；使用：满载功耗核对；边界：非负。
	FullPowerMW *big.Rat
	// PowerPerMachineMW 职责：单台满负荷制造工作功耗 MW；使用：单台均摊；边界：非负。
	PowerPerMachineMW *big.Rat
	// PowerMultiplier 职责：增产功耗倍率（未喷涂 1/1）；使用：统计与诊断；边界：严格为正。
	PowerMultiplier *big.Rat

	// RecipeInputPerRun 职责：单次执行纯配方原料计量（不含喷涂供剂），键为物品 ID；使用：分离同物品配方口与供剂口；边界：严格为正。
	RecipeInputPerRun map[int]*big.Rat
	// SprayInputPerRun 职责：单次执行喷涂供剂精确耗量（未喷涂为 0）；使用：供剂口核算；边界：非负。
	SprayInputPerRun *big.Rat
	// GrossInputPerRun 职责：单次执行总毛原料（含供剂），键为物品 ID；使用：毛流计算；边界：严格为正。
	GrossInputPerRun map[int]*big.Rat
	// GrossOutputPerRun 职责：单次执行总毛产物（含增产额外产出/透镜倍率），键为物品 ID；使用：毛流计算；边界：严格为正。
	GrossOutputPerRun map[int]*big.Rat
	// NetPerRun 职责：单次执行净物料向量（毛产减毛耗），键为物品 ID；使用：净流核对；边界：仅保留非零项。
	NetPerRun map[int]*big.Rat

	// ExpectedNetInputs 职责：整线跨节点期望净输入（件/min）；使用：流边配对与端口守恒；边界：严格为正。
	ExpectedNetInputs map[int]*big.Rat
	// ExpectedNetOutputs 职责：整线跨节点期望净输出（件/min）；使用：流边配对与端口守恒；边界：严格为正。
	ExpectedNetOutputs map[int]*big.Rat
	// ExpectedGrossInputs 职责：整线期望毛输入（含同线回流与供剂，件/min）；使用：期望物流核算；边界：严格为正。
	ExpectedGrossInputs map[int]*big.Rat
	// ExpectedGrossOutputs 职责：整线期望毛输出（含同线回流与副产物，件/min）；使用：机器出带期望毛流；边界：严格为正。
	ExpectedGrossOutputs map[int]*big.Rat
	// ExpectedRecipeInputs 职责：整线纯机器配方槽期望毛输入（不含供剂，件/min）；使用：机器入带期望毛流；边界：严格为正。
	ExpectedRecipeInputs map[int]*big.Rat
	// ExpectedSprayInput 职责：整线喷涂通道期望供剂毛消耗（件/min）；使用：喷涂带份额；边界：非负。
	ExpectedSprayInput *big.Rat
	// ExpectedLocalRecycle 职责：整线同物品同线自回流期望份额（件/min）；使用：本地优先回流规划；边界：仅保留正值项。
	ExpectedLocalRecycle map[int]*big.Rat

	// ConfiguredNetInputs 职责：N 台满负荷净输入（件/min）；使用：满载净能力；边界：严格为正。
	ConfiguredNetInputs map[int]*big.Rat
	// ConfiguredNetOutputs 职责：N 台满负荷净输出（件/min）；使用：满载净能力；边界：严格为正。
	ConfiguredNetOutputs map[int]*big.Rat
	// ConfiguredGrossInputs 职责：N 台满负荷总毛输入（含供剂，件/min）；使用：满载能力；边界：严格为正。
	ConfiguredGrossInputs map[int]*big.Rat
	// ConfiguredGrossOutputs 职责：N 台满负荷总毛输出（件/min）；使用：机器出带满负荷标注与拆行；边界：严格为正。
	ConfiguredGrossOutputs map[int]*big.Rat
	// ConfiguredRecipeInputs 职责：N 台满负荷纯机器配方槽毛输入（不含供剂，件/min）；使用：机器入带满负荷标注与拆行；边界：严格为正。
	ConfiguredRecipeInputs map[int]*big.Rat
	// ConfiguredSprayInput 职责：N 台满负荷喷涂供剂毛消耗（件/min）；使用：喷涂带满负荷容量检查；边界：非负。
	ConfiguredSprayInput *big.Rat

	// SingleMachineGrossInputs 职责：单台满负荷总毛输入（含供剂，件/min）；使用：单机能力；边界：严格为正。
	SingleMachineGrossInputs map[int]*big.Rat
	// SingleMachineGrossOutputs 职责：单台满负荷总毛输出（件/min）；使用：单机分拣器与单行台数上限；边界：严格为正。
	SingleMachineGrossOutputs map[int]*big.Rat
	// SingleMachineRecipeInputs 职责：单台满负荷纯机器配方槽毛输入（件/min）；使用：单机分拣器与单行台数上限；边界：严格为正。
	SingleMachineRecipeInputs map[int]*big.Rat
	// SingleMachineSprayInput 职责：单台满负荷喷涂供剂毛消耗（件/min）；使用：单机供剂核算；边界：非负。
	SingleMachineSprayInput *big.Rat

	// Capacity 职责：经原版精确事实重算且按精度身份规范化的满负荷能力 DTO；使用：兼容既有 Capacity 消费方；边界：纯旧快照自动剥离内部 Exact 指针。
	Capacity *ProductionCapacity
}

// cloneRatMap 职责：深拷贝 map[int]*big.Rat；使用：ProductionFacts 构造与 Clone；边界：返回独立 map 与独立有理数副本。
func cloneRatMap(src map[int]*big.Rat) map[int]*big.Rat {
	out := make(map[int]*big.Rat, len(src))
	for k, v := range src {
		if v != nil {
			out[k] = exact.Clone(v)
		}
	}
	return out
}

// scaleRatMap 职责：将按次物料映射乘以精确倍率 scale（保留正值项）；使用：构造满负荷、期望与单机毛流表；边界：不修改原映射。
func scaleRatMap(src map[int]*big.Rat, scale *big.Rat) map[int]*big.Rat {
	out := make(map[int]*big.Rat, len(src))
	for k, v := range src {
		if v == nil || v.Sign() == 0 {
			continue
		}
		scaled := exact.Mul(v, scale)
		if scaled.Sign() > 0 {
			out[k] = scaled
		}
	}
	return out
}

// mapLookupScaled 职责：从有理数映射安全取值并乘以份额 share；使用：ProductionFacts 行份额查询方法；边界：缺键返回 0，绝不修改内部映射。
func mapLookupScaled(m map[int]*big.Rat, itemID int, share *big.Rat) *big.Rat {
	if m == nil || share == nil || share.Sign() == 0 {
		return exact.Zero()
	}
	v := m[itemID]
	if v == nil || v.Sign() == 0 {
		return exact.Zero()
	}
	return exact.Mul(v, share)
}

// ScaleShare 职责：返回物理机器行 machines 台占整条产线 MachineCount 台的精确配置份额 machines/N；使用：均匀拆行与配置满负荷拆账；边界：machines <= 0 或 f.MachineCount <= 0 返回错误。
func (f *ProductionFacts) ScaleShare(machines int) (*big.Rat, error) {
	if f == nil || f.MachineCount <= 0 || machines <= 0 {
		return nil, qerror("Q_E_BAD_REQUEST", fmt.Sprintf("无效的产线拆行台数 %d/%d", machines, func() int {
			if f == nil {
				return 0
			}
			return f.MachineCount
		}()))
	}
	return exact.Frac(int64(machines), int64(f.MachineCount)), nil
}

// RowConfiguredGrossInput 职责：返回 machines 台机器配置满负荷时对物品 itemID 的总毛输入（含供剂）；使用：满载带宽核验；边界：不修改只读事实。
func (f *ProductionFacts) RowConfiguredGrossInput(itemID, machines int) *big.Rat {
	if f == nil || machines <= 0 {
		return exact.Zero()
	}
	return mapLookupScaled(f.SingleMachineGrossInputs, itemID, exact.Int(int64(machines)))
}

// RowConfiguredRecipeInput 职责：返回 machines 台机器配置满负荷时纯配方槽对物品 itemID 的毛输入（不含供剂）；使用：机器入带满负荷标注与拆行容量；边界：不修改只读事实。
func (f *ProductionFacts) RowConfiguredRecipeInput(itemID, machines int) *big.Rat {
	if f == nil || machines <= 0 {
		return exact.Zero()
	}
	return mapLookupScaled(f.SingleMachineRecipeInputs, itemID, exact.Int(int64(machines)))
}

// RowConfiguredSprayInput 职责：返回 machines 台机器配置满负荷时的喷涂供剂毛消耗；使用：喷涂带满负荷核验；边界：未喷涂返回 0。
func (f *ProductionFacts) RowConfiguredSprayInput(machines int) *big.Rat {
	if f == nil || machines <= 0 || f.SingleMachineSprayInput == nil {
		return exact.Zero()
	}
	return exact.Mul(f.SingleMachineSprayInput, exact.Int(int64(machines)))
}

// RowConfiguredGrossOutput 职责：返回 machines 台机器配置满负荷时对物品 itemID 的毛输出；使用：机器出带满负荷标注与拆行容量；边界：不修改只读事实。
func (f *ProductionFacts) RowConfiguredGrossOutput(itemID, machines int) *big.Rat {
	if f == nil || machines <= 0 {
		return exact.Zero()
	}
	return mapLookupScaled(f.SingleMachineGrossOutputs, itemID, exact.Int(int64(machines)))
}

// RowExpectedGrossInput 职责：按均匀台数份额 machines/N 返回物品 itemID 的期望毛输入（含供剂）；使用：机器带期望流量与监测器核验；边界：非法台数返回 0。
func (f *ProductionFacts) RowExpectedGrossInput(itemID, machines int) *big.Rat {
	share, err := f.ScaleShare(machines)
	if err != nil {
		return exact.Zero()
	}
	return mapLookupScaled(f.ExpectedGrossInputs, itemID, share)
}

// RowExpectedRecipeInput 职责：按均匀台数份额 machines/N 返回纯配方槽对物品 itemID 的期望毛输入（不含供剂）；使用：机器入带双速率标注；边界：非法台数返回 0。
func (f *ProductionFacts) RowExpectedRecipeInput(itemID, machines int) *big.Rat {
	share, err := f.ScaleShare(machines)
	if err != nil {
		return exact.Zero()
	}
	return mapLookupScaled(f.ExpectedRecipeInputs, itemID, share)
}

// RowExpectedSprayInput 职责：按均匀台数份额 machines/N 返回喷涂通道期望供剂耗量；使用：喷涂口份额分配；边界：未喷涂返回 0。
func (f *ProductionFacts) RowExpectedSprayInput(machines int) *big.Rat {
	share, err := f.ScaleShare(machines)
	if err != nil || f.ExpectedSprayInput == nil {
		return exact.Zero()
	}
	return exact.Mul(f.ExpectedSprayInput, share)
}

// RowExpectedGrossOutput 职责：按均匀台数份额 machines/N 返回物品 itemID 的期望毛输出；使用：机器出带双速率标注；边界：非法台数返回 0。
func (f *ProductionFacts) RowExpectedGrossOutput(itemID, machines int) *big.Rat {
	share, err := f.ScaleShare(machines)
	if err != nil {
		return exact.Zero()
	}
	return mapLookupScaled(f.ExpectedGrossOutputs, itemID, share)
}

// RowExpectedNetInput 职责：按均匀台数份额 machines/N 返回跨节点期望净输入；使用：行级输入端口配对；边界：非法台数返回 0。
func (f *ProductionFacts) RowExpectedNetInput(itemID, machines int) *big.Rat {
	share, err := f.ScaleShare(machines)
	if err != nil {
		return exact.Zero()
	}
	return mapLookupScaled(f.ExpectedNetInputs, itemID, share)
}

// RowExpectedNetOutput 职责：按均匀台数份额 machines/N 返回跨节点期望净输出；使用：行级输出端口配对；边界：非法台数返回 0。
func (f *ProductionFacts) RowExpectedNetOutput(itemID, machines int) *big.Rat {
	share, err := f.ScaleShare(machines)
	if err != nil {
		return exact.Zero()
	}
	return mapLookupScaled(f.ExpectedNetOutputs, itemID, share)
}

// RowExpectedLocalRecycle 职责：按均匀台数份额 machines/N 返回同线自回流期望份额；使用：回流带与优先门核算；边界：无回流返回 0。
func (f *ProductionFacts) RowExpectedLocalRecycle(itemID, machines int) *big.Rat {
	share, err := f.ScaleShare(machines)
	if err != nil {
		return exact.Zero()
	}
	return mapLookupScaled(f.ExpectedLocalRecycle, itemID, share)
}

// Clone 职责：深拷贝整份 ProductionFacts，隔离并发候选与终检冻结快照；使用：finalizationCloner 与独立测试；边界：nil 返回 nil。
func (f *ProductionFacts) Clone() *ProductionFacts {
	if f == nil {
		return nil
	}
	cp := *f
	cp.RunsPerMinute = exact.Clone(f.RunsPerMinute)
	cp.CyclesPerMinute = exact.Clone(f.CyclesPerMinute)
	cp.ExactMachineCount = exact.Clone(f.ExactMachineCount)
	cp.RoundingMargin = exact.Clone(f.RoundingMargin)
	cp.Utilization = exact.Clone(f.Utilization)
	cp.OutputPerMinute = exact.Clone(f.OutputPerMinute)
	cp.FullOutputPerMinute = exact.Clone(f.FullOutputPerMinute)
	cp.SingleMachineOutput = exact.Clone(f.SingleMachineOutput)
	cp.PowerMW = exact.Clone(f.PowerMW)
	cp.FullPowerMW = exact.Clone(f.FullPowerMW)
	cp.PowerPerMachineMW = exact.Clone(f.PowerPerMachineMW)
	cp.PowerMultiplier = exact.Clone(f.PowerMultiplier)
	cp.RecipeInputPerRun = cloneRatMap(f.RecipeInputPerRun)
	cp.SprayInputPerRun = exact.Clone(f.SprayInputPerRun)
	cp.GrossInputPerRun = cloneRatMap(f.GrossInputPerRun)
	cp.GrossOutputPerRun = cloneRatMap(f.GrossOutputPerRun)
	cp.NetPerRun = cloneRatMap(f.NetPerRun)
	cp.ExpectedNetInputs = cloneRatMap(f.ExpectedNetInputs)
	cp.ExpectedNetOutputs = cloneRatMap(f.ExpectedNetOutputs)
	cp.ExpectedGrossInputs = cloneRatMap(f.ExpectedGrossInputs)
	cp.ExpectedGrossOutputs = cloneRatMap(f.ExpectedGrossOutputs)
	cp.ExpectedRecipeInputs = cloneRatMap(f.ExpectedRecipeInputs)
	cp.ExpectedSprayInput = exact.Clone(f.ExpectedSprayInput)
	cp.ExpectedLocalRecycle = cloneRatMap(f.ExpectedLocalRecycle)
	cp.ConfiguredNetInputs = cloneRatMap(f.ConfiguredNetInputs)
	cp.ConfiguredNetOutputs = cloneRatMap(f.ConfiguredNetOutputs)
	cp.ConfiguredGrossInputs = cloneRatMap(f.ConfiguredGrossInputs)
	cp.ConfiguredGrossOutputs = cloneRatMap(f.ConfiguredGrossOutputs)
	cp.ConfiguredRecipeInputs = cloneRatMap(f.ConfiguredRecipeInputs)
	cp.ConfiguredSprayInput = exact.Clone(f.ConfiguredSprayInput)
	cp.SingleMachineGrossInputs = cloneRatMap(f.SingleMachineGrossInputs)
	cp.SingleMachineGrossOutputs = cloneRatMap(f.SingleMachineGrossOutputs)
	cp.SingleMachineRecipeInputs = cloneRatMap(f.SingleMachineRecipeInputs)
	cp.SingleMachineSprayInput = exact.Clone(f.SingleMachineSprayInput)
	cp.Capacity = cloneProductionCapacity(f.Capacity)
	return &cp
}

// cloneProductionCapacity 职责：深拷贝 ProductionCapacity 及其全部 ItemRate 与 ExactNumber 指针；使用：ProductionFacts.Clone；边界：nil 返回 nil。
func cloneProductionCapacity(c *ProductionCapacity) *ProductionCapacity {
	if c == nil {
		return nil
	}
	cloneRates := func(list []ItemRate) []ItemRate {
		if list == nil {
			return nil
		}
		out := make([]ItemRate, len(list))
		for i, r := range list {
			r.Exact = CloneExactNumber(r.Exact)
			out[i] = r
		}
		return out
	}
	return &ProductionCapacity{
		Basis:                          c.Basis,
		OutputPerMinute:                c.OutputPerMinute,
		OutputPerMinuteExact:           CloneExactNumber(c.OutputPerMinuteExact),
		OutputPerMachinePerMinute:      c.OutputPerMachinePerMinute,
		OutputPerMachinePerMinuteExact: CloneExactNumber(c.OutputPerMachinePerMinuteExact),
		CyclesPerMinute:                c.CyclesPerMinute,
		CyclesPerMinuteExact:           CloneExactNumber(c.CyclesPerMinuteExact),
		Inputs:                         cloneRates(c.Inputs),
		Outputs:                        cloneRates(c.Outputs),
		GrossInputs:                    cloneRates(c.GrossInputs),
		GrossOutputs:                   cloneRates(c.GrossOutputs),
		Utilization:                    c.Utilization,
		UtilizationExact:               CloneExactNumber(c.UtilizationExact),
		PowerMW:                        c.PowerMW,
		PowerMWExact:                   CloneExactNumber(c.PowerMWExact),
	}
}
