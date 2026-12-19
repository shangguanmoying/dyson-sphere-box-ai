package community

// 文件职责：声明社区用户治理的传输契约。
// 使用：共创和论坛桥接共享；边界：权限和防越权结论由服务器计算。

import (
	"net/http"
	"time"

	api "DysonSphereBox/apiDefinition"
)

// 用户治理路径和跨域缓存标识。
const (
	// PathUserGovernanceStatus 职责：定位治理详情；使用：GET；边界：UserID 为正整数。
	PathUserGovernanceStatus = "/client/community/moderation/users/{{UserID}}/status"
	// PathMuteUser 职责：定位禁言写入；使用：POST；边界：服务端校验目标。
	PathMuteUser = "/client/community/moderation/users/{{UserID}}/mute"
	// PathUnmuteUser 职责：定位解除禁言；使用：POST；边界：服务端校验目标。
	PathUnmuteUser = "/client/community/moderation/users/{{UserID}}/unmute"
	// PathBanUser 职责：定位封禁写入；使用：POST；边界：封禁需要独立权限。
	PathBanUser = "/client/community/moderation/users/{{UserID}}/ban"
	// PathUnbanUser 职责：定位解除封禁；使用：POST；边界：封禁需要独立权限。
	PathUnbanUser = "/client/community/moderation/users/{{UserID}}/unban"
	// MuteUserID 职责：标识禁言写入；使用：作者档案失效；边界：仅用于请求目录。
	MuteUserID = "community.muteUser"
	// UnmuteUserID 职责：标识解除禁言；使用：作者档案失效；边界：仅用于请求目录。
	UnmuteUserID = "community.unmuteUser"
	// BanUserID 职责：标识账号封禁；使用：作者档案失效；边界：仅用于请求目录。
	BanUserID = "community.banUser"
	// UnbanUserID 职责：标识解除封禁；使用：作者档案失效；边界：仅用于请求目录。
	UnbanUserID = "community.unbanUser"
	// InvalidateRelatedViews 职责：发布共享写后缓存失效来源；使用：共创与治理请求；边界：复用已注册的论坛写后中间件。
	InvalidateRelatedViews api.MiddlewareID = "forum.invalidateMutation"
)

// GovernanceCapabilities 职责：承载访问者的实时授权；使用：论坛限制与共创状态；边界：仅用于界面动作可用态。
type GovernanceCapabilities struct {
	CanFeaturePost   bool `json:"canFeaturePost"`   // 帖子精华权限。
	CanHideContent   bool `json:"canHideContent"`   // 隐藏帖子或回复的权限。
	CanWithdrawReply bool `json:"canWithdrawReply"` // 版务撤回回复的权限。
	CanMuteUser      bool `json:"canMuteUser"`      // 禁言和解禁权限。
	CanBanUser       bool `json:"canBanUser"`       // 封禁和解封权限。
}

// MuteStatus 职责：传递本人禁言投影；使用：论坛与共创界面；边界：截止时间仅限时禁言有效。
type MuteStatus struct {
	Muted     bool   `json:"muted"`               // 是否处于活跃禁言。
	Permanent bool   `json:"permanent"`           // 是否永久禁言。
	ExpiresAt string `json:"expiresAt,omitempty"` // 截止时间，RFC3339。
	Reason    string `json:"reason,omitempty"`    // 禁言理由。
	ActorName string `json:"actorName,omitempty"` // 处置人昵称。
}

// UserMutedDetails 职责：保留写入被禁言拦截的业务字段；使用：论坛和反馈提交；边界：截止时间可省略。
type UserMutedDetails struct {
	Permanent  bool   `json:"permanent"`            // 是否永久禁言。
	MutedUntil string `json:"mutedUntil,omitempty"` // 截止时间，RFC3339。
	MuteReason string `json:"muteReason"`           // 处置理由。
}

// AuthorGovernanceTarget 职责：提供账号治理摘要；使用：作者主页与用户治理；边界：动作标志已合并目标保护规则。
type AuthorGovernanceTarget struct {
	UserID        uint   `json:"userId"`                  // 目标账号 ID。
	Enable        int    `json:"enable"`                  // 账号状态，1 为正常，2 为封禁。
	Muted         bool   `json:"muted"`                   // 目标是否被禁言。
	PermanentMute bool   `json:"permanentMute"`           // 是否永久禁言。
	MutedUntil    string `json:"mutedUntil,omitempty"`    // 限时禁言截止时间。
	MuteReason    string `json:"muteReason,omitempty"`    // 当前禁言理由。
	MuteActorName string `json:"muteActorName,omitempty"` // 当前禁言处置人。
	CanMute       bool   `json:"canMute"`                 // 当前调用者可否操作禁言。
	CanBan        bool   `json:"canBan"`                  // 当前调用者可否操作封禁。
}

