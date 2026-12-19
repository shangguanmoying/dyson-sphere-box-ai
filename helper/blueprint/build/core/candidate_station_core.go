package build

// 文件职责：定义物流塔具名候选、纯枚举和单次联合装配的领域边界。
// 使用：工作流工具按只读输入枚举规格，再独立求解、验证和编码。
// 边界：单次求解不调度、不择优、不编码；枚举、归一化与装配只消费具名策略。

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/contract"
	"DysonSphereBox/helper/blueprint/build/shared/stationlayout"
)

// StationSearchOptions 职责：选择有限候选族；使用：工具默认参数或显式枚举；边界：空族等于all，不能覆盖设备事实或删除不合资格保护。
type StationSearchOptions struct {
	// WarperStock 是工作流给专用补给槽设置的库存上限，旧调用的零值取默认值。
	WarperStock int `json:"warperStock"`
	// Family 职责：选择all、blackbox或field；使用：显式候选组；边界：field仅返回真实合资格的密铺塔场。
	Family string `json:"family" enum:",all,blackbox,field"`
	// StandardRowSpans 职责：显式选择普通短行装箱；使用：普通塔枚举；边界：空表保留旧默认，密铺不消费。
	StandardRowSpans []float64 `json:"standardRowSpans"`
	// StandardRowPacking 职责：显式启用普通功能行阵；使用：生产方案；边界：默认关闭，不影响密铺和旧差分基线。
	StandardRowPacking bool `json:"standardRowPacking"`
}

// DefaultStationSearchOptions 职责：集中提供塔候选默认策略；使用：工作流工具注册；边界：不按模式密度复制默认值。
func DefaultStationSearchOptions() StationSearchOptions {
	return StationSearchOptions{Family: "all", WarperStock: 500}
}

// ValidateStationSearchOptions 职责：校验有限塔候选族枚举；使用：ToolSpec 静态参数及核心资格入口；边界：纯函数，空字符串保留既有 all 语义，不读取设备或装配。
func ValidateStationSearchOptions(options StationSearchOptions) error {
	if err := validateWarperStock(options.WarperStock); err != nil {
		return err
	}
	if err := validateStandardRowSpans(options.StandardRowSpans); err != nil {
		return err
	}
	switch options.Family {
	case "", "all", "blackbox", "field":
		return nil
	default:
		return &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "未知物流塔候选族"}
	}
}

// StationCandidateSpec 职责：保存一个塔候选实际消费的全部策略值；使用：跨步骤只读交接；边界：无建筑指针、回调或工作流身份，不携带旧编号。
type StationCandidateSpec struct {
	// ProductionPacking 职责：选择黑盒内部接头和机排策略；使用：与同族塔布局比较；边界：塔数、供需槽和容量仍须按原规则验收。
	ProductionPacking ProductionPackingOptions `json:"productionPacking,omitempty,omitzero"`
	// CascadeModel 指定塔黑盒内多级净产出通道的真实分流模型；使用：同组评分；边界：零值保留原规格。
	CascadeModel int16 `json:"cascadeModel,omitempty"`
	// WholeRowSupply 优先试装满载生产行按下游机排分货、同时排出副产物的塔口布局。
	WholeRowSupply bool `json:"wholeRowSupply,omitempty"`
	// CoproductOverflow 将已过全部取料臂的同源余料接回联产消费工序的上游。
	CoproductOverflow bool `json:"coproductOverflow,omitempty"`
	// TerminalSupplyShares 满足相邻两种成品与前置设备的实物三路份额。
	TerminalSupplyShares bool `json:"terminalSupplyShares,omitempty"`
	// CompactProcess 装配相向共轨和有独立实物余料口的联产收集路线。
	CompactProcess bool `json:"compactProcess,omitempty"`
	// ShortenFreeBelts 在机排与接驳口固定后，缩短两端之间没有物料取放的带段。
	ShortenFreeBelts   bool `json:"shortenFreeBelts,omitempty"`
	NativeOutputRatios bool `json:"nativeOutputRatios,omitempty"`
	// CasimirTracks 按整数区域封闭配方净流，混源进料按区域放置真实优先门。
	CasimirTracks bool   `json:"casimirTracks,omitempty"`
	CasimirLayout string `json:"casimirLayout,omitempty"`
	// CasimirRibbon 启用普通模式的三级整数工序轨、区域实物塔口和相向紧凑机列。
	CasimirRibbon bool `json:"casimirRibbon,omitempty"`
	// CasimirSectionFit 缩短相向制造台的实际物料截面，使用实体跨层出货。
	CasimirSectionFit bool `json:"casimirSectionFit,omitempty"`
	// CasimirCompactDose 将密铺分区的供剂串联顺序与厂区既有边界一起用于布线。
	CasimirCompactDose bool `json:"casimirCompactDose,omitempty"`
	Quadrants          bool `json:"quadrants,omitempty"`
	FoundryProfile     int  `json:"foundryProfile,omitempty"`
	// FoundryPrototypePitch 比较真实原型节距，保留原有满载半排和端口分配。
	FoundryPrototypePitch bool `json:"foundryPrototypePitch,omitempty"`
	// WidebandRails 保留重复炼化区的配比，并用实际同料串供轨连接满载份额。
	WidebandRails bool `json:"widebandRails,omitempty"`
	// HubReroute 独立比较端点固定后的自由带接线，保留原黑盒候选。
	HubReroute       bool `json:"hubReroute,omitempty"`
	HubFaceNeighbors bool `json:"hubFaceNeighbors,omitempty"`
	// ComparePriorityHub 在联产与进口竞争时，用相同来源终检比较集中供给和整机分段两种布局。
	ComparePriorityHub bool `json:"comparePriorityHub,omitempty"`
	// HubOrderSpray 以已放置供剂口重排同物料串供，首尾条件不变。
	HubOrderSpray bool `json:"hubOrderSpray,omitempty"`
	// HubModules 归并真实工序、边界及低流量终端，只影响普通候选的实体排布。
	HubModules bool `json:"hubModules,omitempty"`
	// HubCoatedTrunks 允许同料外供在独立喷涂前共享一条已经额定的实体主干。
	HubCoatedTrunks bool `json:"hubCoatedTrunks,omitempty"`
	// SharedStationCoaters 在支路物料和喷涂条件相同且供剂可达时共享喷涂机。
	SharedStationCoaters bool `json:"sharedStationCoaters,omitempty"`
	// HubFlatLayout 保留同一物流架构的扁平排布，与刚体工序组比较真实占地。
	HubFlatLayout bool `json:"hubFlatLayout,omitempty"`
	// HubProductionStreet 装配高流量工序的实体共轨区。
	HubProductionStreet bool `json:"hubProductionStreet,omitempty"`
	// HubInterleave 职责：允许在已有短接的机排之间独立摆位；使用：生产街道；边界：保留原料口与回路。
	HubInterleave bool `json:"hubInterleave,omitempty"`
	// HubCompactBanks 职责：缩小生产街道同侧机排的余量；使用：密铺黑盒候选；边界：保留主通道宽度、完整刚体和净流份额。
	HubCompactBanks bool `json:"hubCompactBanks,omitempty"`
	// TerminalSeams 职责：比较末端机间和实带交接；使用：黑盒街道；边界：终检核对全部规范份额。
	TerminalSeams bool `json:"terminalSeams,omitempty"`
	// SprayStreets 为两排同料机器选择共用的喷涂前缀，并在最终记录上检查通往各取料端的路径。
	SprayStreets       bool `json:"sprayStreets,omitempty"`
	FoldProductionRows bool `json:"foldProductionRows,omitempty"`
	// MallCells 保存按规范物料份额分组的制造单元规模及接线方向。
	MallCells MallCellSpec `json:"mallCells"`
	// BranchChains 允许在普通汇入布局中把合法内部料带替换为已验证的逐列直递。
	BranchChains bool `json:"branchChains,omitempty"`
	// ContourPacking 允许独立产线及塔占用对方轮廓的真实空位。
	ContourPacking bool `json:"contourPacking,omitempty"`
	// SmallStationFit 职责：启用小型厂的独立实体轮廓靠拢；使用：旧成品之后的候选；边界：保持生产行、塔库存及规范流。
	SmallStationFit bool `json:"smallStationFit,omitempty"`
	// SmallStationFitRank 职责：选择近端塔落点的有界序号；使用：小厂轮廓候选；边界：序号只用于实际预检通过的点。
	SmallStationFitRank int `json:"smallStationFitRank,omitempty"`
	// HalfOffsetRack 给短面三轨机列增加半格相位的备选，保留整数轨候选供同窗比较。
	HalfOffsetRack bool `json:"halfOffsetRack,omitempty"`
	// WarperStock 随候选保留到精修和终检；零值表示关闭。
	WarperStock int `json:"warperStock,omitempty"`
	// RowPacking 职责：启用普通功能行阵；使用：显式近方形候选；边界：与共享塔场的FieldPacking配置独立。
	RowPacking bool `json:"rowPacking"`
	// InputFingerprint 职责：绑定规范输入；使用：阻止跨任务误用；边界：不代替实体终检。
	InputFingerprint string `json:"inputFingerprint"`
	// Kind 职责：选择黑盒、共享塔场或固定塔容量组拓扑；使用：单次求解；边界：未知值拒绝。
	Kind string `json:"kind"`
	// Density 职责：绑定普通或密铺硬规则；使用：一致性校验；边界：不得改写输入密度。
	Density string `json:"density"`
	// StationID 职责：绑定真实物流塔原型；使用：共享设备查询；边界：不允许改变输入模式的塔。
	StationID int `json:"stationId"`
	// Order 职责：选择机器行空间排序；使用：单次装箱；边界：不改变机器数。
	Order int `json:"order"`
	// MaxSpan 职责：限制独立机器行工作格跨度；使用：实际拆行；边界：不扩大带容量。
	MaxSpan float64 `json:"maxSpan"`
	// Refine 职责：启用局部小数位姿搜索；使用：单次几何策略；边界：不放宽碰撞。
	Refine bool `json:"refine"`
	// Street 职责：启用连续街道；使用：有资格的机器行；边界：不产生另一个候选。
	Street bool `json:"street"`
	// Rotation 职责：选择街道四分之一转朝向；使用：装配；边界：无街道时归零。
	Rotation int `json:"rotation"`
	// Groups 职责：选择街道容量分组；使用：局部构造；边界：保持既有0、2、-1策略。
	Groups int `json:"groups"`
	// LatitudeSpan 职责：保存已取整的纬向工作预算；使用：装箱与最终范围核对；边界：零表示未显式限制。
	LatitudeSpan float64 `json:"latitudeSpan"`
	// BackfillOuterRow 在已验证的球面窗口内试放撑宽外缘的机排，复用实际塔距和连接端点。
	BackfillOuterRow bool `json:"backfillOuterRow,omitempty"`
	// MaterialOrder 职责：启用物料相邻排序及供剂网络；使用：大厂布局；边界：不改规范流图。
	MaterialOrder bool `json:"materialOrder"`
	// ConsumerFirst 职责：选择消费者优先；使用：物料排序；边界：与枢纽优先保持不同身份。
	ConsumerFirst bool `json:"consumerFirst"`
	// LinearTowers 职责：选择塔阵列单行；使用：外部塔布局；边界：仍满足真实塔距。
	LinearTowers bool `json:"linearTowers"`
	// HeightChoice 职责：选择真实占位测量的高度方案；使用：单次装配前测量；边界：不是候选调度。
	HeightChoice int `json:"heightChoice"`
	// GroundTracks 职责：启用地面机器轨；使用：独立实体策略；边界：不改变密度。
	GroundTracks bool `json:"groundTracks"`
	// IndependentStations 职责：使真实塔单独落位；使用：全场占位；边界：塔距不放宽。
	IndependentStations bool `json:"independentStations"`
	// HoleSpan 职责：启用20或18格空洞填充；使用：短行拓扑；边界：零为关闭。
	HoleSpan float64 `json:"holeSpan"`
	// BentRows 职责：启用真实L/U接角；使用：18格空洞策略；边界：不使用虚假矩形重叠。
	BentRows bool `json:"bentRows"`
	// ProducerSplits 职责：启用真实产物分流树；使用：有限拓扑；边界：仍需逐边证明。
	ProducerSplits bool `json:"producerSplits"`
	// SplitterModel 职责：指定真实分流器形态；使用：生产者分流；边界：当前只覆盖Model39。
	SplitterModel int16 `json:"splitterModel"`
	// PairedOutputs 职责：启用双侧过滤；使用：多去向输出；边界：与原单侧保持独立候选。
	PairedOutputs bool `json:"pairedOutputs"`
	// Compact 职责：启用黑盒空间靠拢或塔场库存紧排；使用：完整真实轮廓或容量组；边界：不减小碰撞盒、槽位或端口约束。
	Compact bool `json:"compact"`
	// SharedOutputs 职责：启用同物料边界合流；使用：共享出口；边界：无合流资格时枚举移除此修饰。
	SharedOutputs bool `json:"sharedOutputs"`
	// BalancedFrame 职责：启用均衡矩形及预留供电；使用：合资格原生厂；边界：不扩大用户纬带。
	BalancedFrame bool `json:"balancedFrame"`
	// SharedInputs 职责：启用共享原料轨；使用：边界聚合；边界：保留物料角色和容量。
	SharedInputs bool `json:"sharedInputs"`
	// IndependentSupply 职责：试排独立塔口供料；使用：已核验的小型普通塔精修；边界：保留物料图及用户设置。
	IndependentSupply bool `json:"independentSupply,omitempty"`
	// RefineryCollinear 职责：启用同侧炼油轨；使用：真实炼油资格；边界：不替代其它机器模板。
	RefineryCollinear bool `json:"refineryCollinear"`
	// ChemicalFour 职责：启用四端化工模板；使用：既有资格；边界：炼油候选同时保留该能力以支持混合工厂。
	ChemicalFour bool `json:"chemicalFour"`
	// MaterialNetworks 职责：启用全场物料网络；使用：物料布局族；边界：不代表拓扑已验证。
	MaterialNetworks bool `json:"materialNetworks"`
	// FieldPacking 职责：保存塔场阵列或普通功能行阵的实际放置策略；使用：单次装配；边界：不包含编号，不改变拓扑或设备。
	FieldPacking StationFieldPacking `json:"fieldPacking"`
	// NearbyInputPorts 职责：标识获选规格派生的就近口精修；使用：引擎显式新候选；边界：不携带winner实体。
	NearbyInputPorts bool `json:"nearbyInputPorts"`
}

