package build

// 文件职责：为可移动的生产排增加以生产设备位置为依据的排布候选。
// 使用：独立优化阶段为直连、配送黑盒及物流塔黑盒派生紧排规格。
// 边界：不扩充原候选表，不运行装配，紧排方案须完成相同的接线、球面和终检步骤。

import (
	"DysonSphereBox/helper/blueprint"
	"context"
)

// productionPackingKey 职责：隔离当前候选的机排摆放和回流端口策略；使用：行装配与空间搜索；边界：仅在当前候选上下文生效。
type productionPackingKey struct{}

// ProductionPackingOptions 职责：独立控制行内接驳与全厂摆放；使用：完整候选在相同产量和运力下比较占地；边界：零值沿用原装配。
type ProductionPackingOptions struct {
	// CompactPorts 职责：按真实接头和障碍选择接口位置；使用：回流排及地面接驳；边界：不指定机排排序。
	CompactPorts bool `json:"compactPorts,omitempty"`
	// ClusterRows 职责：先摆生产设备与塔，再就近接入附属设施；使用：全场轮廓搜索；边界：既有端口也可参与该摆放。
	ClusterRows bool `json:"clusterRows,omitempty"`
	// ShortBelts 职责：使用按实际交接点布置的短带；使用：已验收布局的独立精修；边界：保留全部端口、运力和终检条件。
	ShortBelts bool `json:"shortBelts,omitempty"`
	// RecycleRack 职责：为有本地回流且具备可用端面和侧面槽的生产排试装短轴物料轨；使用：独立物理候选；边界：保留原回流和优先门验收。
	RecycleRack bool `json:"recycleRack,omitempty"`
	// PairedRows 职责：装配按单带满载拆分的相向双排；使用：独立共轨候选；边界：不选择厂界或全场布线策略。
	PairedRows bool `json:"pairedRows,omitempty"`
	// StandardPairedRows 职责：启用普通密度的紧凑相向共轨候选；使用：独立候选对照原轨；边界：适用性由实际原型、毛流和安装限制共同判定。
	StandardPairedRows bool `json:"standardPairedRows,omitempty"`
	// ProcessCells 职责：按规范流量把上游和消费生产排组合为本地塔供料单元；使用：普通塔黑盒候选；边界：保留真实余量接驳和独立证明。
	ProcessCells bool `json:"processCells,omitempty"`
	// ExchangeUnits 职责：在相同槽形的完整机排或箱体间优化指派；使用：固定原布局后；边界：已有跨单元实物接线的设备保持原位。
	ExchangeUnits bool `json:"exchangeUnits,omitempty"`
	// MatchInputs 职责：优化同等进料份额与真实取料口的匹配；使用：实物端口落位之后；边界：不改变同一规范边的总额或机器归属。
	MatchInputs bool `json:"matchInputs,omitempty"`
	// GroupConnectedUnits 职责：依真实接驳关系依次摆放机排和边界设施；使用：短带精修；边界：每个单元仍保持原实体和端口。
	GroupConnectedUnits bool `json:"groupConnectedUnits,omitempty"`
	// LocalSupplyCells 职责：在配送箱与实际消费端之间先装配独立物流单元；使用：Mode2黑盒候选；边界：零值沿用原设施落位及布线。
	LocalSupplyCells bool `json:"localSupplyCells,omitempty"`
	// CompactFlyCells 职责：在小型配送黑盒中按箱体轮廓与真实槽位试装短接；边界：各选区沿用同一份已验收成品的成本上界。
	CompactFlyCells bool `json:"compactFlyCells,omitempty"`
	// InsetPolarUnits 职责：尝试将已有极区落位的边缘单元跟随实际端口向内移动，不改变纬带和机器配方。
	InsetPolarUnits bool `json:"insetPolarUnits,omitempty"`
	// GridWidth 与 GridHeight 为已通过验收的单区工厂尺寸；使用：为网表装箱限定尝试范围；边界：多区保留自己的原生坐标预算。
	GridWidth  int `json:"gridWidth,omitempty" min:"0" max:"32767"`
	GridHeight int `json:"gridHeight,omitempty" min:"0" max:"32767"`
}

// SingleAreaGrid 职责：读取已验收工厂的编码矩形；使用：约束新候选的平面试摆；边界：多区之间的经向细格不同，不合并为平面尺寸。
func (snapshot VerifiedSnapshot) SingleAreaGrid() (width, height int) {
	if snapshot.dataMismatch() || len(snapshot.geometry.data.document.Areas) != 1 {
		return 0, 0
	}
	area := snapshot.geometry.data.document.Areas[0]
	return int(area.Width), int(area.Height)
}

