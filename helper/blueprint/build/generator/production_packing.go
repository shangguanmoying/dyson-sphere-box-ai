package generator

// 文件职责：把生产紧排规格交给独立候选阶段，不占用原布局的窗口和结算时间。
// 使用：主搜索全部失败时准备紧排备用，成功时为已验收成品准备有限的比较规格。
// 边界：仅产生规格及单次装配，调度、时限、终检和择优仍归工作流。

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	"DysonSphereBox/helper/blueprint"
	core "DysonSphereBox/helper/blueprint/build/core"
	"DysonSphereBox/helper/blueprint/build/workflow"
)

// packingGoals 职责：保存本次方案库的实物改进目标；使用：已通过完整验收的精修按组结算；边界：只控制后续派发，不能放宽任何基线或物理检查。
type packingGoals struct {
	AreaReductionPercent int `json:"areaReductionPercent" min:"0" max:"100"`
	BeltReductionPercent int `json:"beltReductionPercent" min:"0" max:"100"`
}

// packingSpecArgs 职责：向叶候选传递可校验的精修参数；使用：引擎候选输入；边界：不携带已验收快照。
type packingSpecArgs struct {
	Specification packingSpec `json:"specification" required:"true"`
}

// packingPassArgs 职责：选择已验收布局的精修方式；使用：先完成原装箱，再以其成品为短带上界；边界：省略时沿用原装箱。
type packingPassArgs struct {
	ShortBelts bool `json:"shortBelts,omitempty"`
	// TightenSupply 职责：在实际胜者的矩形内重排箱旁供料单元；使用：短线候选结算后的局部搜索。
	TightenSupply bool `json:"tightenSupply,omitempty"`
	// FitStations 职责：在已完成短带精修的获准塔场上比较塔位与真实径向端口。
	FitStations bool `json:"fitStations,omitempty"`
}

// packingCandidateInput 职责：把同一已批准成品的总占地传给各优化叶；使用：在工具绑定前冻结输入；
// 边界：装配可用固定设备证明超界，最终编码仍须验证总占地，零值允许旧方案库省略上界。
type packingCandidateInput struct {
	// Specification 职责：携带物理布局的冻结选择；使用：单次装配；边界：不持有可变几何。
	Specification packingSpec `json:"specification" required:"true"`
	// MaximumEnvelopeArea 职责：记录精修开始时的整厂总占地；使用：对照每个候选的最终 Area；边界：同组所有候选共享一个上界。
	MaximumEnvelopeArea float64 `json:"maximumEnvelopeArea" min:"0"`
}

// shortBeltCandidateInput 职责：将成品的占地、带长和设施上界交给精修；使用：独立短带阶段；边界：保留旧方案库的装箱参数表。
type shortBeltCandidateInput struct {
	Specification           packingSpec `json:"specification"`
	MaximumEnvelopeArea     float64     `json:"maximumEnvelopeArea"`
	MaximumBeltLengthMeters float64     `json:"maximumBeltLengthMeters"`
	MaximumFacilities       int         `json:"maximumFacilities"`
}

// packingSpec 职责：保存原规格下标和紧排增量；使用：单个独立装配；
// 边界：基线的塔精修可能产生原表中没有的规格，只有塔使用完整强类型载荷。
type packingSpec struct {
	Family  string                        `json:"family" required:"true" enum:"connected,distributor,station"`
	Index   int                           `json:"index" min:"0"`
	Options core.ProductionPackingOptions `json:"options"`
	Station *core.StationCandidateSpec    `json:"station,omitempty"`
}

// BeginPackingFallback 职责：在全部原候选无解后切换为紧排备用；使用：总入口的有界失败分支；
// 边界：保留原取消，不为无优化资格的任务执行第二遍原装配。
func (t *toolset) BeginPackingFallback(ctx context.Context, step *workflow.StepContext, _ emptyArgs) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	base, err := workflow.Read(step, t.keys.base)
	if err != nil {
		return err
	}
	req, err := base.RequestSnapshot()
	if err != nil {
		return err
	}
	if !req.HasProductionPackingChoices() {
		return domainFailure(ctx, step, &blueprint.Error{Code: "GEN_I_DENSITY_EQUIVALENT", Message: "此请求没有另一个紧排规格"})
	}
	return workflow.Stage(step, t.keys.packingFallback, true)
}

// packingFallbackSpecs 职责：将空的紧排备用清单映射为真实无解；使用：三类旧枚举器的独立备用；
// 边界：无候选时继续已有回退，避免将空动态列表当作配置错误。
func packingFallbackSpecs[T any](specs []T) ([]T, error) {
	if len(specs) == 0 {
		return nil, &blueprint.Error{Code: "GEN_I_DENSITY_EQUIVALENT", Message: "当前窗口没有独立紧排规格"}
	}
	return specs, nil
}

