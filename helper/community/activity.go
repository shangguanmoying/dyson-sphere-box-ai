package community

// 文件职责：校验活动标识、读取玩家活动详情并映射可辨识的错误原因。
// 使用：社区 Wails 服务查询活动；轮播校验复用相同标识规则。
// 边界：使用已验证账号请求适配器，活动排期和对外可见性由远端处理。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"

	api "DysonSphereBox/apiDefinition/community"
	systemAPI "DysonSphereBox/apiDefinition/system"
	"DysonSphereBox/core/request"
	"DysonSphereBox/helper/system/account"
)

// activitySlugPattern 职责：统一活动标识约束；使用：详情请求和轮播目标；边界：仅接受 ASCII 小写字母、数字和中间连字符。
var activitySlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)

// QueryActivity 职责：查询指定活动；使用：CommunityService.GetActivity；边界：通过应用共享适配器捕获当前已验证会话。
func QueryActivity(ctx context.Context, slug string) (*api.ActivityPageDTO, error) {
	return queryActivity(ctx, account.ServerRequests(), slug)
}

// queryActivity 职责：核验标识并执行活动请求；使用：QueryActivity 和契约测试；边界：失败不交付正文。
func queryActivity(ctx context.Context, adapter *request.Adapter, slug string) (*api.ActivityPageDTO, error) {
	if !activitySlugPattern.MatchString(slug) {
		return nil, failure("invalid", "活动标识无效。")
	}
	result, err := request.Do[api.ActivityPageDTO](ctx, adapter, api.ActivityDetailAPI, request.Input{
		PathParams: api.ActivityPath{Slug: slug},
		Query:      url.Values{"pageVersion": {"2"}},
		Target:     slug,
	})
	if err != nil {
		return nil, activityRequestFailure(err)
	}
	if result.ID == 0 || result.Slug != slug {
		return nil, failure("requestFailed", "活动详情响应格式无效。")
	}
	if result.Meta == nil {
		result.Meta = map[string]any{}
	}
	return &result, nil
}

// activityRequestFailure 职责：区分活动不可见、旧版路由和错误参数；使用：活动详情失败处理；边界：共享会话错误保留原原因。
func activityRequestFailure(err error) error {
	if detail := request.Details(err); detail != nil {
		if detail.Protocol && detail.Code == systemAPI.AccountCodeBusinessFailed {
			var payload struct {
				Reason string `json:"reason"`
			}
			_ = json.Unmarshal(detail.Data, &payload)
			switch payload.Reason {
			case "notFound":
				return failure("notFound", "该活动已结束或下线")
			case "invalid":
				return failure("invalid", "活动标识无效。")
			case "unsupported":
				return failure("unsupported", "当前服务器暂未提供社区活动功能。")
			case "forbidden", "stale", "rateLimited", "unavailable":
				return activityActionFailure(err)
			}
		}
		switch detail.Status {
		case http.StatusNotFound:
			return failure("unsupported", "当前服务器暂未提供社区活动功能。")
		case http.StatusBadRequest:
			return failure("invalid", "活动标识无效。")
		case http.StatusServiceUnavailable:
			return failure("unavailable", "社区活动服务暂不可用，请稍后重试。")
		}
	}
	return communityRequestFailure(err)
}
