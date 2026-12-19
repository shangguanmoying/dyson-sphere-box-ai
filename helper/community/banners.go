package community

// 文件职责：读取并校验社区首页轮播列表，过滤非法动作或恶意链接并规范化返回集合。
// 使用：由 service/community/CommunityService.Banners 调用。
// 边界：不持有会话令牌，不负责前端排期定时器或弹窗呈现；图片相对路径解析留给前端结合 ServerAddress 完成。
// 逻辑流：1. 经 DoJSON 请求 /client/community/banners => 2. 校验 serverTime 与可选 nextChangeAt 为合法 UTC 时间 => 3. 逐条过滤非法动作与不安全链接 => 4. 保证 Items 非 nil 后返回。

import (
	"bytes"
	"context"
	"encoding/json"
	"math/big"
	"net/url"
	"strings"
	"time"

	api "DysonSphereBox/apiDefinition/community"
	"DysonSphereBox/core/request"
)

// QueryBanners 查询社区首页当前生效的轮播列表及下一次排期边界。
// 职责：发送鉴权轮播请求并执行基础协议与外链安全校验。
// 使用：service/community.CommunityService.Banners 调用；排期到点或目标失效时传入 Force=true。
// 边界：单条轮播字段不合规时丢弃该条而不阻塞其余合法轮播；serverTime 非法视为协议无效。
func QueryBanners(ctx context.Context, input api.BannerRequest) (api.BannerListResult, error) {
	var age time.Duration
	result, err := DoJSON[api.BannerListResult](ctx, api.BannersAPI, request.Input{
		SessionKey:   input.SessionKey,
		Force:        input.Force,
		SnapshotOnly: input.SnapshotOnly, SnapshotAge: &age, SnapshotEqual: equalBannerViews,
	})
	if err != nil {
		return api.BannerListResult{}, err
	}
	if _, err := parseBannerUTC(result.ServerTime); err != nil {
		return api.BannerListResult{}, failure("requestFailed", "社区轮播服务器时间格式无效")
	}
	if result.NextChangeAt != nil {
		if _, err := parseBannerUTC(*result.NextChangeAt); err != nil {
			result.NextChangeAt = nil
		}
	}

	validItems := make([]api.BannerItem, 0, len(result.Items))
	for _, item := range result.Items {
		normalized, ok := sanitizeBannerItem(item)
		if ok {
			validItems = append(validItems, normalized)
		}
	}
	result.SnapshotAgeMs = max(0, age.Milliseconds())
	result.Items = validItems
	return result, nil
}

// 职责：对比轮播条目与排期；使用：后台重验判断是否发布更新；边界：服务端当前时间仅用于在读取时校准排期。
func equalBannerViews(previous, current []byte) bool {
	type view struct {
		Items        json.RawMessage `json:"items"`
		NextChangeAt json.RawMessage `json:"nextChangeAt"`
	}
	var oldView, newView view
	if json.Unmarshal(previous, &oldView) != nil || json.Unmarshal(current, &newView) != nil {
		return bytes.Equal(previous, current)
	}
	return bytes.Equal(oldView.Items, newView.Items) && bytes.Equal(oldView.NextChangeAt, newView.NextChangeAt)
}

// sanitizeBannerItem 校验并规范化单条轮播数据。
// 职责：核对必填标识、标题、图片地址形态、可选窗口及动作目标合法性。
// 使用：QueryBanners 过滤服务端返回的轮播数组时调用。
// 边界：协议相对地址或带凭据的链接一律拒绝；动作类型无效或缺少目标字段的条目会被过滤。
func sanitizeBannerItem(item api.BannerItem) (api.BannerItem, bool) {
	item.Title = strings.TrimSpace(item.Title)
	item.Subtitle = strings.TrimSpace(item.Subtitle)
	item.ImageURL = strings.TrimSpace(item.ImageURL)
	item.Kind = strings.TrimSpace(item.Kind)
	if item.ID == 0 || item.Title == "" || !isSafeBannerImageURL(item.ImageURL) {
		return api.BannerItem{}, false
	}
	switch item.Kind {
	case "news", "event", "promotion", "featured":
	default:
		item.Kind = "news"
	}
	if item.PublishedAt != "" {
		if _, err := parseBannerUTC(item.PublishedAt); err != nil {
			item.PublishedAt = ""
		}
	}
	if item.StartsAt != nil {
		if _, err := parseBannerUTC(*item.StartsAt); err != nil {
			item.StartsAt = nil
		}
	}
	if item.EndsAt != nil {
		if _, err := parseBannerUTC(*item.EndsAt); err != nil {
			item.EndsAt = nil
		}
	}

	action, ok := sanitizeBannerAction(item.Action)
	if !ok {
		return api.BannerItem{}, false
	}
	item.Action = action
	return item, true
}

