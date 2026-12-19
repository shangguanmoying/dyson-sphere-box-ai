package account

// 文件职责：捕获请求凭据并串行接纳账号响应。
// 使用：账号HTTP请求及公告复用这里的同步边界。
// 边界：token仅留Go内存；失效请求只能触达原目标，不可提交新会话副作用。

import (
	"context"
	"errors"
	"strconv"

	api "DysonSphereBox/apiDefinition"
	systemAPI "DysonSphereBox/apiDefinition/system"
	systemConstant "DysonSphereBox/constant/system"
	"DysonSphereBox/core"
	"DysonSphereBox/core/request"
)

// requestSnapshot 职责：保存请求发起时的目标、凭据、代次和取消信号；使用：HTTP全生命周期；边界：字段不返回Wails。
type requestSnapshot struct {
	generation uint64
	token      string
	tokenReady bool
	client     *core.HTTPClient
	ctx        context.Context
	detached   bool
	// verified 让可信业务响应也受改密引起的上下文更换约束。
	verified bool
}

// captureRequestLocked 职责：原子捕获凭据；使用：持会话锁的认证/注销流程；边界：只初始化取消上下文。
func captureRequestLocked() requestSnapshot {
	token, ready := tokenLocked()
	if sessionMutationState.ctx == nil {
		sessionMutationState.ctx, sessionMutationState.cancel = context.WithCancel(context.Background())
	}
	return requestSnapshot{generation: sessionMutationState.generation, token: token, tokenReady: ready, client: core.GLOBAL.ServerClient, ctx: sessionMutationState.ctx}
}

// captureRequest 职责：取得不可变请求快照；使用：普通账号请求；边界：不更改代次。
func captureRequest() requestSnapshot {
	sessionMutationState.Lock()
	defer sessionMutationState.Unlock()
	if sessionMutationState.stopping {
		return requestSnapshot{}
	}
	return captureRequestLocked()
}

// ensureRequestCurrent 职责：拒绝已退出、切号或切服请求的迟到结果；使用：账号响应准备返回前；边界：注销请求只允许触达固定旧凭据。
func ensureRequestCurrent(s requestSnapshot, action api.SessionAction) error {
	if s.detached {
		return nil
	}
	sessionMutationState.Lock()
	defer sessionMutationState.Unlock()
	// 身份复验自身可能开启改密门槛。此时代次用于作废媒体 URL，账号上下文仍属于同一次登录。
	verifySameLogin := action == api.SessionVerify && s.ctx == sessionMutationState.ctx
	if sessionMutationState.stopping || (!verifySameLogin && sessionMutationState.generation != s.generation) || core.GLOBAL.ServerClient != s.client ||
		(s.verified && sessionMutationState.verifiedCtx != s.ctx) {
		return errors.New("账号会话或服务器已切换，已丢弃旧响应。")
	}
	return nil
}

// beginLoginRequest 职责：开始登录并捕获同一代次目标；使用：Login发送前；边界：先清旧会话，失败不恢复旧账号。
func beginLoginRequest() (requestSnapshot, error) {
	sessionMutationState.Lock()
	if err := clearSessionLocked(); err != nil {
		sessionMutationState.Unlock()
		return requestSnapshot{}, err
	}
	snapshot := captureRequestLocked()
	sessionMutationState.Unlock()
	notifySessionCleared()
	return snapshot, nil
}

// beginLogoutRequest 职责：立即清本机会话并保留原token注销；使用：Logout发送前；边界：响应不会再作用于任何新会话。
func beginLogoutRequest() (requestSnapshot, error) {
	sessionMutationState.Lock()
	if sessionMutationState.stopping {
		sessionMutationState.Unlock()
		return requestSnapshot{}, errors.New("客户端正在关闭")
	}
	snapshot := captureRequestLocked()
	if err := clearSessionLocked(); err != nil {
		sessionMutationState.Unlock()
		return requestSnapshot{}, err
	}
	snapshot.ctx = context.Background()
	snapshot.detached = true
	sessionMutationState.Unlock()
	emitSessionChange(systemConstant.AccountSessionChangeCleared, "账号已退出登录。")
	notifySessionCleared()
	return snapshot, nil
}

