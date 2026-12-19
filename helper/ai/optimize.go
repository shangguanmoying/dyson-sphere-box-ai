package ai

// 文件职责：AI 方案映射后的本地预检与上下游产出优化；使用：service/ai.Plan 在拿到 PlanResult 后调用。
// 边界：只读求解不改配方/不改求解器；仅把“本地正净产物”且持续过剩的副产物自动设为交付目标，避免下游副产物堆积阻塞产线。

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"DysonSphereBox/helper/quant"
)

// OptimizePlanOutputs 职责：本地预求解方案，发现持续过剩副产物即自动追加交付目标并复核；使用：service/ai.Plan。
// 返回值：被自动设为交付的物品名列表（用于展示/日志）；边界：预检失败不阻断主流程，只追加 warning。
func OptimizePlanOutputs(result *PlanResult) []string {
	if result == nil {
		return nil
	}
	quantReq, ok := result.Request.(quant.Request)
	if !ok {
		return nil
	}
	dataset, err := quant.LoadVanillaDataset("Vanilla")
	if err != nil {
		return nil
	}

	started := time.Now()
	solved, err := quant.Solve(context.Background(), quantReq)
	if err != nil {
		result.Warnings = append(result.Warnings, "本地预检未通过："+err.Error())
		return nil
	}
	if len(solved.Leftovers) == 0 {
		result.Steps = append(result.Steps, PlanStep{
			Key:       "precheck",
			Title:     "上下游产出预检",
			Detail:    fmt.Sprintf("无持续过剩副产物：%d 条产线 / %d 台设备", len(solved.Productions), solved.MachineCount),
			ElapsedMs: time.Since(started).Milliseconds(),
		})
		return nil
	}

	// 只处理本地制造产生的副产物余量：外供/原矿类物品的导入余量不纳入自动交付。
	supplied := map[int]bool{}
	for _, fs := range quantReq.FixedSupplies {
		supplied[fs.ItemID] = true
	}
	type leftoverEntry struct {
		id   int
		name string
		rate float64
	}
	entries := []leftoverEntry{}
	for _, leftover := range solved.Leftovers {
		if leftover.RatePerMinute <= 0 {
			continue
		}
		item, exists := dataset.ByID[leftover.ItemID]
		if !exists {
			continue
		}
		if supplied[leftover.ItemID] || dataset.ExternalOnly[item.Name] {
			continue
		}
		entries = append(entries, leftoverEntry{id: leftover.ItemID, name: leftover.Name, rate: leftover.RatePerMinute})
	}
	if len(entries) == 0 {
		names := make([]string, 0, len(solved.Leftovers))
		for _, leftover := range solved.Leftovers {
			names = append(names, fmt.Sprintf("%s %.0f/min", leftover.Name, leftover.RatePerMinute))
		}
		result.Warnings = append(result.Warnings, "存在外供余量（不自动设为交付）："+strings.Join(names, "、"))
		return nil
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].id < entries[j].id })

	deliverIDs := make([]int, 0, len(entries))
	parts := make([]string, 0, len(entries))
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		deliverIDs = append(deliverIDs, entry.id)
		names = append(names, entry.name)
		parts = append(parts, fmt.Sprintf("%s %.0f/min", entry.name, entry.rate))
	}

	candidate := quantReq
	candidate.DeliverItemIDs = append(append([]int{}, quantReq.DeliverItemIDs...), deliverIDs...)
	recheck, err := quant.Solve(context.Background(), candidate)
	if err != nil {
		result.Warnings = append(result.Warnings, "检测到持续过剩副产物（"+strings.Join(parts, "、")+"），无法自动设为交付："+err.Error())
		return nil
	}
	result.Request = candidate
	result.Suggestion.DeliverItemIDs = deliverIDs

	remaining := []string{}
	for _, leftover := range recheck.Leftovers {
		if leftover.RatePerMinute > 0 {
			remaining = append(remaining, fmt.Sprintf("%s %.0f/min", leftover.Name, leftover.RatePerMinute))
		}
	}
	detail := fmt.Sprintf("检测到持续过剩副产物 %s，已自动设为交付目标，避免下游堆积阻塞产线", strings.Join(parts, "、"))
	if len(remaining) > 0 {
		detail += "（仍有外供余量：" + strings.Join(remaining, "、") + "）"
	}
	result.Steps = append(result.Steps, PlanStep{
		Key:       "precheck",
		Title:     "上下游产出优化",
		Detail:    detail,
		ElapsedMs: time.Since(started).Milliseconds(),
	})
	return names
}