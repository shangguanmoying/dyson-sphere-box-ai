package build

// 文件职责：在全场布线之前证明固定实体几何已经无解。
// 使用：装箱、原生落位和固定塔口准备之后；边界：任何未知、可重排或依赖路线的约束交还原流程。

import (
	"context"
	"fmt"
	"math"

	"DysonSphereBox/helper/blueprint"
	buildgeometry "DysonSphereBox/helper/blueprint/build/geometry"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// fixedGeometryRoundoff 职责：吸收编码平移和原生经度单位转换的数值差；使用：只向内收缩预检盒；
// 边界：仅处理绝对经向不超过一圈、纬向不超过两极及高度不超过64层的原版坐标。
// 在该范围内，坐标转换的 float32 乘加误差在球面上小于一毫米，额外余量涵盖盒朝向及半径误差。
const fixedGeometryRoundoff = .003

// fixedPreflightEntity 职责：绑定发布前不会改变的静态原型和位置；使用：球面碰撞见证；边界：不包含活动臂、带及后加补电设施。
type fixedPreflightEntity struct {
	record blueprint.Building
	at     vector
	shapes []placement.Collider
}

// preflightFixedRoutingGeometry 职责：在昂贵主路前验证固定几何的必要条件；使用：真实厂界或塔场已装配的候选；
// 边界：布线可改变包络和选锚，但不能修复这里证明的静态冲突。正常终检仍完整执行。
func (b *builder) preflightFixedRoutingGeometry(ctx context.Context, req Request) error {
	layout := req.SurfaceLayout
	if layout == nil || layout.Mode == "planar" || layout.GridSegment != 200 || layout.LatitudeZone == "" ||
		len(b.surfaceBlocks) != 0 || !b.denseSpatial {
		return nil
	}
	layout = b.denseLatitudeAssemblyLayout(layout)
	selection, ok := densityLatitudeSelectionFor(layout.LatitudeZone)
	if !ok || !layout.polarRoot && selection.tier >= 4 || layout.polarRoot && (b.polarFrame == nil || b.polarFrame.flipHemisphere) {
		// 非原生高纬还会整体经向补偿；镜像原生的实际坐标留给现有出口。
		return nil
	}
	reportProgress(ctx, "fixed-geometry-preflight", "正在检查布线前不可移动的原生几何", 0, 0)
	if layout.polarRoot {
		if err := b.preflightFixedFlyStorageSlots(ctx); err != nil {
			return err
		}
	}
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return nil
	}
	entities := []fixedPreflightEntity{}
	for i, p := range b.all {
		if err := ctx.Err(); err != nil {
			return err
		}
		if p.record.RecipeID <= 0 && !surfaceIsStation(p.record.ItemID) && p.record.ItemID != 2101 && p.record.ItemID != 2107 {
			continue
		}
		if math.Abs(p.a.x) > 1000 || math.Abs(p.a.y) > 500 || p.a.z < 0 || p.a.z > 64 {
			return nil
		}
		shapes, err := catalog.Shapes(p.record.ItemID, p.record.ModelIndex)
		if err != nil {
			return nil
		}
		entities = append(entities, fixedPreflightEntity{p.geometryRecord(int32(i)), p.a, shapes})
	}
	if len(entities) < 2 {
		return nil
	}
	var a, c int
	if layout.polarRoot {
		a, c = fixedPreflightPair(ctx, entities, func(p vector) vector {
			w := b.polarFrame.world(p, 0)
			return vector{w[0], w[1], w[2]}
		})
	} else {
		band, _, err := densityLayoutBand(layout)
		if err != nil {
			return nil
		}
		a, c = fixedPreflightBandPair(ctx, layout, band, entities)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if a < 0 {
		return nil
	}
	records := []blueprint.Building{entities[a].record, entities[c].record}
	left, right := int(records[0].Index), int(records[1].Index)
	return &blueprint.Error{Code: "GEN_E_COLLISION", Message: fmt.Sprintf(
		"静态建筑三维建造盒冲突：建筑 %d（%s）与建筑 %d（%s）（原型规则 %s；固定几何在路由前已无可用落点）",
		left, describeStaticCollider(records, left), right, describeStaticCollider(records, right), catalog.Version())}
}

// fixedPreflightPair 职责：为已知世界映射寻找一对具有数值裕量的静态冲突；使用：原生固定框架或单带见证；
// 边界：未知的投影与原型盒保留原有流程。
func fixedPreflightPair(ctx context.Context, entities []fixedPreflightEntity, world func(vector) vector) (int, int) {
	boxes := make([]placement.OwnedBox, 0, len(entities))
	for i, entity := range entities {
		w := world(entity.at)
		for _, shape := range entity.shapes {
			box, err := surfaceColliderBox(w, entity.record.Yaw, shape)
			if err != nil {
				return -1, -1
			}
			if fixedPreflightErode(&box, fixedGeometryRoundoff) {
				boxes = append(boxes, placement.OwnedBox{Owner: i, Geometry: box})
			}
		}
	}
	a, c, stats, err := placement.FirstConflictWithStatistics(ctx, boxes)
	recordPerformanceCollision(ctx, "fixedGeometryPreflight", stats.CandidatePairs, stats.NarrowPhaseChecks)
	if err != nil {
		return -1, -1
	}
	return a, c
}

// fixedPreflightBandPair 职责：在真实工作纬带证明每个允许的归一原点都存在固定实体冲突；
// 使用：低纬单区原始装配；边界：路由可改变可用锚点，证明因此覆盖整带和每个经向步长。
func fixedPreflightBandPair(ctx context.Context, layout *SurfaceLayout, band surfacePackedBand, entities []fixedPreflightEntity) (int, int) {
	latStep, err := buildgeometry.LatitudeStep32(buildgeometry.Vanilla200)
	if err != nil {
		return -1, -1
	}
	step := float64(latStep)
	steps := map[float32]struct{}{}
	for _, anchor := range surfaceLayoutAnchorCandidates(layout, 1, 1) {
		steps[surfacePasteLongitudeStep(float32(anchor)*float32(step))] = struct{}{}
	}
	if len(steps) != 1 {
		// 工作选区若跨经向段，留给完整多框架规则。
		return -1, -1
	}
	var longitudeStep float64
	for s := range steps {
		longitudeStep = float64(s)
	}
	low, high := entities[0].at.y, entities[0].at.y
	for _, p := range entities {
		low, high = min(low, p.at.y), max(high, p.at.y)
	}
	// 完整布线后的纬带必须覆盖已有实体。即使带尾在两侧改变包络，
	// 平移也不能把其中任一实体移出已许可的区间。
	// 覆盖当前原版坐标范围内编码 float32 舍入能带来的边界尾差。
	const latitudeRoundoff = .0002
	begin, end := float64(band.low)-low-latitudeRoundoff, float64(band.high)-high+latitudeRoundoff
	if begin > end {
		return -1, -1
	}
	// 将第一个实体的经度置零。改变共同纬度时，第一实体可由刚性旋转完全复现；
	// 第二实体的旋转轴相隔 deltaLon，其单位旋转生成元的差为 2*|sin(deltaLon/2)|。
	// 每段中点用内缩量覆盖本段全部纬度，而不是把离散采样结果当成连续证明。
	const latitudePiece = .25
	a, c := -1, -1
	for row := begin; ; row += latitudePiece {
		if ctx.Err() != nil {
			return -1, -1
		}
		next := min(row+latitudePiece, end)
		center := (row + next) / 2
		witness := func(a, c int) bool {
			if a < 0 {
				return false
			}
			first, second := entities[a], entities[c]
			deltaLon := (second.at.x - first.at.x) * longitudeStep
			deltaLat := (second.at.y - first.at.y) * step
			latitude := (first.at.y + center) * step
			radiusFactor := math.Abs(math.Sin(deltaLon/2)) * (next - row) * step
			return fixedPreflightOverlap(first, second, deltaLon, latitude, deltaLat, radiusFactor)
		}
		if !witness(a, c) {
			a, c = fixedPreflightPair(ctx, entities, func(p vector) vector {
				return fixedPreflightWorld(p.x*longitudeStep, (p.y+center)*step, p.z)
			})
			if !witness(a, c) {
				return -1, -1
			}
		}
		if next == end {
			return a, c
		}
	}
}

// fixedPreflightWorld 职责：以连续经纬计算单带见证；使用：分段中点和相对经度；边界：编码舍入由内缩另行吸收。
func fixedPreflightWorld(lon, lat, z float64) vector {
	radius := 200 + float64(buildgeometry.BaseLift) + z*float64(buildgeometry.LayerPitch)
	xz := radius * math.Cos(lat)
	return vector{xz * math.Sin(lon), radius * math.Sin(lat), -xz * math.Cos(lon)}
}

// fixedPreflightOverlap 职责：核对中点内缩盒仍相交；使用：给定纬度段的连续充分条件；
// 边界：侵蚀半径覆盖第二盒任一角点相对于共同刚体旋转的最大位移。
func fixedPreflightOverlap(a, c fixedPreflightEntity, lon, lat, deltaLat, radiusFactor float64) bool {
	first, second := fixedPreflightWorld(0, lat, a.at.z), fixedPreflightWorld(lon, lat+deltaLat, c.at.z)
	for _, shape := range a.shapes {
		left, err := surfaceColliderBox(first, a.record.Yaw, shape)
		if err != nil || !fixedPreflightErode(&left, fixedGeometryRoundoff) {
			continue
		}
		for _, shape := range c.shapes {
			right, err := surfaceColliderBox(second, c.record.Yaw, shape)
			if err != nil {
				continue
			}
			radius := math.Sqrt(right.Center.Dot(right.Center)) + math.Sqrt(right.HalfSize.Dot(right.HalfSize))
			if fixedPreflightErode(&right, fixedGeometryRoundoff+radius*radiusFactor) && left.Overlaps(right) {
				return true
			}
		}
	}
	return false
}

// fixedPreflightErode 职责：以最小支持面余量收缩原型盒；使用：保守碰撞见证；边界：盒厚不足时舍弃见证，不翻转尺度。
func fixedPreflightErode(box *placement.Box, amount float64) bool {
	for i := range box.HalfSize {
		box.HalfSize[i] -= amount
		if box.HalfSize[i] <= 0 {
			return false
		}
	}
	return true
}

// preflightFixedFlyStorageSlots 职责：验证原生箱臂不会由后续端点适配改写的箱体一侧；
// 使用：已放位、朝向固定的原生配送箱；边界：臂的带侧及货物采样仍可修复，留给完整求解。
func (b *builder) preflightFixedFlyStorageSlots(ctx context.Context) error {
	if b.denseFlyBlackbox == nil || !b.nativeLatitudeScaled {
		return nil
	}
	for _, facility := range b.denseFlyBlackbox.facilities {
		if err := ctx.Err(); err != nil {
			return err
		}
		if facility == nil {
			continue
		}
		endpoint := facility.endpoint
		if endpoint == nil || endpoint.box == nil || endpoint.box.record.ItemID != 2101 {
			continue
		}
		for _, arm := range endpoint.arms {
			if arm == nil || arm.densityCargo.enabled {
				continue
			}
			belt, slot, point := arm.input, arm.record.OutputToSlot, arm.b
			if endpoint.input {
				belt, slot, point = arm.output, arm.record.InputFromSlot, arm.a
			}
			if belt == nil || !surfaceIsBelt(belt.record.ItemID) {
				continue
			}
			box := endpoint.box
			want, ok := storageSlotPoint(box.a, box.record.Yaw, int(slot))
			scale := box.nativeUnitScale
			if scale <= 0 {
				scale = b.nativeLongitudeScale
			}
			want.x = box.a.x + (want.x-box.a.x)*scale
			// 原生端点求解保留2101一侧。经度单位的后续转换最小为原版1/40；
			// 只拒绝即使在最小比例及最终1e-6比较容差下仍有明确偏差的端点。
			if !ok || math.Abs(want.x-point.x) > .0001 || math.Abs(want.y-point.y) > .00001 || math.Abs(want.z-point.z) > .00001 {
				return flyEndpointFailure(endpoint, "箱体分拣器端点未对齐真实槽位或所属带节点")
			}
			if b.polarFrame != nil && !b.usesRadialFlyStorageArm(arm) && b.fixedStoragePortCannotReach(endpoint.input, box, belt, point, slot) {
				return flyEndpointFailure(endpoint, "箱体分拣器端点未对齐真实槽位或所属带节点")
			}
		}
	}
	return nil
}

// fixedStoragePortCannotReach 职责：验证普通箱臂的真实带端是否可能落在固定箱槽的合法朝向锥内；
// 使用：原生固定槽及非径向箱臂；边界：允许整个游戏槽校正量作为自由位移，不依据尚未确定的带方向或臂动画作早期失败。
func (b *builder) fixedStoragePortCannotReach(input bool, box, belt *placed, armBoxPoint vector, slot int8) bool {
	catalog, err := placement.LoadCatalog()
	if err != nil {
		return false
	}
	geometry, err := catalog.Geometry(box.record.ItemID, box.record.ModelIndex)
	if err != nil || slot < 0 || int(slot) >= len(geometry.SlotPoses) {
		return false
	}
	origin := b.polarFrame.world(box.a, 0)
	encoding := &surfaceEncoding{}
	pose, err := encoding.recordPose(vector{origin[0], origin[1], origin[2]}, box.record.Yaw, 0, 0)
	if err != nil {
		return false
	}
	port := surfaceSlotPose(pose, geometry.SlotPoses[slot], !input)
	direction := b.polarFrame.world(belt.a, 0).Sub(port.position)
	if !input {
		direction = direction.Scale(-1)
	}
	delta := port.position.Sub(b.polarFrame.world(armBoxPoint, 0))
	// 实际带侧修正是该差向量去掉沿臂方向的投影，范数不超过完整差量。
	// 浮点变换及最终端点容差共留双倍余量；临界结果继续求解。
	maxShift := math.Sqrt(delta.Dot(delta)) + 2*fixedGeometryRoundoff
	length := math.Sqrt(direction.Dot(direction))
	if length <= maxShift {
		return false
	}
	bestAlignment := max(0, direction.Dot(port.axes[2])+maxShift) / (length - maxShift)
	return surfaceInserterAngleLimitExceeded(bestAlignment, 1, 1)
}