// CanCompactFlyCells 限定小型配送黑盒的独立精修范围；具体装配策略须与获准成品的选区和拓扑匹配。
func (input *PreparedInput) CanCompactFlyCells() bool {
	return input.Mode() == 2 && input.request.Plan.MachineCount >= 2 && input.request.Plan.MachineCount <= 8
}

// PolarInsetRefinements 从获准的跨纬环塔场派生外缘回填位置；保留原塔和货槽结构，同时比较原装箱器的接线优先次序与列高。
func (snapshot VerifiedSnapshot) PolarInsetRefinements(seed StationCandidateSpec) []StationCandidateSpec {
	if snapshot.dataMismatch() || seed.Kind != "blackbox" || seed.ProductionPacking.InsetPolarUnits {
		return nil
	}
	surface := snapshot.geometry.data.surface
	if surface == nil || !surface.rootCoordinates || len(surface.areas) < 2 || surface.plan == nil {
		return nil
	}
	selection, ok := densityLatitudeSelectionFor(surface.plan.LatitudeZone)
	if !ok || selection.tier != 5 {
		return nil
	}
	seed.ProductionPacking.InsetPolarUnits = true
	alternatives := make([]StationCandidateSpec, 0, 4)
	for _, order := range []int{seed.Order, seed.Order ^ 2} {
		for _, height := range []int{seed.HeightChoice, 1 - seed.HeightChoice} {
			trial := seed
			trial.Order, trial.HeightChoice = order, height
			alternatives = append(alternatives, trial)
		}
	}
	return alternatives
}

// apply 职责：将当前规格的几何选项绑定到其装配上下文；使用：共同生产排入口；边界：基线不改上游上下文。
func (options ProductionPackingOptions) apply(ctx context.Context) context.Context {
	if options == (ProductionPackingOptions{}) {
		return ctx
	}
	return context.WithValue(ctx, productionPackingKey{}, options)
}

// productionPackingOptions 职责：读取候选级几何选择；使用：端口与摆放各取所需；边界：缺省保持原有算法。
func productionPackingOptions(ctx context.Context) ProductionPackingOptions {
	if ctx == nil {
		return ProductionPackingOptions{}
	}
	options, _ := ctx.Value(productionPackingKey{}).(ProductionPackingOptions)
	return options
}

// compactProductionLayout 职责：判定是否先摆生产主体；使用：全厂单元定位；边界：与端口缩短独立。
func compactProductionLayout(ctx context.Context) bool {
	options := productionPackingOptions(ctx)
	return options.ClusterRows || options.GroupConnectedUnits
}

// compactProductionPorts 职责：判定是否按真实占位收紧接头；使用：行回流和厂界入口；边界：保留净空、优先槽和出货能力。
func compactProductionPorts(ctx context.Context) bool {
	return productionPackingOptions(ctx).CompactPorts
}

// shortProductionBelts 职责：读取当前候选的短带策略；使用：机排、配送及塔接驳布线；边界：各候选独享选择。
func shortProductionBelts(ctx context.Context) bool {
	return productionPackingOptions(ctx).ShortBelts
}

// unchangedPackingRefinement 职责：在唯一新增操作确实未改变布局时结束当前候选；使用：换位和指派在实物上证明无变化之后；
// 边界：还有其它构造策略时必须执行完整装配，取消始终先返回，基线的两项摆放配置不属于本次增量。
func unchangedPackingRefinement(ctx context.Context, delta ProductionPackingOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	options := productionPackingOptions(ctx)
	options.CompactPorts, options.ClusterRows = false, false
	if options == delta {
		return &blueprint.Error{Code: "GEN_I_DENSITY_EQUIVALENT", Message: "现有实物接线与这项精修的最优指派一致"}
	}
	return nil
}

// HasProductionPackingChoices 职责：判定一次请求是否有多台制造设备可比较间距；使用：独立优化和成品评分；边界：内部物流实验模式和单机沿用既有流程。
func (req Request) HasProductionPackingChoices() bool {
	return req.Mode >= 1 && req.Mode <= 4 && req.Plan.MachineCount > 1
}

