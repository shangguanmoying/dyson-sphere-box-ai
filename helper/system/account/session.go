package account

// 文件职责：维护客户端后端持有的账号会话状态。
// 使用：账号请求附加 token、登录保存 token、续期替换 token、401/注销/切换服务器时清除会话。
// 边界：token 持久化在 Account/Token 配置中，只在后端与服务器之间传递，不返回给前端；强制改密标志只保存在进程内存。

import (
	"context"
	"errors"
	"math/rand/v2"
	"strconv"
	"sync"

	systemAPI "DysonSphereBox/apiDefinition/system"
	systemConstant "DysonSphereBox/constant/system"
	"DysonSphereBox/core"

	"gorm.io/gorm"
)

// needChangePasswordState 保存当前会话是否需要先修改密码。
// 职责：在登录结果或 409/10001 响应后记录强制改密状态，供前端同步。
// 使用：setNeedChangePassword 写入，SessionState 读取。
// 边界：只在本进程内有效；重启后由服务端再次通过 409 告知。
var needChangePasswordState struct {
	sync.Mutex
	value bool
}

// sessionMutationState 职责：串行会话替换与响应副作用，记录登录/退出/切服代次。
// 使用：SaveToken、请求快照及响应接受检查；边界：随机起点隔离重启前后的 WebView 缓存，静默续期保留当前代次。
var sessionMutationState = struct {
	*sync.Mutex
	generation uint64
	// tokenOwner 区分数据库生命周期；仅成功读写后信任镜像，同代次只保留最近一次被替换的凭据。
	tokenOwner    *core.Configure
	tokenLoaded   bool
	cachedToken   string
	previousToken string
	// subject 职责：保存服务端验证过的精确ID；使用：公告捕获；边界：不经JS数值转换。
	subject string
	// ctx/cancel 职责：取消旧代次在途请求；使用：替换会话；边界：取消不能撤回已送达写入。
	ctx    context.Context
	cancel context.CancelFunc
	// verifiedCtx/verifiedCancel 在可信会话失效或进入改密时取消业务请求，不中断账号接口本身。
	verifiedCtx    context.Context
	verifiedCancel context.CancelFunc
	// changed 供常驻工作协程等待下一次可信会话状态变化。
	changed chan struct{}
	// stopping 阻止桌面关闭后重新捕获可信业务作用域。
	stopping bool
}{Mutex: &core.ServerClientMu, generation: rand.Uint64()}

// sessionRuntime 在桌面绑定前设置；无桌面宿主时直接使用现有数据库。
var sessionRuntime struct {
	ready <-chan struct{}
	emit  func(reason, message string)
}

// ConfigureSessionRuntime 职责：接入启动屏障和事件出口；使用：桌面构造时调用一次；边界：须在启动请求与后台观察者前设置。
func ConfigureSessionRuntime(ready <-chan struct{}, emit func(reason, message string)) {
	sessionRuntime.ready, sessionRuntime.emit = ready, emit
}

// emitSessionChange 职责：向桌面报告已提交的变更；使用：释放会话锁后调用；边界：只广播原因和可读提示。
func emitSessionChange(reason, message string) {
	if sessionRuntime.emit != nil {
		sessionRuntime.emit(reason, message)
	}
}

// sessionUserState 职责：缓存当前已验证账号的用户资料，供统一会话快照直接返回。
// 使用：登录、获取当前用户和头像上传成功后写入；SessionState 读取；清除会话、切服或 401 时清空。
// 边界：只在本进程内有效，不持久化，不包含 token 或密码等凭据。
var sessionUserState struct {
	sync.Mutex
	value *systemAPI.AccountUser
}

