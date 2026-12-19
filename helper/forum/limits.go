package forum

// 文件职责：维护客户端论坛动态限制配置的拉取、按会话缓存、默认值回退、安全钳位与字节上限格式化。
// 使用：由 ForumService.Limits 拉取最新配置，并由发帖、编辑、回复、选图、拖图、封面、横幅与草稿校验读取当前生效上限。
// 边界：连接旧版无 /client/forum/limits 端点的服务端时静默回退内置默认值，不暴露会话凭据，也不替代服务端最终校验。

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"sync"

	api "DysonSphereBox/apiDefinition/forum"
	"DysonSphereBox/core/request"
	"DysonSphereBox/helper/system/account"
)

// 论坛动态配置的安全上界（与服务端 config.yaml 硬安全上限对齐）。
const (
	hardMaxPostTitleChars   = 255
	hardMaxPostBodyChars    = 100000
	hardMaxPostImages       = 64
	hardMaxPostEmojis       = 128
	hardMaxPostMentions     = 50
	hardMaxPostStyles       = 500
	hardMaxReplyBodyChars   = 20000
	hardMaxReplyImages      = 16
	hardMaxReplyEmojis      = 64
	hardMaxReplyMentions    = 20
	hardMaxImageBytes       = int64(50 << 20)
	hardMaxVideoBytes       = int64(1024 << 20)
	hardMaxBlueprintBytes   = int64(4096 << 10)
	hardMaxModBytes         = int64(1024 << 20)
	hardMaxSaveBytes        = int64(2048 << 20)
	hardMaxCoverBytes       = int64(10 << 20)
	hardMaxAuthorBannerSize = int64(10 << 20)
	hardMaxQuotaBytes       = int64(1048576) << 20
)

// cachedLimitsStore 职责：保存当前会话的本地验证限制；使用：同步校验；边界：切换会话后旧值不可读取。
var cachedLimitsStore struct {
	mu         sync.RWMutex
	sessionKey string
	limits     api.ForumLimits
}

// DefaultLimits 返回与服务端 config.yaml 默认值完全一致的论坛限制配置。
// 使用：旧版服务端返回 404 或尚未完成首次拉取时作为兜底配置。
// 边界：返回独立值拷贝，调用方可安全读取。
func DefaultLimits() api.ForumLimits {
	return api.ForumLimits{
		Post: api.PostLimits{
			TitleMaxChars: 120,
			BodyMaxChars:  10000,
			MaxImages:     MaxPostImages,
			MaxEmojis:     32,
			MaxMentions:   10,
			MaxStyles:     120,
		},
		Reply: api.ReplyLimits{
			BodyMaxChars: 2000,
			MaxImages:    MaxReplyImages,
			MaxEmojis:    16,
			MaxMentions:  5,
		},
		Files: api.FileLimits{
			MaxImageBytes:        MaxImageBytes,
			MaxVideoBytes:        MaxVideoBytes,
			MaxBlueprintBytes:    MaxBlueprintBytes,
			MaxModBytes:          MaxModBytes,
			MaxSaveBytes:         MaxSaveBytes,
			MaxCoverBytes:        1 << 20,
			MaxAuthorBannerBytes: MaxProfileBannerBytes,
			QuotaBytes:           int64(2) << 30,
		},
	}
}

