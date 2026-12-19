package ai

// 文件职责：AI 蓝图规划器的 Wails 绑定服务；使用：根服务组注册给桌面端。
// 边界：纯本地推理，不发起任何网络请求、不需要 API 密钥；AI 只产出受数据集约束的量化建议，
// 物料平衡、台数与蓝图生成仍由现有 factory 求解器/生成器完成。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"DysonSphereBox/constant/logging"
	"DysonSphereBox/helper/ai"
	"DysonSphereBox/helper/quant"
	systemHelper "DysonSphereBox/helper/system"
)

// AIService 职责：桥接本地 AI 规划能力；使用：前端“AI 规划”入口调用。
type AIService struct{}

// Plan 职责：用内嵌本地小模型生成量化建议并映射为 quant.Request；使用：蓝图页“AI 规划”按钮。
// 引擎选择：主路径为内嵌 Qwen3-0.6B-dyson 本地推理（纯 CPU、不联网）；模型不可用或解析失败时自动回退内置规则解析 LocalPlan。
// 边界：不直接触达蓝图生成；返回的 Request 交由前端走现有 Solve 流程复核；映射后本地预检上下游副产物并优化交付。
func (s *AIService) Plan(req ai.PlanRequest) (*ai.PlanResult, error) {
	if strings.TrimSpace(req.Description) == "" && len(req.Targets) == 0 {
		return nil, errors.New("请描述想要生产的产物和产量，或在目标栏指定产物")
	}

	result, modelErr := s.planWithLocalModel(req)
	if modelErr != nil {
		systemHelper.RecordFailure("ai", "planner", "local_model", "本地小模型推理失败", modelErr, map[string]interface{}{})
		local, _ := ai.LocalPlan(req)
		if local == nil {
			// 小模型与规则解析都失败：优先返回小模型的友好提示（如“不是产线规划需求”）。
			return nil, modelErr
		}
		// 小模型不可用时自动降级：保留本地规则解析结果，并在步骤与警告中说明。
		local.Warnings = append([]string{"本地小模型推理失败，已回退内置规则解析：" + modelErr.Error()}, local.Warnings...)
		local.Steps = append([]ai.PlanStep{{Key: "fallback", Title: "回退内置规则解析", Detail: "本地小模型暂不可用，改用内置规则解析（不联网、不消耗 token）"}}, local.Steps...)
		result = local
	}

	// 上下游产出优化：本地预检求解，把持续过剩的副产物自动设为交付目标，避免下游副产物堆积阻塞产线。
	optStarted := time.Now()
	delivered := ai.OptimizePlanOutputs(result)
	result.ElapsedMs += time.Since(optStarted).Milliseconds()

	logData := map[string]interface{}{
		"engine":    result.Engine,
		"model":     result.Model,
		"targets":   result.MatchedTargets,
		"warnings":  len(result.Warnings),
		"elapsedMs": result.ElapsedMs,
	}
	if len(delivered) > 0 {
		logData["delivered"] = delivered
	}
	if result.Usage != nil {
		logData["promptTokens"] = result.Usage.PromptTokens
		logData["completionTokens"] = result.Usage.CompletionTokens
	}
	systemHelper.RecordLogSilently(systemHelper.LogEntry{
		Action:    "AI 规划方案已生成",
		Level:     logging.Info,
		Source:    "backend.ai",
		Reason:    "本地小模型推理结果已映射为量化请求并通过数据集命中校验",
		Namespace: "ai.planner.plan",
		Handler:   logging.User,
		Data:      logData,
	})
	return result, nil
}

// planWithLocalModel 职责：调用内嵌本地小模型完成解析并映射；使用：Plan 的主路径。
func (s *AIService) planWithLocalModel(req ai.PlanRequest) (*ai.PlanResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	started := time.Now()
	comp, err := ai.CompleteLocal(ctx, req)
	if err != nil {
		return nil, err
	}
	modelElapsed := comp.Elapsed
	if modelElapsed <= 0 {
		modelElapsed = time.Since(started)
	}

	mapStarted := time.Now()
	result, err := ai.ParseAndMap(comp.Content, req)
	if err != nil {
		systemHelper.RecordFailure("ai", "planner", "map", "本地小模型方案映射失败", err, map[string]interface{}{})
		return nil, err
	}
	mapElapsed := time.Since(mapStarted)
	totalElapsed := time.Since(started)

	// 用量、耗时与步骤记录：让前端能展示“在干什么、花了多久、大概多少 token（本地为估算值）”。
	result.Engine = "small_model"
	result.Model = comp.Model
	result.ElapsedMs = totalElapsed.Milliseconds()
	result.ModelElapsedMs = modelElapsed.Milliseconds()
	result.MapElapsedMs = mapElapsed.Milliseconds()
	if comp.HasUsage {
		usage := comp.Usage
		result.Usage = &usage
	}
	result.Steps = buildPlanSteps(req, result, comp, modelElapsed, mapElapsed)
	return result, nil
}

