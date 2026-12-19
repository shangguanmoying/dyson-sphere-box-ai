package system

// AccountSessionRuntimeEvent 通知前端重新读取本地会话。
// 职责：同步账号状态变化；使用：Wails 按原因、提示两个字符串广播；边界：事件不承载凭据或用户资料。
const AccountSessionRuntimeEvent = "system:accountSession"

// 会话变更原因供桌面订阅方区分过期、改密、切服、退出和首次验证。
const (
	AccountSessionChangeExpired          = "expired"
	AccountSessionChangePasswordRequired = "passwordRequired"
	AccountSessionChangeSwapped          = "serverSwapped"
	AccountSessionChangeCleared          = "cleared"
	AccountSessionChangeVerified         = "verified"
)