// sanitizeBannerAction 按动作契约核验跳转目标并清理无关冗余字段。
// 职责：核验帖子、公告、活动与外链动作的对应目标。
// 使用：sanitizeBannerItem 调用。
// 边界：不支持的动作类型或非 HTTPS 外链直接判定无效。
func sanitizeBannerAction(action api.BannerAction) (api.BannerAction, bool) {
	switch strings.TrimSpace(action.Type) {
	case "none":
		return api.BannerAction{Type: "none"}, true
	case "post":
		if action.PostID == 0 {
			return api.BannerAction{}, false
		}
		return api.BannerAction{Type: "post", PostID: action.PostID}, true
	case "announcement":
		id := strings.TrimSpace(action.AnnouncementID)
		if !isPositiveDecimalID(id) {
			return api.BannerAction{}, false
		}
		return api.BannerAction{Type: "announcement", AnnouncementID: id}, true
	case "activity":
		if !activitySlugPattern.MatchString(action.ActivitySlug) {
			return api.BannerAction{}, false
		}
		return api.BannerAction{Type: "activity", ActivitySlug: action.ActivitySlug}, true
	case "url":
		target := strings.TrimSpace(action.URL)
		if !isSafeHTTPSURL(target) {
			return api.BannerAction{}, false
		}
		return api.BannerAction{Type: "url", URL: target}, true
	default:
		return api.BannerAction{}, false
	}
}

// parseBannerUTC 解析协议约定的 UTC RFC3339 时间字符串。
// 职责：校验时间格式合法且时区偏移为零。
// 使用：QueryBanners 与 sanitizeBannerItem 校验时间字段时调用。
// 边界：拒绝非 UTC 偏移时间。
func parseBannerUTC(raw string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, err
	}
	_, offset := parsed.Zone()
	if offset != 0 {
		return time.Time{}, failure("requestFailed", "轮播时间必须为 UTC")
	}
	return parsed, nil
}

// isSafeBannerImageURL 校验轮播封面地址是否符合契约约束。
// 职责：允许相对路径（前端按 ServerAddress 解析）或无内嵌凭据的完整 HTTPS URL。
// 使用：sanitizeBannerItem 校验 ImageURL 时调用。
// 边界：拒绝空值、协议相对地址（//）、带凭据 URL、javascript:/data: 伪协议以及非 HTTPS 的绝对地址。
func isSafeBannerImageURL(raw string) bool {
	if raw == "" || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\r\n") {
		return false
	}
	if strings.Contains(raw, "://") {
		return isSafeHTTPSURL(raw)
	}
	parsed, err := url.Parse(raw)
	return err == nil && parsed != nil && parsed.Scheme == "" && parsed.Host == "" && parsed.User == nil
}

// isSafeHTTPSURL 校验外部地址是否为带主机名且无内嵌凭据的完整 HTTPS URL。
// 职责：防止 javascript:、http: 或携带账号密码的危险链接进入界面与系统浏览器。
// 使用：sanitizeBannerAction 与 isSafeBannerImageURL 调用。
// 边界：要求 scheme 严格为 https 且 Host 非空、User 为 nil。
func isSafeHTTPSURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "https") && parsed.Host != "" && parsed.User == nil
}

// isPositiveDecimalID 校验正整数十进制字符串标识。
// 职责：在不丢失 64 位整数精度的前提下校验公告 ID。
// 使用：sanitizeBannerAction 校验 AnnouncementID 时调用。
// 边界：拒绝前导零、负号或非数字字符。
func isPositiveDecimalID(raw string) bool {
	n, ok := new(big.Int).SetString(raw, 10)
	return ok && n.Sign() > 0 && n.String() == raw
}
