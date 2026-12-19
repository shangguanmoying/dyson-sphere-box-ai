package quant

// 文件职责：加载授权内置数据并保留原始十进制词法精确数值与保序名称索引；使用：量化、蓝图生成、检查与统计共用；边界：只读 go:embed，无运行时联网，JSON 深拷贝可完整保留精确词法索引。
// 数据基于 dsp-calc（神不在的黄昏提供，MulanPSL-2.0），原版原型字段与本地游戏提取结果对齐。

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"sync"

	"DysonSphereBox/utils/exact"
)

// dataFiles 职责：携带原版量化数据；使用：离线量化与蓝图生成；边界：不嵌入外部数据集、不联网、不读取用户 Mod 数据。
//
//go:embed data/Vanilla.json
var dataFiles embed.FS

// datasetCache 职责：保存只读缓存；使用：多次求解；边界：不得修改缓存内的切片或 map。
var datasetCache sync.Map

// ExactItemNumbers 职责：保存从数据集 JSON 原始十进制词法直接提取的设施精确数值文本；使用：零浮点构造单机速率、占地与能耗有理数；边界：导出字段确保 JSON 深拷贝自动保留。
type ExactItemNumbers struct {
	// Speed 职责：工作倍率原始十进制文本；使用：ItemSpeedRat；边界：缺省表示未提供。
	Speed string `json:"speed,omitempty"`
	// Space 职责：设施占地原始十进制文本；使用：ItemSpaceRat；边界：缺省表示未提供。
	Space string `json:"space,omitempty"`
	// WorkEnergyPerTick 职责：每 tick 工作能耗原始十进制文本；使用：ItemWorkEnergyRat；边界：缺省表示未提供。
	WorkEnergyPerTick string `json:"workEnergyPerTick,omitempty"`
	// IdleEnergyPerTick 职责：每 tick 待机能耗原始十进制文本；使用：ItemIdleEnergyRat；边界：缺省表示未提供。
	IdleEnergyPerTick string `json:"idleEnergyPerTick,omitempty"`
}

// ExactRecipeNumbers 职责：保存从数据集 JSON 原始十进制词法直接提取的配方精确计量与耗时文本；使用：零浮点构造配方矩阵与单机执行周期；边界：导出字段确保 JSON 深拷贝自动保留。
type ExactRecipeNumbers struct {
	// ItemCounts 职责：各原料计量原始十进制文本序列；使用：RecipeItemCountRat；边界：与 Recipe.Items 同长。
	ItemCounts []string `json:"itemCounts,omitempty"`
	// ResultCounts 职责：各产物计量原始十进制文本序列；使用：RecipeResultCountRat；边界：与 Recipe.Results 同长。
	ResultCounts []string `json:"resultCounts,omitempty"`
	// TimeSpend 职责：单次配方耗时 tick 原始十进制文本；使用：RecipeTimeSpendRat；边界：必须为正数。
	TimeSpend string `json:"timeSpend,omitempty"`
}

// Dataset 职责：保存归一后的数据、原始十进制词法索引与名称键索引；使用：量化及生成；边界：仅加载时初始化，LoadInputDatasetFacts 通过 JSON 复制时完整保留全部导出索引。
type Dataset struct {
	// Info 职责：摘要；使用：版本提示；边界：不代表当前安装游戏版本。
	Info DatasetInfo
	// Items 职责：原型序列；使用：选项和检查；边界：保源顺序。
	Items []Item
	// Recipes 职责：原配方序列；使用：方案序号对应；边界：不排序。
	Recipes []Recipe
	// ByID 职责：物品索引；使用：边界转换；边界：不驱动遍历顺序。
	ByID map[int]Item
	// ByName 职责：名称索引；使用：图模型；边界：名称区分 Unicode。
	ByName map[string]Item
	// RecipeByID 职责：配方反查序号；使用：生成与检查；边界：返回序号而非指针。
	RecipeByID map[int]int
	// Choices 职责：每个产物的可选配方序号；使用：一基选项转换；边界：按配方输入顺序。
	Choices map[string][]int
	// ExternalOnly 职责：标记没有真实生产配方的原料；使用：作为外部供应节点；边界：不以无中生有伪配方参与求解或菜单。
	ExternalOnly map[string]bool
	// Order 职责：产物首次出现顺序；使用：复刻 JS 对象顺序；边界：不使用 map 遍历替代。
	Order []string
	// ExactItems 职责：按物品 ID 保存从 JSON 原始词法提取的精确十进制文本；使用：零浮点读取设施速度与能耗；边界：导出以便 JSON 深拷贝完整保留。
	ExactItems map[int]ExactItemNumbers
	// ExactRecipes 职责：按配方 ID 保存从 JSON 原始词法提取的精确十进制文本；使用：零浮点读取配方原料/产物数量与耗时；边界：导出以便 JSON 深拷贝完整保留。
	ExactRecipes map[int]ExactRecipeNumbers
}