// setSessionUser 保存服务端确认过的当前用户资料。
// 职责：让后续本地会话读取无需再次请求服务器即可得到用户信息。
// 使用：Login、CurrentUser、UploadAvatar 与资料更新成功后调用。
// 边界：传入 nil 等同于清空；保存副本，调用方后续修改不会影响缓存。
func setSessionUser(user *systemAPI.AccountUser) {
	sessionUserState.Lock()
	defer sessionUserState.Unlock()
	next, previous := cloneAccountUser(user), sessionUserState.value
	// 首次绑定在同一账号内不可撤销，保留已确认邮箱以防较早发出的资料读取迟到。
	if next != nil && previous != nil && next.ID == previous.ID && next.VerifiedEmail == nil && previous.VerifiedEmail != nil {
		email := *previous.VerifiedEmail
		next.Email, next.VerifiedEmail = email, &email
	}
	sessionUserState.value = next
}

// CurrentSessionUser 返回缓存的当前用户副本。
// 职责：读取最近一次服务端确认的用户资料。
// 使用：会话快照组装与需要判断身份的诊断路径。
// 边界：未登录或未验证时返回 nil；不发起网络请求。
func CurrentSessionUser() *systemAPI.AccountUser {
	sessionUserState.Lock()
	defer sessionUserState.Unlock()
	return cloneAccountUser(sessionUserState.value)
}

// 职责：复制会话用户及其可空文本字段；使用：缓存写入和快照交付；边界：nil 保持未登录，调用方不能通过指针修改缓存。
func cloneAccountUser(user *systemAPI.AccountUser) *systemAPI.AccountUser {
	if user == nil {
		return nil
	}
	copy := *user
	if user.VerifiedEmail != nil {
		email := *user.VerifiedEmail
		copy.VerifiedEmail = &email
	}
	if user.PasswordUpdatedAt != nil {
		updatedAt := *user.PasswordUpdatedAt
		copy.PasswordUpdatedAt = &updatedAt
	}
	return &copy
}

// clearSessionUser 清空当前用户缓存。
// 职责：注销、401、切服或切换登录身份时移除旧账号资料。
// 使用：invalidateLocked 与退出流程内部调用。
// 边界：只清内存，不修改数据库或 token 配置。
func clearSessionUser() {
	sessionUserState.Lock()
	sessionUserState.value = nil
	sessionUserState.Unlock()
}

// applySessionUserInfo 职责：把已成功的资料更新合并进缓存用户；使用：SetSelfInfo 成功后；边界：只改非 nil 白名单字段，不改变身份或验证状态。
func applySessionUserInfo(payload systemAPI.AccountSelfInfoRequest) {
	sessionUserState.Lock()
	defer sessionUserState.Unlock()
	if sessionUserState.value == nil {
		return
	}
	if payload.NickName != nil {
		sessionUserState.value.NickName = *payload.NickName
	}
	if payload.HeaderImg != nil {
		sessionUserState.value.HeaderImg = *payload.HeaderImg
	}
	if payload.Phone != nil {
		sessionUserState.value.Phone = *payload.Phone
	}
}

// sessionReady 职责：判断数据库派生配置与服务器客户端是否已初始化；使用：会话快照区分初始化和未登录；边界：只读全局引用，不触发初始化。
func sessionReady() bool {
	return core.GLOBAL.Configure != nil && core.GLOBAL.Configure.AccountToken != nil && core.GLOBAL.ServerClient != nil
}

// Token 返回当前保存的账号 token。
// 职责：读取当前数据库对应的凭据镜像。
// 使用：Request 附加鉴权头、Logout 判断是否需要请求服务端时调用。
// 边界：返回值仅代表可用凭据，账号状态由 SessionState 判定。
func Token() string {
	sessionMutationState.Lock()
	defer sessionMutationState.Unlock()
	token, _ := tokenLocked()
	return token
}

// tokenLocked 职责：首次成功读取后缓存凭据；使用：持锁捕获会话及请求；边界：读取失败时允许下次重试。
func tokenLocked() (string, bool) {
	if sessionMutationState.stopping || !sessionReady() {
		return "", false
	}
	if sessionMutationState.tokenOwner != nil && sessionMutationState.tokenOwner != core.GLOBAL.Configure {
		sessionMutationState.generation++
		invalidateLocked()
		setNeedChangePassword(false)
		sessionMutationState.tokenLoaded = false
		sessionMutationState.cachedToken = ""
	}
	sessionMutationState.tokenOwner = core.GLOBAL.Configure
	if !sessionMutationState.tokenLoaded {
		token, err := core.GLOBAL.Configure.AccountToken.Get()
		if err != nil {
			return "", false
		}
		sessionMutationState.cachedToken, sessionMutationState.tokenLoaded = token, true
	}
	return sessionMutationState.cachedToken, true
}

