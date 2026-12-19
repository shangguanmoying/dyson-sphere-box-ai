package account

// 文件职责：把共享请求适配器的结果转换为账号模块的结构化提示与诊断。
// 使用：账号、验证码和资料 helper 共用。
// 边界：只采用已知业务原因和本地提示，服务端错误原文与请求载荷不进入诊断或 Wails。

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	api "DysonSphereBox/apiDefinition"
	systemAPI "DysonSphereBox/apiDefinition/system"
	"DysonSphereBox/core/request"
)

// 职责：执行账号请求并归一化失败；使用：账号 helper 调用；边界：诊断仅记录脱敏字段。
func accountRequest[T any](ctx context.Context, desc *api.ApiDesc, input request.Input) (T, error) {
	result, err := request.Do[T](ctx, ServerRequests(), desc, input)
	if err == nil || errors.Is(err, errLogoutWithoutToken) {
		return result, err
	}
	failure := accountFailure(desc, err)
	recordRequestFailure(desc.Method, desc.URL, "accountResponse", failure)
	return result, failure
}

// accountRequestError 职责：携带 Wails 可解析的错误与 Go 请求分类；使用：账号请求失败；边界：cause 不包含服务端正文。
type accountRequestError struct {
	// Reason 职责：提供稳定错误原因；使用：界面按条件提示；边界：只发送已知枚举。
	Reason string `json:"reason,omitempty"`
	// Message 职责：提供用户提示；使用：前端展示与会话快照；边界：由 Go 提供的本地文案。
	Message string `json:"message"`
	// RetryAfterSeconds 职责：提供限频冷却时间；使用：前端发码倒计时；边界：非正数省略。
	RetryAfterSeconds int64 `json:"retryAfterSeconds,omitempty"`
	// 职责：保留失败分类；使用：会话归类与诊断；边界：不保留远端原文和业务数据。
	cause *request.Error
}

// Error 职责：序列化 Wails 错误；使用：IPC 错误通道；边界：仅序列化脱敏字段。
func (err *accountRequestError) Error() string {
	payload, marshalErr := json.Marshal(err)
	if marshalErr != nil {
		return err.Message
	}
	return string(payload)
}

// PlainMessage 职责：读取本地纯文本提示；使用：会话快照及内部诊断；边界：不包含 Wails JSON 外壳。
func (err *accountRequestError) PlainMessage() string { return err.Message }

// Unwrap 职责：提供已清洗的底层错误分类；使用：会话同步区分失效或迟到；边界：无传输阶段时返回 nil。
func (err *accountRequestError) Unwrap() error {
	if err.cause == nil {
		return nil
	}
	return err.cause
}

// 职责：取得账号错误的可读文本；使用：SyncSession 失败快照；边界：未知错误使用本地通用提示。
func accountErrorMessage(err error) string {
	var failure *accountRequestError
	if errors.As(err, &failure) {
		return failure.PlainMessage()
	}
	return "账号请求失败，请稍后重试。"
}