// rawDatasetItem 职责：以 json.Number 无损读取原始物品数值词法；使用：LoadDataset；边界：仅加载阶段使用。
type rawDatasetItem struct {
	ID                int         `json:"id"`
	Name              string      `json:"name"`
	Type              int         `json:"type"`
	GridIndex         int         `json:"gridIndex"`
	Speed             json.Number `json:"speed"`
	Space             json.Number `json:"space"`
	WorkEnergyPerTick json.Number `json:"workEnergyPerTick"`
	IdleEnergyPerTick json.Number `json:"idleEnergyPerTick"`
	ModelIndex        int         `json:"modelIndex"`
}

// rawDatasetRecipe 职责：以 json.Number 无损读取原始配方数值词法；使用：LoadDataset；边界：仅加载阶段使用。
type rawDatasetRecipe struct {
	ID           int           `json:"id"`
	Name         string        `json:"name"`
	Type         int           `json:"type"`
	Factories    []int         `json:"factories"`
	Items        []int         `json:"items"`
	ItemCounts   []json.Number `json:"itemCounts"`
	Results      []int         `json:"results"`
	ResultCounts []json.Number `json:"resultCounts"`
	TimeSpend    json.Number   `json:"timeSpend"`
	Proliferator int           `json:"proliferator"`
}

// parseJSONNumberField 职责：将 json.Number 同步解析为精确文本与兼容 float64；使用：LoadDataset；边界：空 json.Number 视为 0。
func parseJSONNumberField(n json.Number) (string, float64, error) {
	text := strings.TrimSpace(n.String())
	if text == "" {
		return "0", 0, nil
	}
	r, err := exact.ParseRat(text)
	if err != nil {
		return "", 0, qerror("Q_E_DATASET", fmt.Sprintf("数据集包含非法数值 %q", text))
	}
	f, err := exact.Float64Checked(r)
	if err != nil {
		return "", 0, qerror("Q_E_DATASET", fmt.Sprintf("数据集数值 %q 超出有限范围", text))
	}
	return text, f, nil
}

// ItemSpeedRat 职责：按原始词法精确读取设施工作倍率；使用：精确配方事实与蓝图反算；边界：若合成数据集缺少 ExactItems，自动回退有限浮点解析。
func (d *Dataset) ItemSpeedRat(itemID int) (*big.Rat, error) {
	if d != nil && d.ExactItems != nil {
		if ex, ok := d.ExactItems[itemID]; ok && strings.TrimSpace(ex.Speed) != "" {
			return parseExactRat(ex.Speed)
		}
	}
	return ratFromFloat(d.ByID[itemID].Speed)
}

// ItemSpaceRat 职责：按原始词法精确读取设施占地；使用：LP 成本权重计算；边界：合成数据集缺省时回退有限浮点解析。
func (d *Dataset) ItemSpaceRat(itemID int) (*big.Rat, error) {
	if d != nil && d.ExactItems != nil {
		if ex, ok := d.ExactItems[itemID]; ok && strings.TrimSpace(ex.Space) != "" {
			return parseExactRat(ex.Space)
		}
	}
	return ratFromFloat(d.ByID[itemID].Space)
}

// ItemWorkEnergyRat 职责：按原始词法精确读取设施每 tick 工作能耗；使用：精确功率计算；边界：合成数据集缺省时回退有限浮点解析。
func (d *Dataset) ItemWorkEnergyRat(itemID int) (*big.Rat, error) {
	if d != nil && d.ExactItems != nil {
		if ex, ok := d.ExactItems[itemID]; ok && strings.TrimSpace(ex.WorkEnergyPerTick) != "" {
			return parseExactRat(ex.WorkEnergyPerTick)
		}
	}
	return ratFromFloat(d.ByID[itemID].WorkEnergyPerTick)
}

// ItemIdleEnergyRat 职责：按原始词法精确读取设施每 tick 待机能耗；使用：精确待机功率计算；边界：合成数据集缺省时回退有限浮点解析。
func (d *Dataset) ItemIdleEnergyRat(itemID int) (*big.Rat, error) {
	if d != nil && d.ExactItems != nil {
		if ex, ok := d.ExactItems[itemID]; ok && strings.TrimSpace(ex.IdleEnergyPerTick) != "" {
			return parseExactRat(ex.IdleEnergyPerTick)
		}
	}
	return ratFromFloat(d.ByID[itemID].IdleEnergyPerTick)
}

// RecipeTimeSpendRat 职责：按原始词法精确读取配方耗时 tick；使用：单机执行速率与蓝图反算；边界：合成数据集缺省时回退有限浮点解析。
func (d *Dataset) RecipeTimeSpendRat(r Recipe) (*big.Rat, error) {
	if d != nil && d.ExactRecipes != nil {
		if ex, ok := d.ExactRecipes[r.ID]; ok && strings.TrimSpace(ex.TimeSpend) != "" {
			return parseExactRat(ex.TimeSpend)
		}
	}
	return ratFromFloat(r.TimeSpend)
}

