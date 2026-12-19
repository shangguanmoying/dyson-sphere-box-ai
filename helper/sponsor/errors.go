package sponsor

// 文件职责：构造赞助 helper 返回给前端的结构化错误契约，包含限频冷却秒数。
// 使用：helper/sponsor 在网络失败、鉴权失效、限频或业务错误时生成统一 JSON 错误文本。
// 边界：不暴露账号凭据、服务器堆栈或未清洗的底层传输细节。

import "encoding/json"

// requestError 描述返回给 Wails 前端的赞助模块结构化错误。
// 职责：携带稳定错误原因码、可读中文提示及可选的 429 认领冷却秒数。
// 使用：由 failure 与 rateLimitedFailure 构造，经 Wails 错误通道传递给前端解析。
// 边界：Reason 仅取约定小写驼峰枚举值，RetryAfterSeconds 仅在 rateLimited 时非零。
type requestError struct {
	// Reason 职责：稳定错误码（unauthorized/passwordRequired/stale/unsupported/rateLimited/unavailable/businessFailed/timeout/canceled/invalid/requestFailed）；使用：前端错误分支；边界：非空小写驼峰标识。
	Reason string `json:"reason"`
	// Message 职责：用户可读中文错误提示；使用：赞助卡片内联提示文案；边界：脱敏文案。
	Message string `json:"message"`
	// RetryAfterSeconds 职责：认领限频冷却秒数；使用：前端认领按钮倒计时；边界：仅在 Reason 为 rateLimited 时大于 0。
	RetryAfterSeconds int64 `json:"retryAfterSeconds,omitempty"`
}

// Error 将结构化赞助错误序列化为 JSON 字符串。
// 职责：实现标准 error 接口以便跨 Wails IPC 保留 Reason、Message 与 RetryAfterSeconds。
// 使用：Go 错误返回链路自动调用。
// 边界：序列化失败时回退返回纯 Message 文本。
func (err *requestError) Error() string {
	raw, marshalErr := json.Marshal(err)
	if marshalErr != nil {
		return err.Message
	}
	return string(raw)
}

// failure 构造普通赞助结构化错误。
// 职责：统一收口 helper/sponsor 各类非限频错误实例创建。
// 使用：request.go 与 sponsor.go 的失败分支调用。
// 边界：调用方应提供明确中文提示文案。
func failure(reason, message string) error {
	return &requestError{Reason: reason, Message: message}
}

// rateLimitedFailure 构造携带重试等待秒数的认领限频结构化错误。
// 职责：封装服务端 HTTP 429 返回的限频原因、提示与冷却秒数。
// 使用：request.go 映射 429 认领限频响应时调用。
// 边界：retryAfterSeconds 非正时归零，由前端按默认文案提示。
func rateLimitedFailure(message string, retryAfterSeconds int64) error {
	if retryAfterSeconds < 0 {
		retryAfterSeconds = 0
	}
	return &requestError{
		Reason:            "rateLimited",
		Message:           message,
		RetryAfterSeconds: retryAfterSeconds,
	}
}
