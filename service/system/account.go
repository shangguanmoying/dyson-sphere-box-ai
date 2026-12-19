package system

// 文件职责：提供账号认证与资料相关的 Wails 服务。
// 使用：前端账号弹窗与主布局通过生成绑定调用；请求由客户端后端经 core.GLOBAL.ServerClient 发往应用服务器。
// 边界：只暴露账号能力并编排 helper；token 由后端保存，不返回给前端，前端不直接请求服务器。

import (
	"context"

	systemAPI "DysonSphereBox/apiDefinition/system"
	accountHelper "DysonSphereBox/helper/system/account"
)

// AccountService 提供前端可调用的账号能力。
// 职责：转发验证码、注册、登录、资料、改密与注销请求，并暴露本地会话状态。
// 使用：RegisterServices 绑定给前端 services/account.ts。
// 边界：注册时不访问数据库或网络；服务器地址来自全局 HTTP 客户端。
type AccountService struct {
	// DatabaseReady 由桌面入口在绑定前设置，迁移与服务器初始化完成后关闭。
	DatabaseReady <-chan struct{}
}

// waitForDatabase 职责：同步账号入口与启动初始化；使用：所有绑定方法；边界：独立构造时沿用已有配置。
func (service *AccountService) waitForDatabase() {
	if service.DatabaseReady != nil {
		<-service.DatabaseReady
	}
}

// UploadAvatar 职责：上传选中图片并返回服务器已保存的当前用户。
// 使用：资料页选图后经 Wails 调用，helper 负责限长、内容校验与 multipart 传输。
// 边界：token 留在后端；失败不更改本地账号资料，成功才记录头像更新日志。
func (service *AccountService) UploadAvatar(fileName, contentBase64 string) (*systemAPI.AccountUser, error) {
	service.waitForDatabase()
	user, err := accountHelper.UploadAvatar(context.Background(), fileName, contentBase64)
	if err == nil {
		accountHelper.RecordStateChange("avatarUpdated", "账号头像上传并保存完成")
	}
	return user, err
}

// GetCaptcha 获取一次性验证码。
// 职责：返回验证码图片、ID 与登录是否需要验证码。
// 使用：账号弹窗打开、切换模式或提交后刷新。
// 边界：公开接口，不携带 token。
func (service *AccountService) GetCaptcha() (*systemAPI.AccountCaptcha, error) {
	service.waitForDatabase()
	return accountHelper.Captcha(context.Background())
}

// Register 注册账号。
// 职责：创建账号并返回新用户。
// 使用：账号弹窗注册提交时调用。
// 边界：注册成功不会自动登录。
func (service *AccountService) Register(payload systemAPI.AccountRegisterRequest) (*systemAPI.AccountUser, error) {
	service.waitForDatabase()
	user, err := accountHelper.Register(context.Background(), payload)
	if err == nil {
		accountHelper.RecordStateChange("registered", "账号注册完成")
	}
	return user, err
}

// Login 登录账号。
// 职责：登录并在后端保存 token，返回用户与强制改密状态。
// 使用：账号弹窗登录提交时调用。
// 边界：返回值不包含 token。
func (service *AccountService) Login(payload systemAPI.AccountLoginRequest) (*systemAPI.AccountLoginResult, error) {
	service.waitForDatabase()
	result, err := accountHelper.Login(context.Background(), payload)
	if err == nil {
		accountHelper.RecordStateChange("loggedIn", "账号登录状态已保存")
	}
	return result, err
}

// GetCurrentUser 获取当前登录用户。
// 职责：用已保存 token 拉取用户资料。
// 使用：启动恢复会话、登录后刷新资料时调用。
// 边界：token 失效（401）时后端清除会话并返回错误。
func (service *AccountService) GetCurrentUser() (*systemAPI.AccountUser, error) {
	service.waitForDatabase()
	return accountHelper.CurrentUser(context.Background())
}

// SetSelfInfo 修改当前用户资料。
// 职责：部分更新昵称、头像与手机号。
// 使用：账号资料编辑时调用。
// 边界：省略或 null 不更新；空字符串可清除头像和手机号；邮箱验证走首次绑定入口。
func (service *AccountService) SetSelfInfo(payload systemAPI.AccountSelfInfoRequest) error {
	service.waitForDatabase()
	err := accountHelper.SetSelfInfo(context.Background(), payload)
	if err == nil {
		accountHelper.RecordStateChange("profileUpdated", "账号资料更新完成")
	}
	return err
}

