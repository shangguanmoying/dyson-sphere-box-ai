package factory

// 文件职责：本地量化/蓝图公共 API 编排；使用：生成器页面调用；边界：无数据库、账号或服务器依赖，所有失败通过响应 code 传递。

import (
	"DysonSphereBox/core"
	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build"
	"DysonSphereBox/helper/blueprint/build/workflow"
	factoryHelper "DysonSphereBox/helper/factory"
	contract "DysonSphereBox/helper/factory/contract"
	"DysonSphereBox/helper/factory/progressjournal"
	"DysonSphereBox/helper/factory/workflowjournal"
	"DysonSphereBox/helper/factory/workspacecode"
	"DysonSphereBox/helper/quant"
	systemHelper "DysonSphereBox/helper/system"
	"context"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"strings"
	"sync"
)

// Service 职责：校验输入、保存有限方案快照并编排纯引擎；使用：Wails 绑定；边界：构造无副作用，不将账号或真实游戏资源纳入计算。
type Service struct {
	// workflow 职责：保存真实工作流增量轨迹；使用：Generate 生命周期及只读跟踪接口；边界：有界内存，独立于实体预览日志，零值可用。
	workflow workflowjournal.Store
	progress progressjournal.Store
	// mu 职责：保护快照；使用：Solve/Generate；边界：计算不持锁。
	mu sync.Mutex
	// plans 职责：后端可信求解结果；使用：防篡改生成；边界：仅最近 16 个。
	plans map[string]quant.Result
	// order 职责：快照淘汰顺序；使用：限制内存；边界：不持久化。
	order []string
	// generation 职责：新请求取消旧请求并串行接替；使用：Generate；边界：旧任务释放前不并行启动新引擎。
	generation factoryHelper.GenerationTasks
	// artifacts 职责：管理大串临时文件；使用：分片读取；边界：不访问用户指定路径。
	artifacts factoryHelper.Artifacts
	// reportStitches 职责：管理原画工程报告分块流式 PNG 拼接会话；使用：Begin/Append/Finish/AbortReportStitch；边界：零值可用，异常自动清理临时文件。
	reportStitches factoryHelper.ReportStitchStore
}

// ListDatasets 职责：返回原版游戏量化数据集；使用：页面初始化；边界：不暴露外部 Mod 数据，不运行联网发现。
func (s *Service) ListDatasets() contract.DatasetResponse {
	data, err := quant.ListDatasets()
	return contract.DatasetResponse{Status: factoryHelper.Status(err), Data: data}
}

// DescribeDataset 职责：返回当前物品与配方选项；使用：目标及人工方案控件；边界：前端不执行配方计算。
func (s *Service) DescribeDataset(key string) contract.DatasetDetailResponse {
	d, err := quant.LoadVanillaDataset(key)
	if err != nil {
		return contract.DatasetDetailResponse{Status: factoryHelper.Status(err)}
	}
	return contract.DatasetDetailResponse{Status: factoryHelper.Status(nil), Data: &contract.DatasetDetail{DensityLatitudeOptions: build.DensityLatitudeOptions(), DensityProfileVersion: build.DensityProfileVersion, Info: d.Info, Items: d.Items, Recipes: d.Recipes}}
}

// Solve 职责：校验并执行量化，保存可信快照；使用：工作区量化按钮；边界：失败不缓存部分结果，不修改数据集。
func (s *Service) Solve(req quant.Request) contract.QuantResponse {
	if !quant.IsVanillaDatasetKey(req.Dataset) {
		err := &blueprint.Error{Code: "Q_E_DATASET_MOD_UNSUPPORTED", Message: "蓝图生成仅支持原版游戏数据集"}
		systemHelper.RecordFailure("factory", "quant", "solve", "量化求解失败", err, map[string]interface{}{"targets": len(req.Targets), "dataset": req.Dataset})
		return contract.QuantResponse{Status: factoryHelper.Status(err)}
	}
	data, err := quant.Solve(context.Background(), req)
	if err != nil {
		systemHelper.RecordFailure("factory", "quant", "solve", "量化求解失败", err, map[string]interface{}{"targets": len(req.Targets), "dataset": req.Dataset})
		return contract.QuantResponse{Status: factoryHelper.Status(err)}
	}
	if err := s.rememberPlan(data); err != nil {
		return contract.QuantResponse{Status: factoryHelper.Status(err)}
	}
	return contract.QuantResponse{Status: factoryHelper.Status(nil), Data: &data}
}