// NormalizeLimits 对服务端返回或本地构造的限制配置执行缺省回退与安全上下界钳位。
// 职责：保证每一项限制恒为正值且不超过协议硬安全上限。
// 使用：QueryLimits 与 ActiveLimits 返回前统一调用。
// 边界：纯函数，无副作用。
func NormalizeLimits(raw api.ForumLimits) api.ForumLimits {
	defaults := DefaultLimits()
	return api.ForumLimits{
		Post: api.PostLimits{
			TitleMaxChars: clampIntLimit(raw.Post.TitleMaxChars, defaults.Post.TitleMaxChars, 1, hardMaxPostTitleChars),
			BodyMaxChars:  clampIntLimit(raw.Post.BodyMaxChars, defaults.Post.BodyMaxChars, 1, hardMaxPostBodyChars),
			MaxImages:     clampIntLimit(raw.Post.MaxImages, defaults.Post.MaxImages, 1, hardMaxPostImages),
			MaxEmojis:     clampIntLimit(raw.Post.MaxEmojis, defaults.Post.MaxEmojis, 1, hardMaxPostEmojis),
			MaxMentions:   clampIntLimit(raw.Post.MaxMentions, defaults.Post.MaxMentions, 1, hardMaxPostMentions),
			MaxStyles:     clampIntLimit(raw.Post.MaxStyles, defaults.Post.MaxStyles, 1, hardMaxPostStyles),
		},
		Reply: api.ReplyLimits{
			BodyMaxChars: clampIntLimit(raw.Reply.BodyMaxChars, defaults.Reply.BodyMaxChars, 1, hardMaxReplyBodyChars),
			MaxImages:    clampIntLimit(raw.Reply.MaxImages, defaults.Reply.MaxImages, 1, hardMaxReplyImages),
			MaxEmojis:    clampIntLimit(raw.Reply.MaxEmojis, defaults.Reply.MaxEmojis, 1, hardMaxReplyEmojis),
			MaxMentions:  clampIntLimit(raw.Reply.MaxMentions, defaults.Reply.MaxMentions, 1, hardMaxReplyMentions),
		},
		Files: api.FileLimits{
			MaxImageBytes:        clampInt64Limit(raw.Files.MaxImageBytes, defaults.Files.MaxImageBytes, 1<<20, hardMaxImageBytes),
			MaxVideoBytes:        clampInt64Limit(raw.Files.MaxVideoBytes, defaults.Files.MaxVideoBytes, 1<<20, hardMaxVideoBytes),
			MaxBlueprintBytes:    clampInt64Limit(raw.Files.MaxBlueprintBytes, defaults.Files.MaxBlueprintBytes, 1<<10, hardMaxBlueprintBytes),
			MaxModBytes:          clampInt64Limit(raw.Files.MaxModBytes, defaults.Files.MaxModBytes, 1<<20, hardMaxModBytes),
			MaxSaveBytes:         clampInt64Limit(raw.Files.MaxSaveBytes, defaults.Files.MaxSaveBytes, 1<<20, hardMaxSaveBytes),
			MaxCoverBytes:        clampInt64Limit(raw.Files.MaxCoverBytes, defaults.Files.MaxCoverBytes, 1<<20, hardMaxCoverBytes),
			MaxAuthorBannerBytes: clampInt64Limit(raw.Files.MaxAuthorBannerBytes, defaults.Files.MaxAuthorBannerBytes, 1<<20, hardMaxAuthorBannerSize),
			QuotaBytes:           clampInt64Limit(raw.Files.QuotaBytes, defaults.Files.QuotaBytes, 1<<20, hardMaxQuotaBytes),
		},
		CoCreatorPrivileges:    slices.Clone(raw.CoCreatorPrivileges),
		GovernanceCapabilities: raw.GovernanceCapabilities,
		MuteStatus:             raw.MuteStatus,
	}
}

// QueryLimits 从当前应用服务器读取生效的论坛限制配置并刷新会话缓存。
// 职责：兼容旧版无此接口的服务端（404 静默回退默认值），成功拉取后同步调整本地预览注册表容量。
// 使用：ForumService.Limits 调用。
// 边界：鉴权失败或网络异常按标准论坛错误返回，不覆盖其他服务器的缓存项。
func QueryLimits(ctx context.Context, input api.SessionRequest) (api.ForumLimits, error) {
	if input.SessionKey == "" {
		input.SessionKey = currentLimitsSessionKey()
	}
	result, err := DoJSON[api.ForumLimits](ctx, api.LimitsAPI, request.Input{
		SessionKey:   input.SessionKey,
		Force:        input.Force,
		SnapshotOnly: input.SnapshotOnly,
	})
	if err != nil {
		if domain, ok := err.(*requestError); ok && (domain.Reason == "notFound" || domain.Reason == "unsupported") {
			fallback := DefaultLimits()
			storeCachedLimits(input.SessionKey, fallback)
			return fallback, nil
		}
		return api.ForumLimits{}, err
	}
	normalized := NormalizeLimits(result)
	storeCachedLimits(input.SessionKey, normalized)
	return normalized, nil
}

// ActiveLimits 返回当前会话下已缓存的生效论坛限制，未命中时回退默认值。
// 职责：供文件选择、拖入校验、发帖/编辑/回复校验、封面与横幅上传读取最新限制。
// 使用：service/forum 与 helper/forum 校验流程同步调用。
// 边界：不发起网络请求，不会阻塞桌面交互。
func ActiveLimits(sessionKey string) api.ForumLimits {
	current := currentLimitsSessionKey()
	if current == "" || (sessionKey != "" && current != sessionKey) {
		return DefaultLimits()
	}
	cachedLimitsStore.mu.RLock()
	defer cachedLimitsStore.mu.RUnlock()
	if cachedLimitsStore.sessionKey == current {
		return cachedLimitsStore.limits
	}
	return DefaultLimits()
}

