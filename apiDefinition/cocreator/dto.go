package cocreator

// 文件职责：提供个人主页和成员资格的只读投影；使用：HTTP 和 Wails；边界：不转交报名资料。

import "DysonSphereBox/apiDefinition/community"

// CoCreatorAssignedRoleDTO 职责：传递已附加角色摘要；使用：本人状态；边界：角色摘要不作为治理授权依据。
type CoCreatorAssignedRoleDTO struct {
	AuthorityID   uint   `json:"authorityId"`   // 原生角色 ID。
	AuthorityName string `json:"authorityName"` // 原生角色名称。
}

// CoCreatorMembershipDTO 职责：描述本人共创资格；使用：共创权益展示；边界：实际能力由对应服务端接口计算。
type CoCreatorMembershipDTO struct {
	Status          string                     `json:"status"`          // 成员当前状态。
	TitleCode       string                     `json:"titleCode"`       // 当前成员头衔编码。
	Directions      []string                   `json:"directions"`      // 成员共创方向。
	Privileges      []string                   `json:"privileges"`      // 个人创作权益。
	AssignedRoles   []CoCreatorAssignedRoleDTO `json:"assignedRoles"`   // 共创计划附加的原生角色。
	GrantedAt       string                     `json:"grantedAt"`       // 授予时间，RFC3339。
	QuotaLimitBytes int64                      `json:"quotaLimitBytes"` // 本人有效存储上限。
}

// CoCreatorProjectDTO 职责：传递定制主页项目卡；使用：作者主页；边界：只允许结构化文本与 HTTPS 地址。
type CoCreatorProjectDTO struct {
	Kind     string `json:"kind"`               // 项目类型。
	Name     string `json:"name"`               // 项目名称。
	URL      string `json:"url"`                // 项目 HTTPS 地址。
	Summary  string `json:"summary,omitempty"`  // 项目简介。
	RepoSlug string `json:"repoSlug,omitempty"` // 可选仓库名称。
	Badge    string `json:"badge,omitempty"`    // 可选短标签。
}

// CoCreatorSocialLinkDTO 职责：传递视频或社交链接；使用：作者主页；边界：仅允许合法 HTTPS。
type CoCreatorSocialLinkDTO struct {
	Platform string `json:"platform"` // 链接平台。
	Label    string `json:"label"`    // 展示名称。
	URL      string `json:"url"`      // 链接的 HTTPS 地址。
}

// CoCreatorProfileDTO 职责：描述定制作者主页；使用：主页编辑器和公开档案；边界：不包括任意样式或 HTML。
type CoCreatorProfileDTO struct {
	Tagline       string                   `json:"tagline"`       // 定位标语。
	Bio           string                   `json:"bio"`           // 个人简介。
	SpecialtyTags []string                 `json:"specialtyTags"` // 擅长标签。
	Projects      []CoCreatorProjectDTO    `json:"projects"`      // 按展示顺序排列的精选项目。
	SocialLinks   []CoCreatorSocialLinkDTO `json:"socialLinks"`   // 按展示顺序排列的视频和社交链接。
	PinnedPostIDs []uint                   `json:"pinnedPostIds"` // 本人公开帖 ID。
	AccentTheme   string                   `json:"accentTheme"`   // 枚举化的强调色。
}

// UpdateCoCreatorProfileRequest 职责：承载主页覆盖更新；使用：UpdateProfile；边界：列表空值送空数组以支持清空。
type UpdateCoCreatorProfileRequest CoCreatorProfileDTO

// CoCreatorStateDTO 职责：提供共创本人状态；使用：作者主页编辑器；边界：关联记录不存在时可空。
type CoCreatorStateDTO struct {
	Membership             *CoCreatorMembershipDTO           `json:"membership"`                       // 本人成员资格。
	Profile                *CoCreatorProfileDTO              `json:"profile"`                          // 本人定制主页。
	GovernanceCapabilities *community.GovernanceCapabilities `json:"governanceCapabilities,omitempty"` // 本人实时治理能力。
	MuteStatus             *community.MuteStatus             `json:"muteStatus,omitempty"`             // 本人当前禁言状态。
}