// rememberPlan 保存本机求解结果的独立副本。普通求解与分享导入均可接续生成，最多保留最近十六个方案。
func (s *Service) rememberPlan(data quant.Result) error {
	snapshot, err := factoryHelper.CloneQuantPlan(data)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.plans == nil {
		s.plans = map[string]quant.Result{}
	}
	if _, ok := s.plans[data.PlanID]; !ok {
		s.order = append(s.order, data.PlanID)
	}
	s.plans[data.PlanID] = snapshot
	for len(s.order) > 16 {
		delete(s.plans, s.order[0])
		s.order = s.order[1:]
	}
	s.mu.Unlock()
	return nil
}

// EncodeWorkspaceCode 复核工作区并生成紧凑分享串。使用：页面分享方案；边界：仅记录审计摘要，结果不写磁盘。
func (s *Service) EncodeWorkspaceCode(req contract.WorkspaceCodeEncodeRequest) contract.WorkspaceCodeEncodeResponse {
	code, err := workspacecode.Encode(context.Background(), req)
	if err != nil {
		systemHelper.RecordFailure("factory", "workspace", "encode", "方案分享编码失败", err, map[string]interface{}{"targets": len(req.Request.Targets)})
		return contract.WorkspaceCodeEncodeResponse{Status: factoryHelper.Status(err)}
	}
	factoryHelper.RecordWorkspaceCode("encode", len(code))
	return contract.WorkspaceCodeEncodeResponse{Status: factoryHelper.Status(nil), Data: &contract.WorkspaceCodeEncodeResult{Code: code}}
}

// DecodeWorkspaceCode 校验分享串并恢复已求解的工作区。使用：页面导入方案；边界：只有完整通过检验的计划进入可信快照缓存。
func (s *Service) DecodeWorkspaceCode(req contract.WorkspaceCodeDecodeRequest) contract.WorkspaceCodeDecodeResponse {
	data, err := workspacecode.Decode(context.Background(), req.Code)
	if err == nil {
		err = s.rememberPlan(data.Plan)
	}
	if err != nil {
		systemHelper.RecordFailure("factory", "workspace", "decode", "方案分享导入失败", err, map[string]interface{}{"length": len(req.Code)})
		return contract.WorkspaceCodeDecodeResponse{Status: factoryHelper.Status(err)}
	}
	factoryHelper.RecordWorkspaceCode("decode", len(req.Code))
	return contract.WorkspaceCodeDecodeResponse{Status: factoryHelper.Status(nil), Data: data}
}

// Decode 职责：严格解析蓝图；使用：导入/诊断；边界：缺省校验 MD5F，忽略校验必须显式选择。
func (s *Service) Decode(req contract.DecodeRequest) contract.DecodeResponse {
	strict := true
	if req.Strict != nil {
		strict = *req.Strict
	}
	data, err := blueprint.Decode(req.Blueprint, strict)
	if err != nil {
		systemHelper.RecordFailure("factory", "blueprint", "decode", "蓝图解码失败", err, map[string]interface{}{"length": len(req.Blueprint)})
		return contract.DecodeResponse{Status: factoryHelper.Status(err)}
	}
	return contract.DecodeResponse{Status: factoryHelper.Status(nil), Data: &data}
}

// Encode 职责：编码并自检；使用：无损写回；边界：始终重算校验，大串分片，不进行资源落盘。
func (s *Service) Encode(req contract.EncodeRequest) contract.EncodeResponse {
	envelope := req.Document.EnvelopeVersion
	if req.Envelope != nil {
		envelope = *req.Envelope
	}
	data, err := blueprint.Encode(req.Document, envelope)
	if err != nil {
		return contract.EncodeResponse{Status: factoryHelper.Status(err)}
	}
	if len(data.Blueprint) > 1<<20 {
		data.BlueprintRef, err = s.artifacts.Put(data.Blueprint)
		if err != nil {
			return contract.EncodeResponse{Status: factoryHelper.Status(err)}
		}
		data.BlueprintLength = len(data.Blueprint)
		data.Blueprint = ""
	}
	return contract.EncodeResponse{Status: factoryHelper.Status(nil), Data: &data}
}