// UserGovernanceActionDTO 职责：承载用户处置历史条目；使用：治理详情；边界：只包含社区治理可见的审计摘要。
type UserGovernanceActionDTO struct {
	ID            uint   `json:"id"`                      // 治理记录 ID。
	Action        string `json:"action"`                  // 治理动作编码。
	ActorID       uint   `json:"actorId"`                 // 操作人 ID。
	ActorName     string `json:"actorName"`               // 操作人昵称快照。
	AuthorityID   uint   `json:"authorityId"`             // 命中的原生角色 ID。
	AuthorityName string `json:"authorityName,omitempty"` // 原生角色展示名。
	Reason        string `json:"reason"`                  // 操作理由。
	CreatedAt     string `json:"createdAt"`               // 操作时间，RFC3339。
	ExpiresAt     string `json:"expiresAt,omitempty"`     // 禁言到期时间。
}

// UserGovernanceStatusDTO 职责：聚合目标当前账号状态和处置历史；使用：状态查询和写后回执；边界：历史由服务器限制为最近十条。
type UserGovernanceStatusDTO struct {
	AuthorGovernanceTarget
	MuteStatus MuteStatus                `json:"muteStatus"` // 当前禁言状态及处置摘要。
	History    []UserGovernanceActionDTO `json:"history"`    // 最近的账号治理记录。
}

// GovernanceUserPath 职责：绑定治理目标路径；使用：请求适配器；边界：不承载正文参数。
type GovernanceUserPath struct {
	UserID uint // 目标账号 ID。
}

// GovernanceReasonRequest 职责：携带治理理由；使用：解禁、封禁、解封；边界：正文仅发送给服务器。
type GovernanceReasonRequest struct {
	Reason string `json:"reason"` // 两至两百字的处置理由。
}

// MuteUserRequest 职责：携带禁言长度及理由；使用：MuteUser；边界：时长零表示永久。
type MuteUserRequest struct {
	DurationSeconds int64  `json:"durationSeconds"` // 时长秒数。
	Reason          string `json:"reason"`          // 两至两百字的处置理由。
}

// 用户治理请求描述共享会话和响应外壳，写入成功发出跨域失效来源。
var (
	// UserGovernanceStatusAPI 职责：查询账号处置状态；使用：治理弹窗；边界：实时查询。
	UserGovernanceStatusAPI = governanceEndpoint("community.userGovernanceStatus", "查询用户治理状态", http.MethodGet, PathUserGovernanceStatus)
	// MuteUserAPI 职责：提交禁言；使用：账号治理；边界：远端原子更新。
	MuteUserAPI = governanceEndpoint(MuteUserID, "禁言社区用户", http.MethodPost, PathMuteUser)
	// UnmuteUserAPI 职责：解除禁言；使用：账号治理；边界：远端原子更新。
	UnmuteUserAPI = governanceEndpoint(UnmuteUserID, "解除社区禁言", http.MethodPost, PathUnmuteUser)
	// BanUserAPI 职责：提交封禁；使用：账号治理；边界：远端校验独立权限。
	BanUserAPI = governanceEndpoint(BanUserID, "封禁社区用户", http.MethodPost, PathBanUser)
	// UnbanUserAPI 职责：解除封禁；使用：账号治理；边界：远端校验独立权限。
	UnbanUserAPI = governanceEndpoint(UnbanUserID, "解除社区封禁", http.MethodPost, PathUnbanUser)
)

// governanceEndpoint 职责：构造治理请求策略；使用：共创服务；边界：状态不缓存，处置理由不进入传输诊断。
func governanceEndpoint(id, description, method, path string) *api.ApiDesc {
	desc := &api.ApiDesc{
		ID: id, Description: description, Method: method, URL: path, Auth: api.AuthVerified,
		Timeout: 15 * time.Second, RequestLimit: 4 << 10, Sensitive: true,
		ShareRequest: method == http.MethodGet,
		Envelope:     api.EnvelopePolicy{RequireMessage: true, RenewOnHTTPError: true},
	}
	if method != http.MethodGet {
		desc.AfterMiddleware = []api.MiddlewareID{InvalidateRelatedViews}
	}
	return desc
}