// RecipeItemCountRat 职责：按原始词法精确读取配方第 index 项原料单次计量；使用：精确配方事实与蓝图反算；边界：索引越界报错，合成数据集缺省时回退有限浮点解析。
func (d *Dataset) RecipeItemCountRat(r Recipe, index int) (*big.Rat, error) {
	if index < 0 || index >= len(r.ItemCounts) {
		return nil, qerror("Q_E_DATASET", fmt.Sprintf("配方 %d 原料下标 %d 越界", r.ID, index))
	}
	if d != nil && d.ExactRecipes != nil {
		if ex, ok := d.ExactRecipes[r.ID]; ok && index < len(ex.ItemCounts) && strings.TrimSpace(ex.ItemCounts[index]) != "" {
			return parseExactRat(ex.ItemCounts[index])
		}
	}
	return ratFromFloat(r.ItemCounts[index])
}

// RecipeResultCountRat 职责：按原始词法精确读取配方第 index 项产物单次计量；使用：精确配方事实与蓝图反算；边界：索引越界报错，合成数据集缺省时回退有限浮点解析。
func (d *Dataset) RecipeResultCountRat(r Recipe, index int) (*big.Rat, error) {
	if index < 0 || index >= len(r.ResultCounts) {
		return nil, qerror("Q_E_DATASET", fmt.Sprintf("配方 %d 产物下标 %d 越界", r.ID, index))
	}
	if d != nil && d.ExactRecipes != nil {
		if ex, ok := d.ExactRecipes[r.ID]; ok && index < len(ex.ResultCounts) && strings.TrimSpace(ex.ResultCounts[index]) != "" {
			return parseExactRat(ex.ResultCounts[index])
		}
	}
	return ratFromFloat(r.ResultCounts[index])
}

// IsVanillaDatasetKey 职责：判断数据集键是否属于原版数据；使用：服务层阻断外部 Mod 进入蓝图工作流；边界：只按稳定键判断，不检查文件内容。
func IsVanillaDatasetKey(key string) bool {
	return strings.TrimSpace(key) == "" || strings.EqualFold(strings.TrimSpace(key), "Vanilla")
}

// LoadVanillaDataset 职责：读取唯一允许进入用户量化/生成流程的原版数据；使用：Wails factory 服务边界；边界：外部数据集键明确失败。
func LoadVanillaDataset(key string) (*Dataset, error) {
	if !IsVanillaDatasetKey(key) {
		return nil, qerror("Q_E_DATASET_MOD_UNSUPPORTED", "蓝图生成仅支持原版游戏数据集")
	}
	return LoadDataset("Vanilla")
}