// Generate 职责：复核方案后取消旧生成并串行接替、自检；使用：生成按钮；边界：只接受可信方案，被替代任务不返回成功结果。
func (s *Service) Generate(req build.Request) (response contract.GenerateResponse) {
	// 先原子占用任务身份再做输入校验或取消旧请求，避免重复 ID 把旧任务的预览与轨迹混到新任务。
	var writer *workflowjournal.Writer
	var engineLost uint64
	boundWorkflow := false
	if req.TaskID != "" {
		var reserveErr error
		writer, reserveErr = s.workflow.Reserve(req.TaskID)
		if reserveErr != nil {
			var journalErr *workflowjournal.Error
			if errors.As(reserveErr, &journalErr) && journalErr.Code == "conflict" {
				return contract.GenerateResponse{Status: contract.Status{Code: "GEN_E_TASK_CONFLICT", Message: "任务身份已使用，请使用新的任务身份"}}
			}
			if errors.As(reserveErr, &journalErr) && journalErr.Code == "invalid_argument" {
				return contract.GenerateResponse{Status: contract.Status{Code: "GEN_E_TASK_ID", Message: "任务身份格式无效"}}
			}
			// 日志容量或关闭只影响旁路可用性，不阻止已有蓝图生成流程。
		}
	}
	defer func() {
		if writer == nil {
			return
		}
		code, message := response.Code, response.Message
		if code == "" {
			code, message = "GEN_E_INTERNAL", "生成异常终止"
		}
		if !boundWorkflow {
			_ = writer.FinishBeforeStart(code, message)
			return
		}
		state := "failed"
		if code == "OK" {
			state = "succeeded"
		} else if code == "GEN_E_CANCELED" {
			state = "canceled"
		}
		_ = writer.FinishWithLost(state, code, message, engineLost)
	}()
	density, densityErr := build.NormalizeDensity(req.Density)
	if densityErr != nil {
		return contract.GenerateResponse{Status: factoryHelper.Status(densityErr)}
	}
	req.Density = density
	if !quant.IsVanillaDatasetKey(req.Plan.Dataset) {
		err := &blueprint.Error{Code: "GEN_E_DATASET_MOD_UNSUPPORTED", Message: "蓝图生成仅支持原版游戏数据集"}
		return contract.GenerateResponse{Status: factoryHelper.Status(err)}
	}
	if req.Mode < 1 || req.Mode > 4 {
		err := &blueprint.Error{Code: "GEN_E_MODE", Message: "当前只支持机器直连带、物流配送器、行星物流塔和星际物流塔模式"}
		return contract.GenerateResponse{Status: factoryHelper.Status(err)}
	}
	// 与生成器和工作区导出共用校验，避免服务入口拦截已经支持的密铺建造区域。
	if _, err := build.NormalizeSurfaceLayout(req.SurfaceLayout); err != nil {
		return contract.GenerateResponse{Status: factoryHelper.Status(err)}
	}
	req.Setting = factoryHelper.NormalizeCurrentLayoutSetting(req.Setting)
	s.mu.Lock()
	plan, ok := s.plans[req.Plan.PlanID]
	s.mu.Unlock()
	if !ok || !factoryHelper.MatchQuantSnapshot(plan, req.Plan) {
		return contract.GenerateResponse{Status: contract.Status{Code: "GEN_E_PLAN_STALE", Message: "方案已过期或内容改变，请重新量化"}}
	}
	var err error
	req.Plan, err = factoryHelper.CloneQuantPlan(plan)
	if err != nil {
		return contract.GenerateResponse{Status: factoryHelper.Status(err)}
	}
	ctx, finish := s.generation.Begin(context.Background())
	defer finish()
	if ctx.Err() != nil {
		return contract.GenerateResponse{Status: contract.Status{Code: "GEN_E_CANCELED", Message: "已中止旧任务，改为执行新的生成请求"}}
	}
	var generationContext context.Context
	if req.PreviewProtocolVersion == 4 && req.EmitPreviewDeltas && req.TaskID != "" {
		s.progress.Begin(req.TaskID)
		defer s.progress.Finish(req.TaskID)
		generationContext = factoryHelper.GenerationContext(ctx, req.TaskID, s.progress.Append)
	} else {
		generationContext = factoryHelper.GenerationContext(ctx, req.TaskID)
	}
	if writer != nil {
		generationContext = build.WithWorkflowStart(generationContext, func(graph workflow.PlanDescription) error {
			boundWorkflow = true
			_ = writer.BindPlan(graph)
			return nil
		})
		generationContext = build.WithWorkflowTracking(generationContext, writer.Append)
		generationContext = build.WithWorkflowFinish(generationContext, func(trace *workflow.RunResult, _ error) {
			if trace != nil {
				engineLost = trace.ExecutionEventsLost
			}
		})
	}
	data, err := build.Generate(generationContext, req)
	if ctx.Err() != nil {
		return contract.GenerateResponse{Status: contract.Status{Code: "GEN_E_CANCELED", Message: "已中止旧任务，改为执行新的生成请求"}}
	}
	if err != nil {
		systemHelper.RecordFailure("factory", "blueprint", "generate", "蓝图生成失败", err, map[string]interface{}{"planId": plan.PlanID, "mode": req.Mode, "machines": plan.MachineCount})
		return contract.GenerateResponse{Status: factoryHelper.Status(err)}
	}
	if len(data.Blueprint) > 1<<20 {
		data.BlueprintRef, err = s.artifacts.Put(data.Blueprint)
		if err != nil {
			return contract.GenerateResponse{Status: factoryHelper.Status(err)}
		}
		data.BlueprintLength = len(data.Blueprint)
		data.Blueprint = ""
	}
	if ctx.Err() != nil {
		return contract.GenerateResponse{Status: contract.Status{Code: "GEN_E_CANCELED", Message: "已中止旧任务，改为执行新的生成请求"}}
	}
	factoryHelper.RecordGeneration(req, data)
	return contract.GenerateResponse{Status: factoryHelper.Status(nil), Data: &data}
}

