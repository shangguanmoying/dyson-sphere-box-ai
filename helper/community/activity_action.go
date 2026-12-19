package community

// 文件职责：执行活动操作，验证桥接数据和服务端回执。
// 使用：由 CommunityService 调用，沿用统一请求适配器。
// 边界：仅转交指定字段，不解析业务处理器，不打印申请资料或传输异常详情。

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	api "DysonSphereBox/apiDefinition/community"
	"DysonSphereBox/core/request"
	"DysonSphereBox/helper/system/account"
)

var activityIdentifier = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,63}$`)
var activityUUID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// InvokeActivityAction 锁定发起时的会话；不自动重试，避免误用新的账号或请求号。
func InvokeActivityAction(ctx context.Context, slug, sessionKey string, input api.ActivityActionRequest) (*api.ActivityActionResult, error) {
	return invokeActivityAction(ctx, account.ServerRequests(), slug, sessionKey, input)
}

// validActivityKey 仅接受声明式字段名，拒绝原型链特殊键。
func validActivityKey(key string) bool {
	switch key {
	case "constructor", "prototype", "__proto__", "toString", "toLocaleString", "valueOf",
		"hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable":
		return false
	}
	return activityIdentifier.MatchString(key)
}

// validActivityValues 核对 Wails JSON 解码后的基本形状，列表只允许字符串或单层文本记录。
func validActivityValues(values map[string]any) bool {
	if values == nil || len(values) > 128 {
		return false
	}
	for key, value := range values {
		if !validActivityKey(key) {
			return false
		}
		switch v := value.(type) {
		case string:
		case []any:
			if len(v) > 64 {
				return false
			}
			rows := false
			for index, entry := range v {
				switch item := entry.(type) {
				case string:
					if rows {
						return false
					}
				case map[string]any:
					if (index > 0 && !rows) || len(v) > 10 || len(item) > 8 {
						return false
					}
					rows = true
					for child, text := range item {
						if _, ok := text.(string); !validActivityKey(child) || !ok {
							return false
						}
					}
				default:
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

// invokeActivityAction 校验操作载荷和页面归属，阻止缺失版本视图的回执降级。
func invokeActivityAction(ctx context.Context, adapter *request.Adapter, slug, sessionKey string, input api.ActivityActionRequest) (*api.ActivityActionResult, error) {
	if sessionKey == "" || !activitySlugPattern.MatchString(slug) || !validActivityKey(input.ActionID) ||
		strings.TrimSpace(input.Revision) == "" || !activityUUID.MatchString(input.RequestID) || !validActivityValues(input.Values) {
		return nil, failure("invalid", "请检查活动操作和填写内容。")
	}
	data, err := json.Marshal(input)
	if err != nil || len(data) > api.ActivityActionAPI.RequestLimit {
		return nil, failure("tooLarge", "填写内容过长，请精简后提交。")
	}
	result, err := request.Do[api.ActivityActionResult](ctx, adapter, api.ActivityActionAPI, request.Input{
		PathParams: api.ActivityPath{Slug: slug}, SessionKey: sessionKey, Target: slug, Payload: input,
	})
	if err != nil {
		return nil, activityActionFailure(err)
	}
	if _, ok := result.Page.Meta["page"]; !ok || result.Page.Slug != slug || result.Page.ID == 0 {
		return nil, failure("requestFailed", "无法确认操作结果，请刷新活动。")
	}
	return &result, nil
}

// activityActionFailure 仅传递约定的错误信息，不传递原始响应和认证头。
func activityActionFailure(err error) error {
	detail := request.Details(err)
	if detail == nil || detail.Kind == request.Unauthorized || detail.Kind == request.PasswordRequired || detail.Kind == request.Stale {
		return communityRequestFailure(err)
	}
	var payload requestError
	if detail.Protocol {
		_ = json.Unmarshal(detail.Data, &payload)
		payload.Message = ""
		if validActivityKey(payload.Reason) && len(detail.Message) <= 1024 {
			payload.Message = detail.Message
		}
	}
	if !validActivityKey(payload.Reason) {
		payload.Reason = map[int]string{
			http.StatusBadRequest: "invalid", http.StatusForbidden: "forbidden",
			http.StatusNotFound: "notFound", http.StatusConflict: "conflict",
			http.StatusRequestEntityTooLarge: "tooLarge", http.StatusTooManyRequests: "rateLimited",
			http.StatusServiceUnavailable: "unavailable",
		}[detail.Status]
	}
	if payload.Reason == "" {
		return communityRequestFailure(err)
	}
	payload.RetryAfterSeconds = max(payload.RetryAfterSeconds, detail.RetryAfterSeconds)
	return &payload
}
