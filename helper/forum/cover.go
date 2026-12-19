package forum

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
)

// CoverPart 校验桌面裁剪结果并构造独立封面字段。
// 职责：按当前生效封面体积上限限制体积、格式及尺寸；使用：草稿保存及发帖前调用；边界：不占用正文图片槽位。
func CoverPart(encoded string) (MultipartFilePart, error) {
	return CoverPartWithLimit(encoded, ActiveLimits("").Files.MaxCoverBytes)
}

// CoverPartWithLimit 按指定最大字节数校验桌面裁剪结果并构造独立封面字段。
func CoverPartWithLimit(encoded string, maxBytes int64) (MultipartFilePart, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultLimits().Files.MaxCoverBytes
	}
	limit := int(maxBytes)
	limitText := FormatByteLimit(maxBytes)
	if len(encoded) > base64.StdEncoding.EncodedLen(limit) {
		return MultipartFilePart{}, InvalidInput("封面不能超过 " + limitText)
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > limit {
		return MultipartFilePart{}, InvalidInput("封面数据无效或超过 " + limitText)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 960 || config.Height != 540 {
		return MultipartFilePart{}, InvalidInput("封面必须为 960 × 540 的 JPEG 图片")
	}
	if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
		return MultipartFilePart{}, InvalidInput("封面图片已损坏")
	}
	return MultipartFilePart{FieldName: "cover", Data: data, File: InspectedFile{Name: "cover.jpg", ContentType: "image/jpeg"}}, nil
}
