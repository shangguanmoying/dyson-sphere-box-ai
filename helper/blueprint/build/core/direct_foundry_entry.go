package build

// 文件职责：通过公开候选进入专用冶炼装配，继承同一球面、供电与编码终检。

import (
	"context"

	"DysonSphereBox/helper/blueprint/build/contract"
)

func (b *builder) assembleDirectFoundry(ctx context.Context, input *PreparedInput, config contract.StationConfig) error {
	p, ok := directFoundryPlanFor(input)
	if !ok || config.StationID != 2104 {
		return foundryProofError("请求与单件星际塔尺寸切口不符")
	}
	policy := *b.policy
	policy.directFoundry, policy.groundRowGeometry = true, true
	policy.records = recordStation
	policy.logistics = logisticsFinalization{preserveStationLanes: true}
	b.policy = &policy
	b.connectedGlobalPower = true
	if err := b.buildDirectFoundryFactory(ctx, p, config); err != nil {
		return err
	}
	b.zones = planZones(input.request.Plan)
	return nil
}
