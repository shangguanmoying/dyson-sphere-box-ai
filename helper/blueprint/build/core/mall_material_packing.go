package build

// 文件职责：按真实跨组机口和相同物料端点的邻接关系选择整数落点。仅在估算摆位阶段增加关联，
// 已验证的规范份额、单带容量和实际寻路仍由原路线重新核销。

import (
	"context"
	"math"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/utils/exact"
)

func (b *builder) placeMallMaterialGroups(ctx context.Context, units []denseSpatialUnit, nets []*periodicNetwork, height float64) error {
	original := b.transportRoutes
	physical := append([]*transportRoute(nil), original...)
	for _, net := range nets {
		for _, taps := range net.taps {
			for i, first := range taps {
				for _, second := range taps[i+1:] {
					// 同一物料最终要沿实际机口连续访问。按端口数归一，避免几十个相同原料口压倒独立内部边。
					physical = append(physical, &transportRoute{edge: quant.FlowEdge{ItemID: net.key.item}, start: first.tip, end: second.tip,
						rate: exact.One(), placementWeight: 1 / float64(len(taps)-1)})
				}
			}
		}
	}
	probe := *b
	probe.transportRoutes = physical
	smallest := 1.
	for _, unit := range units {
		lo, hi := bounds(unit.entities)
		smallest = math.Max(smallest, math.Min(hi.x-lo.x, hi.y-lo.y)+1)
	}
	if maxHeight := denseLatitudeHeightLimit(ctx, math.Max(height, smallest)); maxHeight >= smallest {
		// 少量真实分组有多个可安放顺序。保留已有小工厂轮廓搜索使用过的矩形尺寸约束。
		placed, err := probe.placeNeighborUnits(ctx, units, maxHeight)
		if err != nil {
			return err
		}
		if placed {
			return nil
		}
	}
	return b.placeDenseSpatialUnits(ctx, units, height)
}
