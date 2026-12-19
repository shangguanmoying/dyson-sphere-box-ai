package moderation

// 文件职责：将论坛与反馈服务端的禁言拦截映射到统一 Wails 错误。
// 使用：论坛和反馈请求错误适配；边界：只转交约定中的禁言字段和本地生成的提示。

import (
	"encoding/json"
	"strings"
	"time"

	"DysonSphereBox/apiDefinition/community"
)

// UserMutedError 职责：交付机读禁言状态与友好提示；使用：Wails 拒绝回执；边界：不携带服务端原始响应。
type UserMutedError struct {
	Reason  string `json:"reason"`  // 稳定原因码 userMuted。
	Message string `json:"message"` // 提供给投稿或回复用户的中文提示。
	community.UserMutedDetails
}

// Error 职责：序列化 Wails 拒绝内容；使用：Go error 接口；边界：保留禁言详情供前端展示。
func (err *UserMutedError) Error() string {
	raw, _ := json.Marshal(err)
	return string(raw)
}

// UserMuteFailure 职责：识别统一禁言拦截；使用：论坛或反馈收到 code 7；边界：其他原因返回 nil 供领域继续映射。
func UserMuteFailure(code int, raw json.RawMessage) *UserMutedError {
	if code != 7 {
		return nil
	}
	var data struct {
		Reason string `json:"reason"`
		community.UserMutedDetails
	}
	if json.Unmarshal(raw, &data) != nil || data.Reason != "userMuted" {
		return nil
	}
	data.MuteReason = strings.TrimSpace(data.MuteReason)
	message := "当前账号处于禁言状态，暂时无法提交。"
	if data.Permanent {
		message = "当前账号已被永久禁言，无法提交。"
	} else if expiry, err := time.Parse(time.RFC3339, data.MutedUntil); err == nil {
		message = "当前账号已被禁言，解禁时间为 " + expiry.Local().Format("2006-01-02 15:04") + "。"
	}
	if data.MuteReason != "" {
		message += "禁言原因：" + data.MuteReason
	}
	return &UserMutedError{Reason: data.Reason, Message: message, UserMutedDetails: data.UserMutedDetails}
}