// algorithmContext 职责：将显式塔策略适配到现有几何原语；使用：单候选局部计算；边界：上下文仅在本次调用内存在，不跨步骤保存。
func (spec StationCandidateSpec) algorithmContext(ctx context.Context, req Request) context.Context {
	for _, entry := range []struct {
		key     any
		enabled bool
	}{
		{denseGroundTracksKey{}, spec.GroundTracks}, {independentStationPlacementKey{}, spec.IndependentStations},
		{denseBentRowsKey{}, spec.BentRows}, {denseProducerSplittersKey{}, spec.ProducerSplits},
		{denseShortPairedOutputsKey{}, spec.PairedOutputs}, {denseSpatialCompactKey{}, spec.Compact && spec.Kind != "field" || spec.HoleSpan > 0},
		{denseStationSharedOutputsKey{}, spec.SharedOutputs}, {denseStationSharedInputsKey{}, spec.SharedInputs},
		{refineryCollinearKey{}, spec.RefineryCollinear}, {chemicalFourKey{}, spec.ChemicalFour},
		{denseMaterialNetworksKey{}, spec.MaterialNetworks}, {stationInputAssignmentKey{}, spec.NearbyInputPorts},
	} {
		if entry.enabled {
			ctx = context.WithValue(ctx, entry.key, true)
		}
	}
	if spec.HoleSpan > 0 {
		ctx = context.WithValue(ctx, denseSpatialHolesKey{}, spec.HoleSpan)
	}
	if spec.ProducerSplits {
		ctx = context.WithValue(ctx, splitterGateModelKey{}, spec.SplitterModel)
	}
	if spec.BalancedFrame {
		ctx = denseBalancedFrameContext(ctx)
		ctx = context.WithValue(ctx, denseUnitPowerRequestedKey{}, req.Setting.NeedPower == nil || *req.Setting.NeedPower)
	}
	if root, _ := ctx.Value(densityPolarRootKey{}).(bool); root && spec.SharedInputs {
		ctx = context.WithValue(ctx, densityPrototypeFootprintKey{}, true)
	}
	return ctx
}

// checkStationInput 职责：核对塔模式和共享设备事实；使用：枚举与单解入口；边界：零值或其它模式不回退为塔。
func checkStationInput(input *PreparedInput) (contract.StationConfig, error) {
	if input == nil || input.dataset == nil || input.graph == nil || input.policy == nil || input.policy.station == nil || (input.request.Mode != 3 && input.request.Mode != 4) {
		return contract.StationConfig{}, &blueprint.Error{Code: "GEN_E_MODE", Message: "物流塔核心需要完整的行星塔或星际塔输入"}
	}
	config := input.policy.station.Config
	if err := stationlayout.ValidateConfiguration(config); err != nil {
		return config, err
	}
	if config.Mode != input.request.Mode {
		return config, &blueprint.Error{Code: "GEN_E_MODE", Message: "物流塔事实与输入模式不一致"}
	}
	return config, nil
}

