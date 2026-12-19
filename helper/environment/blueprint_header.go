package environment

// 文件职责：提供蓝图文件轻量头部图标读取、蓝图类型识别与批量删除层级去重辅助能力。
// 使用：EnvironmentManagerService 在列表展示蓝图图标组、详情区分工厂/戴森球蓝图以及批量删除目录树节点时调用。
// 边界：只做前缀只读解析与内存节点过滤，不解压蓝图负载、不修改磁盘文件、不操作数据库。

import (
	"io"
	"os"
	"strconv"
	"strings"
)

// blueprintHeaderPeekBytes 限制列表扫描时读取单个蓝图文件头部的最大字节数。
// 职责：只读取外层信封前部的类型前缀、布局编号与 5 个图标槽，避免扫描目录时把数百 KB 甚至数 MB 的蓝图正文读入内存。
// 使用：ReadBlueprintIconHeader 读取文件前缀时调用。
// 边界：足够覆盖 BLUEPRINT:1,layout,i0,i1,i2,i3,i4,... 的前 7 个字段，不用于解析完整描述或 Base64 负载。
const blueprintHeaderPeekBytes = 512

// BlueprintIconHeader 描述从蓝图文件头部提取的轻量展示信息。
// 职责：承载蓝图类型（factory/sphere）、原生图标布局编号和 5 个图标槽 ID。
// 使用：ListBlueprints 为当前目录的蓝图卡片填充真实图标组。
// 边界：读取失败或非标准蓝图文件时全部保持零值，由前端回退通用蓝图图标。
type BlueprintIconHeader struct {
	// BlueprintKind 职责：标识蓝图类别（factory 表示地面工厂 BLUEPRINT，sphere 表示戴森球 DYBP，空字符串表示未知）；使用：前端选择图标回退与详情预览器；边界：仅由头部前缀判定。
	BlueprintKind string
	// IconLayout 职责：保存蓝图信封声明的原生图标布局编号（如 10/20/30/32/40/51）；使用：前端按游戏内规则排版图标组；边界：戴森球蓝图或未知格式为 0。
	IconLayout int
	// Icons 职责：保存蓝图信封声明的最多 5 个图标 ID（0 表示空槽）；使用：前端映射物品、配方、信号或科技图标；边界：不校验资源文件是否存在。
	Icons []int
}

// IsDysonSphereBlueprintCode 判断输入文本是否为戴森球球壳/戴森云蓝图（DYBP:）。
// 职责：为蓝图详情和头部扫描提供统一、去 BOM 的前缀检测。
// 使用：GetBlueprintDetail 和 ParseBlueprintIconHeader 调用。
// 边界：只检查前缀，不校验 DYBP 二进制完整性。
func IsDysonSphereBlueprintCode(input string) bool {
	return strings.HasPrefix(stripUTF8BOMAndSpace(input), "DYBP:")
}

// ReadBlueprintIconHeader 轻量读取单个蓝图文件头部的类型与图标组信息。
// 职责：只打开并读取文件前 512 字节，解析出 BlueprintKind、IconLayout 和 Icons。
// 使用：ListBlueprints 仅对当前目录可见的蓝图文件调用，避免递归扫描整库造成额外磁盘 I/O。
// 边界：文件不可读、为空或内容非蓝图时返回零值，不返回错误以防单个损坏文件阻断目录展示。
func ReadBlueprintIconHeader(filePath string) BlueprintIconHeader {
	file, err := os.Open(filePath)
	if err != nil {
		return BlueprintIconHeader{}
	}
	defer file.Close()

	buf := make([]byte, blueprintHeaderPeekBytes)
	n, err := file.Read(buf)
	if n == 0 || (err != nil && err != io.EOF) {
		return BlueprintIconHeader{}
	}
	return ParseBlueprintIconHeader(string(buf[:n]))
}

// ParseBlueprintIconHeader 从蓝图文本前缀中提取蓝图类别、布局编号与 5 个图标 ID。
// 职责：快速拆分 BLUEPRINT: 信封前 7 个逗号字段，或识别 DYBP: 戴森球蓝图。
// 使用：ReadBlueprintIconHeader 与单元测试调用。
// 边界：不解析完整信封、不验证引号或校验和；非法数字槽位按 0 处理。
func ParseBlueprintIconHeader(prefix string) BlueprintIconHeader {
	clean := stripUTF8BOMAndSpace(prefix)
	if strings.HasPrefix(clean, "DYBP:") {
		return BlueprintIconHeader{BlueprintKind: "sphere"}
	}
	if !strings.HasPrefix(clean, "BLUEPRINT:") {
		return BlueprintIconHeader{}
	}

	raw := strings.TrimPrefix(clean, "BLUEPRINT:")
	if quoteIdx := strings.IndexByte(raw, '"'); quoteIdx >= 0 {
		raw = raw[:quoteIdx]
	}
	fields := strings.Split(raw, ",")
	if len(fields) < 7 {
		return BlueprintIconHeader{BlueprintKind: "factory"}
	}

	layout, err := strconv.Atoi(strings.TrimSpace(fields[1]))
	if err != nil || layout < 0 {
		layout = 0
	}
	icons := make([]int, 5)
	hasAnyIcon := false
	for slot := 0; slot < 5; slot++ {
		id, parseErr := strconv.Atoi(strings.TrimSpace(fields[2+slot]))
		if parseErr != nil || id < 0 {
			id = 0
		}
		icons[slot] = id
		if id > 0 {
			hasAnyIcon = true
		}
	}
	if !hasAnyIcon {
		icons = nil
	}

	return BlueprintIconHeader{
		BlueprintKind: "factory",
		IconLayout:    layout,
		Icons:         icons,
	}
}

// FilterTopLevelBlueprintIDs 对批量删除请求的蓝图节点 ID 去重并剔除已被选中父文件夹覆盖的子节点。
// 职责：防止同时传入父文件夹与内部子项时，父文件夹先删除导致子项报“未找到蓝图资源”的误失败。
// 使用：EnvironmentManagerService.BatchDeleteBlueprints 执行前整理待删除列表。
// 边界：保持去重后的原始顺序；不在资源树中的 ID 仍会保留，交由服务层按单条失败汇报。
func FilterTopLevelBlueprintIDs(resources []BlueprintResource, ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	byID := make(map[string]BlueprintResource, len(resources))
	for _, resource := range resources {
		byID[resource.ID] = resource
	}

	unique := make([]string, 0, len(ids))
	selectedSet := make(map[string]struct{}, len(ids))
	for _, rawID := range ids {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if _, exists := selectedSet[id]; exists {
			continue
		}
		selectedSet[id] = struct{}{}
		unique = append(unique, id)
	}

	filtered := make([]string, 0, len(unique))
	for _, id := range unique {
		resource, exists := byID[id]
		if !exists {
			filtered = append(filtered, id)
			continue
		}
		coveredByAncestor := false
		parentID := resource.ParentID
		for guard := 0; parentID != "" && guard < 128; guard++ {
			if _, ok := selectedSet[parentID]; ok {
				coveredByAncestor = true
				break
			}
			parent, ok := byID[parentID]
			if !ok {
				break
			}
			parentID = parent.ParentID
		}
		if !coveredByAncestor {
			filtered = append(filtered, id)
		}
	}
	return filtered
}
