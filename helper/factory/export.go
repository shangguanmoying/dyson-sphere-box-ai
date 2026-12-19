package factory

// 文件职责：约束蓝图文本、计算方案与工程报告图导出的文件名清理、载荷校验及原子写入。
// 使用：由 factory 服务在桌面原生保存对话框确认后调用。
// 边界：仅允许白名单扩展名（.txt / .json / .png）的普通文件；拒绝符号链接与非法载荷，重命名失败不截断原文件。

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 工程报告 PNG 载荷校验常量：限制最大解码体积并核验标准 8 字节 PNG 文件头，避免写入非图片数据或超大内存占用。
const (
	// maxReportPNGBytes 职责：限制单次导出的工程报告 PNG 解码后体积上限（64 MiB）；使用：DecodePNGPayload；边界：超限立即拒绝，不尝试写入磁盘。
	maxReportPNGBytes = 64 * 1024 * 1024
)

// pngSignature 职责：保存标准 PNG 文件前 8 字节魔数；使用：DecodePNGPayload 校验输入是否为合法 PNG；边界：只做头签名校验，不完整重编码图片。
var pngSignature = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}

// sanitizeExportBase 职责：清理用户提供的默认文件基础名并移除常见导出扩展名；使用：ExportName 与 ExportReportName；边界：不把名称当作目录路径，空名回退为「量化产线」。
func sanitizeExportBase(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "量化产线"
	}
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`\/:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	for _, ext := range []string{".txt", ".json", ".png"} {
		if len(name) > len(ext) && strings.EqualFold(name[len(name)-len(ext):], ext) {
			name = name[:len(name)-len(ext)]
		}
	}
	name = strings.TrimRight(name, " .")
	if name == "" {
		return "量化产线"
	}
	return name
}

// ExportName 职责：清理用户提供的蓝图文本默认文件名；使用：ExportBlueprint 保存对话框；边界：不把名称作为目录路径，固定补齐 .txt 扩展名。
func ExportName(name string) string {
	return sanitizeExportBase(name) + ".txt"
}

// ExportReportName 职责：清理用户提供的蓝图工程报告图默认文件名；使用：ExportReportPNG 保存对话框；边界：固定补齐 .png 扩展名，不携带目录分隔符。
func ExportReportName(name string) string {
	return sanitizeExportBase(name) + ".png"
}

// DecodePNGPayload 职责：解码前端传回的 base64 或 data URL 格式 PNG 载荷并校验体积与文件头；使用：ExportReportPNG；边界：拒绝空内容、超限载荷与非 PNG 签名数据。
// 逻辑流：1. 剥离可选 data:image/png;base64, 前缀 => 2. 预检编码长度防内存放大 => 3. Base64 解码 => 4. 校验解码体积与 PNG 魔数头。
func DecodePNGPayload(encoded string) ([]byte, error) {
	raw := strings.TrimSpace(encoded)
	if raw == "" {
		return nil, fmt.Errorf("工程报告图片内容为空")
	}
	if comma := strings.IndexByte(raw, ','); comma >= 0 && strings.HasPrefix(strings.ToLower(raw[:comma]), "data:image/png") {
		raw = strings.TrimSpace(raw[comma+1:])
	}
	if base64.StdEncoding.DecodedLen(len(raw)) > maxReportPNGBytes+4 {
		return nil, fmt.Errorf("工程报告图片超过 64 MiB 上限，请适当降低画布分辨率")
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("无法解析工程报告图片数据：%w", err)
	}
	if len(data) == 0 || len(data) > maxReportPNGBytes {
		return nil, fmt.Errorf("工程报告图片大小超出允许范围")
	}
	if len(data) < len(pngSignature) || !bytes.Equal(data[:len(pngSignature)], pngSignature) {
		return nil, fmt.Errorf("导出内容不是有效的 PNG 图片")
	}
	return data, nil
}

// ExportText 职责：将已校验文本写入用户明确选择的位置；使用：ExportBlueprint；边界：拒绝链接和非文本扩展，重命名失败不截断原文件。
func ExportText(target, text string) error {
	return exportBytes(target, []byte(text), ".txt")
}

// ExportJSON 职责：导出方案记录；使用：原生保存框之后；边界：只允许 .json 普通文件。
func ExportJSON(target, text string) error {
	return exportBytes(target, []byte(text), ".json")
}

// ExportPNG 职责：将已校验的 PNG 二进制内容原子写入目标路径；使用：ExportReportPNG；边界：仅允许 .png 普通文件，写入失败保留原文件。
func ExportPNG(target string, data []byte) error {
	return exportBytes(target, data, ".png")
}

// exportBytes 职责：按允许的单一扩展名执行临时文件原子写入；使用：文本、方案与工程报告 PNG 导出；边界：目标为非普通文件或重命名失败时不截断原文件。
// 逻辑流：1. 校验目标扩展名与普通文件属性 => 2. 同目录创建临时文件写入并落盘 => 3. 原子重命名替换目标文件。
func exportBytes(target string, data []byte, extension string) error {
	if !strings.EqualFold(filepath.Ext(target), extension) {
		return fmt.Errorf("请选择 %s 文件", extension)
	}
	if info, err := os.Lstat(target); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("导出目标必须是普通文件")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".dsbox-blueprint-*.tmp")
	if err != nil {
		return err
	}
	temporary := f.Name()
	defer os.Remove(temporary)
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, target)
}