// EnumerateStationCandidates 职责：返回普通或密铺塔所有有效具名候选；使用：引擎建立隔离候选组；边界：不装配实体、不执行候选、不选择结果。
func EnumerateStationCandidates(ctx context.Context, input *PreparedInput, options StationSearchOptions) ([]StationCandidateSpec, error) {
	if input == nil {
		return nil, &blueprint.Error{Code: "GEN_E_MODE", Message: "物流塔输入为空"}
	}
	ctx = input.algorithmContext(ctx)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config, err := checkStationInput(input)
	if err != nil {
		return nil, err
	}
	if options.Family == "" {
		options.Family = DefaultStationSearchOptions().Family
	}
	if err := ValidateStationSearchOptions(options); err != nil {
		return nil, err
	}
	b, err := input.newAssembly(ctx, nil)
	if err != nil {
		return nil, err
	}
	req := input.request
	plans, fieldBudget := stationRowPlans(), 0
	dominant := false
	for _, p := range req.productions {
		if p.MachineCount*2 >= req.Plan.MachineCount && p.MachineCount >= 2*req.Setting.MaxMachineInALine {
			dominant = true
			break
		}
	}
	if req.Density == densityDense {
		prepared, err := prepareStationLayoutInput(ctx, req, input.dataset, b.setting, input.graph)
		if err != nil {
			return nil, err
		}
		plans, fieldBudget, err = b.enumerateDenseStationPlans(ctx, req, input.dataset, prepared)
		if err != nil {
			return nil, err
		}
	} else {
		if input.policy.sharedSupply && (dominant || options.Family == "field") && len(req.productions) > 1 && !b.setting.EnableIntermediateBuffer &&
			(req.SurfaceLayout == nil || !req.SurfaceLayout.polarRoot) && !needsByproductPriority(req.Plan, b.flowGraph, input.dataset) {
			recycle, err := denseBlackboxHasMachineRecycle(req.productions, input.dataset)
			if err != nil {
				return nil, err
			}
			if !recycle {
				fieldBudget = 4
			}
		}
		for _, plan := range stationRowPlans() {
			plan.spec.IndependentStations = true
			plans = append(plans, plan)
		}
		for _, plan := range standardStationRowPlans(options.StandardRowSpans) {
			plan.spec.RowPacking = options.StandardRowPacking
			plans = append(plans, plan)
		}
	}
	specs, err := b.stationCandidateSpecs(ctx, req, input.dataset, "station-"+req.Density, plans)
	if err != nil {
		return nil, err
	}
	result := []StationCandidateSpec{}
	if options.Family != "field" {
		if mallCellsEligible(input) {
			if refineryMallEligible(input) {
				result = append(result, StationCandidateSpec{Kind: mallCellKind, MallCells: MallCellSpec{MachinesPerCell: 4, Profile: 1, SharedFurnaceRows: true, FanInTower: true}})
			}
			cells := mallCellCandidates(input.request.Plan.MachineCount)
			if req.Plan.MachineCount <= 24 {
				for _, cell := range cells {
					cell.TowerInfill = true
					result = append(result, StationCandidateSpec{Kind: mallCellKind, MallCells: cell})
				}
			}
			for _, cell := range cells {
				result = append(result, StationCandidateSpec{Kind: mallCellKind, MallCells: cell})
			}
		}
		if plan, ok := casimirTracks(input); ok {
			if req.Density == densityStandard {
				if _, valid := planCasimirRibbon(input, plan); valid {
					fitted := StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 48, IndependentStations: true, CasimirTracks: true, CasimirRibbon: true, CasimirSectionFit: true}
					result = append(result, fitted)
					result = append(result, StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 48, IndependentStations: true, CasimirTracks: true, CasimirRibbon: true})
				}
				if _, valid := casimirLayoutPlan(input, plan, casimirPaired); valid {
					result = append(result, StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 48, IndependentStations: true, CasimirTracks: true, CasimirLayout: casimirPaired})
				}
			}
			if req.Density == densityDense {
				result = append(result, StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 48, IndependentStations: true, CasimirTracks: true, CasimirCompactDose: true})
			}
			result = append(result, StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 48, IndependentStations: true, CasimirTracks: true})
			if req.Density == densityDense {
				if _, valid := casimirLayoutPlan(input, plan, casimirPaired); valid {
					result = append(result, StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 48, Order: 2, IndependentStations: true, CasimirTracks: true, CasimirLayout: casimirPaired})
				}
			}
			if _, valid := casimirLayoutPlan(input, plan, casimirDirect); valid {
				result = append(result, StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 48, IndependentStations: true, CasimirTracks: true, CasimirLayout: casimirDirect})
			}
		}
		if len(priorityFactoryPlan(input)) != 0 {
			if req.Plan.MachineCount >= 64 {
				if prioritySharedSupplyEligible(input) {
					result = append(result, StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 54, Order: 2, IndependentStations: true, MaterialOrder: true, MaterialNetworks: true, ConsumerFirst: true, SharedOutputs: true})
				}
				result = append(result, StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 44, Order: 1, IndependentStations: true})
				result = append(result, StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 54, Order: 3, IndependentStations: true})
			}
			result = append(result, StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 54, IndependentStations: true})
		}
		if _, ok := widebandRails(input); ok {
			result = append(result, StationCandidateSpec{Kind: refineryCellsKind, MaxSpan: 36, IndependentStations: true, WidebandRails: true})
		}
		if refineryCellPlan(input) != 0 {
			result = append(result, StationCandidateSpec{Kind: refineryCellsKind, MaxSpan: 36, Order: 1, IndependentStations: true})
			result = append(result, StationCandidateSpec{Kind: refineryCellsKind, MaxSpan: 36, IndependentStations: true})
		}
		if refineryFactoryEligible(input) {
			if req.Plan.MachineCount >= 64 {
				result = append(result, StationCandidateSpec{Kind: refineryFactoryKind, MaxSpan: 36, Order: 3, IndependentStations: true})
			}
			for order, span := range []float64{36, 52, 28} {
				result = append(result, StationCandidateSpec{Kind: refineryFactoryKind, MaxSpan: span, Order: order, IndependentStations: true})
			}
		}
		if stationPeriodicEligible(input) {
			result = append(result, StationCandidateSpec{Kind: stationPeriodicKind})
		}
		if plan, err := planStationQuadrants(input); err == nil {
			for _, profile := range []int{foundryAdjacentTracks, foundryReverseAdjacentTracks, foundryCompactCore, foundrySharedTaps, foundryThroughRails, foundryTightTracks, foundryPairedDoseTracks, foundrySparseTracks} {
				if profile == foundrySharedTaps && !canPlaceSharedFoundry(input, plan) {
					continue
				}
				if (profile == foundryCompactCore || profile == foundryThroughRails || isCompactFoundryTrackProfile(profile)) && input.request.Setting.StationInputPilerLevel > 1 {
					continue
				}
				spec := StationCandidateSpec{Kind: "blackbox", Quadrants: true, FoundryProfile: profile, MaxSpan: 48, SharedOutputs: true, NearbyInputPorts: true}
				result = append(result, spec)
				if profile == foundrySharedTaps {
					spec.FoundryPrototypePitch = true
					result = append(result, spec)
				}
			}
			result = append(result, StationCandidateSpec{Kind: "blackbox", Quadrants: true, FoundryProfile: 7, MaxSpan: 48, SharedOutputs: true, NearbyInputPorts: true})
			result = append(result, StationCandidateSpec{Kind: "blackbox", Quadrants: true, FoundryProfile: 10, MaxSpan: 48, SharedOutputs: true, NearbyInputPorts: true})
			result = append(result, StationCandidateSpec{Kind: "blackbox", Quadrants: true, FoundryProfile: 19, MaxSpan: 48, SharedOutputs: true, NearbyInputPorts: true})
		}
		if stationSprayStreetsEligible(input) {
			base := StationCandidateSpec{Kind: "blackbox", SprayStreets: true, MaxSpan: 48,
				Order: 3, MaterialOrder: true, ConsumerFirst: true, MaterialNetworks: true, IndependentStations: true}
			if sprayStreetHasOutputPair(input) {
				merged := base
				merged.SharedOutputs, merged.NearbyInputPorts, merged.Compact = true, true, true
				folded := merged
				folded.FoldProductionRows = true
				result = append(result, folded)
				result = append(result, merged)
			}
			result = append(result, base)
		}
		if stationBranchChainsEligible(input) {
			result = append(result, StationCandidateSpec{Kind: "blackbox", BranchChains: true,
				MaxSpan: 48, Order: 3, MaterialOrder: true, ConsumerFirst: true, MaterialNetworks: true, IndependentStations: true})
		}
		if stationContourPackingEligible(input) {
			base := StationCandidateSpec{Kind: "blackbox", ContourPacking: true, GroundTracks: req.Density == densityDense, Order: 2, MaxSpan: 72, MaterialOrder: true, MaterialNetworks: true, IndependentStations: true}
			result = append(result, base)
			if stationHasShortThreeTrackRack(input) {
				base.HalfOffsetRack = true
				result = append(result, base)
			}
		}
		if _, ok := selectPeriodicSeamScope(input, config); ok {
			result = append(result, StationCandidateSpec{Kind: stationPeriodicSeamKind})
		}
		if _, ok := selectPeriodicJoinScope(input, config); ok {
			result = append(result, StationCandidateSpec{Kind: stationPeriodicJoinedKind})
		}
		if stationProductionChainEligible(input) {
			result = append(result, StationCandidateSpec{Kind: stationCloseChainKind})
			result = append(result, StationCandidateSpec{Kind: stationProductionChainKind})
		}
		if stationBankStackInputsEligible(input) {
			result = append(result, StationCandidateSpec{Kind: stationBanksStackInputsKind})
		}
		if stationBanksEligible(input) {
			result = append(result, StationCandidateSpec{Kind: stationBanksKind})
		}
		result = append(result, specs...)
	}
	if options.Family != "blackbox" {
		if dominant && fieldBudget > 0 && len(req.productions) > 1 && len(req.Plan.Leftovers) == 0 && !input.policy.separateBelts {
			// 每座塔就地服务一个配方的容量组，跨工序由实际供需塔衔接。
			result = append([]StationCandidateSpec{{Kind: productionStationsKind, MaxSpan: 128}, {Kind: productionStationsKind, MaxSpan: 48}}, result...)
		}
		// 四种真实放置组合先保留独立行，再保留有资格的前两种连续街道。
		packing := []StationFieldPacking{{}, {NarrowColumns: true}, {Staggered: true}, {Staggered: true, NarrowColumns: true}}
		for index := 0; index < fieldBudget; index++ {
			choice := packing[index%len(packing)]
			span := 24.
			if choice.NarrowColumns {
				span = 32
			}
			result = append(result, StationCandidateSpec{Kind: "field", FieldPacking: choice, Street: index >= len(packing), MaxSpan: span})
		}
	}
	if options.Family != "blackbox" && stackFieldsEligible(input) {
		result = append([]StationCandidateSpec{{Kind: productionStackFieldsKind, MaxSpan: 192}, {Kind: productionStackFieldsKind, MaxSpan: 144, Order: 1}}, result...)
	}
	if options.Family != "blackbox" && colliderBanksEligible(input) {
		result = append([]StationCandidateSpec{{Kind: colliderCorridorKind, MaxSpan: 48, Order: 1},
			{Kind: colliderCorridorKind, MaxSpan: 48, Order: 0},
			{Kind: colliderCorridorKind, MaxSpan: 48, Order: 2}}, result...)
	}
	if options.Family != "blackbox" && colliderBanksEligible(input) {
		result = append([]StationCandidateSpec{{Kind: colliderBanksKind, MaxSpan: 48, Order: 1},
			{Kind: colliderBanksKind, MaxSpan: 72, Order: 3}}, result...)
	}
	if options.Family != "field" && stationHubEligible(input) && len(req.productions) >= 8 {
		hub := StationCandidateSpec{Kind: "blackbox", HubModules: true, MaxSpan: 72, Order: 3,
			MaterialOrder: true, ConsumerFirst: true, MaterialNetworks: true, IndependentStations: true}
		hub.HubCoatedTrunks = true
		flat := hub
		flat.HubFlatLayout = true
		flat.ConsumerFirst = false
		result = append([]StationCandidateSpec{hub, flat}, result...)
	}
	if options.Family != "field" && stationHubEligible(input) {
		polished := StationCandidateSpec{Kind: "blackbox", HubModules: true, HubCoatedTrunks: true, HubFlatLayout: true,
			HubReroute: true, HubOrderSpray: true, MaxSpan: 72, Order: 3,
			MaterialOrder: true, MaterialNetworks: true, IndependentStations: true}
		polished.ComparePriorityHub = len(priorityFactoryPlan(input)) != 0
		if nativeRatioEligible(req, input.graph) {
			ratio := polished
			ratio.NativeOutputRatios, ratio.ComparePriorityHub = true, false
			ratio.MaxSpan = 48
			if req.Density == densityStandard {
				// 将同源多档产品所需的原料就近接塔，实际比例门和末端机组一同生成。
				ratio.Order = 2
				ratio.NearbyInputPorts = true
			}
			result = append([]StationCandidateSpec{ratio}, result...)
		}
		result = append([]StationCandidateSpec{polished}, result...)
		if selectHubStreet(input.graph, req.productions, hubStreetBelt(req.Setting)) != nil {
			street := polished
			street.HubProductionStreet, street.ComparePriorityHub = true, false
			street.MaxSpan = 48
			interleaved := street
			interleaved.HubInterleave = true
			result = append([]StationCandidateSpec{interleaved, street}, result...)
			if req.Density == densityDense {
				compact := interleaved
				compact.HubCompactBanks = true
				result = append([]StationCandidateSpec{compact}, result...)
			}
			if stationSharedCoatersEligible(req) {
				shared := street
				shared.SharedStationCoaters = true
				result = append([]StationCandidateSpec{shared}, result...)
			}
			if terminalSeamsEligible(input) {
				// 优先尝试从实际塔口直接接到末端机组，同时保留普通端口和共喷方案竞争。
				seams := interleaved
				seams.TerminalSeams = true
				nearby := seams
				nearby.NearbyInputPorts = true
				result = append([]StationCandidateSpec{nearby, seams}, result...)
				supply := planCoproductSupply(input)
				spills := coproductOverflowPlans(input.graph, supply)
				if len(spills) > 0 {
					spill := nearby
					spill.CoproductOverflow = true
					result = append([]StationCandidateSpec{spill}, result...)
					if len(terminalShareConsumers(input.graph)) > 0 {
						shares := spill
						shares.TerminalSupplyShares = true
						result = append([]StationCandidateSpec{shares}, result...)
						if _, paired := compactProcessSpillPair(input.graph, supply, spills); paired {
							compact := shares
							compact.CompactProcess = true
							if req.Density == densityDense {
								compact.HeightChoice = 1
							}
							result = append([]StationCandidateSpec{compact}, result...)
							if req.Density == densityStandard {
								short := compact
								short.ShortenFreeBelts = true
								result = append([]StationCandidateSpec{short}, result...)
							}
						}
					}
				}
			}
		}
		if len(req.productions) >= 8 {
			facing := polished
			facing.HubFaceNeighbors = true
			result = append([]StationCandidateSpec{facing}, result...)
		}
	}
	if options.Family != "blackbox" {
		if _, _, ok := planStripFactory(input); ok {
			result = append([]StationCandidateSpec{{Kind: stripFactoryKind}}, result...)
		}
		if _, _, ok := planStripBoardFactory(input); ok {
			result = append([]StationCandidateSpec{{Kind: stripBoardWeaveKind}, {Kind: stripBoardFactoryKind}}, result...)
		}
		if _, ok := directFoundryPlanFor(input); ok {
			result = append([]StationCandidateSpec{{Kind: directFoundryKind}}, result...)
		}
		if _, ok := planPackedColliders(input); ok {
			result = append([]StationCandidateSpec{{Kind: compactPackedColliderKind}, {Kind: packedColliderKind}}, result...)
			if _, eligible := planSharedColliders(input); eligible {
				result = append([]StationCandidateSpec{{Kind: transferColliderKind}, {Kind: sharedColliderKind}}, result...)
				if _, ok := planLowerColliders(input); ok {
					result = append([]StationCandidateSpec{{Kind: lowerColliderKind}}, result...)
				}
			}
		}
	}
	if options.Family != "field" && needsWholeRowSupply(req, input.graph) {
		for _, spec := range result {
			if spec.Kind != "blackbox" || spec.IndependentStations || spec.RowPacking || spec.HubModules {
				continue
			}
			denseSupply := req.Density == densityDense && spec.Street && spec.MaterialOrder && spec.MaterialNetworks
			standardSupply := req.Density == densityStandard && spec.Order == 2 && !spec.Street && !spec.MaterialNetworks
			if denseSupply || standardSupply {
				spec.WholeRowSupply, spec.NearbyInputPorts = true, true
				if denseSupply && stationEquatorEdge(req.SurfaceLayout) {
					// 地面行由整排供料候选先试装，沿用既有物料排序及附近塔口分配。
					ground := spec
					ground.GroundTracks, ground.Street = true, false
					ground.Rotation, ground.Groups = 0, 0
					ground.LatitudeSpan = 0
					ground.MaxSpan = 48
					short := ground
					short.MaxSpan, short.Order = 36, 2
					result = append([]StationCandidateSpec{ground, short}, result...)
				}
				result = append([]StationCandidateSpec{spec}, result...)
				break
			}
		}
	}
	if options.Family != "field" && denseNarrowStationGroundRows(input) {
		// 邻带窗口先试独立地面机排，避免低轨机距在异段经度网格内耗尽首轮接线预算。
		ground := StationCandidateSpec{Kind: "blackbox", GroundTracks: true, MaxSpan: 24}
		result = append([]StationCandidateSpec{ground}, result...)
	}
	if len(req.productions) > 1 {
		// 可选紧排沿用主窗口，基础规格先获得装配机会。无实际合流或少塔的重复规格在接线前退出。
		if options.Family != "field" && input.policy.sharedSupply && !input.policy.separateBelts &&
			!req.Setting.UseMixed && !req.Setting.EnableIntermediateBuffer && !req.Setting.EnableFlowMonitor {
			base := StationCandidateSpec{Kind: "blackbox", MaxSpan: 48, Order: 2, HeightChoice: 1,
				IndependentStations: true, MaterialOrder: true, MaterialNetworks: true, SharedInputs: true, Compact: true}
			result = append(result, base)
			base.SharedOutputs = true
			result = append(result, base)
		}
		if options.Family != "blackbox" && fieldBudget > 0 {
			result = append(result, StationCandidateSpec{Kind: "field", FieldPacking: StationFieldPacking{NarrowColumns: true}, MaxSpan: 32, Compact: true})
		}
	}
	for i := range result {
		result[i].InputFingerprint, result[i].Density, result[i].StationID = input.fingerprint, req.Density, config.StationID
		if req.Setting.RequestStationWarpers {
			result[i].WarperStock = options.WarperStock
			if result[i].WarperStock == 0 {
				result[i].WarperStock = DefaultStationSearchOptions().WarperStock
			}
		}
	}
	result = cascadeCandidates(input.graph, result, func(spec *StationCandidateSpec) *int16 {
		if spec.Kind != "blackbox" {
			return nil
		}
		return &spec.CascadeModel
	})
	if len(result) == 0 {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "所选塔布局族在当前纬圈、附件和物料约束下没有可用规格"}
	}
	ordered, err := prioritizeLargeStandardStationRows(ctx, input, options, result)
	if err != nil {
		return nil, err
	}
	ordered = prioritizeStationHubs(ordered)
	return ordered, nil
}

