package forum

// 文件职责：校验个人主页封面图片并编排上传/移除请求，构造符合论坛契约的单文件 multipart 载荷。
// 使用：由 service/forum.ForumService.UploadMyBanner 与 DeleteMyBanner 调用。
// 边界：不直接读写本地任意路径、不绕过统一请求适配器；鉴权、限频与最终解码校验以服务端裁定为准。

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/jpeg"
	"image/png"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"

	boxAPI "DysonSphereBox/apiDefinition"
	api "DysonSphereBox/apiDefinition/forum"
	"DysonSphereBox/core/request"
	"DysonSphereBox/helper/system/account"
)

// 个人主页封面尺寸与体积约束，与服务端 POST /client/forum/my/banner 契约保持一致。
const (
	// MaxProfileBannerBytes 职责：限制单次个人主页封面上传不超过 2 MiB；使用：Base64 解码前后双重校验；边界：独立于 2 GiB 帖子托管配额。
	MaxProfileBannerBytes = 2 << 20
	// MaxProfileBannerWidth 职责：限制个人主页封面最大宽度为 2560 像素；使用：客户端提前拦截超宽图；边界：比例自由。
	MaxProfileBannerWidth = 2560
	// MaxProfileBannerHeight 职责：限制个人主页封面最大高度为 1024 像素；使用：客户端提前拦截超高图；边界：比例自由。
	MaxProfileBannerHeight = 1024
)

// UploadMyBanner 校验 Base64 图片并以 multipart 表单字段 banner 上传个人主页封面。
// 职责：检查大小、MIME 类型与图像合法性，通过论坛请求层上传并返回服务端最新封面路径。
// 使用：ForumService.UploadMyBanner 在用户确认裁剪或选择封面图后调用。
// 边界：仅接受 JPEG/PNG/WebP 且不超过 2 MiB、2560×1024；失败不缓存也不修改前端状态。
// 逻辑流：1. 限长解码 Base64 并嗅探图片类型 => 2. 校验 JPEG/PNG 完整性与宽高上限 => 3. 构造单字段 banner multipart => 4. 发送认证请求并映射业务错误。
func UploadMyBanner(ctx context.Context, sessionKey, fileName, contentBase64 string) (api.AuthorBannerResult, error) {
	maxBytes := ActiveLimits(sessionKey).Files.MaxAuthorBannerBytes
	maxBytesInt := int(maxBytes)
	limitText := FormatByteLimit(maxBytes)
	encoded := strings.TrimSpace(contentBase64)
	if encoded == "" {
		return api.AuthorBannerResult{}, InvalidInput("请先选择要上传的主页封面图片")
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(maxBytesInt) {
		return api.AuthorBannerResult{}, failure("fileTooLarge", "个人主页封面不能超过 "+limitText+"，请重新裁剪或选择较小图片")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 {
		return api.AuthorBannerResult{}, InvalidInput("封面图片数据无效，请重新选择图片")
	}
	if len(data) > maxBytesInt {
		return api.AuthorBannerResult{}, failure("fileTooLarge", "个人主页封面不能超过 "+limitText+"，请重新裁剪或选择较小图片")
	}

	contentType, defaultName, err := validateProfileBannerImage(data)
	if err != nil {
		return api.AuthorBannerResult{}, err
	}
	safeName := normalizeBannerFileName(fileName, defaultName)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "banner", "filename": safeName}))
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return api.AuthorBannerResult{}, failure("requestFailed", "无法构造封面上传请求")
	}
	if _, err = part.Write(data); err != nil {
		return api.AuthorBannerResult{}, failure("requestFailed", "写入封面上传数据失败")
	}
	if err = writer.Close(); err != nil {
		return api.AuthorBannerResult{}, failure("requestFailed", "封装封面上传请求失败")
	}

	result, err := mutateMyBanner(ctx, api.UploadMyBannerAPI, request.Input{
		SessionKey:  sessionKey,
		Body:        &body,
		ContentType: writer.FormDataContentType(),
	})
	if err != nil {
		return api.AuthorBannerResult{}, bannerUploadFailure(err)
	}
	if strings.TrimSpace(result.Banner) == "" {
		return api.AuthorBannerResult{}, failure("requestFailed", "服务器未返回已保存的主页封面地址，请重试")
	}
	return result, nil
}

// DeleteMyBanner 调用 DELETE /client/forum/my/banner 移除当前登录作者的个人主页封面。
// 职责：清空服务端自定义封面并触发作者档案视图缓存失效。
// 使用：ForumService.DeleteMyBanner 在用户点击「恢复默认封面」后调用。
// 边界：服务端支持幂等重复删除；返回结果中 Banner 为空串。
func DeleteMyBanner(ctx context.Context, sessionKey string) (api.AuthorBannerResult, error) {
	result, err := mutateMyBanner(ctx, api.DeleteMyBannerAPI, request.Input{SessionKey: sessionKey})
	if err != nil {
		return result, forumRequestFailure(api.DeleteMyBannerAPI, err)
	}
	return result, nil
}