// 职责：把请求失败映射为固定提示和安全元数据；使用：账号 HTTP 与会话入口；边界：未知原因不透传服务端原文。
func accountFailure(desc *api.ApiDesc, err error) *accountRequestError {
	failure := &accountRequestError{Reason: "requestFailed", Message: "账号请求失败，请稍后重试。"}
	if errors.Is(err, context.DeadlineExceeded) {
		failure.Reason, failure.Message = "timeout", "账号请求超时，请稍后重试。"
	} else if errors.Is(err, context.Canceled) {
		failure.Reason, failure.Message = "canceled", "账号请求已取消。"
	}
	detail := request.Details(err)
	if detail == nil {
		return failure
	}
	if detail.Code == systemAPI.AccountCodeBusinessFailed || detail.Status == http.StatusTooManyRequests {
		var payload struct {
			// Reason 职责：读取协议失败原因；使用：本地枚举匹配；边界：未知内容不发布。
			Reason string `json:"reason"`
			// RetryAfterSeconds 职责：读取限流等待秒数；使用：客户端倒计时；边界：只在限频时发布。
			RetryAfterSeconds int64 `json:"retryAfterSeconds"`
		}
		if json.Unmarshal(detail.Data, &payload) != nil {
			payload.Reason, payload.RetryAfterSeconds = "", 0
		}
		if detail.Status == http.StatusTooManyRequests {
			payload.Reason = systemAPI.AccountReasonRateLimited
		}
		if known := emailReasonFailure(payload.Reason, payload.RetryAfterSeconds); known != nil {
			failure = known
		}
	}
	failure.cause = &request.Error{Kind: detail.Kind, Status: detail.Status, Code: detail.Code, Protocol: detail.Protocol}
	switch detail.Kind {
	case request.Unavailable:
		failure.Reason, failure.Message = "unavailable", "服务器连接尚未初始化。"
	case request.Unauthorized, request.AuthRequired:
		failure.Reason, failure.Message = "unauthorized", "登录已失效，请重新登录。"
	case request.PasswordRequired:
		failure.Reason, failure.Message = "passwordRequired", "请先修改账号密码。"
	case request.Stale:
		failure.Reason, failure.Message = "stale", "账号会话或服务器已切换，请重试。"
	case request.TransportFailed:
		failure.Reason, failure.Message = "transport", "无法连接账号服务器，请稍后重试。"
	case request.ReadFailed:
		failure.Reason, failure.Message = "readFailed", "账号响应读取失败或超过 4 MiB。"
	case request.InvalidEnvelope:
		failure.Reason, failure.Message = "invalidEnvelope", "账号响应格式无效。"
	case request.InvalidData:
		failure.Reason, failure.Message = "invalidData", "账号响应字段格式无效。"
	case request.InvalidInput:
		failure.Reason, failure.Message = systemAPI.AccountReasonInvalidRequest, "账号请求参数无效。"
	case request.BusinessFailed:
		if failure.Reason == "requestFailed" && desc == systemAPI.LoginAPI {
			failure.Message = "登录失败，请检查账号、密码和图形验证码。"
		}
	}
	return failure
}

// 职责：将协议邮箱错误映射到脱敏中文提示；使用：本地输入校验和 HTTP 业务失败；边界：未知原因返回 nil。
func emailReasonFailure(reason string, retryAfter int64) *accountRequestError {
	failure := &accountRequestError{Reason: reason}
	switch reason {
	case systemAPI.AccountReasonInvalidRequest:
		failure.Message = "账号请求参数无效，请检查后重试。"
	case systemAPI.AccountReasonInvalidEmail:
		failure.Message = "邮箱格式无效，请检查后重试。"
	case systemAPI.AccountReasonEmailBindingRequired:
		failure.Message = "请先完成当前账号的邮箱绑定。"
	case systemAPI.AccountReasonUsernameInUse:
		failure.Message = "该用户名已被使用。"
	case systemAPI.AccountReasonInvalidPassword:
		failure.Message = "密码不符合安全要求，请修改后重试。"
	case systemAPI.AccountReasonEmailAlreadyBound:
		failure.Message = "当前账号已绑定邮箱。"
	case systemAPI.AccountReasonEmailInUse:
		failure.Message = "该邮箱已被使用。"
	case systemAPI.AccountReasonInvalidEmailCode:
		failure.Message = "邮箱验证码无效或已过期，请重试。"
	case systemAPI.AccountReasonInvalidCaptcha:
		failure.Message = "图形验证码无效，请刷新后重试。"
	case systemAPI.AccountReasonEmailUnavailable:
		failure.Message = "邮箱不可用，请核对地址后重试。"
	case systemAPI.AccountReasonRateLimited:
		failure.Message = "操作过于频繁，请稍后重试。"
		failure.RetryAfterSeconds = max(0, retryAfter)
	default:
		return nil
	}
	return failure
}