// SetSelfSetting 覆盖保存个人界面配置。
// 职责：整体保存 originSetting。
// 使用：需要保存账号级界面配置时调用。
// 边界：调用方负责先读取并合并。
func (service *AccountService) SetSelfSetting(settings map[string]interface{}) error {
	service.waitForDatabase()
	return accountHelper.SetSelfSetting(context.Background(), settings)
}

// ChangePassword 修改当前账号密码。
// 职责：校验旧密码并设置新密码。
// 使用：账号弹窗改密提交时调用。
// 边界：成功后调用方应调用 Logout 并重新登录。
func (service *AccountService) ChangePassword(payload systemAPI.AccountChangePasswordRequest) error {
	service.waitForDatabase()
	err := accountHelper.ChangePassword(context.Background(), payload)
	if err == nil {
		accountHelper.RecordStateChange("passwordChanged", "账号密码修改完成")
	}
	return err
}

// Logout 注销当前账号。
// 职责：作废服务端 token 并清除本地会话。
// 使用：用户退出登录或改密后调用。
// 边界：服务端请求失败时本地会话仍已清除。
func (service *AccountService) Logout() error {
	service.waitForDatabase()
	err := accountHelper.Logout(context.Background())
	if err == nil {
		accountHelper.RecordStateChange("loggedOut", "账号注销完成")
	}
	return err
}

// SyncSession 同步当前账号会话与用户资料。
// 职责：验证已保存 token、获取并缓存用户资料，返回包含会话阶段与用户的统一快照。
// 使用：前端启动引导、账号弹窗打开、登录完成和资料更新后统一调用；force 为 true 时强制刷新服务器资料。
// 边界：网络异常保留 token 并返回 offline；服务器拒绝 token 时返回 expired；不向前端返回 token。
func (service *AccountService) SyncSession(force bool) (*systemAPI.AccountSessionSnapshot, error) {
	service.waitForDatabase()
	return accountHelper.SyncSession(context.Background(), force)
}

// GetSessionState 返回本地会话状态。
// 职责：告知前端基础设施、token、验证、改密状态与缓存用户。
// 使用：前端在轻量同步时调用；需要远程验证时改用 SyncSession。
// 边界：不访问网络，不保证 token 仍被服务器接受。
func (service *AccountService) GetSessionState() systemAPI.AccountSessionState {
	service.waitForDatabase()
	return accountHelper.SessionState()
}

// SendEmailCode 职责：发送注册或重置用邮箱验证码；使用：匿名账号表单；边界：回执只报告倒计时。
func (service *AccountService) SendEmailCode(payload systemAPI.AccountSendEmailCodeRequest) (*systemAPI.AccountEmailCodeReceipt, error) {
	service.waitForDatabase()
	return accountHelper.SendEmailCode(context.Background(), payload)
}

// ResetPassword 职责：通过已发送的邮箱验证码重置密码；使用：忘记密码表单；边界：成功后记录操作结果，不登录。
func (service *AccountService) ResetPassword(payload systemAPI.AccountResetPasswordRequest) error {
	service.waitForDatabase()
	err := accountHelper.ResetPassword(context.Background(), payload)
	if err == nil {
		accountHelper.RecordStateChange("passwordReset", "账号邮箱重置密码完成")
	}
	return err
}

// SendBindEmailCode 职责：发送首次绑定邮箱验证码；使用：已登录账号资料表单；边界：验证对象是当前账号和请求邮箱。
func (service *AccountService) SendBindEmailCode(payload systemAPI.AccountSendBindEmailCodeRequest) (*systemAPI.AccountEmailCodeReceipt, error) {
	service.waitForDatabase()
	return accountHelper.SendBindEmailCode(context.Background(), payload)
}

// BindEmail 职责：首次绑定邮箱并返回最新用户；使用：账号资料提交邮箱验证码；边界：只更新原会话，操作日志不含邮箱。
func (service *AccountService) BindEmail(payload systemAPI.AccountBindEmailRequest) (*systemAPI.AccountUser, error) {
	service.waitForDatabase()
	user, err := accountHelper.BindEmail(context.Background(), payload)
	if err == nil {
		accountHelper.RecordStateChange("emailBound", "账号首次绑定邮箱完成")
	}
	return user, err
}