// SaveToken 保存服务端签发的账号 token。
// 职责：写入 Account/Token 配置，供后续请求与重启后恢复会话使用。
// 使用：登录成功或显式替换会话时调用；静默续期由 acceptAccountResponse 写入。
// 边界：递增会话代次以作废旧响应；配置未初始化时返回错误，空 token 等同于清除。
func SaveToken(token string) error {
	sessionMutationState.Lock()
	defer sessionMutationState.Unlock()
	if err := saveTokenValue(token); err != nil {
		return err
	}
	sessionMutationState.generation++
	invalidateLocked()
	setNeedChangePassword(false)
	return nil
}

// saveTokenValue 职责：写入 token 配置；使用：持有会话锁的替换或续期流程；边界：不变更会话代次。
func saveTokenValue(token string) error {
	if sessionMutationState.stopping || !sessionReady() {
		return errors.New("configure account token is not initialized")
	}
	if err := core.GLOBAL.Configure.AccountToken.Set(token); err != nil {
		return err
	}
	sessionMutationState.tokenOwner = core.GLOBAL.Configure
	sessionMutationState.cachedToken, sessionMutationState.tokenLoaded = token, true
	return nil
}

// ClearSession 清除本地账号会话。
// 职责：删除已保存 token 并重置强制改密状态。
// 使用：注销、收到 401、切换服务器地址时调用。
// 边界：只清除客户端状态，不通知服务端作废 token。
func ClearSession() error {
	sessionMutationState.Lock()
	err := clearSessionLocked()
	sessionMutationState.Unlock()
	if err == nil {
		emitSessionChange(systemConstant.AccountSessionChangeCleared, "本地账号会话已清除。")
		notifySessionCleared()
	}
	return err
}

// clearSessionLocked 职责：提交清除后换代；使用：持锁退出、失效、登录和切服；边界：落库失败时保留原作用域并返回错误。
func clearSessionLocked() error {
	if err := saveTokenValue(""); err != nil {
		return err
	}
	sessionMutationState.generation++
	invalidateLocked()
	setNeedChangePassword(false)
	return nil
}

// notifySessionCleared 职责：在会话锁外通知连接清理；使用：主动注销或服务器401；边界：回调不得再次清除会话。
func notifySessionCleared() {
	sessionClearedHooks.Lock()
	hooks := append([]func(){}, sessionClearedHooks.list...)
	sessionClearedHooks.Unlock()
	for _, hook := range hooks {
		hook()
	}
}

// VerifiedSession 职责：捕获已验证主体、HTTP目标、token及可取消代次；使用：公告GET/POST；边界：token仅留Go内存。
func VerifiedSession() (generation uint64, subject, serverKey, token string, ctx context.Context, client *core.HTTPClient, ok bool) {
	if sessionRuntime.ready != nil {
		<-sessionRuntime.ready
	}
	sessionMutationState.Lock()
	defer sessionMutationState.Unlock()
	if sessionMutationState.stopping {
		return
	}
	client = core.GLOBAL.ServerClient
	token, _ = tokenLocked()
	if client == nil || token == "" || sessionMutationState.subject == "" || needPasswordLocked() {
		return
	}
	if sessionMutationState.verifiedCtx == nil {
		sessionMutationState.verifiedCtx, sessionMutationState.verifiedCancel = context.WithCancel(context.Background())
	}
	return sessionMutationState.generation, sessionMutationState.subject, client.BaseURL(), token, sessionMutationState.verifiedCtx, client, true
}