// denseNarrowStationGroundRows 职责：为大型窄纬塔场选择地面机排。
// 使用：相邻纬带获准且实际进入原生窗口之后；边界：单带、高纬缓存和其它密度候选沿用原几何。
func denseNarrowStationGroundRows(input *PreparedInput) bool {
	req := input.request
	if req.Density != densityDense || input.geometry.Strategy != "native-window" || !input.geometry.ExpandAdjacent ||
		req.SurfaceLayout == nil || req.Plan.MachineCount < req.search.LargeLayoutThreshold || req.Setting.EnableIntermediateBuffer {
		return false
	}
	selection, ok := densityLatitudeSelectionFor(req.SurfaceLayout.LatitudeZone)
	return ok && selection.tier == 3
}

// ProductionTrialClass 将可直接装配的定形行、需搜索局部几何的重复制造组、通用全厂布局分开调度。
func (spec StationCandidateSpec) ProductionTrialClass() string {
	if spec.TerminalSupplyShares {
		return "terminal-supply-shares"
	}
	if spec.CoproductOverflow {
		return "coproduct-overflow"
	}
	if spec.TerminalSeams && spec.NearbyInputPorts {
		return "terminal-seams"
	}
	if spec.WholeRowSupply {
		return "whole-row-supply"
	}
	if spec.Quadrants && (spec.FoundryProfile == foundryThroughRails || isCompactFoundryTrackProfile(spec.FoundryProfile)) {
		// 末道多排共用满载炉时，尾端溢流已落实主排优先取料的顺序。
		return "foundry-overflow"
	}
	if spec.NativeOutputRatios {
		return "native-output-ratios"
	}
	if spec.CasimirTracks {
		return "regional-priority"
	}
	if spec.HubProductionStreet {
		return "production-street"
	}
	if spec.ComparePriorityHub {
		return "priority"
	}
	switch spec.Kind {
	case mallCellKind:
		if spec.MallCells.FanInTower {
			return "mall"
		}
		if spec.MallCells.TowerInfill {
			if spec.MallCells.MachinesPerCell == mallPrimaryCellSize {
				return "mall"
			}
			return "mall-alternate"
		}
		return "general"
	case stationBanksKind, stationBanksStackInputsKind, stationProductionChainKind, stationCloseChainKind:
		return "fixed"
	case stationPeriodicKind, stationPeriodicJoinedKind, stationPeriodicSeamKind:
		return "periodic"
	case stripBoardWeaveKind, stripBoardFactoryKind, stripFactoryKind, directFoundryKind:
		return "fixed"
	case lowerColliderKind, transferColliderKind, sharedColliderKind, compactPackedColliderKind, packedColliderKind, colliderBanksKind, colliderCorridorKind:
		return "collider"
	case refineryCellsKind:
		return "refinery-cells"
	case refineryFactoryKind:
		return "refinery"
	case priorityFactoryKind:
		return "priority"
	default:
		return "general"
	}
}

