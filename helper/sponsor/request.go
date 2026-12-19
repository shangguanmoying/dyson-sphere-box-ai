package sponsor

// 文件职责：将赞助玩家接口接入全局盒子服务器请求适配器并收敛结构化错误映射。
// 使用：helper/sponsor/sponsor.go 通过 DoJSON 发起已验证会话请求。
// 边界：不持有账号令牌或缓存赞助状态，所有错误均收敛为前端可稳定处理的 requestError。
// 逻辑流：1. 复用 account.ServerRequests() 发送请求 => 2. 成功时直接返回解码结果 => 3. 失败时区分取消、超时、404 不支持、429 认领限频、鉴权失效、会话不可用与普通业务错误后返回结构化错误。

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	api "DysonSphereBox/apiDefinition"
	"DysonSphereBox/core/request"
	"DysonSphereBox/core/requestcache"
	"DysonSphereBox/helper/system/account"
)

// sponsorErrorPayload 描述服务端在 429 认领限频或会话不可用响应中附带的错误 data 字段。
// 职责：安全解码 reason 与 retryAfterSeconds 供错误映射层使用。
// 使用：sponsorRequestFailure 解析 detail.Data 时使用。
// 边界：解析失败不影响主错误提示返回。
type sponsorErrorPayload struct {
	// Reason 职责：服务端细化原因标识（如 rateLimited、unavailable）；使用：识别特殊业务态；边界：可为空。
	Reason string `json:"reason"`
	// RetryAfterSeconds 职责：认领限频冷却秒数；使用：回传前端启动倒计时；边界：非负整数。
	RetryAfterSeconds int64 `json:"retryAfterSeconds"`
}

// resolveRequestAdapter 返回赞助请求默认使用的盒子服务器请求适配器。
// 职责：默认返回全局账号请求适配器，测试时可替换为隔离的本地模拟适配器。
// 使用：DoJSON 发起请求时调用。
// 边界：生产运行期不得修改该变量。
var resolveRequestAdapter = account.ServerRequests

// DoJSON 执行赞助接口描述并解码业务响应数据。
// 职责：复用全局 ServerRequests 适配器完成鉴权、令牌续期、外壳校验与会话隔离。
// 使用：helper/sponsor 内部 Verify、CreateCheckout、ClaimOrder 调用。
// 边界：所有底层错误均经 sponsorRequestFailure 映射为稳定前端错误。
func DoJSON[T any](ctx context.Context, desc *api.ApiDesc, input request.Input) (T, error) {
	result, err := request.Do[T](ctx, resolveRequestAdapter(), desc, input)
	if err != nil {
		return result, sponsorRequestFailure(err)
	}
	return result, nil
}

// sponsorRequestFailure 将请求管道错误映射为赞助前端可处理的稳定错误。
// 职责：区分取消、超时、鉴权失效、强制改密、旧服务器 404、429 认领限频与业务失败。
// 使用：DoJSON 错误返回路径调用。
// 边界：由于赞助接口启用了 RenewOnHTTPError，404 非 JSON 响应可能表现为 InvalidEnvelope 且 Status=404，同样按 unsupported 处理而不误判为格式错误。
func sponsorRequestFailure(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return failure("timeout", "赞助服务请求超时，请稍后重试")
	case errors.Is(err, context.Canceled):
		return failure("canceled", "赞助请求已取消")
	case errors.Is(err, requestcache.ErrInvalidated):
		return failure("requestFailed", "赞助数据已更新，请重新加载")
	}
	if detail := request.Details(err); detail != nil {
		serverMsg := strings.TrimSpace(detail.Message)
		switch detail.Kind {
		case request.AuthRequired:
			return failure("unauthorized", "请先登录并完成账号验证")
		case request.Unauthorized:
			return failure("unauthorized", "登录已失效，请重新登录")
		case request.PasswordRequired:
			return failure("passwordRequired", "请先在账号窗口修改密码")
		case request.Stale:
			return failure("stale", "账号会话或服务器已切换")
		case request.InvalidInput:
			return failure("invalid", "赞助请求参数无效")
		case request.TransportFailed:
			return failure("requestFailed", "无法连接赞助服务，请稍后重试")
		case request.ReadFailed:
			return failure("requestFailed", "赞助响应读取失败，请稍后重试")
		case request.InvalidEnvelope, request.InvalidData:
			if detail.Status == http.StatusNotFound {
				return failure("unsupported", "当前服务器暂未提供赞助功能")
			}
			return failure("requestFailed", "赞助服务响应格式无效")
		case request.HTTPFailed:
			if detail.Status == http.StatusNotFound {
				return failure("unsupported", "当前服务器暂未提供赞助功能")
			}
			if detail.Status == http.StatusTooManyRequests {
				payload := decodeErrorPayload(detail.Data)
				if serverMsg == "" {
					serverMsg = "认领过于频繁，请稍后再试"
				}
				return rateLimitedFailure(serverMsg, payload.RetryAfterSeconds)
			}
			if detail.Protocol && serverMsg != "" {
				return failure("requestFailed", serverMsg)
			}
			return failure("requestFailed", "赞助服务暂不可用，请稍后重试")
		case request.BusinessFailed:
			payload := decodeErrorPayload(detail.Data)
			switch payload.Reason {
			case "unavailable":
				if serverMsg == "" {
					serverMsg = "会话服务暂不可用，请稍后重试"
				}
				return failure("unavailable", serverMsg)
			case "invalidInput", "invalidText", "sponsorRequired", "tributeNotAllowed":
				if serverMsg == "" {
					serverMsg = "赞助致谢设置未能保存，请检查填写内容后重试"
				}
				return failure(payload.Reason, serverMsg)
			}
			if serverMsg == "" {
				serverMsg = "赞助操作未能完成，请稍后重试"
			}
			return failure("businessFailed", serverMsg)
		}
	}
	var domain *requestError
	if errors.As(err, &domain) {
		return domain
	}
	return failure("requestFailed", "赞助请求失败，请稍后重试")
}

// decodeErrorPayload 容错解析服务端错误响应中的可选 data JSON 对象。
// 职责：提取 reason 与 retryAfterSeconds，忽略非对象或空负载。
// 使用：sponsorRequestFailure 处理 HTTPFailed 与 BusinessFailed 时调用。
// 边界：无法解析时返回零值结构，不产生额外错误。
func decodeErrorPayload(raw json.RawMessage) sponsorErrorPayload {
	if len(raw) == 0 {
		return sponsorErrorPayload{}
	}
	var payload sponsorErrorPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return sponsorErrorPayload{}
	}
	return payload
}
