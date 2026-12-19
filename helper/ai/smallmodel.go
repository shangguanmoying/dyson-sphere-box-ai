package ai

// 文件职责：纯本地小模型推理（Qwen3-0.6B-dyson GGUF + llama.cpp CPU 运行时，全部内嵌在 exe 中）。
// 使用：service/ai 的规划主路径；不发起任何网络请求，不需要 API 密钥。
// 边界：首次调用会把内嵌运行时与模型释放到本机缓存目录；推理失败由 service 回退到 LocalPlan 规则解析。

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed localassets
var localAssetsFS embed.FS

// 本地小模型标识与运行参数。
const (
	// SmallModelName 职责：界面展示的小模型名称。
	SmallModelName = "Qwen3-0.6B-dyson"
	// smallModelDisplayName 职责：步骤详情里展示的模型与量化规格。
	smallModelDisplayName = "Qwen3-0.6B-dyson 轻量版（词表裁剪 + GGUF Q5_K_M，约 305MB，CPU 本地推理、不联网）"
	// localAssetsVersion 职责：内嵌资源版本标记；升级内嵌模型/运行时后修改，触发重新释放。
	localAssetsVersion = "qwen3-0.6b-dyson-pruned-v11-q5km-llama-b2"
)

// smallModelSystemPrompt 职责：与训练脚本 train.py 的 SYSTEM_PROMPT 保持逐字一致，保证训练/推理分布一致。
const smallModelSystemPrompt = "你是戴森球计划蓝图规划助手。把用户的中文需求解析成 JSON，只输出 JSON，不要解释。" +
	"物品名必须是游戏内正式中文名。字段：targets（目标产物数组，itemName、ratePerMinute 每分钟产量）；" +
	"supplies（可选，外部供给数组，itemName、ratePerMinute，若用户要求全部用完 mode 为 exact）；" +
	"settings（可选，proliferator 为 none/speed/extra，proliferatorPoints 为 1/2/4，" +
	"beltLv 与 inserterLv 为 1/2/3，stackLabs 为 1~15，density 为 standard/dense）；" +
	"rationale（简短中文说明）。"

// Completion 职责：一次本地模型调用的结果快照；使用：规划服务展示耗时与 token 估算。
type Completion struct {
	Content  string
	Model    string
	Usage    TokenUsage
	HasUsage bool
	Elapsed  time.Duration
}

var (
	extractMu         sync.Mutex
	extractedDir      string
	extractedStamp    string
	requiredAssetList = []string{"llama-cli.exe", "model.gguf"}
)

// SmallModelReady 职责：判断当前版本是否内置了本地推理运行时与模型。
func SmallModelReady() bool {
	if dir := overrideAssetDir(); dir != "" {
		return true
	}
	_, err := fs.Stat(localAssetsFS, "localassets/llama-cli.exe")
	return err == nil
}

// overrideAssetDir 职责：开发/调试时允许通过环境变量指向外部运行时目录；未设置返回空。
func overrideAssetDir() string {
	dir := strings.TrimSpace(os.Getenv("DSBOX_LOCAL_AI_DIR"))
	if dir == "" {
		return ""
	}
	for _, name := range requiredAssetList {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return ""
		}
	}
	return dir
}