// PreparePacking 职责：从已验收成品规格及同窗口原候选表挑选紧排起点；使用：运输和表面已选定后；
// 边界：备用成功时已经试过紧排，直接保留当前成品。
func (t *toolset) PreparePacking(ctx context.Context, step *workflow.StepContext, pass packingPassArgs) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fallback, err := workflow.Read(step, t.keys.packingFallback)
	if err != nil {
		return err
	}
	if fallback && !pass.ShortBelts && !pass.TightenSupply && !pass.FitStations {
		return workflow.Stage(step, t.keys.packingSpecs, []packingSpecArgs{})
	}
	choice, err := workflow.Read(step, t.keys.choice)
	if err != nil {
		return err
	}
	input, err := workflow.Read(step, t.keys.input)
	if err != nil {
		return err
	}
	if pass.TightenSupply || pass.FitStations {
		if pass.ShortBelts {
			return fmt.Errorf("一次精修只能选择一个阶段")
		}
		var specs []packingSpecArgs
		if pass.FitStations && choice.Family == "station" {
			approved, readErr := workflow.Read(step, t.keys.approved)
			if readErr != nil {
				return readErr
			}
			variants := approved.Verified.StationSmallFitRefinements(choice.Station)
			variants = append(variants, approved.Verified.PolarInsetRefinements(choice.Station)...)
			for _, seed := range variants {
				specs = append(specs, packingSpecArgs{Specification: packingSpec{Family: choice.Family, Station: &seed}})
			}
		}
		if pass.TightenSupply && choice.Family == "distributor" && choice.Distributor.Topology == core.DistributorDenseBlackbox && !choice.Distributor.Street && input.CanTightenSupplyWindows() {
			approved, readErr := workflow.Read(step, t.keys.approved)
			if readErr != nil {
				return readErr
			}
			base, readErr := workflow.Read(step, t.keys.distributor)
			if readErr != nil {
				return readErr
			}
			index := slices.IndexFunc(base, func(s core.DistributorCandidateSpec) bool { return s.ID == choice.Distributor.ID })
			if index < 0 {
				return fmt.Errorf("supply window seed absent from approved layout")
			}
			w, h := approved.Verified.SingleAreaGrid()
			for _, options := range core.TighterSupplyWindows(choice.Distributor.ProductionPacking, w, h) {
				specs = append(specs, packingSpecArgs{packingSpec{Family: choice.Family, Index: index, Options: options}})
			}
		}
		return workflow.Stage(step, t.keys.packingSpecs, specs)
	}
	var specs []packingSpecArgs
	switch choice.Family {
	case "connected":
		base, err := workflow.Read(step, t.keys.connected)
		if err != nil {
			return err
		}
		var variants []core.ConnectedCandidateSpec
		if pass.ShortBelts {
			if choice.Connected.MachineDirect == nil && choice.Connected.MallCells.MachinesPerCell == 0 {
				variant := choice.Connected
				for _, options := range input.ShortBeltOptions(variant.ProductionPacking, variant.CascadeModel != 0) {
					seed := variant
					if options.StandardPairedRows && !seed.SpatialRows {
						i := slices.IndexFunc(base, func(s core.ConnectedCandidateSpec) bool {
							return s.SpatialRows && s.CascadeModel == seed.CascadeModel && s.InputGroup() == seed.InputGroup()
						})
						if i < 0 {
							continue
						}
						seed = base[i]
					}
					seed.ProductionPacking = options
					variants = append(variants, seed)
				}
			}
		} else {
			variants = core.ConnectedProductionPackingVariants(input, &choice.Connected, base)
		}
		for _, variant := range variants {
			options := variant.ProductionPacking
			variant.ProductionPacking = core.ProductionPackingOptions{}
			// 已选规格的诊断副本不保存内部度量，物理种子仍取原表中的权威值。
			variant.ObjectiveBound = core.ConnectedObjectiveBound{}
			index := slices.IndexFunc(base, func(spec core.ConnectedCandidateSpec) bool {
				spec.ObjectiveBound = core.ConnectedObjectiveBound{}
				spec.ProductionPacking = core.ProductionPackingOptions{}
				return reflect.DeepEqual(spec, variant)
			})
			if index < 0 {
				return fmt.Errorf("connected packing seed absent from the winning window")
			}
			specs = append(specs, packingSpecArgs{Specification: packingSpec{Family: choice.Family, Index: index, Options: options}})
		}
	case "distributor":
		base, err := workflow.Read(step, t.keys.distributor)
		if err != nil {
			return err
		}
		var variants []core.DistributorCandidateSpec
		if pass.ShortBelts {
			variant := choice.Distributor
			if variant.Topology == core.DistributorStandardField || variant.Topology == core.DistributorDenseBlackbox {
				if input.CanCompactFlyCells() {
					short := variant
					short.ProductionPacking = core.ProductionPackingOptions{CompactFlyCells: true, ShortBelts: !variant.Street}
					variants = append(variants, short)
				}
				if !variant.Street {
					cell := variant
					cell.ProductionPacking.LocalSupplyCells = true
					variants = append(variants, cell)
				}
				for _, options := range input.ShortBeltOptions(variant.ProductionPacking, variant.CascadeModel != 0) {
					variant.ProductionPacking = options
					variants = append(variants, variant)
				}
			}
		} else {
			variants = core.DistributorProductionPackingVariants(input, &choice.Distributor, base)
		}
		for _, variant := range variants {
			index := slices.IndexFunc(base, func(spec core.DistributorCandidateSpec) bool { return spec.ID == variant.ID })
			if index < 0 {
				return fmt.Errorf("distributor packing seed absent from the winning group")
			}
			specs = append(specs, packingSpecArgs{Specification: packingSpec{Family: choice.Family, Index: index, Options: variant.ProductionPacking}})
		}
	case "station":
		base, err := workflow.Read(step, t.keys.station)
		if err != nil {
			return err
		}
		var variants []core.StationCandidateSpec
		if pass.ShortBelts {
			variant := choice.Station
			if variant.Kind != "blackbox" || variant.Quadrants {
				idx := slices.IndexFunc(base, func(s core.StationCandidateSpec) bool {
					return s.Kind == "blackbox" && !s.HubModules && !s.Quadrants && !s.Street
				})
				if idx >= 0 {
					variant = base[idx]
				}
			}
			if variant.Kind == "blackbox" && !variant.Quadrants {
				bulkCells := input.HasBulkStationProcessCells()
				if cell, ok := processCellSeed(variant, base, bulkCells); ok && input.HasStationProcessCells() {
					cell.ProductionPacking.ProcessCells = true
					if bulkCells {
						cell.ProductionPacking.ShortBelts = true
					}
					variants = append(variants, cell)
					if !bulkCells && input.CanPairStandardRows() {
						paired := cell
						paired.ProductionPacking.StandardPairedRows = true
						variants = append(variants, paired)
					}
				}
				for _, options := range input.ShortBeltOptions(variant.ProductionPacking, variant.CascadeModel != 0) {
					variant.ProductionPacking = options
					variants = append(variants, variant)
				}
			}
		} else {
			variants = core.StationProductionPackingVariants(input, &choice.Station, base)
		}
		for _, spec := range variants {
			specs = append(specs, packingSpecArgs{Specification: packingSpec{Family: choice.Family, Station: &spec}})
		}
	}
	return workflow.Stage(step, t.keys.packingSpecs, specs)
}

