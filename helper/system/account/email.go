package account

// 文件职责：负责邮箱发码、首次绑定和邮箱重置密码的账号请求。
// 使用：AccountService 的邮箱方法以及注册流程。
// 边界：认证和传输复用共享适配器，验证码与密码仅用于本次提交。

import (
	"context"
	"strings"

	api "DysonSphereBox/apiDefinition"
	systemAPI "DysonSphereBox/apiDefinition/system"
	"DysonSphereBox/core/request"
)

// SendEmailCode 职责：请求匿名邮箱验证码；使用：注册与重置密码表单；边界：图形验证码必填，回执不揭示账号状态。
func SendEmailCode(ctx context.Context, payload systemAPI.AccountSendEmailCodeRequest) (*systemAPI.AccountEmailCodeReceipt, error) {
	if payload.Purpose != systemAPI.AccountEmailCodePurposeRegister && payload.Purpose != systemAPI.AccountEmailCodePurposeReset {
		return nil, &accountRequestError{Reason: systemAPI.AccountReasonInvalidRequest, Message: "邮箱验证码用途无效。"}
	}
	payload.Email = normalizeEmail(payload.Email)
	payload.CaptchaID = strings.TrimSpace(payload.CaptchaID)
	payload.Captcha = strings.TrimSpace(payload.Captcha)
	if payload.Email == "" {
		return nil, emailReasonFailure(systemAPI.AccountReasonInvalidEmail, 0)
	}
	if payload.CaptchaID == "" || payload.Captcha == "" {
		return nil, emailReasonFailure(systemAPI.AccountReasonInvalidCaptcha, 0)
	}
	return sendEmailCode(ctx, systemAPI.EmailCodeAPI, payload)
}

// ResetPassword 职责：通过邮箱验证码设置新密码；使用：忘记密码表单；边界：无需旧密码，成功后仍需由用户登录。
func ResetPassword(ctx context.Context, payload systemAPI.AccountResetPasswordRequest) error {
	payload.Email = normalizeEmail(payload.Email)
	payload.EmailCode = strings.TrimSpace(payload.EmailCode)
	if err := validateEmailCode(payload.Email, payload.EmailCode); err != nil {
		return err
	}
	if payload.NewPassword == "" {
		return &accountRequestError{Reason: systemAPI.AccountReasonInvalidPassword, Message: "请输入新密码。"}
	}
	_, err := accountRequest[struct{}](ctx, systemAPI.ResetPasswordAPI, request.Input{Payload: payload})
	return err
}

// SendBindEmailCode 职责：为已登录用户发首次绑定验证码；使用：个人资料邮箱表单；边界：只向服务端发送规范化邮箱。
func SendBindEmailCode(ctx context.Context, payload systemAPI.AccountSendBindEmailCodeRequest) (*systemAPI.AccountEmailCodeReceipt, error) {
	payload.Email = normalizeEmail(payload.Email)
	if payload.Email == "" {
		return nil, emailReasonFailure(systemAPI.AccountReasonInvalidEmail, 0)
	}
	return sendEmailCode(ctx, systemAPI.UserEmailCodeAPI, payload)
}

// BindEmail 职责：首次验证并绑定当前账号邮箱；使用：个人资料提交验证码；边界：仅原会话接纳验证邮箱与用户资料。
// 逻辑流：1. 校验输入并固定原会话 => 2. 由服务端验证邮箱 => 3. 核对账号和邮箱 => 4. 原子更新会话投影。
func BindEmail(ctx context.Context, payload systemAPI.AccountBindEmailRequest) (*systemAPI.AccountUser, error) {
	payload.Email = normalizeEmail(payload.Email)
	payload.EmailCode = strings.TrimSpace(payload.EmailCode)
	if err := validateEmailCode(payload.Email, payload.EmailCode); err != nil {
		return nil, err
	}
	access, err := ServerRequests().Capture(systemAPI.BindEmailAPI, "")
	if err != nil {
		return nil, accountFailure(systemAPI.BindEmailAPI, err)
	}
	result, err := accountRequest[systemAPI.AccountBindEmailData](ctx, systemAPI.BindEmailAPI, request.Input{Session: &access, Payload: payload})
	if err != nil {
		return nil, err
	}
	user := &result.User
	if user.ID == 0 || user.VerifiedEmail == nil || normalizeEmail(*user.VerifiedEmail) != payload.Email {
		return nil, &accountRequestError{Reason: "invalidData", Message: "服务器未返回有效的已验证邮箱。"}
	}
	verifiedEmail := payload.Email
	user.Email, user.VerifiedEmail = verifiedEmail, &verifiedEmail
	if err := projectProfile(access, user.ID, func() { setSessionUser(user) }); err != nil {
		return nil, accountFailure(systemAPI.BindEmailAPI, &request.Error{Kind: request.Stale})
	}
	return cloneAccountUser(user), nil
}

// 职责：执行发码并核对时间回执；使用：匿名和已登录发码入口复用；边界：回执缺失时不虚构倒计时。
func sendEmailCode(ctx context.Context, endpoint *api.ApiDesc, payload any) (*systemAPI.AccountEmailCodeReceipt, error) {
	receipt, err := accountRequest[systemAPI.AccountEmailCodeReceipt](ctx, endpoint, request.Input{Payload: payload})
	if err != nil {
		return nil, err
	}
	if receipt.ExpiresInSeconds <= 0 || receipt.RetryAfterSeconds <= 0 {
		return nil, &accountRequestError{Reason: "invalidData", Message: "服务器未返回有效的邮箱验证码回执。"}
	}
	return &receipt, nil
}

// 职责：归一化邮箱；使用：所有邮箱接口的请求准备；边界：邮箱归属与实际格式由服务端验证。
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// 职责：核对必填邮箱与六位数字码；使用：注册、绑定和重置；边界：仅检查输入，不判断验证码是否有效。
func validateEmailCode(email, code string) error {
	if email == "" {
		return emailReasonFailure(systemAPI.AccountReasonInvalidEmail, 0)
	}
	if len(code) != 6 || strings.ContainsFunc(code, func(char rune) bool { return char < '0' || char > '9' }) {
		return emailReasonFailure(systemAPI.AccountReasonInvalidEmailCode, 0)
	}
	return nil
}