// ShortBeltOptions 职责：从已验收的完整布局派生彼此独立的短线算法；使用：同一份批准成本约束所有方案；
// 边界：满载共轨按真实配方、臂和带的必要条件派发，回流门和箱塔照原契约验收。
func (input *PreparedInput) ShortBeltOptions(base ProductionPackingOptions, cascade bool) []ProductionPackingOptions {
	short := base
	short.ShortBelts = true
	var choices []ProductionPackingOptions
	if input.CanUseRecycleRack() {
		rack := short
		rack.RecycleRack, rack.CompactPorts, rack.ClusterRows = true, true, true
		choices = append(choices, rack)
	}
	if cascade && input.Mode() == 1 {
		alternate := short
		alternate.ClusterRows = !short.ClusterRows
		return append(choices, short, alternate)
	}
	if input.CanPairStandardRows() {
		standard := base
		standard.StandardPairedRows = true
		choices = append(choices, standard)
	}
	paired := false
	if input.Density() == densityDense && !input.request.Setting.EnableFlowMonitor && !input.request.Setting.EnableIntermediateBuffer {
		for _, p := range input.request.productions {
			r, err := datasetRecipeForProduction(input.dataset, p)
			if err == nil && p.MachineCount >= 2 && densePairRecipe(p, r) && referenceLowRecipe(p, r) && referenceSingleArmsSufficient(p, r, input.request.Setting.InserterLv) {
				paired = true
				break
			}
		}
	}
	if paired {
		rows := base
		rows.PairedRows = true
		choices = append(choices, rows)
		if input.Mode() != 1 {
			rows.ExchangeUnits = true
			rows.MatchInputs = true
			choices = append(choices, rows)
		}
	}
	if input.Mode() != 1 {
		exchange := base
		exchange.ExchangeUnits = true
		choices = append(choices, exchange)
	}
	match := base
	match.MatchInputs = true
	choices = append(choices, match)
	choices = append(choices, short)
	if input.Mode() != 1 || len(input.request.productions) > 1 {
		short.GroupConnectedUnits = true
		choices = append(choices, short)
	}
	return choices
}

// CanPairStandardRows 职责：在派发前检查普通相向排的必要工况；使用：基础机排及有相同物料边界的其它规格；边界：槽位和完整带宽仍在装配时核验。
func (input *PreparedInput) CanPairStandardRows() bool {
	if input.Density() != densityStandard || input.request.Setting.EnableIntermediateBuffer || input.policy.separateBelts {
		return false
	}
	for _, p := range input.request.productions {
		r, err := datasetRecipeForProduction(input.dataset, p)
		if err == nil && p.MachineCount >= 2 && densePairRecipe(p, r) {
			return true
		}
	}
	return false
}

// CanTightenSupplyWindows 职责：筛选值得重排满带供给组的原生工厂；使用：配送厂首轮精修之后；边界：普通、跨模式或单股原料不重复试算。
func (input *PreparedInput) CanTightenSupplyWindows() bool {
	return input.Mode() == 2 && input.Density() == densityDense && input.geometry.Strategy == "native-window" &&
		len(input.request.productions) > 1 && parallelFactoryImports(input.request) &&
		len(input.request.search.NativeWindowRows) > 0 && denseAdjacentIdealRows(input.nativeWorkload) >= input.request.search.NativeWindowRows[0]
}

// TighterSupplyWindows 职责：从已验收的真实矩形生成横向、纵向以及联合收紧的窗口；使用：将箱喂料与已有胜者的满载机排结合；
// 边界：每轴以窗口的三十二分之一（至少一格）作局部步长，所有物理路径按原生坐标重算，失败保留当前工厂。
func TighterSupplyWindows(winner ProductionPackingOptions, width, height int) []ProductionPackingOptions {
	if width < 2 || height < 2 {
		return nil
	}
	dx, dy := max(1, width/32), max(1, height/32)
	result := make([]ProductionPackingOptions, 0, 3)
	for _, size := range [][2]int{{width, height - dy}, {width - dx, height}, {width - dx, height - dy}} {
		result = append(result, ProductionPackingOptions{PairedRows: winner.PairedRows, LocalSupplyCells: true, MatchInputs: true, GridWidth: size[0], GridHeight: size[1]})
	}
	return result
}

// productionPackingSeed 职责：标识一个基础布局族中有实际差异的紧排起点；使用：避免按每个软列高重复派发同一策略；边界：互不兼容的物理门、供料组及行阵各自保留。
type productionPackingSeed struct {
	family string
	model  int16
	shelf  bool
}