// processCellSeed 职责：选择能按份额重组整机的通用黑盒；使用：已选种子与专用方案共存时；边界：始终在当前输入合法枚举的塔规格内派生。
func processCellSeed(winner core.StationCandidateSpec, base []core.StationCandidateSpec, bulk bool) (core.StationCandidateSpec, bool) {
	generic := func(s core.StationCandidateSpec) bool {
		return s.Kind == "blackbox" && !s.Street && (!s.HubModules || bulk) && !s.BranchChains && !s.Quadrants && !s.CasimirTracks && s.CascadeModel == 0
	}
	if generic(winner) {
		return winner, true
	}
	for _, s := range base {
		if generic(s) {
			return s, true
		}
	}
	return core.StationCandidateSpec{}, false
}

// packingSpecProvider 职责：发布具有真实类型约束的紧排参数；使用：includeCurrent 的候选项；
// 边界：通过叶输入传值，避免装配的新 choice 使基线精修表失效。
func packingSpecProvider[T any](a artifacts, name string, bind func(packingSpec, core.VerifiedSnapshot) T) workflow.StateProvider {
	return workflow.StateProvider{
		Name: name, Type: reflect.TypeFor[[]T](),
		Requires: []workflow.Artifact{a.packingSpecs.Ref(), a.approved.Ref()},
		Resolve: func(_ context.Context, step *workflow.StepContext) (any, error) {
			specs, err := workflow.Read(step, a.packingSpecs)
			if err != nil {
				return nil, err
			}
			base, err := workflow.Read(step, a.approved)
			if err != nil {
				return nil, err
			}
			width, height := base.Verified.SingleAreaGrid()
			items := make([]T, 0, len(specs))
			for _, spec := range specs {
				seed := spec.Specification
				options := seed.Options
				if seed.Station != nil {
					options = seed.Station.ProductionPacking
				}
				if options.MatchInputs && !options.PairedRows && !options.LocalSupplyCells && !options.GroupConnectedUnits && !base.Verified.HasInterchangeableFeeds() {
					continue
				}
				if seed.Options.GroupConnectedUnits {
					seed.Options.GridWidth, seed.Options.GridHeight = width, height
				}
				if seed.Station != nil && seed.Station.ProductionPacking.GroupConnectedUnits {
					station := *seed.Station
					station.ProductionPacking.GridWidth, station.ProductionPacking.GridHeight = width, height
					seed.Station = &station
				}
				if seed.Station != nil && options.ProcessCells && options.ShortBelts && seed.Station.LatitudeSpan == 0 && width > 0 && height > 0 {
					// 大宗塔场独立试装较短的纬向矩形，实际带路和成品范围仍按完整规则核验。
					station := *seed.Station
					station.LatitudeSpan = float64(min(width, height) * 4 / 5)
					seed.Station = &station
				}
				items = append(items, bind(seed, base.Verified))
			}
			return items, nil
		},
	}
}

