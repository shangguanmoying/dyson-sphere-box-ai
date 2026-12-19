package forum

// 文件职责：声明论坛快捷治理路径、请求与扩展作者档案。
// 使用：论坛桥接和请求目录；边界：由服务器验证当前账号真实治理权限。

import (
	"net/http"

	api "DysonSphereBox/apiDefinition"
	"DysonSphereBox/apiDefinition/cocreator"
	"DysonSphereBox/apiDefinition/community"
)

// 论坛治理路径与本地快照失效标识。
const (
	// PathPostFeatured 职责：定位设精接口；使用：PUT；边界：PostID 为正整数。
	PathPostFeatured = "/client/forum/posts/{{PostID}}/featured"
	// PathModerationHide 职责：定位隐藏接口；使用：POST；边界：只接受帖子或回复。
	PathModerationHide = "/client/forum/moderation/hide"
	// PathModerationWithdrawReply 职责：定位版务撤回接口；使用：POST；边界：与个人自行撤回接口独立。
	PathModerationWithdrawReply = "/client/forum/moderation/withdraw-reply"
	// SetPostFeaturedID 职责：标识设精写入；使用：帖子快照失效；边界：仅作请求标识。
	SetPostFeaturedID = "forum.setPostFeatured"
	// HideTargetID 职责：标识隐藏写入；使用：帖子与回复快照失效；边界：仅作请求标识。
	HideTargetID = "forum.hideTarget"
	// WithdrawReplyByModeratorID 职责：标识版务撤回；使用：同帖回复快照失效；边界：仅作请求标识。
	WithdrawReplyByModeratorID = "forum.withdrawReplyByModerator"
)

// 论坛治理继承普通 JSON 策略与写后失效中间件。
var (
	// SetPostFeaturedAPI 职责：提交帖子精华状态；使用：论坛治理；边界：重复提交同一状态由服务端裁决。
	SetPostFeaturedAPI = moderationWrite(SetPostFeaturedID, "设置帖子精华状态", http.MethodPut, PathPostFeatured)
	// HideTargetAPI 职责：隐藏论坛内容；使用：论坛治理；边界：保留服务端目标保护原因。
	HideTargetAPI = moderationWrite(HideTargetID, "隐藏论坛内容", http.MethodPost, PathModerationHide)
	// WithdrawReplyByModeratorAPI 职责：撤回回复及其直接子回复；使用：论坛治理；边界：服务端执行状态迁移。
	WithdrawReplyByModeratorAPI = moderationWrite(WithdrawReplyByModeratorID, "版务撤回回复", http.MethodPost, PathModerationWithdrawReply)
)

// moderationWrite 职责：构造治理写入策略；使用：三种快捷治理动作；边界：区分目标不存在与旧路由缺失。
func moderationWrite(id, description, method, path string) *api.ApiDesc {
	desc := forumMutationJSON(id, description, method, path)
	desc.Envelope.RenewOnHTTPError = true
	desc.Sensitive = true
	return desc
}

// AuthorCoCreator 职责：传递作者的共创展示资料；使用：公开作者主页；边界：不携带申请或治理私有信息。
type AuthorCoCreator struct {
	Active      bool                           `json:"active"`      // 是否为活跃成员。
	Directions  []string                       `json:"directions"`  // 公开共创方向。
	GrantedAt   string                         `json:"grantedAt"`   // 资格授予时间。
	Profile     *cocreator.CoCreatorProfileDTO `json:"profile"`     // 定制主页资料。
	PinnedPosts []PostSummary                  `json:"pinnedPosts"` // 当前可见的本人置顶帖。
}

// AuthorGovernanceTarget 职责：复用用户治理摘要；使用：作者主页；边界：旧服务端未返回时省略。
type AuthorGovernanceTarget = community.AuthorGovernanceTarget

// GovernanceCapabilities 职责：复用实时能力投影；使用：论坛限制；边界：缺省时界面不开启治理入口。
type GovernanceCapabilities = community.GovernanceCapabilities

// MuteStatus 职责：复用本人禁言快照；使用：论坛限制；边界：缺省时仍允许尝试原有投稿流程。
type MuteStatus = community.MuteStatus

// SetPostFeaturedRequest 职责：携带目标精华状态；使用：设精或取消设精；边界：false 必须随请求发送。
type SetPostFeaturedRequest struct {
	Featured bool `json:"featured"` // 新的精华状态。
}

// HideTargetRequest 职责：携带隐藏的内容目标；使用：隐藏帖子或回复；边界：理由至少两字。
type HideTargetRequest struct {
	TargetType string `json:"targetType"` // post 或 reply。
	TargetID   uint   `json:"targetId"`   // 目标 ID。
	Reason     string `json:"reason"`     // 治理理由。
}

// WithdrawReplyByModeratorRequest 职责：携带版务撤回的回复位置；使用：撤回对话；边界：帖子和回复 ID 均须为正整数。
type WithdrawReplyByModeratorRequest struct {
	PostID  uint   `json:"postId"`  // 所属帖子 ID。
	ReplyID uint   `json:"replyId"` // 被撤回的回复 ID。
	Reason  string `json:"reason"`  // 治理理由。
}
