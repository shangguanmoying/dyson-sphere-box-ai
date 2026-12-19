package build

// 文件职责：集中处理物流诊断有理数和 Wails 数值的双向边界。使用：证明发布和回放。边界：双表示不一致或超宽时拒绝。
import (
	"fmt"

	"DysonSphereBox/helper/quant"
	"DysonSphereBox/helper/transport"
	"DysonSphereBox/utils/exact"
)

// transferRate 职责：编码已证明的精确值或核验已发布的双表示。使用：诊断各层字段。边界：读取快照时缺失值与零严格区分。
func transferRate(amount *materialRate, number **quant.ExactNumber, compat *float64, reading bool) error {
	if reading {
		r, err := quant.ParseExactNumberWithFloat(*number, *compat)
		if err != nil {
			return err
		}
		if *amount != nil && !exact.Equal(*amount, r) {
			return fmt.Errorf("已发布分数与物料证明不同")
		}
		*amount = r
	} else {
		var err error
		*number, *compat, err = quant.ToExactNumberChecked(*amount)
		if err != nil {
			return err
		}
	}
	if exact.Sign(*amount) < 0 {
		return fmt.Errorf("负的物流速率")
	}
	return nil
}

// transferLogistics 职责：逐项转换完整物流报告。使用：最终发布或独立读取。边界：单位关系、有限投影、位宽及协议显示均须相符。
func transferLogistics(s *LogisticsSummary, reading bool) error {
	if s == nil {
		return fmt.Errorf("缺少物流报告")
	}
	if err := transferRate(&s.beltCapacity, &s.BeltCapacityPerMinuteExact, &s.BeltCapacityPerMinute, reading); err != nil {
		return fmt.Errorf("LogisticsSummary.BeltCapacityPerMinute: %w", err)
	}
	rated, err := transport.BeltCapacityRat(s.BeltLevel)
	if err != nil || !exact.Equal(s.beltCapacity, rated) {
		return fmt.Errorf("带等级与额定能力不一致")
	}
	for i := range s.Lanes {
		v := &s.Lanes[i]
		if err := transferRate(&v.rate, &v.RatePerMinuteExact, &v.RatePerMinute, reading); err != nil {
			return fmt.Errorf("TransportLane.RatePerMinute: %w", err)
		}
		if err := transferRate(&v.capacity, &v.CapacityPerMinuteExact, &v.CapacityPerMinute, reading); err != nil {
			return fmt.Errorf("TransportLane.CapacityPerMinute: %w", err)
		}
		if err := transferRate(&v.utilization, &v.UtilizationExact, &v.Utilization, reading); err != nil {
			return fmt.Errorf("TransportLane.Utilization: %w", err)
		}
		if !exact.IsPositive(v.capacity) || !exact.IsPositive(v.rate) || exact.Cmp(v.rate, v.capacity) > 0 || !exact.Equal(v.rate, exact.Mul(v.utilization, v.capacity)) {
			return fmt.Errorf("边 %s 的分配、容量与利用率不一致", v.EdgeID)
		}
	}
	for i := range s.ExternalPorts {
		v := &s.ExternalPorts[i]
		if err := transferRate(&v.rate, &v.RatePerMinuteExact, &v.RatePerMinute, reading); err != nil {
			return fmt.Errorf("BoundaryPort.RatePerMinute: %w", err)
		}
	}
	for i := range s.PacketBelts {
		v := &s.PacketBelts[i]
		if err := transferRate(&v.itemsRate, &v.ItemsPerMinuteExact, &v.ItemsPerMinute, reading); err != nil {
			return fmt.Errorf("PacketBeltLoad.ItemsPerMinute: %w", err)
		}
		if err := transferRate(&v.packetRate, &v.PacketsPerMinuteExact, &v.PacketsPerMinute, reading); err != nil {
			return fmt.Errorf("PacketBeltLoad.PacketsPerMinute: %w", err)
		}
		if v.ItemsPerPacket <= 0 || !exact.Equal(v.itemsRate, exact.Mul(v.packetRate, exact.Int(int64(v.ItemsPerPacket)))) || exact.Cmp(v.packetRate, s.beltCapacity) > 0 {
			return fmt.Errorf("带 %d 的件数、货包或带宽不一致", v.BuildingIndex)
		}
	}
	for i := range s.RateAnnotations {
		v := &s.RateAnnotations[i]
		if err := transferRate(&v.plannedRate, &v.PlannedRatePerMinuteExact, &v.PlannedRatePerMinute, reading); err != nil {
			return fmt.Errorf("ProductionRateAnnotation.PlannedRatePerMinute: %w", err)
		}
		if err := transferRate(&v.plannedNet, &v.PlannedNetRatePerMinuteExact, &v.PlannedNetRatePerMinute, reading); err != nil {
			return fmt.Errorf("ProductionRateAnnotation.PlannedNetRatePerMinute: %w", err)
		}
		if err := transferRate(&v.configuredRate, &v.ConfiguredRatePerMinuteExact, &v.ConfiguredRatePerMinute, reading); err != nil {
			return fmt.Errorf("ProductionRateAnnotation.ConfiguredRatePerMinute: %w", err)
		}
		label, err := exact.CeilInt32(v.configuredRate)
		if err != nil || int(label) != v.DisplayedRatePerMinute {
			return fmt.Errorf("产线 %d 带标记超出协议或与满载流量不符", v.ProductionIndex)
		}
	}
	return nil
}