// mutateMyBanner 职责：提交封面写入并清除该作者的旧图片；使用：上传和删除；边界：失效目标使用请求开始时的服务器和账号。
func mutateMyBanner(ctx context.Context, desc *boxAPI.ApiDesc, input request.Input) (api.AuthorBannerResult, error) {
	adapter := account.ServerRequests()
	session, err := adapter.Capture(desc, input.SessionKey)
	if err != nil {
		return api.AuthorBannerResult{}, err
	}
	input.Session = &session
	result, err := request.Do[api.AuthorBannerResult](ctx, adapter, desc, input)
	if err == nil {
		id, parseErr := strconv.ParseUint(session.Subject, 10, 64)
		if parseErr == nil && id > 0 {
			media := remoteMedia{kind: authorBannerKind, id: id}
			sharedMediaCache().Invalidate(media.cacheKey(session).Server, authorBannerKind, id)
		}
	}
	return result, err
}

// validateProfileBannerImage 检测封面图片的真实格式与像素尺寸上限。
// 职责：拦截不支持的格式、损坏的 JPEG/PNG 以及超过 2560×1024 的图片。
// 使用：UploadMyBanner 构造 multipart 前调用。
// 边界：WebP 验证 RIFF/WEBP 头魔数后由服务端完成最终解码与尺寸校验。
func validateProfileBannerImage(data []byte) (contentType, defaultName string, err error) {
	detected := http.DetectContentType(data)
	switch detected {
	case "image/jpeg":
		cfg, cfgErr := jpeg.DecodeConfig(bytes.NewReader(data))
		if cfgErr != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			return "", "", InvalidInput("JPEG 封面图片已损坏，请重新选择图片")
		}
		if cfg.Width > MaxProfileBannerWidth || cfg.Height > MaxProfileBannerHeight {
			return "", "", InvalidInput("个人主页封面尺寸不能超过 2560 × 1024")
		}
		if _, decErr := jpeg.Decode(bytes.NewReader(data)); decErr != nil {
			return "", "", InvalidInput("JPEG 封面图片解码失败，请重新选择图片")
		}
		return "image/jpeg", "banner.jpg", nil

	case "image/png":
		cfg, cfgErr := png.DecodeConfig(bytes.NewReader(data))
		if cfgErr != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			return "", "", InvalidInput("PNG 封面图片已损坏，请重新选择图片")
		}
		if cfg.Width > MaxProfileBannerWidth || cfg.Height > MaxProfileBannerHeight {
			return "", "", InvalidInput("个人主页封面尺寸不能超过 2560 × 1024")
		}
		if _, decErr := png.Decode(bytes.NewReader(data)); decErr != nil {
			return "", "", InvalidInput("PNG 封面图片解码失败，请重新选择图片")
		}
		return "image/png", "banner.png", nil

	case "image/webp":
		if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
			return "", "", InvalidInput("WebP 封面图片格式无效，请重新选择图片")
		}
		return "image/webp", "banner.webp", nil

	default:
		return "", "", InvalidInput("个人主页封面仅支持 JPEG、PNG 或 WebP 图片")
	}
}

// normalizeBannerFileName 清洗客户端传入的展示文件名。
// 职责：去除路径分隔符并限制长度，避免在 multipart 头部引入非法路径片段。
// 使用：UploadMyBanner 写入 Content-Disposition 时调用。
// 边界：清洗后为空或超长时回退至与实际格式匹配的默认文件名。
func normalizeBannerFileName(rawName, fallback string) string {
	cleaned := strings.TrimSpace(strings.ReplaceAll(rawName, "\\", "/"))
	if idx := strings.LastIndex(cleaned, "/"); idx >= 0 {
		cleaned = cleaned[idx+1:]
	}
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" || len(cleaned) > 255 {
		return fallback
	}
	return cleaned
}

// bannerUploadFailure 为个人主页封面上传提供更贴合场景的错误文案，同时保留全部标准原因码。
// 职责：细化 invalid 与 fileTooLarge 提示，复用 forumRequestFailure 处理鉴权、限频与网络故障。
// 使用：UploadMyBanner 失败路径调用。
// 边界：不改变前端依赖的标准 reason 枚举。
func bannerUploadFailure(err error) error {
	mapped := forumRequestFailure(api.UploadMyBannerAPI, err)
	if domain, ok := mapped.(*requestError); ok {
		switch domain.Reason {
		case "invalid":
			return failure("invalid", "封面图片格式、尺寸或内容不符合要求（仅支持 JPEG/PNG/WebP，不超过 2560 × 1024）")
		case "fileTooLarge":
			return failure("fileTooLarge", "个人主页封面不能超过 "+FormatByteLimit(ActiveLimits("").Files.MaxAuthorBannerBytes)+"，请压缩或重新裁剪后重试")
		}
	}
	return mapped
}