// VerifiedSessionChanges 职责：唤醒可信会话的后台消费者；使用：先取信号再捕获会话；边界：静默续期保留当前作用域。
func VerifiedSessionChanges() <-chan struct{} {
	sessionMutationState.Lock()
	defer sessionMutationState.Unlock()
	if sessionMutationState.changed == nil {
		sessionMutationState.changed = make(chan struct{})
	}
	return sessionMutationState.changed
}

// StopServerRequests 职责：结束桌面退出时的账号和可信业务请求；使用：关闭应用时调用；边界：保留下次启动恢复会话所需的凭据。
func StopServerRequests() {
	sessionMutationState.Lock()
	defer sessionMutationState.Unlock()
	sessionMutationState.stopping = true
	sessionMutationState.tokenLoaded = false
	sessionMutationState.tokenOwner = nil
	sessionMutationState.cachedToken, sessionMutationState.previousToken = "", ""
	sessionMutationState.subject = ""
	clearSessionUser()
	setNeedChangePassword(false)
	if sessionMutationState.cancel != nil {
		sessionMutationState.cancel()
	}
	signalVerifiedChangeLocked()
}

// 职责：取消旧可信业务请求并唤醒观察者；使用：持会话锁的状态变更；边界：不触碰账号请求或凭据。
func signalVerifiedChangeLocked() {
	if sessionMutationState.verifiedCancel != nil {
		sessionMutationState.verifiedCancel()
		sessionMutationState.verifiedCtx, sessionMutationState.verifiedCancel = nil, nil
	}
	if sessionMutationState.changed != nil {
		close(sessionMutationState.changed)
		sessionMutationState.changed = nil
	}
}

// needPasswordLocked 职责：读取改密标志；使用：持会话锁捕获凭据；边界：不改变状态。
func needPasswordLocked() bool {
	needChangePasswordState.Lock()
	defer needChangePasswordState.Unlock()
	return needChangePasswordState.value
}

// sessionClearedHooks 保存会话清除后的回调。
// 职责：让依赖账号会话的长连接（联机控制链路）在注销、401、切换服务器时主动断开。
// 使用：OnSessionCleared 注册，ClearSession 调用。
// 边界：回调不得再调用 ClearSession；只在本进程内有效。
var sessionClearedHooks struct {
	sync.Mutex
	list []func()
}

// OnSessionCleared 注册会话清除后的回调。
// 职责：解耦账号会话与联机控制链路；使用：service/multiplayer 注册服务时调用一次；边界：回调需快速返回。
func OnSessionCleared(hook func()) {
	sessionClearedHooks.Lock()
	sessionClearedHooks.list = append(sessionClearedHooks.list, hook)
	sessionClearedHooks.Unlock()
}

// SessionState 返回前端可见的本地会话状态。
// 职责：汇总基础设施就绪、token、验证结果、强制改密、会话身份和缓存用户，作为前端全局账号 store 的数据源。
// 使用：AccountService.GetSessionState 返回本地快照；SyncSession 在发起远端验证前后读取。
// 边界：Authenticated 不保证 token 仍被服务端接受；Verified 只表示本进程已完成一次验证；不返回 token。
func SessionState() systemAPI.AccountSessionState {
	sessionMutationState.Lock()
	defer sessionMutationState.Unlock()
	token, ready := tokenLocked()
	authenticated := token != ""
	needPassword := needPasswordLocked()
	subjectID := sessionMutationState.subject
	serverKey := ""
	if !sessionMutationState.stopping && core.GLOBAL.ServerClient != nil {
		serverKey = core.GLOBAL.ServerClient.BaseURL()
	}
	verified := authenticated && !needPassword && subjectID != ""
	status := systemAPI.AccountSessionStatusAnonymous
	switch {
	case !ready:
		status = systemAPI.AccountSessionStatusInitializing
	case !authenticated:
		status = systemAPI.AccountSessionStatusAnonymous
	case needPassword:
		status = systemAPI.AccountSessionStatusPasswordRequired
	case subjectID != "":
		status = systemAPI.AccountSessionStatusAuthenticated
	default:
		status = systemAPI.AccountSessionStatusPending
	}
	var user *systemAPI.AccountUser
	if authenticated {
		user = CurrentSessionUser()
	}
	return systemAPI.AccountSessionState{
		Ready:              ready,
		Authenticated:      authenticated,
		Verified:           verified,
		NeedChangePassword: needPassword,
		Status:             status,
		SubjectID:          subjectID,
		Generation:         strconv.FormatUint(sessionMutationState.generation, 10),
		ServerKey:          serverKey,
		User:               user,
	}
}