// productionPackingSeedLimit 职责：限定优化阶段的物理起点数；使用：所有物流族；边界：每个起点只比较三种紧排选项。
const productionPackingSeedLimit = 4

// productionPackingVariants 职责：先派生已选规格，再补少量不同物理起点；使用：完整原搜索结束后；
// 边界：仅返回优化规格，不重新执行基线，已使用紧排的规格也不重复运行。
func productionPackingVariants[T any](input *PreparedInput, winner *T, base []T, field func(*T) (productionPackingSeed, *ProductionPackingOptions)) []T {
	if !input.request.HasProductionPackingChoices() {
		return nil
	}
	// 直连可能需要独立厂界列。箱/塔只有厂内机器回流才会读取原 CompactPorts 策略。
	compactPorts := input.request.Mode == 1
	if !compactPorts && !input.request.Setting.EnableIntermediateBuffer {
		recycle, err := denseBlackboxHasMachineRecycle(input.request.productions, input.dataset)
		compactPorts = err != nil || recycle
	}
	seen := map[productionPackingSeed]bool{}
	var result []T
	add := func(spec T, approved bool) {
		key, options := field(&spec)
		if options == nil || *options != (ProductionPackingOptions{}) || seen[key] {
			return
		}
		seen[key] = true
		for _, variant := range [...]ProductionPackingOptions{{CompactPorts: true}, {CompactPorts: true, ClusterRows: true}, {ClusterRows: true}} {
			if !compactPorts && (!variant.CompactPorts || approved && !variant.ClusterRows) {
				continue
			}
			*options = variant
			result = append(result, spec)
		}
	}
	if winner != nil {
		add(*winner, true)
	}
	for _, spec := range base {
		if len(seen) >= productionPackingSeedLimit {
			break
		}
		add(spec, false)
	}
	return result
}

// ConnectedProductionPackingVariants 职责：派生直连紧排规格；使用：原直连列表或其获选规格；边界：单机直递、街道等采用独立的布局机制。
func ConnectedProductionPackingVariants(input *PreparedInput, winner *ConnectedCandidateSpec, base []ConnectedCandidateSpec) []ConnectedCandidateSpec {
	return productionPackingVariants(input, winner, base, func(spec *ConnectedCandidateSpec) (productionPackingSeed, *ProductionPackingOptions) {
		if spec.MachineDirect != nil || spec.MallCells.MachinesPerCell > 0 || spec.Street || spec.ProducerSplits || spec.BentRows {
			return productionPackingSeed{}, nil
		}
		return productionPackingSeed{family: string(spec.InputGroup()), model: spec.CascadeModel, shelf: spec.SpatialRows}, &spec.ProductionPacking
	})
}

// DistributorProductionPackingVariants 职责：派生配送紧排规格；使用：原配送组或其获选规格；边界：只扩展能移动的黑盒或普通行阵。
func DistributorProductionPackingVariants(input *PreparedInput, winner *DistributorCandidateSpec, base []DistributorCandidateSpec) []DistributorCandidateSpec {
	if input.request.Mode != 2 {
		return nil
	}
	return productionPackingVariants(input, winner, base, func(spec *DistributorCandidateSpec) (productionPackingSeed, *ProductionPackingOptions) {
		if spec.Street || spec.LargeField || spec.Topology != DistributorDenseBlackbox && spec.Topology != DistributorStandardField {
			return productionPackingSeed{}, nil
		}
		return productionPackingSeed{family: spec.GroupID, model: spec.CascadeModel, shelf: spec.RowPacking}, &spec.ProductionPacking
	})
}

// StationProductionPackingVariants 职责：派生塔黑盒紧排规格；使用：原塔试装组或其获选规格；边界：固定、街道和工序专用模板保持原规格。
func StationProductionPackingVariants(input *PreparedInput, winner *StationCandidateSpec, base []StationCandidateSpec) []StationCandidateSpec {
	return productionPackingVariants(input, winner, base, func(spec *StationCandidateSpec) (productionPackingSeed, *ProductionPackingOptions) {
		if spec.Kind != "blackbox" || spec.Street || spec.HubModules || spec.BranchChains || spec.Quadrants {
			return productionPackingSeed{}, nil
		}
		return productionPackingSeed{family: spec.ProductionTrialClass(), model: spec.CascadeModel, shelf: spec.RowPacking}, &spec.ProductionPacking
	})
}
