package cocreator

// 文件职责：接入已验证账号的共创 HTTP 请求并归一化 Wails 错误。
// 使用：共创计划及账号治理服务；边界：不会打印主页正文或治理理由。

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	api "DysonSphereBox/apiDefinition"
	"DysonSphereBox/core/request"
	"DysonSphereBox/helper/system/account"
)

// Do 职责：运行共创接口并捕获会话；使用：Wails 服务；边界：在同一次会话内执行，写后可按目标失效。
func Do[T any](ctx context.Context, desc *api.ApiDesc, input request.Input) (*T, error) {
	adapter := account.ServerRequests()
	session, err := adapter.Capture(desc, "")
	if err != nil {
		return nil, requestFailure(err)
	}
	return doCaptured[T](ctx, adapter, desc, input, &session)
}

// DoOwnProfileUpdate 职责：把主页保存绑定本人账号；使用：主页写入；边界：仅失效同一会话的本人作者缓存。
func DoOwnProfileUpdate[T any](ctx context.Context, desc *api.ApiDesc, payload any) (*T, error) {
	adapter := account.ServerRequests()
	session, err := adapter.Capture(desc, "")
	if err != nil {
		return nil, requestFailure(err)
	}
	return doCaptured[T](ctx, adapter, desc, request.Input{Payload: payload, Target: session.Subject}, &session)
}

// doCaptured 职责：在捕获的会话中解码响应；使用：共创查询和写入；边界：响应外壳错误按业务原因映射。
func doCaptured[T any](ctx context.Context, adapter *request.Adapter, desc *api.ApiDesc, input request.Input, session *request.Session) (*T, error) {
	input.Session = session
	result, err := request.Do[T](ctx, adapter, desc, input)
	if err != nil {
		return nil, requestFailure(err)
	}
	return &result, nil
}

// bridgeError 职责：交付稳定原因与中文消息；使用：共创前端服务；边界：不包含原响应或请求载荷。
type bridgeError struct {
	Reason  string `json:"reason"`  // 对应协议错误码或客户端传输错误类别。
	Message string `json:"message"` // 本地中文提示。
}

// Error 职责：实现 error 接口；使用：Wails 拒绝字符串；边界：只交付桥接错误字段。
func (err *bridgeError) Error() string {
	raw, _ := json.Marshal(err)
	return string(raw)
}

// Invalid 职责：构造协议参数错误；使用：服务入参检查；边界：提示只包含字段规则。
func Invalid(message string) error {
	return &bridgeError{Reason: "invalid", Message: message}
}

// InvalidPinnedPost 职责：报告不可用置顶项；使用：主页入参检查；边界：帖子归属和公开状态由服务器校验。
func InvalidPinnedPost() error {
	return &bridgeError{Reason: "invalidPinnedPost", Message: "最多可置顶两篇本人已公开的帖子，请检查所选帖子。"}
}

// messages 职责：将已知服务端原因映射为中文；使用：响应失败；边界：未知响应使用稳定兜底。
var messages = map[string]string{
	"invalid":           "提交内容不符合要求，请检查后重试。",
	"rateLimited":       "操作过于频繁，请稍后重试。",
	"invalidPinnedPost": "最多可置顶两篇本人已公开的帖子，请检查所选帖子。",
	"forbidden":         "当前账号无权执行此操作。",
	"cannotModifySelf":  "无法对本人执行此治理操作。",
	"protectedTarget":   "目标账号受保护，无法执行此治理操作。",
	"protectedUser":     "目标账号受保护，无法执行此治理操作。",
	"notFound":          "目标账号或记录不存在。",
	"conflict":          "目标状态已变化，请刷新后重试。",
	"unavailable":       "共创或治理服务暂不可用，请稍后重试。",
	"unsupported":       "当前服务器暂未提供此共创或社区治理功能。",
	"unauthorized":      "请重新登录并完成账号验证。",
	"passwordRequired":  "请先在账号窗口修改密码。",
	"stale":             "账号会话已切换，请重试。",
	"timeout":           "请求超时，请稍后重试。",
	"canceled":          "请求已取消。",
	"requestFailed":     "连接共创或社区治理服务失败，请稍后重试。",
}

// requestFailure 职责：映射 HTTP 状态、会话与业务码；使用：共创桥；边界：先区分结构化业务 404 与旧服务器的缺失路由。
func requestFailure(err error) error {
	reason := "requestFailed"
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		reason = "timeout"
	case errors.Is(err, context.Canceled):
		reason = "canceled"
	default:
		if detail := request.Details(err); detail != nil {
			reason = failureReason(detail)
		}
	}
	return &bridgeError{Reason: reason, Message: messages[reason]}
}

// failureReason 职责：解析协议原因和通用 HTTP 状态；使用：桥接失败分支；边界：忽略未知服务端原因和文案。
func failureReason(detail *request.Error) string {
	switch detail.Kind {
	case request.AuthRequired, request.Unauthorized:
		return "unauthorized"
	case request.PasswordRequired:
		return "passwordRequired"
	case request.Stale:
		return "stale"
	case request.InvalidInput:
		return "invalid"
	}
	if detail.Code == 7 {
		var data struct {
			Reason string `json:"reason"`
		}
		if json.Unmarshal(detail.Data, &data) == nil && messages[data.Reason] != "" {
			return data.Reason
		}
	}
	switch detail.Status {
	case http.StatusNotFound:
		return "unsupported"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusTooManyRequests:
		return "rateLimited"
	case http.StatusServiceUnavailable:
		return "unavailable"
	default:
		return "requestFailed"
	}
}
