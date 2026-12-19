package workspacecode

// 文件职责：读写版本化分享串外壳。使用：在业务载荷转换前后执行；边界：校验存储字节再解压，原文与解压结果均限长。

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"DysonSphereBox/helper/blueprint"
)

// prefix 与 maxPayload 固定第一版文本标识和未压缩 JSON 大小上限。
const prefix = "DSBPLAN:1:"
const maxPayload = 1 << 20

// formatError 保留可供界面区分的格式错误，避免回显分享串内容。
func formatError(reason string) error {
	return &blueprint.Error{Code: "PLAN_E_FORMAT", Message: reason}
}

// tooLarge 对过长编码、存储数据与展开后的 JSON 使用同一大小错误。
func tooLarge() error {
	return &blueprint.Error{Code: "PLAN_E_TOO_LARGE", Message: "方案数据超过 1 MiB，请减少配置项"}
}

// versionError 指示客户端需升级或使用第一版分享串。
func versionError() error {
	return &blueprint.Error{Code: "PLAN_E_VERSION", Message: "当前仅支持第 1 版方案编码"}
}

// wrap 压缩并选择较短的表示。CRC32 使用 IEEE 多项式，覆盖实际存储的载荷字节。
func wrap(raw []byte) (string, error) {
	if len(raw) > maxPayload {
		return "", tooLarge()
	}
	var compressed bytes.Buffer
	writer, err := flate.NewWriter(&compressed, flate.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err = writer.Write(raw); err != nil {
		return "", err
	}
	if err = writer.Close(); err != nil {
		return "", err
	}
	flags := byte(0)
	if compressed.Len() < len(raw) {
		raw = compressed.Bytes()
		flags = 1
	}
	header := make([]byte, 5, 5+len(raw))
	header[0] = flags
	binary.BigEndian.PutUint32(header[1:], crc32.ChecksumIEEE(raw))
	return prefix + base64.RawURLEncoding.EncodeToString(append(header, raw...)), nil
}

// unwrap 在复制文本时跳过 Unicode 空白与 BOM，限制有效编码长度；截断、尾随压缩数据和无效 UTF-8 都会被拒绝。
func unwrap(code string) ([]byte, error) {
	limit := len(prefix) + base64.RawURLEncoding.EncodedLen(5+maxPayload)
	var clean strings.Builder
	for _, r := range code {
		if unicode.IsSpace(r) || r == '\uFEFF' {
			continue
		}
		if r > 127 {
			return nil, formatError("方案编码含无效字符")
		}
		if clean.Len() >= limit {
			return nil, tooLarge()
		}
		clean.WriteByte(byte(r))
	}
	tag, rest, ok := strings.Cut(clean.String(), ":")
	if !ok || tag != "DSBPLAN" {
		return nil, formatError("方案编码缺少 DSBPLAN 前缀")
	}
	version, body, ok := strings.Cut(rest, ":")
	if !ok || version == "" {
		return nil, formatError("方案编码缺少版本或载荷")
	}
	if version != "1" {
		return nil, versionError()
	}
	packet, err := base64.RawURLEncoding.Strict().DecodeString(body)
	if err != nil || len(packet) <= 5 {
		return nil, formatError("方案编码不完整或 Base64URL 无效")
	}
	payload := packet[5:]
	if packet[0] > 1 {
		return nil, formatError("方案编码使用了未知的压缩标志")
	}
	if crc32.ChecksumIEEE(payload) != binary.BigEndian.Uint32(packet[1:5]) {
		return nil, &blueprint.Error{Code: "PLAN_E_CHECKSUM", Message: "方案校验和不一致，请重新复制完整编码"}
	}
	if packet[0] == 1 {
		source := bytes.NewReader(payload)
		reader := flate.NewReader(source)
		defer reader.Close()
		payload, err = io.ReadAll(io.LimitReader(reader, maxPayload+1))
		if len(payload) > maxPayload {
			return nil, tooLarge()
		}
		if err != nil || source.Len() != 0 {
			return nil, formatError("方案压缩数据损坏或存在尾随内容")
		}
	}
	if !utf8.Valid(payload) {
		return nil, formatError("方案内容不是有效的 UTF-8 文本")
	}
	return payload, nil
}

// readJSON 只接受一个与目标结构匹配的 JSON 值；不接收额外字段或尾随文档。
func readJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return formatError("方案字段、类型或 JSON 格式无效")
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return formatError("方案 JSON 含多余内容")
	}
	return nil
}