// packingAvailableProvider 职责：判断是否有独立优化规格；使用：根层跳过无候选时的比较；
// 边界：有效基线已验收，无额外规格时直接编码。
func packingAvailableProvider(key workflow.ArtifactKey[[]packingSpecArgs]) workflow.StateProvider {
	return workflow.StateProvider{
		Name: "production-packing.available", Type: reflect.TypeFor[bool](), Requires: []workflow.Artifact{key.Ref()},
		Resolve: func(_ context.Context, step *workflow.StepContext) (any, error) {
			specs, err := workflow.Read(step, key)
			return len(specs) > 0, err
		},
	}
}

// AssemblePacking 职责：装配一个独立紧排候选；使用：共同几何和验证子流之前；
// 边界：与基线使用同一领域入口，不跳过实体、容量、选区或形状校验。
func (t *toolset) AssemblePacking(ctx context.Context, step *workflow.StepContext, args packingCandidateInput) error {
	input, err := workflow.Read(step, t.keys.input)
	if err != nil {
		return err
	}
	ctx, err = core.WithCandidateObservation(ctx, step.Node(), step.Candidate())
	if err != nil {
		return err
	}
	spec := args.Specification
	choice := selection{Family: spec.Family}
	if choice.Family == "station" && (spec.Station == nil || !spec.Station.SmallStationFit && spec.Station.ProductionPacking == (core.ProductionPackingOptions{})) ||
		choice.Family != "station" && (spec.Station != nil || spec.Options == (core.ProductionPackingOptions{})) {
		return fmt.Errorf("invalid production packing specification")
	}
	var assembly core.AssemblySnapshot
	switch choice.Family {
	case "connected":
		seed, readErr := workflow.ReadItem(step, t.keys.connected, spec.Index)
		if readErr != nil {
			return readErr
		}
		choice.Connected = seed
		choice.Connected.ProductionPacking = spec.Options
		if err = recordSpecification(step, choice.Family, choice.Connected); err == nil {
			assembly, err = core.AssembleConnectedCandidate(ctx, input, choice.Connected)
		}
	case "distributor":
		seed, readErr := workflow.ReadItem(step, t.keys.distributor, spec.Index)
		if readErr != nil {
			return readErr
		}
		choice.Distributor = seed
		choice.Distributor.ProductionPacking = spec.Options
		if err = recordSpecification(step, choice.Family, choice.Distributor); err == nil {
			assembly, err = core.AssembleDistributorCandidate(ctx, input, choice.Distributor)
		}
	case "station":
		choice.Station = *spec.Station
		if err = recordSpecification(step, choice.Family, choice.Station); err == nil {
			assembly, err = core.AssembleStationCandidate(core.WithOrdinaryStationEnvelopeLimit(ctx, args.MaximumEnvelopeArea), input, choice.Station)
		}
	default:
		return fmt.Errorf("unsupported production packing family %q", choice.Family)
	}
	if err != nil {
		return domainFailure(ctx, step, err)
	}
	if err := workflow.Stage(step, t.keys.choice, choice); err != nil {
		return err
	}
	return workflow.Stage(step, t.keys.geometryStages.assembly, assembly)
}