// Inspect 职责：只读反算配方理论速率；使用：导入或库内回放；边界：不伪造量化结果，不修改原资源。
func (s *Service) Inspect(req contract.InspectRequest) contract.InspectResponse {
	if !quant.IsVanillaDatasetKey(req.Dataset) {
		err := &blueprint.Error{Code: "Q_E_DATASET_MOD_UNSUPPORTED", Message: "蓝图回放仅支持原版游戏数据集"}
		return contract.InspectResponse{Status: factoryHelper.Status(err)}
	}
	data, err := factoryHelper.Inspect(req)
	if err != nil {
		return contract.InspectResponse{Status: factoryHelper.Status(err)}
	}
	return contract.InspectResponse{Status: factoryHelper.Status(nil), Data: &data}
}

// ReadBlueprintChunk 职责：分片读取本实例生成的大串；使用：预览及导出；边界：未知令牌拒绝，不接受路径。
func (s *Service) ReadBlueprintChunk(req contract.ChunkRequest) contract.ChunkResponse {
	data, err := s.artifacts.Read(req)
	if err != nil {
		return contract.ChunkResponse{Status: factoryHelper.Status(err)}
	}
	return contract.ChunkResponse{Status: factoryHelper.Status(nil), Data: &data}
}

// ExportBlueprint 职责：通过原生对话框导出校验后的文本；使用：页面导出按钮；边界：取消不写入，只能保存 .txt，不依赖浏览器下载策略。
func (s *Service) ExportBlueprint(name, text string) (string, error) {
	if _, err := blueprint.Decode(text, true); err != nil {
		return "", err
	}
	if core.GLOBAL.RuntimeContext == nil {
		return "", fmt.Errorf("桌面运行时尚未初始化")
	}
	target, err := runtime.SaveFileDialog(core.GLOBAL.RuntimeContext, runtime.SaveDialogOptions{Title: "导出蓝图文本", DefaultFilename: factoryHelper.ExportName(name), Filters: []runtime.FileFilter{{DisplayName: "蓝图文本 (*.txt)", Pattern: "*.txt"}}})
	if err != nil || target == "" {
		return "", err
	}
	if err = factoryHelper.ExportText(target, text); err != nil {
		systemHelper.RecordFailure("factory", "blueprint", "export", "导出蓝图失败", err, map[string]interface{}{"length": len(text)})
		return "", err
	}
	factoryHelper.RecordExport(len(text))
	return target, nil
}

// ExportWorkspace 职责：把经重新求解复核的方案保存为 JSON；使用：页面导出方案；边界：原生对话框取消不写文件，不新增持久化模型。
func (s *Service) ExportWorkspace(req contract.WorkspaceRequest) (string, error) {
	text, err := factoryHelper.MarshalWorkspace(req)
	if err != nil {
		return "", err
	}
	if core.GLOBAL.RuntimeContext == nil {
		return "", fmt.Errorf("桌面运行时尚未初始化")
	}
	name := strings.TrimSuffix(factoryHelper.ExportName(req.Name), ".txt") + ".json"
	target, err := runtime.SaveFileDialog(core.GLOBAL.RuntimeContext, runtime.SaveDialogOptions{Title: "导出计算方案", DefaultFilename: name, Filters: []runtime.FileFilter{{DisplayName: "计算方案 (*.json)", Pattern: "*.json"}}})
	if err != nil || target == "" {
		return "", err
	}
	if err = factoryHelper.ExportJSON(target, text); err != nil {
		systemHelper.RecordFailure("factory", "workspace", "export", "导出计算方案失败", err, map[string]interface{}{"targets": len(req.Request.Targets)})
		return "", err
	}
	factoryHelper.RecordWorkspaceExport(len(req.Request.Targets))
	return target, nil
}