// ensureLocalAssets 职责：把内嵌的 llama-cli 运行时与量化模型释放到本机缓存目录；使用：首次/版本变更后的第一次推理。
// 边界：只落盘到用户缓存目录，不写入安装目录；按版本标记与文件大小校验，避免重复释放。
func ensureLocalAssets() (string, error) {
	if dir := overrideAssetDir(); dir != "" {
		return dir, nil
	}
	extractMu.Lock()
	defer extractMu.Unlock()

	base, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(base) == "" {
		base = os.TempDir()
	}
	target := filepath.Join(base, "DysonSphereBox", "local_ai")
	marker := filepath.Join(target, ".ready")
	if stamp, readErr := os.ReadFile(marker); readErr == nil && strings.TrimSpace(string(stamp)) == localAssetsVersion {
		if assetsSizesMatch(target) {
			return target, nil
		}
	}

	if extractedDir == target && extractedStamp == localAssetsVersion {
		return target, nil
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return "", fmt.Errorf("创建本地模型缓存目录失败: %w", err)
	}

	entries, err := fs.ReadDir(localAssetsFS, "localassets")
	if err != nil {
		return "", fmt.Errorf("读取内嵌本地推理资源失败: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		data, readErr := fs.ReadFile(localAssetsFS, "localassets/"+name)
		if readErr != nil {
			return "", fmt.Errorf("读取内嵌资源 %s 失败: %w", name, readErr)
		}
		dst := filepath.Join(target, name)
		if info, statErr := os.Stat(dst); statErr == nil && info.Size() == int64(len(data)) {
			continue
		}
		tmp := dst + ".tmp"
		_ = os.Remove(tmp)
		if writeErr := os.WriteFile(tmp, data, 0o644); writeErr != nil {
			return "", fmt.Errorf("释放本地推理资源 %s 失败: %w", name, writeErr)
		}
		_ = os.Remove(dst)
		if renameErr := os.Rename(tmp, dst); renameErr != nil {
			return "", fmt.Errorf("替换本地推理资源 %s 失败: %w", name, renameErr)
		}
	}
	if err := os.WriteFile(marker, []byte(localAssetsVersion), 0o644); err != nil {
		return "", fmt.Errorf("写入本地推理资源标记失败: %w", err)
	}
	extractedDir = target
	extractedStamp = localAssetsVersion
	return target, nil
}

// assetsSizesMatch 职责：校验缓存目录中的关键文件大小与内嵌资源一致；使用：跳过重复释放。
func assetsSizesMatch(dir string) bool {
	for _, name := range requiredAssetList {
		info, err := fs.Stat(localAssetsFS, "localassets/"+name)
		if err != nil {
			return false
		}
		disk, statErr := os.Stat(filepath.Join(dir, name))
		if statErr != nil || disk.Size() != info.Size() {
			return false
		}
	}
	return true
}

// smallModelUserText 职责：把规划请求拼成模型训练时见过的自然语言描述；使用：本地推理输入。
// 边界：模型按纯中文需求训练，不添加“需求：”等前缀；偏好附在句末。
func smallModelUserText(req PlanRequest) string {
	parts := []string{}
	if desc := strings.TrimSpace(req.Description); desc != "" {
		parts = append(parts, desc)
	}
	for _, target := range req.Targets {
		name := strings.TrimSpace(target.ItemName)
		if name == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %s/分钟", name, strconv.FormatFloat(target.RatePerMinute, 'f', -1, 64)))
	}
	for _, supply := range req.ExternalSupplies {
		name := strings.TrimSpace(supply.ItemName)
		if name == "" {
			continue
		}
		parts = append(parts, name+"外供")
	}
	if note := strings.TrimSpace(req.Note); note != "" {
		parts = append(parts, note)
	}
	return strings.Join(parts, "，")
}

// CompleteLocal 职责：调用内嵌 llama.cpp 运行时完成一次本地小模型推理；使用：规划服务主路径。
// 边界：不联网、不读取任何 API 密钥；模型输出 JSON 文本、token 估算与耗时。
func CompleteLocal(ctx context.Context, req PlanRequest) (Completion, error) {
	userText := smallModelUserText(req)
	if userText == "" {
		return Completion{}, errors.New("请描述想要生产的产物和产量，或在目标栏指定产物")
	}
	assetDir, err := ensureLocalAssets()
	if err != nil {
		return Completion{}, err
	}

	workDir, err := os.MkdirTemp("", "dsbox-local-ai-*")
	if err != nil {
		return Completion{}, fmt.Errorf("创建推理临时目录失败: %w", err)
	}
	defer os.RemoveAll(workDir)
	// 系统提示与用户输入通过 UTF-8 文件传入，避免命令行引号/编码问题。
	sysFile := filepath.Join(workDir, "system.txt")
	userFile := filepath.Join(workDir, "user.txt")
	if err := os.WriteFile(sysFile, []byte(smallModelSystemPrompt), 0o600); err != nil {
		return Completion{}, fmt.Errorf("写入系统提示失败: %w", err)
	}
	if err := os.WriteFile(userFile, []byte(userText), 0o600); err != nil {
		return Completion{}, fmt.Errorf("写入需求描述失败: %w", err)
	}

	llamaCLI := filepath.Join(assetDir, "llama-cli.exe")
	modelPath := filepath.Join(assetDir, "model.gguf")
	threads := runtime.NumCPU()
	if threads > 12 {
		threads = 12
	}
	if threads < 1 {
		threads = 1
	}
	args := []string{
		"-m", modelPath,
		"-sysf", sysFile,
		"-f", userFile,
		"-c", "2048",
		"-n", "160",
		"-t", strconv.Itoa(threads),
		"--temp", "0",
		"--seed", "42",
		"--reasoning", "off",
		"--no-display-prompt",
		"--single-turn",
		"--no-warmup",
	}
	cmd := exec.CommandContext(ctx, llamaCLI, args...)
	cmd.Dir = assetDir
	hideCommandWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	started := time.Now()
	runErr := cmd.Run()
	elapsed := time.Since(started)
	if ctx.Err() != nil {
		return Completion{}, errors.New("本地小模型推理超时，请重试或简化描述")
	}
	if runErr != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		if len(detail) > 240 {
			detail = detail[:240]
		}
		if detail != "" {
			return Completion{}, fmt.Errorf("本地小模型运行失败: %v（%s）", runErr, detail)
		}
		return Completion{}, fmt.Errorf("本地小模型运行失败: %w", runErr)
	}

	content := extractJSONObject(stdout.String())
	if content == "" {
		return Completion{}, errors.New("本地小模型没有返回有效的 JSON 方案")
	}
	promptTokens := estimateTokens(smallModelSystemPrompt + userText)
	completionTokens := estimateTokens(content)
	if promptTokens < 1 {
		promptTokens = 1
	}
	if completionTokens < 1 {
		completionTokens = 1
	}
	return Completion{
		Content: content,
		Model:   SmallModelName,
		Usage: TokenUsage{
			PromptTokens:     promptTokens,
			CompletionTokens: completionTokens,
			TotalTokens:      promptTokens + completionTokens,
		},
		HasUsage: true,
		Elapsed:  elapsed,
	}, nil
}