// RefineStationCandidate 职责：由获选黑盒规格派生独立就近塔口规格；使用：引擎显式精修候选；边界：不读取winner实体、不分配预算或运行求解。
func RefineStationCandidate(spec StationCandidateSpec) (StationCandidateSpec, error) {
	if spec.Kind != "blackbox" || spec.NearbyInputPorts {
		return StationCandidateSpec{}, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "就近塔口精修需要尚未精修的黑盒规格"}
	}
	spec.NearbyInputPorts = true
	return spec, nil
}

// assembleStationCandidate 职责：在独立短时内存中装配一个具名规格；使用：新核心及临时兼容桥；边界：不终检、不编码、不构造或调用其它候选。
func assembleStationCandidate(ctx context.Context, input *PreparedInput, spec StationCandidateSpec, preview *generationPreview) (*builder, error) {
	config, err := checkStationInput(input)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if spec.TerminalSupplyShares && (!spec.CoproductOverflow || !spec.HubProductionStreet || !spec.NearbyInputPorts || len(terminalShareConsumers(input.graph)) == 0) {
		return nil, terminalShareError("规格需要已核验的三路净流、独立的主供给和余料出口")
	}
	if spec.InputFingerprint != input.fingerprint || spec.Density != input.request.Density || spec.StationID != config.StationID {
		return nil, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: "物流塔候选规格不属于此规范输入"}
	}
	if spec.SmallStationFit && (spec.SmallStationFitRank < 0 ||
		(input.geometry.Strategy != "strict" && input.geometry.Strategy != "native-window") || !spec.permitsSmallStationFit(input.request)) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "就近塔试排需要小型单纬带塔黑盒"}
	}
	if spec.IndependentSupply {
		if input.RequiresNativeSurface() || !spec.permitsIndependentSupply(input.request, input.policy) {
			return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "独立供料精修需要已启用监测与共享供料的小型普通塔"}
		}
		input = input.WithProductionBelts(false, false, false)
	}
	if spec.Kind == mallCellKind {
		if !mallCellsEligible(input) || spec.MallCells.MachinesPerCell < 2 || spec.MallCells.MachinesPerCell > machineDirectMaxRows ||
			spec != (StationCandidateSpec{Kind: mallCellKind, MallCells: spec.MallCells,
				InputFingerprint: input.fingerprint, Density: input.request.Density, StationID: config.StationID}) ||
			spec.MallCells.Profile < 0 || spec.MallCells.Profile > 2 {
			return nil, mallUnsupported("候选规格与单元分组不吻合")
		}
		b, err := input.newAssembly(ctx, preview)
		if err != nil {
			return nil, err
		}
		b.beginPreview()
		return b, b.assembleMallCells(ctx, input, config, spec.MallCells)
	}
	if spec.MallCells != (MallCellSpec{}) {
		return nil, mallUnsupported("该塔布局没有使用局部制造分组")
	}
	fixedTopology := spec.Kind == stripBoardWeaveKind || spec.Kind == stripBoardFactoryKind || spec.Kind == stripFactoryKind || spec.Kind == directFoundryKind || spec.Kind == lowerColliderKind || spec.Kind == transferColliderKind || spec.Kind == sharedColliderKind || spec.Kind == compactPackedColliderKind || spec.Kind == packedColliderKind || spec.Kind == stationBanksKind || spec.Kind == stationBanksStackInputsKind || spec.Kind == stationProductionChainKind || spec.Kind == stationCloseChainKind || spec.Kind == stationPeriodicKind || spec.Kind == stationPeriodicJoinedKind || spec.Kind == stationPeriodicSeamKind
	if spec.Kind != "blackbox" && spec.Kind != "field" && !fixedTopology && spec.Kind != colliderCorridorKind && spec.Kind != colliderBanksKind && spec.Kind != productionStationsKind && spec.Kind != productionStackFieldsKind && spec.Kind != refineryFactoryKind && spec.Kind != priorityFactoryKind && spec.Kind != refineryCellsKind {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "未知物流塔实体拓扑"}
	}
	if fixedTopology && spec != (StationCandidateSpec{Kind: spec.Kind, InputFingerprint: input.fingerprint, Density: input.request.Density, StationID: config.StationID, WarperStock: spec.WarperStock}) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "固定塔容量组不消费其它布局参数"}
	}
	if (spec.HubModules || spec.HubCoatedTrunks || spec.HubFlatLayout) && (!spec.HubModules || spec.Kind != "blackbox" ||
		!stationHubEligible(input) || !spec.MaterialNetworks || !spec.MaterialOrder || spec.RowPacking || spec.Street) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "工序组只适用于具有真实共料和边界端口的普通黑盒"}
	}
	if spec.BranchChains && (spec.Kind != "blackbox" || spec.Street || spec.ProducerSplits || spec.HoleSpan != 0 || !stationBranchChainsEligible(input)) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "分支工序只接受兼容的普通黑盒汇入布局"}
	}
	if spec.HalfOffsetRack && !spec.ContourPacking || spec.ContourPacking && (spec.Kind != "blackbox" || spec.Street || spec.RowPacking || !stationContourPackingEligible(input)) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "工序轮廓装箱需要可独立落位的有限普通机组"}
	}
	if spec.RowPacking && (spec.Kind != "blackbox" || spec.Density != densityStandard || spec.MaterialOrder) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "功能行阵仅接受普通非物料排序黑盒"}
	}
	if spec.FoldProductionRows && !spec.SprayStreets || spec.SprayStreets && (spec.Kind != "blackbox" || spec.Street || spec.BranchChains || !stationSprayStreetsEligible(input)) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "喷涂机组需要兼容的物流塔和实际供剂"}
	}
	invalidSpan := !fixedTopology && !finitePositive(spec.MaxSpan) || spec.MaxSpan > 10000
	if spec.Order < 0 || spec.Order > 3 || spec.Rotation < 0 || spec.Rotation > 3 || spec.Groups != -1 && spec.Groups != 0 && spec.Groups != 2 || spec.HeightChoice < 0 || spec.HeightChoice > 1 || invalidSpan || spec.LatitudeSpan < 0 || math.IsNaN(spec.LatitudeSpan) || math.IsInf(spec.LatitudeSpan, 0) || spec.HoleSpan != 0 && spec.HoleSpan != 18 && spec.HoleSpan != 20 || spec.ProducerSplits && spec.SplitterModel != 39 || spec.ConsumerFirst && !spec.MaterialOrder || spec.BentRows != (spec.HoleSpan == 18) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "物流塔候选几何或分流器参数无效"}
	}
	if spec.Kind == "field" && (spec.GroundTracks || spec.IndependentStations || spec.HoleSpan > 0 || spec.ProducerSplits || spec.PairedOutputs || spec.SharedOutputs || spec.BalancedFrame || spec.SharedInputs || spec.RefineryCollinear || spec.ChemicalFour || spec.MaterialNetworks || spec.MaterialOrder || spec.NearbyInputPorts) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "塔场规格不能夹带黑盒专属拓扑策略"}
	}
	if spec.WidebandRails && spec.Kind != refineryCellsKind {
		return nil, refineryPairError("宽带连续轨道需要独立炼化区规格")
	}
	if spec.Kind == refineryCellsKind {
		count := refineryCellPlan(input)
		if spec.WidebandRails {
			plan, ok := widebandRails(input)
			if !ok || spec.Order != 0 {
				return nil, refineryPairError("宽带连续轨须保留单件净流和成对精炼")
			}
			count = plan.regions
			ctx = context.WithValue(ctx, widebandRailsKey{}, plan)
		}
		if count < 1 || !spec.WidebandRails && (count < 2 || spec.Order > 1) || spec != (StationCandidateSpec{Kind: refineryCellsKind, MaxSpan: 36, Order: spec.Order, IndependentStations: true, WidebandRails: spec.WidebandRails,
			InputFingerprint: input.fingerprint, Density: input.request.Density, StationID: config.StationID, WarperStock: spec.WarperStock}) {
			return nil, refineryPairError("重复炼化区规格与可整除的真实工况不符")
		}
		ctx = context.WithValue(ctx, refineryCellsKey{}, count)
		ctx = context.WithValue(ctx, refineryFactoryKey{}, 1)
		if spec.Order == 1 || spec.WidebandRails {
			ctx = context.WithValue(ctx, refineryCellsTightKey{}, true)
		}
	}
	if spec.Kind == refineryFactoryKind {
		spans := []float64{36, 52, 28, 36}
		if spec.Order >= len(spans) || spec != (StationCandidateSpec{Kind: refineryFactoryKind, MaxSpan: spans[spec.Order], Order: spec.Order,
			IndependentStations: true, InputFingerprint: input.fingerprint, Density: input.request.Density, StationID: config.StationID, WarperStock: spec.WarperStock}) ||
			!refineryFactoryEligible(input) {
			return nil, refineryPairError("整厂规格不属于可证明的联产配对")
		}
		clearance := spec.Order + 2
		if spec.Order == 3 {
			clearance = 1
		}
		ctx = context.WithValue(ctx, refineryFactoryKey{}, clearance)
	}
	if spec.CasimirSectionFit && !spec.CasimirRibbon {
		return nil, refineryPairError("三料窄截面需要完整的普通整数工序轨")
	}
	if spec.CasimirCompactDose && (!spec.CasimirTracks || input.request.Density != densityDense || spec.CasimirLayout != "" || spec.CasimirRibbon) {
		return nil, refineryPairError("紧凑供剂需要密铺的独立整数分区")
	}
	if (spec.CasimirLayout != "" || spec.CasimirRibbon) && !spec.CasimirTracks {
		return nil, refineryPairError("卡晶接线规格需要已验证的整数区")
	}
	if spec.CasimirTracks {
		plan, ok := casimirTracks(input)
		if spec.CasimirRibbon {
			ribbon, valid := planCasimirRibbon(input, plan)
			if !ok || !valid || spec.CasimirLayout != "" {
				return nil, refineryPairError("缺少可复用的整数分区工序轨")
			}
			ctx = context.WithValue(ctx, casimirRibbonKey{}, ribbon)
			if spec.CasimirSectionFit {
				ctx = context.WithValue(ctx, casimirSectionFitKey{}, true)
				// 相向机排已经确定，按真实喷涂入口和出口排供剂顺序，避免在相邻机排之间往返。
				ctx = context.WithValue(ctx, hubSprayOrderKey{}, true)
			}
			ctx = context.WithValue(ctx, stationInputAssignmentKey{}, true)
			ctx = context.WithValue(ctx, casimirLayoutKey{}, casimirLayout{kind: casimirPaired, consumer: ribbon.consumer})
		}
		if spec.CasimirLayout != "" {
			if !ok {
				return nil, refineryPairError("当前工况没有合法的整数区")
			}
			layout, valid := casimirLayoutPlan(input, plan, spec.CasimirLayout)
			if !valid {
				return nil, refineryPairError("当前工况不能形成指定的同料接驳")
			}
			ctx = context.WithValue(ctx, casimirLayoutKey{}, layout)
		}
		order := 0
		if spec.CasimirLayout == casimirPaired && input.request.Density == densityDense {
			order = 2
		}
		if !ok || spec != (StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: 48, Order: order, IndependentStations: true, CasimirTracks: true, CasimirLayout: spec.CasimirLayout, CasimirRibbon: spec.CasimirRibbon, CasimirSectionFit: spec.CasimirSectionFit, CasimirCompactDose: spec.CasimirCompactDose,
			InputFingerprint: input.fingerprint, Density: input.request.Density, StationID: config.StationID, WarperStock: spec.WarperStock}) {
			return nil, refineryPairError("联产连续轨没有合法的闭合整数区域")
		}
		ctx = context.WithValue(ctx, casimirTracksKey{}, plan)
		if spec.CasimirCompactDose {
			ctx = context.WithValue(ctx, hubSprayOrderKey{}, true)
			ctx = context.WithValue(ctx, casimirCompactDoseKey{}, true)
		}
		ctx = context.WithValue(ctx, refineryCellsKey{}, plan.regions)
		ctx = context.WithValue(ctx, refineryCellsTightKey{}, true)
		ctx = context.WithValue(ctx, priorityFactoryTightKey{}, true)
		ctx = context.WithValue(ctx, stationHubCoatedKey{}, true)
		ctx = context.WithValue(ctx, hubOrientKey{}, true)
	} else if spec.Kind == priorityFactoryKind {
		plan := priorityFactoryPlan(input)
		spans := []float64{54, 44, 54, 54}
		shared := spec.Order == 2
		if len(plan) == 0 || shared && !prioritySharedSupplyEligible(input) || spec.Order >= len(spans) || spec != (StationCandidateSpec{Kind: priorityFactoryKind, MaxSpan: spans[spec.Order], Order: spec.Order,
			MaterialOrder: shared, MaterialNetworks: shared, ConsumerFirst: shared, SharedOutputs: shared,
			IndependentStations: true, InputFingerprint: input.fingerprint, Density: input.request.Density, StationID: config.StationID, WarperStock: spec.WarperStock}) {
			return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "联产优先工厂规格没有可证明的混合来源"}
		}
		ctx = context.WithValue(ctx, priorityFactoryKey{}, plan)
		if spec.Order != 1 {
			ctx = context.WithValue(ctx, priorityFactoryPlacementKey{}, 1)
		}
		if spec.Order > 0 {
			ctx = context.WithValue(ctx, priorityFactoryTightKey{}, true)
		}
		if shared {
			ctx = context.WithValue(ctx, hubSprayOrderKey{}, true)
		}
	}
	if spec.FoundryPrototypePitch && (!spec.Quadrants || spec.FoundryProfile != foundrySharedTaps) {
		return nil, quadrantError("原型节距需要相向共轨规格")
	}
	if spec.FoundryProfile != 0 && !spec.Quadrants {
		return nil, quadrantError("冶炼排向需要完整的配比单元")
	}
	if spec.Quadrants {
		if spec.FoundryProfile < 1 || spec.FoundryProfile > 19 && spec.FoundryProfile != foundryAdjacentTracks && spec.FoundryProfile != foundryReverseAdjacentTracks && spec.FoundryProfile != foundryCompactCore && spec.FoundryProfile != foundryThroughRails && !isCompactFoundryTrackProfile(spec.FoundryProfile) {
			return nil, quadrantError("冶炼排向不在已实现范围内")
		}
		if spec != (StationCandidateSpec{Kind: "blackbox", Quadrants: true, FoundryProfile: spec.FoundryProfile, FoundryPrototypePitch: spec.FoundryPrototypePitch, MaxSpan: 48, SharedOutputs: true,
			NearbyInputPorts: true, InputFingerprint: input.fingerprint, Density: input.request.Density,
			StationID: config.StationID, WarperStock: spec.WarperStock}) {
			return nil, quadrantError("候选不接受其它摆位策略")
		}
		plan, err := planStationQuadrants(input)
		if err != nil {
			return nil, err
		}
		if spec.FoundryProfile == foundrySharedTaps && !canPlaceSharedFoundry(input, plan) {
			return nil, quadrantError("相向共轨需要四个独立炉额和成对余量行")
		}
		ctx = context.WithValue(ctx, quadrantPlanKey{}, plan)
		if (spec.FoundryProfile == foundryCompactCore || spec.FoundryProfile == foundryThroughRails || isCompactFoundryTrackProfile(spec.FoundryProfile)) && input.request.Setting.StationInputPilerLevel > 1 {
			return nil, quadrantError("相向炉芯只接受单件工况")
		}
		ctx = context.WithValue(ctx, planarFoundryProfileKey{}, spec.FoundryProfile-1)
		if spec.FoundryPrototypePitch {
			ctx = context.WithValue(ctx, foundryPrototypePitchKey{}, true)
		}
		if active, _ := foundationTracks(ctx); active {
			ctx = context.WithValue(ctx, hubSprayOrderKey{}, true)
		}
		ctx = context.WithValue(ctx, hubRerouteKey{}, true)
	}
	ctx, err = cascadeCandidateContext(ctx, input.graph, spec.CascadeModel)
	if err != nil {
		return nil, err
	}
	ctx = spec.ProductionPacking.apply(ctx)
	ctx = spec.algorithmContext(ctx, input.request)
	if spec.BackfillOuterRow {
		if spec.Kind != "blackbox" || spec.Density != densityDense || !spec.MaterialOrder || spec.LatitudeSpan <= 0 || input.geometry.Strategy != "native-window" {
			return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "边缘机排回填需要有纬向预算的超密度原生塔布局"}
		}
		ctx = WithNativeStationBackfill(ctx)
	}
	if spec.NativeOutputRatios {
		if spec.Kind != "blackbox" || !spec.MaterialNetworks || !nativeRatioEligible(input.request, input.graph) {
			return nil, hubStreetError("实体比例出货规格不适用于当前规范图")
		}
		ctx = context.WithValue(ctx, nativeOutputRatioKey{}, true)
	}
	if spec.TerminalSeams {
		if !spec.HubProductionStreet || !terminalSeamsEligible(input) {
			return nil, hubStreetError("末端短接规格缺少适用的真实末端工序")
		}
		ctx = context.WithValue(ctx, terminalSeamsKey{}, terminalSeamOptions{compare: input.request.Density == densityDense && !spec.CompactProcess})
	}
	if spec.CompactProcess && (!spec.TerminalSupplyShares || !spec.CoproductOverflow || !spec.HubProductionStreet) {
		return nil, terminalShareError("相向共轨需要实际终端份额及联产余料")
	}
	if spec.ShortenFreeBelts && (!spec.CompactProcess || input.request.Density != densityStandard) {
		return nil, terminalShareError("缩短空带段需要已核对的普通相向工序")
	}
	if spec.HubInterleave && !spec.HubProductionStreet {
		return nil, hubStreetError("交错摆位需要生产街道规格")
	}
	if spec.HubCompactBanks && (!spec.HubInterleave || input.request.Density != densityDense) {
		return nil, hubStreetError("紧排街道需要密铺交错摆位")
	}
	if spec.HubProductionStreet {
		if !spec.HubModules || !spec.HubFlatLayout || !spec.MaterialNetworks || !stationHubEligible(input) {
			return nil, hubStreetError("高流量生产街道需要真实黑盒物料网络")
		}
		street := selectHubStreet(input.graph, input.request.productions, hubStreetBelt(input.request.Setting))
		if street == nil {
			return nil, hubStreetError("缺少可接续的高流量工序")
		}
		street.interleave = spec.HubInterleave
		street.compactBanks = spec.HubCompactBanks
		ctx = context.WithValue(ctx, hubStreetKey{}, street)
		if supply := planCoproductSupply(input); supply != nil {
			supply.overflow = spec.CoproductOverflow
			if spec.TerminalSupplyShares {
				supply.terminalConsumers = terminalShareConsumers(input.graph)
			}
			if supply.overflow {
				supply.spills = coproductOverflowPlans(input.graph, supply)
			}
			if spec.CompactProcess {
				pair, ok := compactProcessSpillPair(input.graph, supply, supply.spills)
				if !ok || len(supply.terminalConsumers) == 0 {
					return nil, terminalShareError("缺少有实际出货依赖的两条同源余料")
				}
				supply.spills = pair[:]
			}
			ctx = context.WithValue(ctx, coproductSupplyKey{}, supply)
		} else if spec.CompactProcess {
			return nil, terminalShareError("缺少联产取用工序")
		}
	}
	if spec.ComparePriorityHub && (!spec.HubReroute || !spec.HubModules || len(priorityFactoryPlan(input)) == 0) {
		return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "来源对照规格需要真实的联产和进口规范边"}
	}
	if spec.HubFaceNeighbors {
		if !spec.HubReroute || !spec.HubModules {
			return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "机排转向需要已登记的工序组和端口"}
		}
		ctx = context.WithValue(ctx, hubOrientKey{}, true)
	}
	if spec.Kind == refineryCellsKind || spec.Kind == priorityFactoryKind || spec.SprayStreets && spec.FoldProductionRows {
		ctx = context.WithValue(ctx, hubRerouteKey{}, true)
	}
	if spec.HubReroute {
		if !spec.HubModules || !stationHubEligible(input) {
			return nil, &blueprint.Error{Code: "GEN_E_LAYOUT", Message: "自由带精简需要完整普通塔候选"}
		}
		ctx = context.WithValue(ctx, hubRerouteKey{}, true)
		ctx = context.WithValue(ctx, hubSprayOrderKey{}, spec.HubOrderSpray)
	}
	if spec.SharedStationCoaters {
		if !spec.HubProductionStreet || !spec.MaterialNetworks || !spec.HubCoatedTrunks || !stationHubEligible(input) || !stationSharedCoatersEligible(input.request) {
			return nil, stationSharedCoatError("共喷需要由真实单料外供的街道工序")
		}
		ctx = context.WithValue(ctx, stationSharedCoatersKey{}, stationSharedCoaterOptions{matchProfiles: spec.Density == densityStandard})
	}
	if spec.HubModules {
		ctx = context.WithValue(ctx, stationHubModulesKey{}, !spec.HubFlatLayout)
		ctx = context.WithValue(ctx, stationHubCoatedKey{}, spec.HubCoatedTrunks)
	}
	if spec.RowPacking {
		ctx = context.WithValue(ctx, denseBalancedFrameKey{}, false)
	}
	b, err := input.newAssembly(ctx, preview)
	if err != nil {
		return nil, err
	}
	if (spec.WarperStock != 0) != input.request.Setting.RequestStationWarpers {
		return nil, &blueprint.Error{Code: "GEN_E_PLAN_STALE", Message: "物流塔候选与当前翘曲器补给选项不一致"}
	}
	if err := validateWarperStock(spec.WarperStock); err != nil {
		return nil, err
	}
	b.warperStock = spec.WarperStock
	b.beginPreview()
	if spec.Kind == stripBoardFactoryKind || spec.Kind == stripBoardWeaveKind {
		return b, b.assembleStripBoardFactory(ctx, input, config, spec.Kind == stripBoardWeaveKind)
	}
	if spec.Kind == stripFactoryKind {
		return b, b.assembleStripFactory(ctx, input, config)
	}
	if spec.Kind == directFoundryKind {
		return b, b.assembleDirectFoundry(ctx, input, config)
	}
	if spec.Kind == lowerColliderKind {
		if _, ok := planLowerColliders(input); !ok {
			return nil, packedColliderError("错轴单元要求真实独立料轨与可布局的完整塔组")
		}
		selected := context.WithValue(ctx, transferColliderKey{}, true)
		selected = context.WithValue(selected, lowerColliderKey{}, true)
		return b, b.assembleSharedColliders(selected, input, config)
	}
	if spec.Kind == transferColliderKind {
		if input.request.Setting.UseMixed {
			return nil, packedColliderError("共享转运需要独立纯料")
		}
		return b, b.assembleSharedColliders(context.WithValue(ctx, transferColliderKey{}, true), input, config)
	}
	if spec.Kind == sharedColliderKind {
		return b, b.assembleSharedColliders(ctx, input, config)
	}
	if spec.Kind == compactPackedColliderKind || spec.Kind == packedColliderKind {
		return b, b.assemblePackedColliders(ctx, input, config, spec.Kind == compactPackedColliderKind)
	}
	if spec.Kind == stationPeriodicKind {
		policy := *b.policy
		policy.records = recordStationBlackbox
		policy.logistics = logisticsFinalization{validateConnectedRoutes: true, validateSelfSprays: true, validateEdgeConservation: true, reportSharedPath: true, periodicStation: true}
		b.policy = &policy
		return b, b.buildPeriodicStation(ctx, input, config)
	}
	if spec.Kind == stationPeriodicSeamKind {
		policy := *b.policy
		policy.records = recordStationBlackbox
		policy.logistics = logisticsFinalization{validateConnectedRoutes: true, validateEdgeConservation: true, reportSharedPath: true, periodicStation: true, periodicSeamed: true}
		b.policy = &policy
		return b, b.assemblePeriodicSeam(ctx, input, config)
	}
	if spec.Kind == stationPeriodicJoinedKind {
		policy := *b.policy
		policy.records = recordStationBlackbox
		policy.logistics = logisticsFinalization{validateConnectedRoutes: true, validateEdgeConservation: true, reportSharedPath: true, periodicStation: true, periodicJoined: true}
		b.policy = &policy
		return b, b.assembleJoinedPeriodicStation(ctx, input, config)
	}
	if spec.Kind == stationProductionChainKind || spec.Kind == stationCloseChainKind {
		return b, b.assembleStationProductionChain(ctx, input, config, spec.Kind == stationCloseChainKind)
	}
	if spec.Kind == stationBanksKind || spec.Kind == stationBanksStackInputsKind {
		return b, b.assembleStationBanks(ctx, input, config, spec.Kind == stationBanksStackInputsKind)
	}
	if spec.Kind == productionStackFieldsKind {
		if !stackFieldsEligible(input) {
			return nil, stackFieldError("当前请求不具备纯料集装工序塔资格")
		}
		ctx = context.WithValue(ctx, stackFieldsKey{}, true)
		ctx = context.WithValue(ctx, stackFieldColumnsKey{}, spec.Order == 1)
		b.generationCtx = ctx
	}
	if spec.Kind == colliderBanksKind || spec.Kind == colliderCorridorKind {
		if !colliderBanksEligible(input) {
			return nil, colliderBankError("当前输入不适用")
		}
		policy := *b.policy
		policy.sharedSupply = true
		policy.groundRowGeometry = true
		policy.colliderBanks = true
		policy.colliderCorridor = spec.Kind == colliderCorridorKind
		if policy.colliderCorridor {
			ctx = context.WithValue(ctx, colliderCorridorKey{}, spec.Order+1)
			b.generationCtx = ctx
		}
		b.policy = &policy
		ctx = context.WithValue(ctx, denseGroundTracksKey{}, true)
		ctx = context.WithValue(ctx, colliderBanksRouteKey{}, spec.Order)
		b.generationCtx = ctx
		return b, b.assembleProductionStations(ctx, input, config, spec)
	}
	if spec.Kind == productionStationsKind || spec.Kind == productionStackFieldsKind {
		return b, b.assembleProductionStations(ctx, input, config, spec)
	}
	if spec.Kind == "blackbox" || spec.Kind == refineryFactoryKind || spec.Kind == priorityFactoryKind || spec.Kind == refineryCellsKind {
		edgePower := spec.WholeRowSupply && stationEquatorEdge(input.request.SurfaceLayout)
		if spec.GroundTracks && (edgePower || denseNarrowStationGroundRows(input)) {
			// 同时应用地面机排的拆行和机距，原容量与逐边检查仍由黑盒装配执行。
			policy := *b.policy
			policy.groundRowGeometry = true
			b.policy = &policy
			if edgePower {
				ctx = context.WithValue(ctx, stationEdgePowerKey{}, true)
			}
		}
		if spec.RowPacking || spec.Kind == priorityFactoryKind && spec.Order == 1 {
			ctx = b.configureStandardStationRows(ctx)
			b.generationCtx = ctx
		}
		if spec.Density == densityStandard {
			// 普通行的局部估算没有塔和边界带；复用裁尾后全部实体模块的预算，保留普通碰撞与带间距。
			b.directBoundaryExtentScale = 1.25
		}
		err = b.assembleStationBlackbox(ctx, input.request, input.dataset, config, spec)
	} else {
		err = b.assembleStationField(ctx, input, config, spec)
	}
	return b, err
}