// acceptAccountResponse 职责：原子提交当前请求的续期、鉴权及可信用户；使用：完整解析响应后；边界：同代次旧凭据只能返回结果，不覆盖较新凭据。
func acceptAccountResponse(s requestSnapshot, update request.AuthUpdate, action api.SessionAction, user *systemAPI.AccountUser, loginToken string, password *bool) error {
	if s.detached {
		return nil
	}
	sessionMutationState.Lock()
	if sessionMutationState.stopping || sessionMutationState.generation != s.generation || core.GLOBAL.ServerClient != s.client ||
		(s.verified && (s.ctx == nil || sessionMutationState.verifiedCtx != s.ctx)) {
		sessionMutationState.Unlock()
		return &request.Error{Kind: request.Stale}
	}
	currentCredential := sessionMutationState.tokenLoaded && sessionMutationState.cachedToken == s.token
	previousCredential := s.token != "" && sessionMutationState.previousToken == s.token
	requiresCredential := user != nil || update.NeedPassword || (action == api.SessionChangePassword && update.Success)
	if !currentCredential && (update.Unauthorized || (!previousCredential && requiresCredential)) {
		sessionMutationState.Unlock()
		return &request.Error{Kind: request.Stale}
	}
	if user != nil && sessionMutationState.subject != "" && sessionMutationState.subject != strconv.FormatUint(uint64(user.ID), 10) {
		sessionMutationState.Unlock()
		return errors.New("账号验证主体与当前会话不匹配。")
	}
	if update.Unauthorized {
		err := clearSessionLocked()
		if err != nil {
			// 服务端已拒绝凭据。保留落库错误供重试，但立即撤销已验证业务权限。
			sessionMutationState.generation++
			invalidateLocked()
		}
		sessionMutationState.Unlock()
		if err == nil {
			emitSessionChange(systemConstant.AccountSessionChangeExpired, update.Message)
			notifySessionCleared()
		}
		return err
	}
	previousSubject := sessionMutationState.subject
	previousPassword := needPasswordLocked()
	if action == api.SessionLogin {
		if loginToken == "" {
			sessionMutationState.Unlock()
			return errors.New("服务器未返回登录凭据")
		}
		if err := saveTokenValue(loginToken); err != nil {
			sessionMutationState.Unlock()
			return err
		}
	} else if currentCredential && update.Refreshed != "" && update.Refreshed != s.token {
		if err := saveTokenValue(update.Refreshed); err != nil {
			sessionMutationState.Unlock()
			return err
		}
		sessionMutationState.previousToken = s.token
	}
	switch {
	case update.NeedPassword:
		setNeedChangePassword(true)
	case password != nil:
		setNeedChangePassword(*password)
	case update.Success && action == api.SessionChangePassword:
		setNeedChangePassword(false)
		sessionMutationState.subject = ""
	}
	// 可信主体与资料一同生效，连接观察者醒来时读到的是完整快照。
	if user != nil {
		setSessionUser(user)
		if user.ID != 0 {
			sessionMutationState.subject = strconv.FormatUint(uint64(user.ID), 10)
		}
	}
	passwordRequired := needPasswordLocked()
	subject := sessionMutationState.subject
	if action != api.SessionLogin && !previousPassword && passwordRequired {
		// 作废改密前签出的媒体 URL 与同代次旧凭据。
		sessionMutationState.generation++
		sessionMutationState.previousToken = ""
	}
	if previousSubject != subject || previousPassword != passwordRequired {
		signalVerifiedChangeLocked()
	}
	sessionMutationState.Unlock()
	switch {
	case !previousPassword && passwordRequired:
		emitSessionChange(systemConstant.AccountSessionChangePasswordRequired, "请先修改账号密码。")
	case subject != "" && !passwordRequired && (previousSubject == "" || previousPassword):
		emitSessionChange(systemConstant.AccountSessionChangeVerified, "账号身份已验证。")
	}
	return nil
}
