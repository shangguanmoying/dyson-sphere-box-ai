package workspacecode

// 文件职责：协调第一版分享载荷的构造和恢复。使用：方案编解码服务；边界：每次均重新求解，序列化对象仅包含输入。

import (
	"context"
	"encoding/json"
	"slices"

	"DysonSphereBox/helper/blueprint"
	"DysonSphereBox/helper/blueprint/build"
	contract "DysonSphereBox/helper/factory/contract"
	"DysonSphereBox/helper/quant"
)

// payload 是第一版协议白名单；短字段名称使无压缩的小方案也适合复制。
type payload struct {
	Version    int                     `json:"v"`
	Name       string                  `json:"n,omitempty"`
	Dataset    string                  `json:"d,omitempty"`
	Targets    []itemDriver            `json:"t,omitempty"`
	Supplies   []itemDriver            `json:"f,omitempty"`
	Pins       []recipePin             `json:"p,omitempty"`
	Extensions []quant.RecipeExtension `json:"x,omitempty"`
	Choices    map[int]int             `json:"c,omitempty"`
	Groups     []recipeGroup           `json:"g,omitempty"`
	Minerals   []int                   `json:"m,omitempty"`
	Options    fields                  `json:"q,omitempty"`
	Weight     fields                  `json:"w,omitempty"`
	Mode       int                     `json:"l,omitempty"`
	Density    string                  `json:"y,omitempty"`
	Setting    fields                  `json:"s,omitempty"`
	Surface    fields                  `json:"a,omitempty"`

	// DeliverItems 职责：记录显式选择交付的本地物品 ID；使用：回放时由量化校验；边界：省略表示旧版默认行为。
	DeliverItems []int `json:"o,omitempty"`
}

// validMode 限定页面支持的四种布局模式。零只在协议内部表示被省略的默认模式。
func validMode(mode int) error {
	if mode < 1 || mode > 4 {
		return &blueprint.Error{Code: "GEN_E_MODE", Message: "方案策略必须为 1 到 4"}
	}
	return nil
}

// Encode 根据调用方输入重新求解，按数据集校验非活跃配方覆盖，再写入最小输入增量。
func Encode(ctx context.Context, req contract.WorkspaceCodeEncodeRequest) (string, error) {
	if err := validMode(req.Mode); err != nil {
		return "", err
	}
	d, err := quant.LoadVanillaDataset(req.Request.Dataset)
	if err != nil {
		return "", err
	}
	density, err := build.NormalizeDensity(req.Density)
	if err != nil {
		return "", err
	}
	setting, err := layoutSetting(req.Setting)
	if err != nil {
		return "", err
	}
	surface, err := normalizeSurface(req.SurfaceLayout)
	if err != nil {
		return "", err
	}
	plan, err := quant.Solve(ctx, req.Request)
	if err != nil {
		return "", err
	}
	p := payload{Version: 1, Name: req.Name, DeliverItems: plan.DeliverItemIDs}
	if req.Mode != 1 {
		p.Mode = req.Mode
	}
	if density != "standard" {
		p.Density = density
	}
	if err = p.packDrivers(req.Request); err != nil {
		return "", err
	}
	if err = p.packScheme(req.Request, d); err != nil {
		return "", err
	}
	options, err := quant.NormalizeSettings(req.Request.Settings)
	if err != nil {
		return "", err
	}
	options.MineralizeList = nil
	qbase, err := quant.NormalizeSettings(quant.Settings{StackResearchLab: 3})
	if err != nil {
		return "", err
	}
	p.Options, err = difference(options, qbase)
	if err != nil {
		return "", err
	}
	weight := req.Request.Scheme.CostWeight
	if weight.Space != nil && *weight.Space == 1 {
		weight.Space = nil
	}
	p.Weight, err = difference(weight, quant.CostWeight{})
	if err != nil {
		return "", err
	}
	base, err := layoutSetting(build.Setting{})
	if err != nil {
		return "", err
	}
	p.Setting, err = difference(setting, base)
	if err != nil {
		return "", err
	}
	delete(p.Setting, "beltSpeed") // 额定带宽由带等级唯一确定。
	p.Surface, err = difference(surface, defaultSurface())
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", formatError("方案配置无法编码")
	}
	return wrap(raw)
}

// Decode 先验证外壳和版本，再恢复输入并返回本机求解器的结果；任何错误都不交付部分工作区。
func Decode(ctx context.Context, code string) (*contract.WorkspaceCodeDecodeResult, error) {
	raw, err := unwrap(code)
	if err != nil {
		return nil, err
	}
	var p payload
	if err = readJSON(raw, &p); err != nil {
		return nil, err
	}
	if p.Version != 1 {
		return nil, versionError()
	}
	d, err := quant.LoadVanillaDataset(p.Dataset)
	if err != nil {
		return nil, err
	}
	out := &contract.WorkspaceCodeDecodeResult{Name: p.Name, Mode: p.Mode}
	if out.Mode == 0 {
		out.Mode = 1
	}
	if err = validMode(out.Mode); err != nil {
		return nil, err
	}
	out.Density, err = build.NormalizeDensity(p.Density)
	if err != nil {
		return nil, err
	}
	base, err := layoutSetting(build.Setting{})
	if err != nil {
		return nil, err
	}
	if err = p.Setting.apply(&base); err != nil {
		return nil, err
	}
	out.Setting, err = layoutSetting(base)
	if err != nil {
		return nil, err
	}
	surface := defaultSurface()
	if err = p.Surface.apply(&surface); err != nil {
		return nil, err
	}
	out.SurfaceLayout, err = normalizeSurface(&surface)
	if err != nil {
		return nil, err
	}
	req := &out.Request
	req.Dataset = d.Info.Key
	req.Settings, err = quant.NormalizeSettings(quant.Settings{StackResearchLab: 3})
	if err != nil {
		return nil, err
	}
	if err = p.Options.apply(&req.Settings); err != nil {
		return nil, err
	}
	if req.Settings.MineralizeList != nil {
		return nil, formatError("原料化选项须使用物品 ID")
	}
	req.Settings, err = quant.NormalizeSettings(req.Settings)
	if err != nil {
		return nil, err
	}
	if err = p.Weight.apply(&req.Scheme.CostWeight); err != nil {
		return nil, err
	}
	if req.Scheme.CostWeight.Space == nil {
		space := 1.
		req.Scheme.CostWeight.Space = &space
	}
	if err = p.restoreDrivers(req); err != nil {
		return nil, err
	}
	if err = p.restoreScheme(req, d); err != nil {
		return nil, err
	}
	req.DeliverItemIDs = p.DeliverItems
	out.Plan, err = quant.Solve(ctx, *req)
	if err != nil {
		return nil, err
	}
	req.DeliverItemIDs = slices.Clone(out.Plan.DeliverItemIDs)
	return out, nil
}