// buildPlanSteps 职责：把本地推理阶段拆成用户能看懂的步骤记录；使用：AI 面板“步骤对话”时间线。
func buildPlanSteps(req ai.PlanRequest, result *ai.PlanResult, comp ai.Completion, modelElapsed, mapElapsed time.Duration) []ai.PlanStep {
	desc := strings.TrimSpace(req.Description)
	if desc == "" {
		desc = "（未填描述，使用显式目标）"
	}
	steps := []ai.PlanStep{{Key: "request", Title: "解析需求", Detail: truncateRunes(desc, 80)}}

	modelDetail := ai.SmallModelName + " · 纯 CPU 本地推理，不联网"
	if comp.HasUsage {
		modelDetail = fmt.Sprintf("%s · 约输入 %d / 输出 %d tokens（本地估算）", modelDetail, comp.Usage.PromptTokens, comp.Usage.CompletionTokens)
	}
	steps = append(steps, ai.PlanStep{Key: "model", Title: "本地小模型推理", Detail: modelDetail, ElapsedMs: modelElapsed.Milliseconds()})

	matchDetail := "目标：" + strings.Join(result.MatchedTargets, "、")
	supplyNames := make([]string, 0, len(result.Suggestion.Supplies))
	for _, supply := range result.Suggestion.Supplies {
		supplyNames = append(supplyNames, supply.Name)
	}
	if len(supplyNames) > 0 {
		matchDetail += "；外供：" + strings.Join(supplyNames, "、")
	} else {
		matchDetail += "；外供：无（由求解器按配方表自动推导上游）"
	}
	if len(result.Warnings) > 0 {
		matchDetail += fmt.Sprintf("；%d 条警告", len(result.Warnings))
	}
	steps = append(steps, ai.PlanStep{Key: "match", Title: "物品名匹配与校验", Detail: matchDetail, ElapsedMs: mapElapsed.Milliseconds()})

	chainDetail := "配方链、中间产物与台数交由本机求解器自动推导"
	if result.Suggestion.Settings != nil {
		chainDetail += "；偏好：" + describePlanSettings(result.Suggestion.Settings)
	}
	steps = append(steps, ai.PlanStep{Key: "plan", Title: "生成求解请求", Detail: chainDetail})
	return steps
}

// describePlanSettings 职责：把规范化偏好转为中文摘要；使用：步骤展示。
func describePlanSettings(s *ai.PlanSettings) string {
	parts := []string{}
	switch s.Proliferator {
	case "none":
		parts = append(parts, "不喷涂")
	case "speed":
		points := s.ProliferatorPoints
		if points == 0 {
			points = 4
		}
		parts = append(parts, fmt.Sprintf("加速 %d 点", points))
	case "extra":
		points := s.ProliferatorPoints
		if points == 0 {
			points = 4
		}
		parts = append(parts, fmt.Sprintf("额外产出 %d 点", points))
	}
	if s.BeltLv > 0 {
		parts = append(parts, fmt.Sprintf("传送带 %d 级", s.BeltLv))
	}
	if s.InserterLv > 0 {
		parts = append(parts, fmt.Sprintf("分拣器 %d 级", s.InserterLv))
	}
	if s.StackLabs > 0 {
		parts = append(parts, fmt.Sprintf("研究站堆叠 %d 层", s.StackLabs))
	}
	if s.Density == "dense" {
		parts = append(parts, "密铺布局")
	} else if s.Density == "standard" {
		parts = append(parts, "标准布局")
	}
	if len(parts) == 0 {
		return "无"
	}
	return strings.Join(parts, "、")
}

// truncateRunes 职责：按字符截断长文本；使用：步骤详情避免溢出。
func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}

// PlanAndSolve 职责：AI 出方案后直接复用现有量化求解器复核；使用：希望一步得到产线结果的入口。
// 边界：只做量化求解，不生成蓝图；求解失败返回原错误码，由前端提示。
func (s *AIService) PlanAndSolve(req ai.PlanRequest) (quant.Result, error) {
	plan, err := s.Plan(req)
	if err != nil {
		return quant.Result{}, err
	}
	quantReq, ok := plan.Request.(quant.Request)
	if !ok {
		return quant.Result{}, errors.New("AI 方案类型异常")
	}
	// 复用 factory 服务同款求解入口；这里直接调用 quant 引擎，避免循环依赖 service 层。
	data, err := quant.Solve(context.Background(), quantReq)
	if err != nil {
		systemHelper.RecordFailure("ai", "planner", "solve", "AI 方案量化求解失败", err, map[string]interface{}{})
		return quant.Result{}, err
	}
	return data, nil
}