// AssembleStationCandidate 职责：只装配一个显式规格并冻结装配图；使用：工作流装配节点；边界：后续定位、补电、绑定、规则和编码由独立节点执行。
func AssembleStationCandidate(ctx context.Context, input *PreparedInput, spec StationCandidateSpec) (AssemblySnapshot, error) {
	if input == nil {
		return AssemblySnapshot{}, &blueprint.Error{Code: "GEN_E_MODE", Message: "物流塔输入为空"}
	}
	ctx = input.algorithmContext(ctx)
	b, err := assembleStationCandidate(ctx, input, spec, previewFromContext(ctx).fork())
	if err != nil {
		if b != nil {
			b.rollbackPreview()
		}
		return AssemblySnapshot{}, err
	}
	req := input.request
	req.warperStock = spec.WarperStock
	geometry, err := freezeAssembly(b.generationCtx, b, req, input)
	if err != nil {
		b.rollbackPreview()
	}
	return geometry, err
}

// assembleStationField 职责：装配一次共享塔场并连接真实路线；使用：合资格密铺field规格；边界：无完整证据能力的输入拒绝，不降级为其它拓扑。
func (b *builder) assembleStationField(ctx context.Context, input *PreparedInput, config contract.StationConfig, spec StationCandidateSpec) error {
	req := input.request
	if (req.Density != densityDense && !input.policy.sharedSupply) || spec.NearbyInputPorts || b.setting.EnableIntermediateBuffer || needsByproductPriority(req.Plan, b.flowGraph, input.dataset) || req.SurfaceLayout != nil && req.SurfaceLayout.polarRoot {
		return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "此输入不具备共享塔场的完整实体能力"}
	}
	recycle, err := denseBlackboxHasMachineRecycle(req.productions, input.dataset)
	if err != nil {
		return err
	}
	if recycle {
		return &blueprint.Error{Code: "GEN_E_PORT_UNVERIFIED", Message: "共享塔场不支持本地毛流回收"}
	}
	prepared, err := prepareStationLayoutInput(ctx, req, input.dataset, b.setting, b.flowGraph)
	if err != nil {
		return err
	}
	plan, err := stationlayout.PlanField(ctx, prepared, config)
	if err != nil {
		return err
	}
	if err := stationlayout.Validate(ctx, prepared, plan, config); err != nil {
		return err
	}
	b.denseSpatial, b.connectedGlobalPower = true, spec.Street
	rows, routes, err := b.assembleDenseStationRows(ctx, prepared, req.productions, plan, config, spec.MaxSpan, spec.Street)
	if err != nil {
		return err
	}
	inventory := stationInventory{config.ItemSlots, spec.WarperStock}
	towers, err := planDenseStationTowers(ctx, rows, routes, inventory)
	if err != nil {
		return err
	}
	if spec.Compact {
		originalCount := len(towers)
		towers, err = compactStationFieldTowers(ctx, rows, routes, inventory, towers)
		if err != nil {
			return err
		}
		if len(towers) == originalCount {
			return &blueprint.Error{Code: "GEN_I_DENSITY_EQUIVALENT", Message: "当前端口紧排未减少塔数，沿用同行容量规格"}
		}
	}
	if err := b.placeDenseStationField(ctx, rows, routes, towers, config, spec.FieldPacking); err != nil {
		return err
	}
	if err := b.connectDenseStationField(ctx, rows, routes, towers, config); err != nil {
		return err
	}
	b.surfaceBlocks = nil
	b.zones = make([]Zone, 0, len(plan.Zones))
	for _, zone := range plan.Zones {
		b.zones = append(b.zones, zoneFromLayout(zone.Zone))
	}
	if req.SurfaceLayout != nil {
		err = b.completeConnectedSurfacePower(ctx, req)
	} else {
		err = b.completeBoundaryFlowMonitors(ctx, req.Mode)
		if err == nil {
			err = b.completeConnectedPower(ctx)
		}
	}
	if err != nil {
		return err
	}
	for _, link := range b.stationLinks {
		previous := link.head
		for _, belt := range link.path {
			a, c := previous.a, belt.a
			b.logistics.Metrics.InternalBeltLength += math.Sqrt((a.x-c.x)*(a.x-c.x) + (a.y-c.y)*(a.y-c.y) + (a.z-c.z)*(a.z-c.z))
			previous = belt
		}
	}
	return nil
}