// MultipartJSONLimit 计算发帖或编辑 multipart 首段 JSON 的动态字节上限。
// 职责：与服务端 max(1 MiB, maxBlueprintBytes + postBodyMaxChars*6 + 256 KiB) 规则保持一致。
// 使用：DoMultipart 序列化首段元数据前校验。
// 边界：不低于 api.JSONRequestLimit（1 MiB）。
func MultipartJSONLimit(limits api.ForumLimits) int {
	normalized := NormalizeLimits(limits)
	dynamic := normalized.Files.MaxBlueprintBytes + int64(normalized.Post.BodyMaxChars)*6 + (256 << 10)
	if dynamic < int64(api.JSONRequestLimit) {
		return api.JSONRequestLimit
	}
	return int(dynamic)
}

// LocalDraftBindingsLimit 计算本地草稿资源绑定快照 JSON 的动态上限。
// 职责：确保较大内联蓝图（最高 4 MiB）保存为本地草稿时不被固定 1 MiB 截断。
// 使用：SaveDraft 校验 bindingsJson 大小时调用。
// 边界：不低于 1 MiB。
func LocalDraftBindingsLimit(limits api.ForumLimits) int {
	normalized := NormalizeLimits(limits)
	dynamic := normalized.Files.MaxBlueprintBytes + (512 << 10)
	if dynamic < maxLocalDraftBindingsBytes {
		return maxLocalDraftBindingsBytes
	}
	return int(dynamic)
}

// FormatByteLimit 将配置字节上限格式化为易读的 KiB / MiB / GiB 文案。
// 职责：供错误提示与原生文件选择框标题动态展示当前生效上限。
// 使用：InspectLocalFile、CoverPart、UploadMyBanner 与文件对话框标题构造。
// 边界：整除 1 GiB / 1 MiB / 1 KiB 时输出整数单位，否则保留一位小数。
func FormatByteLimit(bytes int64) string {
	const (
		kib = int64(1 << 10)
		mib = int64(1 << 20)
		gib = int64(1 << 30)
	)
	if bytes <= 0 {
		return "0 B"
	}
	switch {
	case bytes >= gib && bytes%gib == 0:
		return strconv.FormatInt(bytes/gib, 10) + " GiB"
	case bytes >= mib && bytes%mib == 0:
		return strconv.FormatInt(bytes/mib, 10) + " MiB"
	case bytes >= mib:
		return fmt.Sprintf("%.1f MiB", float64(bytes)/float64(mib))
	case bytes >= kib && bytes%kib == 0:
		return strconv.FormatInt(bytes/kib, 10) + " KiB"
	case bytes >= kib:
		return fmt.Sprintf("%.1f KiB", float64(bytes)/float64(kib))
	default:
		return strconv.FormatInt(bytes, 10) + " B"
	}
}

// storeCachedLimits 职责：更新同会话限制；使用：成功读取或旧接口回退；边界：丢弃旧会话在途回执。
func storeCachedLimits(sessionKey string, limits api.ForumLimits) {
	cachedLimitsStore.mu.Lock()
	if sessionKey == "" || sessionKey != currentLimitsSessionKey() {
		cachedLimitsStore.mu.Unlock()
		return
	}
	cachedLimitsStore.sessionKey = sessionKey
	cachedLimitsStore.limits = limits
	cachedLimitsStore.mu.Unlock()
	ensureLocalPreviewCapacity(limits.Post.MaxImages)
}

// currentLimitsSessionKey 职责：获取账号限制的真实作用域；使用：本地限制缓存；边界：未登录时使用默认限制。
func currentLimitsSessionKey() string {
	generation, subject, server, _, _, _, ok := account.VerifiedSession()
	if ok {
		return account.ScopeKey(generation, subject, server)
	}
	return ""
}

func clampIntLimit(value, fallback, minVal, maxVal int) int {
	if value <= 0 {
		return fallback
	}
	if value < minVal {
		return minVal
	}
	if value > maxVal {
		return maxVal
	}
	return value
}

func clampInt64Limit(value, fallback, minVal, maxVal int64) int64 {
	if value <= 0 {
		return fallback
	}
	if value < minVal {
		return minVal
	}
	if value > maxVal {
		return maxVal
	}
	return value
}