// LoadDataset 职责：以 json.Number 原始十进制词法读取并缓存唯一内置原版数据；使用：量化与生成内部统一入口；边界：非原版键明确失败，不保留外部数据回放通道。
func LoadDataset(key string) (*Dataset, error) {
	if !IsVanillaDatasetKey(key) {
		return nil, qerror("Q_E_DATASET_MOD_UNSUPPORTED", "蓝图生成仅支持原版游戏数据集")
	}
	key = "Vanilla"
	if v, ok := datasetCache.Load(key); ok {
		return v.(*Dataset), nil
	}
	raw, err := dataFiles.ReadFile("data/" + key + ".json")
	if err != nil {
		return nil, qerror("Q_E_DATASET", "原版内置数据集不存在")
	}
	var input struct {
		GameVersion string             `json:"gameVersion"`
		Items       []rawDatasetItem   `json:"items"`
		Recipes     []rawDatasetRecipe `json:"recipes"`
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte{239, 187, 191})))
	dec.UseNumber()
	if err := dec.Decode(&input); err != nil {
		return nil, qerror("Q_E_DATASET", "内置数据损坏")
	}
	if input.GameVersion == "" || len(input.Items) == 0 || len(input.Recipes) == 0 {
		return nil, qerror("Q_E_DATASET", "数据集缺少游戏版本、物品或配方")
	}
	sum := sha256.Sum256(raw)
	d := &Dataset{
		Info:         DatasetInfo{Key: key, Name: "原版游戏", GameVersion: input.GameVersion, DataVersion: hex.EncodeToString(sum[:8]) + "-sources-v2", ItemCount: len(input.Items)},
		Items:        make([]Item, 0, len(input.Items)),
		ByID:         map[int]Item{},
		ByName:       map[string]Item{},
		RecipeByID:   map[int]int{},
		Choices:      map[string][]int{},
		ExternalOnly: map[string]bool{},
		ExactItems:   make(map[int]ExactItemNumbers, len(input.Items)),
		ExactRecipes: make(map[int]ExactRecipeNumbers, len(input.Recipes)),
	}
	for _, ri := range input.Items {
		speedText, speedF, err := parseJSONNumberField(ri.Speed)
		if err != nil {
			return nil, err
		}
		spaceText, spaceF, err := parseJSONNumberField(ri.Space)
		if err != nil {
			return nil, err
		}
		workText, workF, err := parseJSONNumberField(ri.WorkEnergyPerTick)
		if err != nil {
			return nil, err
		}
		idleText, idleF, err := parseJSONNumberField(ri.IdleEnergyPerTick)
		if err != nil {
			return nil, err
		}
		item := Item{
			ID:                ri.ID,
			Name:              ri.Name,
			Type:              ri.Type,
			GridIndex:         ri.GridIndex,
			Speed:             speedF,
			Space:             spaceF,
			WorkEnergyPerTick: workF,
			IdleEnergyPerTick: idleF,
			ModelIndex:        ri.ModelIndex,
		}
		d.Items = append(d.Items, item)
		d.ByID[item.ID] = item
		d.ByName[item.Name] = item
		d.ExactItems[item.ID] = ExactItemNumbers{
			Speed:             speedText,
			Space:             spaceText,
			WorkEnergyPerTick: workText,
			IdleEnergyPerTick: idleText,
		}
	}
	// 数据源尾部的虚拟供给仅声明可采集/外部原料，不再进入配方列表。制造品的外供统一由 MineralizeList 表达。
	for _, rr := range input.Recipes {
		if rr.Type == -1 {
			for _, id := range rr.Results {
				d.ExternalOnly[d.ByID[id].Name] = true
			}
			continue
		}
		timeText, timeF, err := parseJSONNumberField(rr.TimeSpend)
		if err != nil {
			return nil, err
		}
		itemCountsF := make([]float64, len(rr.ItemCounts))
		itemCountsText := make([]string, len(rr.ItemCounts))
		for i, n := range rr.ItemCounts {
			t, f, pErr := parseJSONNumberField(n)
			if pErr != nil {
				return nil, pErr
			}
			itemCountsText[i] = t
			itemCountsF[i] = f
		}
		resultCountsF := make([]float64, len(rr.ResultCounts))
		resultCountsText := make([]string, len(rr.ResultCounts))
		for i, n := range rr.ResultCounts {
			t, f, pErr := parseJSONNumberField(n)
			if pErr != nil {
				return nil, pErr
			}
			resultCountsText[i] = t
			resultCountsF[i] = f
		}
		recipe := Recipe{
			ID:           rr.ID,
			Name:         rr.Name,
			Type:         rr.Type,
			Factories:    rr.Factories,
			Items:        rr.Items,
			ItemCounts:   itemCountsF,
			Results:      rr.Results,
			ResultCounts: resultCountsF,
			TimeSpend:    timeF,
			Proliferator: rr.Proliferator,
		}
		d.Recipes = append(d.Recipes, recipe)
		d.ExactRecipes[recipe.ID] = ExactRecipeNumbers{
			ItemCounts:   itemCountsText,
			ResultCounts: resultCountsText,
			TimeSpend:    timeText,
		}
	}
	d.Info.RecipeCount = len(d.Recipes)
	for i, r := range d.Recipes {
		if len(r.Items) != len(r.ItemCounts) || len(r.Results) != len(r.ResultCounts) || r.TimeSpend <= 0 {
			return nil, qerror("Q_E_DATASET", fmt.Sprintf("配方 %d 结构无效", r.ID))
		}
		d.RecipeByID[r.ID] = i
		for _, id := range append(append([]int{}, r.Items...), r.Results...) {
			if _, ok := d.ByID[id]; !ok {
				return nil, qerror("Q_E_DATASET", fmt.Sprintf("配方 %d 引用未知物品 %d", r.ID, id))
			}
		}
		for _, id := range r.Results {
			name := d.ByID[id].Name
			delete(d.ExternalOnly, name)
			if _, ok := d.Choices[name]; !ok {
				d.Order = append(d.Order, name)
			}
			d.Choices[name] = append(d.Choices[name], i)
		}
	}
	for _, item := range d.Items {
		if d.ExternalOnly[item.Name] {
			d.Order = append(d.Order, item.Name)
		}
	}
	actual, _ := datasetCache.LoadOrStore(key, d)
	return actual.(*Dataset), nil
}

// ListDatasets 职责：返回唯一可供用户选择的原版数据集；使用：工作区初始化；边界：不扫描目录或暴露外部数据组合。
func ListDatasets() ([]DatasetInfo, error) {
	d, err := LoadVanillaDataset("Vanilla")
	if err != nil {
		return nil, err
	}
	return []DatasetInfo{d.Info}, nil
}
