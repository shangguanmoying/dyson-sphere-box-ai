package build

// 文件职责：复查紧凑普通相向排与短轴回流排在最终锚点的实际臂跨格。
// 使用：机器硬规则；边界：仍调用原生运动盒与常规逐机运力核验。

import (
	"context"
	"fmt"

	"DysonSphereBox/helper/blueprint"
)

// verifyGroundRackSpans 职责：核对紧凑普通排的分拣器原生跨度与逐机毛流所用跨度；使用：其他最终机器规则之前；边界：只读取最终记录与冻结实体关系。
func (b *builder) verifyGroundRackSpans(ctx context.Context, encoding *surfaceEncoding, records []blueprint.Building) error {
	var machines map[*placed]bool
	for _, l := range b.machineLines {
		if !l.standardCompactPaired && !l.recycleRack {
			continue
		}
		if machines == nil {
			machines = make(map[*placed]bool)
		}
		for _, machine := range l.machines {
			machines[machine] = true
		}
	}
	if len(machines) == 0 {
		return nil
	}
	if len(b.all) != len(records) {
		return &blueprint.Error{Code: "GEN_E_CONNECTIVITY", Message: "普通紧凑排的最终实体与记录数量不一致"}
	}
	spans := make(map[int32]int32)
	if _, err := encoding.surfaceInserterBoxesMeasured(ctx, records, spans); err != nil {
		return err
	}
	for i, entity := range b.all {
		if entity.record.ItemID < 2011 || entity.record.ItemID > 2014 || !machines[entity.input] && !machines[entity.output] {
			continue
		}
		record := records[i]
		actual := spans[record.Index]
		if len(record.Parameters) != 1 || actual != record.Parameters[0] {
			return &blueprint.Error{Code: "GEN_E_INSERTER_CAPACITY", Message: fmt.Sprintf("普通紧凑排分拣器 %d 的最终跨格 %d 与配置 %v 不一致", record.Index, actual, record.Parameters)}
		}
	}
	return nil
}
