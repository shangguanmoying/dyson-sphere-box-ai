package workspacecode

// 文件职责：将工作区配置对照第一版工作台默认值保存增量，用原型 ID 重建名称与索引。
// 使用：导入时重新校验全部覆盖项；边界：数据集中已不存在的配置明确报错。

import (
	"bytes"
	"encoding/json"
	"slices"

	"DysonSphereBox/helper/blueprint/build"
	factory "DysonSphereBox/helper/factory"
	"DysonSphereBox/helper/quant"
)

// fields 只保存发生变化的 JSON 字段；显式 false 或零值仍可覆盖非零默认值。
type fields map[string]json.RawMessage

// difference 对已经规范化的同类型值做字段比较，值沿用原 DTO 的类型和精度。
func difference(current, base any) (fields, error) {
	asFields := func(value any) (fields, error) {
		data, err := json.Marshal(value)
		if err != nil {
			return nil, formatError("方案配置无法转换为 JSON")
		}
		var out fields
		err = json.Unmarshal(data, &out)
		return out, err
	}
	result, err := asFields(current)
	if err != nil {
		return nil, err
	}
	defaults, err := asFields(base)
	if err != nil {
		return nil, err
	}
	for key, v := range result {
		if bytes.Equal(v, defaults[key]) {
			delete(result, key)
		}
	}
	return result, nil
}

// apply 将增量应用到已填入默认值的新对象；未知字段和 null 不作为默认选择静默接受。
func (f fields) apply(value any) error {
	if len(f) == 0 {
		return nil
	}
	for _, v := range f {
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return formatError("方案选项不能为 null")
		}
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return readJSON(raw, value)
}

// defaultSurface 保存第一版工作台的默认球面，显式平面布局仍独立编码。
func defaultSurface() build.SurfaceLayout {
	return build.SurfaceLayout{Mode: "autoTropic", GridSegment: 200, ExpandAdjacent: true}
}

// normalizeSurface 保留用户显式选择的平面模式，其他有效区域交给生成器规范化。
func normalizeSurface(s *build.SurfaceLayout) (*build.SurfaceLayout, error) {
	if s == nil {
		v := defaultSurface()
		return &v, nil
	}
	value, err := build.NormalizeSurfaceLayout(s)
	if err == nil && value == nil {
		return &build.SurfaceLayout{Mode: "planar"}, nil
	}
	return value, err
}

// layoutSetting 使用工作台已有的混带与单层塔默认值，并沿用生成器的范围校验。
func layoutSetting(s build.Setting) (build.Setting, error) {
	if s.StationInputPilerLevel == 0 {
		s.StationInputPilerLevel = 1
	}
	return build.NormalizeSetting(factory.NormalizeCurrentLayoutSetting(s))
}

// recipeGroup 共享一套设施、模式和点数，成员按游戏配方编号保存。
type recipeGroup struct {
	Building int   `json:"b,omitempty"`
	Mode     int   `json:"m,omitempty"`
	Points   int   `json:"p,omitempty"`
	IDs      []int `json:"r"`
}

// packScheme 将界面使用的一基配方选项和切片覆盖转换为原型编号；未参与当前求解的配置也须合法。
func (p *payload) packScheme(req quant.Request, d *quant.Dataset) error {
	for name, choice := range req.Scheme.ItemRecipeChoices {
		item, ok := d.ByName[name]
		options := d.Choices[name]
		if !ok || choice < 0 || choice > len(options) {
			return formatError("物品或配方选项无效：" + name)
		}
		if choice <= 1 {
			continue
		}
		if p.Choices == nil {
			p.Choices = map[int]int{}
		}
		p.Choices[item.ID] = d.Recipes[options[choice-1]].ID
	}
	for name, on := range req.Settings.MineralizeList {
		if !on {
			continue
		}
		item, ok := d.ByName[name]
		if !ok {
			return formatError("原料化选项含未知物品：" + name)
		}
		p.Minerals = append(p.Minerals, item.ID)
	}
	slices.Sort(p.Minerals)
	if len(req.Scheme.SchemeForRecipe) > len(d.Recipes) {
		return formatError("配方覆盖超出当前数据集")
	}
	groups := map[quant.RecipeScheme]int{}
	for i, v := range req.Scheme.SchemeForRecipe {
		if v == (quant.RecipeScheme{}) {
			continue
		}
		recipe := d.Recipes[i]
		if _, err := quant.NormalizeRecipeScheme(recipe, v); err != nil {
			return err
		}
		index, ok := groups[v]
		if !ok {
			index = len(p.Groups)
			groups[v] = index
			p.Groups = append(p.Groups, recipeGroup{Building: v.Building, Mode: v.ProductionMode, Points: v.IncreasePoints})
		}
		p.Groups[index].IDs = append(p.Groups[index].IDs, recipe.ID)
	}
	return nil
}

// restoreScheme 在当前原版数据集上恢复完整配方切片。每个配方最多属于一个覆盖组。
func (p payload) restoreScheme(req *quant.Request, d *quant.Dataset) error {
	req.Scheme.SchemeForRecipe = make([]quant.RecipeScheme, len(d.Recipes))
	req.Scheme.ItemRecipeChoices = map[string]int{}
	for id, recipeID := range p.Choices {
		item, ok := d.ByID[id]
		index, found := d.RecipeByID[recipeID]
		pos := slices.Index(d.Choices[item.Name], index)
		if !ok || !found || pos < 0 {
			return formatError("方案所选配方与物品不匹配")
		}
		req.Scheme.ItemRecipeChoices[item.Name] = pos + 1
	}
	req.Settings.MineralizeList = map[string]bool{}
	for _, id := range p.Minerals {
		item, ok := d.ByID[id]
		if !ok || req.Settings.MineralizeList[item.Name] {
			return formatError("方案的原料化物品未知或重复")
		}
		req.Settings.MineralizeList[item.Name] = true
	}
	for _, g := range p.Groups {
		v := quant.RecipeScheme{Building: g.Building, ProductionMode: g.Mode, IncreasePoints: g.Points}
		if len(g.IDs) == 0 || v == (quant.RecipeScheme{}) {
			return formatError("配方覆盖组为空或只包含默认配置")
		}
		for _, id := range g.IDs {
			i, ok := d.RecipeByID[id]
			if !ok || req.Scheme.SchemeForRecipe[i] != (quant.RecipeScheme{}) {
				return formatError("覆盖组内的配方未知或重复")
			}
			if _, err := quant.NormalizeRecipeScheme(d.Recipes[i], v); err != nil {
				return err
			}
			req.Scheme.SchemeForRecipe[i] = v
		}
	}
	return nil
}
