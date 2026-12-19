package forum

// 文件职责：提供社区论坛本地 SQLite 草稿箱的 Wails 服务入口。
// 使用：由前端「我的帖子 -> 草稿箱」与发帖画布「存草稿」调用。
// 边界：本文件仅包含 ForumService 方法，所有数据库读写、作用域校验与本地预览重建由 helper/forum/drafts.go 承接。

import (
	"strings"

	api "DysonSphereBox/apiDefinition/forum"
	forumHelper "DysonSphereBox/helper/forum"
)

// ListLocalDrafts 列出当前已验证账号在本机 SQLite 中保存的全部未发布草稿摘要。
// 职责：校验当前账号会话作用域后按最近更新时间倒序返回草稿列表。
// 使用：「我的帖子 -> 草稿箱」加载与刷新时调用。
// 边界：按服务器与账号主体严格隔离，不访问远端论坛接口。
func (service *ForumService) ListLocalDrafts(input api.SessionRequest) ([]api.LocalDraftSummary, error) {
	scopeKey, err := forumHelper.ResolveDraftScope(input.SessionKey)
	if err != nil {
		return nil, err
	}
	return forumHelper.ListDrafts(scopeKey)
}

// GetLocalDraft 读取指定本地草稿的完整内容并恢复已选图片的本地预览地址。
// 职责：核对账号作用域与草稿 ID 后返回草稿正文、封面、绑定快照与缺失文件提醒。
// 使用：用户点击草稿箱「继续编辑」恢复写作时调用。
// 边界：ID 为 0 或不属于当前账号作用域时返回错误。
func (service *ForumService) GetLocalDraft(input api.LocalDraftIDRequest) (api.LocalDraftDetail, error) {
	if input.ID == 0 {
		return api.LocalDraftDetail{}, forumHelper.InvalidInput("缺少有效的草稿标识")
	}
	scopeKey, err := forumHelper.ResolveDraftScope(input.SessionKey)
	if err != nil {
		return api.LocalDraftDetail{}, err
	}
	return forumHelper.GetDraft(scopeKey, input.ID)
}

// SaveLocalDraft 新建或原地更新当前账号的本地发帖草稿。
// 职责：校验标题/正文长度与可选封面合法性后写入 SQLite，并记录本地操作日志。
// 使用：发帖画布点击「保存草稿」时调用。
// 边界：空标题空正文且无附件时拒绝保存；仅保存本地路径元数据，不复制大文件二进制。
func (service *ForumService) SaveLocalDraft(input api.SaveLocalDraftRequest) (api.LocalDraftSummary, error) {
	scopeKey, err := forumHelper.ResolveDraftScope(input.SessionKey)
	if err != nil {
		return api.LocalDraftSummary{}, err
	}
	limits := forumHelper.ActiveLimits(input.SessionKey)
	if err := forumHelper.ValidateDraftTextLengthsWithLimits(input.Title, input.Body, limits); err != nil {
		return api.LocalDraftSummary{}, err
	}
	if strings.TrimSpace(input.CoverJPEG) != "" {
		if _, err := forumHelper.CoverPartWithLimit(input.CoverJPEG, limits.Files.MaxCoverBytes); err != nil {
			return api.LocalDraftSummary{}, err
		}
	}
	if strings.TrimSpace(input.Title) == "" && strings.TrimSpace(input.Body) == "" && strings.TrimSpace(input.CoverJPEG) == "" && strings.TrimSpace(input.ResourceSummary) == "" {
		return api.LocalDraftSummary{}, forumHelper.InvalidInput("草稿内容为空，无需保存")
	}
	summary, err := forumHelper.SaveDraft(scopeKey, input)
	if err == nil {
		forumHelper.RecordAction("saveDraft", "保存论坛本地草稿", "已将未发布帖子草稿存入本地数据库", map[string]interface{}{
			"draftId":    summary.ID,
			"categoryId": summary.CategoryID,
			"hasCover":   summary.HasCover,
		})
	}
	return summary, err
}

// DeleteLocalDraft 删除当前账号作用域下的指定本地草稿。
// 职责：校验账号作用域后删除 SQLite 草稿记录。
// 使用：草稿箱点击删除，或草稿正式发布成功后自动清理对应草稿时调用。
// 边界：不删除用户磁盘上的原图片、蓝图、模组或存档文件。
func (service *ForumService) DeleteLocalDraft(input api.LocalDraftIDRequest) error {
	if input.ID == 0 {
		return forumHelper.InvalidInput("缺少有效的草稿标识")
	}
	scopeKey, err := forumHelper.ResolveDraftScope(input.SessionKey)
	if err != nil {
		return err
	}
	if err := forumHelper.DeleteDraft(scopeKey, input.ID); err != nil {
		return err
	}
	forumHelper.RecordAction("deleteDraft", "删除论坛本地草稿", "已移除本地论坛草稿记录", map[string]interface{}{
		"draftId": input.ID,
	})
	return nil
}