// extractJSONObject 职责：从 llama-cli 的标准输出里提取模型生成的 JSON 对象；使用：绕过启动横幅与统计行。
// 边界：优先返回含 targets 字段的完整 JSON 对象；找不到时返回空串。
func extractJSONObject(output string) string {
	type candidate struct {
		start int
		end   int
	}
	candidates := []candidate{}
	for i := 0; i < len(output); i++ {
		if output[i] != '{' {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(output[i:]))
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			continue
		}
		end := i + int(dec.InputOffset())
		if end > len(output) {
			end = len(output)
		}
		candidates = append(candidates, candidate{start: i, end: end})
	}
	// 先挑含 targets 的合法对象，避免误取启动横幅或用户输入里的花括号。
	for _, c := range candidates {
		text := strings.TrimSpace(output[c.start:c.end])
		var obj map[string]json.RawMessage
		if err := json.Unmarshal([]byte(text), &obj); err != nil {
			continue
		}
		if _, ok := obj["targets"]; ok {
			return text
		}
	}
	if len(candidates) > 0 {
		last := candidates[len(candidates)-1]
		return strings.TrimSpace(output[last.start:last.end])
	}
	// 兜底：截取首个 { 到末个 }。
	start, end := strings.Index(output, "{"), strings.LastIndex(output, "}")
	if start >= 0 && end > start {
		return strings.TrimSpace(output[start : end+1])
	}
	return ""
}

// estimateTokens 职责：按中英文比例估算 token 数（本地模式无服务端 usage）；使用：界面展示消耗。
// 边界：仅估算值，前端会标注“约”；汉字按约 1 token，ASCII/标点按约 1/3 token。
func estimateTokens(text string) int {
	total := 0.0
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r):
			total += 1.0
		case r == '\n' || r == '\r':
			total += 0.5
		default:
			total += 0.34
		}
	}
	if total < 1 && utf8.RuneCountInString(text) > 0 {
		return 1
	}
	return int(total + 0.5)
}
