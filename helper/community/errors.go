package community

// 文件职责：构造社区首页 helper 返回给前端的结构化错误契约。
// 使用：helper/community 在网络失败、鉴权失效或协议校验异常时生成统一 JSON 错误文本。
// 边界：不暴露原始底层诊断细节、账号凭据或服务器内部堆栈。

import "encoding/json"

// requestError 描述返回给 Wails 前端的社区首页结构化错误。
// 职责：携带稳定错误原因码与可读中文提示，供前端精确区分回退与会话重置。
// 使用：由 failure 与 InvalidInput 构造，经 Wails 错误通道传递到 Vue 层。
// 边界：Reason 仅取约定枚举值，不透传未清洗的服务端内部消息。
type requestError struct {
	// Reason 职责：稳定错误码（unauthorized/passwordRequired/stale/unsupported/timeout/canceled/invalid/requestFailed）；使用：前端状态分支；边界：非空小写驼峰标识。
	Reason string `json:"reason"`
	// Message 职责：用户可读中文错误提示；使用：页面错误态或提示文案；边界：脱敏文案。
	Message           string            `json:"message"`
	FieldErrors       map[string]string `json:"fieldErrors,omitempty"`
	RetryAfterSeconds int               `json:"retryAfterSeconds,omitempty"`
}

// Error 将结构化社区错误序列化为 JSON 字符串。
// 职责：实现标准 error 接口以便跨 Wails IPC 保留 Reason 与 Message。
// 使用：Go 错误返回链路自动调用。
// 边界：序列化失败时回退返回纯 Message。
func (err *requestError) Error() string {
	raw, marshalErr := json.Marshal(err)
	if marshalErr != nil {
		return err.Message
	}
	return string(raw)
}

// failure 构造指定原因码的社区结构化错误。
// 职责：统一收口 helper/community 的错误实例创建。
// 使用：request.go 与 banners.go 失败分支调用。
// 边界：调用方应提供明确中文文案。
func failure(reason, message string) error {
	return &requestError{Reason: reason, Message: message}
}