// BetterStationCandidate 职责：在达标布局中先节省塔，再减小全区包络；使用：两种塔的终检归约；边界：长斜带数仅在同面积时裁决。
func BetterStationCandidate(aSpec StationCandidateSpec, aTowers int, a LayoutMetrics, bSpec StationCandidateSpec, bTowers int, b LayoutMetrics) bool {
	return betterLayoutCandidate(a, aTowers, b, bTowers, true)
}

// BetterStationRefinement 职责：比较同塔数就近接驳的精修结果；使用：引擎归约可选精修；边界：沿用完整终检后共同排序，塔数不同不替换基线。
func BetterStationRefinement(candidateTowers int, candidate LayoutMetrics, baseTowers int, base LayoutMetrics) bool {
	return candidateTowers == baseTowers && betterLayoutCandidate(candidate, candidateTowers, base, baseTowers, true)
}

// StationCandidateTowerCount 职责：直接读取不可变定稿中的真实塔数；使用：最终验证后的评分；边界：不返回内部记录，不把零值快照当作可行结果。
func StationCandidateTowerCount(geometry GeometrySnapshot) (int, error) {
	if geometry.data == nil {
		return 0, &blueprint.Error{Code: "GEN_E_FINAL_SNAPSHOT", Message: "物流塔评分缺少几何定稿"}
	}
	count := 0
	for _, record := range geometry.data.document.Buildings {
		if surfaceIsStation(record.ItemID) {
			count++
		}
	}
	return count, nil
}