// invalidateLocked 职责：作废可信身份、缓存用户并取消旧请求；使用：持锁的代次切换；边界：不写配置。
func invalidateLocked() {
	sessionMutationState.previousToken = ""
	if sessionMutationState.cancel != nil {
		sessionMutationState.cancel()
	}
	sessionMutationState.subject = ""
	signalVerifiedChangeLocked()
	sessionMutationState.ctx, sessionMutationState.cancel = context.WithCancel(context.Background())
	clearSessionUser()
}

// CurrentServerBaseURL 职责：读取当前应用服务器基址；使用：联机等不需要账号快照的调用方；边界：未初始化或已停止时返回空字符串。
func CurrentServerBaseURL() string {
	sessionMutationState.Lock()
	defer sessionMutationState.Unlock()
	if sessionMutationState.stopping || core.GLOBAL.ServerClient == nil {
		return ""
	}
	return core.GLOBAL.ServerClient.BaseURL()
}

// CurrentServerDialCredentials 职责：在同一把会话锁内原子读取当前服务器基址与账号 token；使用：联机控制链路拨号前捕获一致的服务器与凭据快照；边界：未初始化或已停止时返回空串，避免切服瞬间旧地址混用新会话凭据。
func CurrentServerDialCredentials() (string, string) {
	sessionMutationState.Lock()
	defer sessionMutationState.Unlock()
	if sessionMutationState.stopping || core.GLOBAL.ServerClient == nil {
		return "", ""
	}
	token, _ := tokenLocked()
	return core.GLOBAL.ServerClient.BaseURL(), token
}

// SwapServer 职责：原子提交服务器地址和会话凭据，随后更新运行态；使用：设置保存规范化地址时；边界：同基址不清会话、不换客户端。
func SwapServer(address string, client *core.HTTPClient) (bool, error) {
	sessionMutationState.Lock()
	changed, err := persistServerLocked(address, client)
	sessionMutationState.Unlock()
	if err == nil && changed {
		emitSessionChange(systemConstant.AccountSessionChangeSwapped, "服务器已切换。")
		notifySessionCleared()
	}
	return changed, err
}

// persistServerLocked 职责：在同一事务保存地址及清除旧凭据；使用：持有会话锁的切服流程；边界：事务失败时保留原客户端、代次和缓存。
func persistServerLocked(address string, client *core.HTTPClient) (bool, error) {
	db, configure := core.GLOBAL.DB, core.GLOBAL.Configure
	if sessionMutationState.stopping || db == nil || configure == nil || client == nil {
		return false, errors.New("服务器配置尚未就绪")
	}
	current := core.GLOBAL.ServerClient
	changed := current == nil || current.BaseURL() != client.BaseURL()
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := configure.ServerAddress.SetWithDB(tx, address); err != nil {
			return err
		}
		if changed {
			return configure.AccountToken.SetWithDB(tx, "")
		}
		return nil
	})
	if err != nil || !changed {
		return false, err
	}
	sessionMutationState.tokenOwner = configure
	sessionMutationState.cachedToken, sessionMutationState.tokenLoaded = "", true
	sessionMutationState.generation++
	core.GLOBAL.ServerClient = client
	invalidateLocked()
	setNeedChangePassword(false)
	return true, nil
}

// setNeedChangePassword 更新强制改密状态。
// 职责：并发安全地写入进程内改密标志。
// 使用：登录结果、409/10001 响应与清除会话时调用。
// 边界：不持久化。
func setNeedChangePassword(value bool) {
	needChangePasswordState.Lock()
	needChangePasswordState.value = value
	needChangePasswordState.Unlock()
}
