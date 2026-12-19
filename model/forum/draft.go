package forum

// 文件职责：定义社区论坛本地草稿的 GORM SQLite 持久化模型。
// 使用：由 model/forum/enter.go 注册并在启动时由 core.InitDatabase 自动迁移，由 helper/forum/drafts.go 读写。
// 边界：仅描述数据库表结构，不包含网络 DTO、会话鉴权逻辑或本地文件操作。

import (
	"time"

	"gorm.io/datatypes"
)

// Draft 保存当前账号在桌面端尚未发布的论坛发帖草稿。
// 职责：按服务器与账号主体作用域隔离持久化标题、正文、裁剪封面与本地资源绑定快照。
// 使用：草稿箱列表、读取、保存与删除操作通过 core.GLOBAL.DB 读写该表。
// 边界：ScopeKey 仅含服务器标识与账号主体 ID，严禁写入令牌或敏感凭据；大文件只记录本机路径而非文件内容。
type Draft struct {
	// ID 职责：本地草稿自增主键；使用：更新、读取与删除定位；边界：正整数。
	ID uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	// ScopeKey 职责：账号与服务器隔离作用域键（serverKey + "\n" + subjectId）；使用：防止切号或切服后串读草稿；边界：建索引，不含凭据。
	ScopeKey string `gorm:"type:varchar(255);not null;index:idx_forum_draft_scope_updated,priority:1" json:"scopeKey"`
	// CategoryID 职责：草稿所选论坛分类 ID；使用：恢复编辑器分类；边界：未选择时为 0。
	CategoryID uint `gorm:"not null;default:0" json:"categoryId"`
	// Title 职责：草稿标题；使用：草稿列表与编辑回填；边界：纯文本，不超过 120 字符。
	Title string `gorm:"type:varchar(255);not null;default:''" json:"title"`
	// Excerpt 职责：草稿正文纯文本摘要；使用：草稿箱列表快速展示；边界：由 helper 截断保存。
	Excerpt string `gorm:"type:varchar(512);not null;default:''" json:"excerpt"`
	// Body 职责：草稿 Markdown 正文；使用：回填编辑器；边界：不超过 10,000 字符。
	Body string `gorm:"type:text;not null;default:''" json:"body"`
	// CoverJPEG 职责：已裁剪封面 JPEG Base64；使用：回填封面预览；边界：空串表示无封面，最大 1 MiB 原始字节对应 Base64。
	CoverJPEG string `gorm:"type:text;not null;default:''" json:"coverJpeg"`
	// ResourceSummary 职责：已绑资源的简短中文摘要（如「2 张图片、1 份蓝图」）；使用：草稿列表展示；边界：可为空。
	ResourceSummary string `gorm:"type:varchar(255);not null;default:''" json:"resourceSummary"`
	// Bindings 职责：前端已选资源路径与内联/市场引用的 JSON 快照；使用：恢复绑定与本地预览；边界：仅存路径与元数据，不存二进制文件。
	Bindings datatypes.JSON `gorm:"type:text" json:"bindings"`
	// CreatedAt 职责：首次创建时间；使用：审计辅助；边界：由 GORM 自动维护。
	CreatedAt time.Time `json:"createdAt"`
	// UpdatedAt 职责：最近保存时间；使用：草稿箱倒序展示；边界：带复合索引。
	UpdatedAt time.Time `gorm:"index:idx_forum_draft_scope_updated,priority:2,sort:desc" json:"updatedAt"`
}

// TableName 指定社区论坛本地草稿表名。
// 职责：固定 SQLite 表名为 forum_local_drafts，避免与其他业务表混淆。
// 使用：由 GORM 自动调用。
// 边界：纯常量表名返回。
func (Draft) TableName() string {
	return "forum_local_drafts"
}