// ExportReportPNG 职责：校验并保存前端 blueprint-charts 渲染的工程报告 PNG 图片；使用：量化与蓝图页面的「导出报告」弹窗点击导出时调用；边界：依赖已初始化桌面运行时，仅允许通过原生对话框保存 .png 文件，用户取消返回空路径且不报错。
// 逻辑流：1. 解码并校验 PNG 魔数头与体积上限 => 2. 弹出原生保存对话框选择 .png 路径 => 3. 原子写入磁盘 => 4. 失败记录错误日志，成功记录导出审计并返回保存路径。
func (s *Service) ExportReportPNG(name, pngBase64 string) (string, error) {
	raw, err := factoryHelper.DecodePNGPayload(pngBase64)
	if err != nil {
		return "", err
	}
	if core.GLOBAL.RuntimeContext == nil {
		return "", fmt.Errorf("桌面运行时尚未初始化")
	}
	target, err := runtime.SaveFileDialog(core.GLOBAL.RuntimeContext, runtime.SaveDialogOptions{
		Title:           "导出蓝图工程报告",
		DefaultFilename: factoryHelper.ExportReportName(name),
		Filters:         []runtime.FileFilter{{DisplayName: "蓝图工程报告 (*.png)", Pattern: "*.png"}},
	})
	if err != nil || target == "" {
		return "", err
	}
	if err = factoryHelper.ExportPNG(target, raw); err != nil {
		systemHelper.RecordFailure("factory", "report", "export", "导出蓝图工程报告失败", err, map[string]interface{}{"bytes": len(raw)})
		return "", err
	}
	factoryHelper.RecordReportExport(len(raw))
	return target, nil
}

// BeginReportStitch 职责：打开原生保存框并创建工程报告分块流式 PNG 拼接会话；使用：原画材质模式点击「导出 PNG」时调用；边界：用户取消时返回空 SessionID 且不报错。
func (s *Service) BeginReportStitch(name string, width, height int) (contract.ReportStitchSession, error) {
	if core.GLOBAL.RuntimeContext == nil {
		return contract.ReportStitchSession{}, fmt.Errorf("桌面运行时尚未初始化")
	}
	target, err := runtime.SaveFileDialog(core.GLOBAL.RuntimeContext, runtime.SaveDialogOptions{
		Title:           "导出原画材质蓝图工程报告",
		DefaultFilename: factoryHelper.ExportReportName(name),
		Filters:         []runtime.FileFilter{{DisplayName: "蓝图工程报告 (*.png)", Pattern: "*.png"}},
	})
	if err != nil || target == "" {
		return contract.ReportStitchSession{}, err
	}
	sid, tileW, bandH, err := s.reportStitches.Begin(target, width, height)
	if err != nil {
		systemHelper.RecordFailure("factory", "report", "stitch_begin", "初始化原画报告拼接失败", err, map[string]interface{}{"width": width, "height": height})
		return contract.ReportStitchSession{}, err
	}
	return contract.ReportStitchSession{SessionID: sid, TileWidth: tileW, BandHeight: bandH}, nil
}

// AppendReportTile 职责：向指定拼接会话写入单个分块 PNG；使用：前端逐行带自左向右流式提交分块；边界：须严格按行带顺序写入，单块失败可立即中止清理。
func (s *Service) AppendReportTile(sessionID string, tileX, tileY int, pngBase64 string) error {
	return s.reportStitches.AppendTile(sessionID, tileX, tileY, pngBase64)
}

// FinishReportStitch 职责：提交末行带并原子落盘生成完整无损 PNG；使用：全部原画分块提交完成后调用；边界：成功后记录导出审计日志并返回最终路径。
func (s *Service) FinishReportStitch(sessionID string) (string, error) {
	target, written, err := s.reportStitches.Finish(sessionID)
	if err != nil {
		systemHelper.RecordFailure("factory", "report", "stitch_finish", "完成原画报告拼接失败", err, map[string]interface{}{"sessionId": sessionID})
		return "", err
	}
	factoryHelper.RecordReportExport(int(written))
	return target, nil
}

// AbortReportStitch 职责：中止并清理未完成的原画报告拼接临时文件；使用：前端取消导出、关闭弹窗或分块异常时调用；边界：幂等安全。
func (s *Service) AbortReportStitch(sessionID string) {
	s.reportStitches.Abort(sessionID)
}
