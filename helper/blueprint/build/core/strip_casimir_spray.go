package build

// 文件职责：解析原版喷涂机的物料宿主与上层供剂宿主，并登记真实样本处的用剂事件。

import (
	"context"
	"math"

	"DysonSphereBox/helper/blueprint/build/placement"
)

func (p *stripCasimirProof) readSprayers(ctx context.Context) error {
	var belts worldSpatialIndex
	for i, r := range p.records {
		if r.ItemID == 2003 {
			belts.addPoint(p.world[i], 1, i)
		}
	}
	for host, r := range p.records {
		coater, exists := p.coaters[host]
		if !exists {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		item := p.material[host]
		if item == 0 || item == p.doseItem || item == stripProofProduct {
			return stripCasimirError("喷涂机 %d 在物料 %d 无生产用途", coater, item)
		}
		c := p.records[coater]
		proto, err := p.catalog.Geometry(c.ItemID, c.ModelIndex)
		if err != nil {
			return err
		}
		if len(proto.AddonAreaColPoses) != 2 || len(proto.AddonAreaPoses) != 2 || len(proto.AddonAreaSize) != 2 {
			return stripCasimirError("喷涂机 %d 的实际模型缺少双通道", coater)
		}
		pose, err := p.frame.recordPose(p.world[coater], c.Yaw, 0, 0)
		if err != nil {
			return err
		}
		material := p.findSprayChannel(&belts, pose, proto, 0)
		dose := p.findSprayChannel(&belts, pose, proto, 1)
		if material != host || dose < 0 || p.material[dose] != p.doseItem {
			return stripCasimirError("喷涂机 %d 原版宿主/供剂通道不符（物料带 %d，剂带 %d）", coater, material, dose)
		}
		pivot, err := p.sampler.ResolveAt(r.Index, 0)
		if err != nil {
			return stripCasimirError("喷涂机 %d 无可证明的物料货物枢轴：%v", coater, err)
		}
		window, err := p.sampler.PickupWindowAt(int32(dose), 0)
		if err != nil {
			return stripCasimirError("喷涂机 %d 无真实五样本供剂取料窗：%v", coater, err)
		}
		for _, sample := range window {
			if p.material[sample.NodeIndex] != p.doseItem {
				return stripCasimirError("喷涂机 %d 的真实供剂窗跨出纯剂轨", coater)
			}
		}
		// 在枢轴之后留出两样本再允许生产臂取料，保持与共用货物证书一致。
		pivot.SampleIndex += 2
		p.addAction(pivot, stripProofAction{kind: stripProofCoat, entity: coater})
		p.addAction(window[0], stripProofAction{kind: stripProofDoseDraw, entity: coater, window: window})
	}
	return nil
}

func (p *stripCasimirProof) findSprayChannel(belts *worldSpatialIndex, pose surfacePose, proto placement.PrefabGeometry, slot int) int {
	logical := proto.AddonAreaPoses[slot].Position
	logicalCenter := pose.position.Add(pose.transform(placement.Vector{float64(logical[0]), float64(logical[1]), float64(logical[2])}))
	collider := proto.AddonAreaColPoses[slot]
	q := collider.Position
	center := pose.position.Add(pose.transform(placement.Vector{float64(q[0]), float64(q[1]), float64(q[2])}))
	axis := pose.transform(rotateSurfaceQuaternion(placement.Vector{0, 0, 1}, collider.Rotation))
	half := float64(proto.AddonAreaSize[slot][2]) * 1.5
	found, best, second := -1, math.Inf(1), math.Inf(1)
	near := worldSpatialNeighbors(vector{logicalCenter[0], logicalCenter[1], logicalCenter[2]}, 1)
	belts.any(near, func(i int) bool {
		v := p.stripWorld(i)
		delta := v.Sub(center)
		perpendicular := delta.Sub(axis.Scale(max(-half, min(half, delta.Dot(axis)))))
		offset := v.Sub(logicalCenter)
		distance := offset.Dot(offset)
		if distance >= 1 || perpendicular.Dot(perpendicular) >= .09 {
			return false
		}
		if distance < best {
			found, best, second = i, distance, best
		} else if distance < second {
			second = distance
		}
		return false
	})
	if second-best < 1e-7 {
		return -1
	}
	return found
}
