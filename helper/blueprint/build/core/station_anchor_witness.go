package build

// 文件职责：用普通塔候选的实际分拣器冲突复核后续锚点，不重复检查已经确定无解的锚点。
// 使用：已接线单区普通塔的锚点检查；边界：每个跳过的锚点重建同一对实际盒，通过的锚点仍走原完整检查。

import (
	"context"
	"errors"
	"strings"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build/placement"
)

// validateStationAnchorCandidates 职责：在已核对的真实候选锚点范围内复验分拣器碰撞见证。
// 使用：普通塔黑盒供电前的实际原生几何；边界：首个锚点及任何见证不再成立的锚点继续走全部正式规则。
func (b *builder) validateStationAnchorCandidates(ctx context.Context, req Request, encoding *surfaceEncoding, records []blueprint.Building) error {
	if req.Density != densityStandard || b.policy == nil || b.policy.records != recordStationBlackbox ||
		encoding.planar || encoding.rootCoordinates || len(encoding.areas) != 1 || len(encoding.anchorCandidates) < 2 {
		return encoding.validateAnchorCandidates(ctx, records)
	}
	var witness []blueprint.Building
	var lastErr error
	for i, anchor := range encoding.anchorCandidates {
		if ctx.Err() != nil {
			return &blueprint.Error{Code: "GEN_E_TIMEOUT", Message: "锚点预检已取消或超时"}
		}
		encoding.reanchorSurfaceEncoding(anchor)
		// 最后一档仍产生原先的完整诊断，供调用方决定是否启用其它退路。
		if len(witness) != 0 && i+1 < len(encoding.anchorCandidates) {
			boxes, err := encoding.surfaceInserterBoxes(ctx, witness)
			if err == nil && stationAnchorPairOverlaps(ctx, boxes) {
				continue
			}
		}
		lastErr = encoding.checkAnchor(ctx, records)
		if lastErr == nil || !surfaceAnchorRetryable(lastErr) {
			return lastErr
		}
		witness = nil
		var domain *blueprint.Error
		// 诊断只决定是否尝试提取见证。跳过锚点必须重新计算出两台实体臂的真实冲突。
		if errors.As(lastErr, &domain) && domain.Code == "GEN_E_COLLISION" &&
			strings.HasPrefix(domain.Message, "分拣器动态建造盒冲突") {
			witness = stationAnchorInserterWitness(ctx, encoding, records)
		}
	}
	return lastErr
}

// stationAnchorPairOverlaps 职责：判断两台实际分拣器在当前候选锚点是否依然冲突。
// 使用：对同一对实体的快速复核；边界：只比较不同 Owner 的实际动态盒。
func stationAnchorPairOverlaps(ctx context.Context, boxes []placement.OwnedBox) bool {
	for _, box := range boxes {
		if box.Owner < 0 || !box.Geometry.Valid() {
			return false
		}
	}
	var checked uint64
	defer func() { recordPerformanceCollision(ctx, "ordinaryStationAnchorWitness", checked, checked) }()
	for i := range boxes {
		for j := 0; j < i; j++ {
			if boxes[i].Owner == boxes[j].Owner {
				continue
			}
			checked++
			if placement.BoxesOverlap(&boxes[i].Geometry, &boxes[j].Geometry) {
				return true
			}
		}
	}
	return false
}

// stationAnchorInserterWitness 职责：从一次实际冲突提取两台分拣器和其直接连接的真实实体。
// 使用：完整锚点失败之后；边界：只保存本次冻结记录，每次新锚点从原版规则复算盒体。
func stationAnchorInserterWitness(ctx context.Context, encoding *surfaceEncoding, records []blueprint.Building) []blueprint.Building {
	boxes, err := encoding.surfaceInserterBoxes(ctx, records)
	if err != nil {
		return nil
	}
	a, c, err := placement.FirstConflict(ctx, boxes)
	if err != nil || a < 0 || c < 0 {
		return nil
	}
	required := map[int32]bool{int32(a): true, int32(c): true}
	for _, record := range records {
		if record.Index == int32(a) || record.Index == int32(c) {
			required[record.InputObjIdx] = true
			required[record.OutputObjIdx] = true
		}
	}
	result := make([]blueprint.Building, 0, len(required))
	for _, record := range records {
		if required[record.Index] {
			result = append(result, record)
		}
	}
	if len(result) != len(required) {
		return nil
	}
	return result
}
