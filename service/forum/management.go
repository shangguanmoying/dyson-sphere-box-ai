package forum

// 文件职责：提供社区论坛「作者首页、我的帖子、配额概览、编辑重提与删帖」的 Wails 业务服务方法。
// 使用：由前端社区论坛服务封装通过生成的 ForumService 绑定调用。
// 边界：本文件仅包含 ForumService 方法，不定义包级自由函数；网络传输、校验、缓存失效与日志构造委托给 helper/forum。

import (
	"strconv"
	"strings"
	"unicode/utf8"

	api "DysonSphereBox/apiDefinition/forum"
	forumHelper "DysonSphereBox/helper/forum"
)

// AuthorProfile 查询指定作者的公开档案、创作统计与成长摘要。
// 职责：返回作者资料、封面、创作统计及公开成长信息，归一化已获得头衔列表。
// 使用：用户点击任意帖子或回复的作者头像/昵称进入作者首页时调用。
// 边界：沿用请求层的错误规则，缺省的头衔列表初始化为空切片。
func (service *ForumService) AuthorProfile(input api.AuthorProfileRequest) (api.AuthorProfile, error) {
	profile, err := forumHelper.QueryAuthorProfile(service.callerContext(), input)
	if err != nil {
		return api.AuthorProfile{}, err
	}
	if profile.Titles == nil {
		profile.Titles = []api.AuthorTitleItem{}
	}
	return profile, nil
}

// UploadMyBanner 上传或替换当前登录作者的个人主页封面图片。
// 职责：校验图片体积/格式/尺寸并通过 POST /client/forum/my/banner 提交，成功后记录审计日志。
// 使用：用户在本人主页顶部封面区选择并裁剪封面图片确认后调用。
// 边界：仅支持 JPEG/PNG/WebP、≤ 2 MiB、≤ 2560×1024；独立于帖子审核与 2 GiB 托管配额；限频返回 rateLimited。
func (service *ForumService) UploadMyBanner(input api.UploadMyBannerRequest) (api.AuthorBannerResult, error) {
	result, err := forumHelper.UploadMyBanner(service.callerContext(), input.SessionKey, input.FileName, input.ContentBase64)
	if err == nil {
		forumHelper.RecordAction("uploadMyBanner", "更新个人主页封面", "论坛服务确认个人主页封面已更新", map[string]interface{}{
			"banner": result.Banner,
		})
	}
	return result, err
}

// DeleteMyBanner 移除当前登录作者的个人主页封面并恢复默认背景。
// 职责：调用 DELETE /client/forum/my/banner 清空自定义封面，成功后记录审计日志。
// 使用：用户在本人主页封面区点击「恢复默认」时调用。
// 边界：可安全重复执行，返回结果中的 Banner 为空串。
func (service *ForumService) DeleteMyBanner(input api.SessionRequest) (api.AuthorBannerResult, error) {
	result, err := forumHelper.DeleteMyBanner(service.callerContext(), input.SessionKey)
	if err == nil {
		forumHelper.RecordAction("deleteMyBanner", "移除个人主页封面", "论坛服务确认个人主页封面已恢复默认", nil)
	}
	return result, err
}

// MyPosts 分页查询当前登录作者的全生命周期帖子列表。
// 职责：按状态筛选与关键词搜索拉取我的帖子，并保证切片字段非 nil。
// 使用：「我的帖子」创作管理台加载、切换状态筛选、搜索与翻页时调用。
// 边界：仅返回当前已验证账号本人帖子；默认按最近更新时间倒序。
func (service *ForumService) MyPosts(input api.MyPostListRequest) (api.MyPostPage, error) {
	page, err := forumHelper.QueryMyPosts(service.callerContext(), input)
	if err != nil {
		return api.MyPostPage{}, err
	}
	if page.List == nil {
		page.List = []api.MyPostSummary{}
	}
	for index := range page.List {
		if page.List[index].ResourceTypes == nil {
			page.List[index].ResourceTypes = []string{}
		}
	}
	return page, nil
}

// MyPostDetail 查询当前登录作者单篇帖子（含待审、驳回与版务隐藏）的私有详情。
// 职责：调用 GET /client/forum/my/posts/:id 返回完整正文、资源列表与审核状态信息。
// 使用：作者在「我的帖子」打开编辑画布或私读待审/隐藏帖时调用。
// 边界：他人私有详情由服务端返回 notFound；保证 Resources 与 ResourceTypes 非 nil。
func (service *ForumService) MyPostDetail(input api.PostDetailRequest) (api.MyPostDetail, error) {
	detail, err := forumHelper.QueryMyPostDetail(service.callerContext(), input)
	if err != nil {
		return api.MyPostDetail{}, err
	}
	if detail.Resources == nil {
		detail.Resources = []api.Resource{}
	}
	if detail.ResourceTypes == nil {
		detail.ResourceTypes = []string{}
	}
	return detail, nil
}

// MyOverview 查询当前登录作者的托管空间配额与各状态帖子计数。
// 职责：调用 GET /client/forum/my/overview 返回 2 GiB 配额占用及状态统计。
// 使用：「我的帖子」空间进度卡、筛选计数、顶栏未通过提醒红点及本人主页「创作管理」卡调用。
// 边界：仅反映当前已验证账号，写操作后自动失效缓存并可实时刷新。
func (service *ForumService) MyOverview(input api.SessionRequest) (api.MyOverview, error) {
	return forumHelper.QueryMyOverview(service.callerContext(), input)
}

// UpdatePost 以 multipart/form-data 编辑已发布帖子或修改重提待审/驳回帖。
// 职责：校验标题、正文、封面三态操作、新增本地文件与保留资源参数，发起 PUT /client/forum/posts/:id 并记录审计日志。
// 使用：编辑画布点击「保存修改」或「重新提交审核」时调用；同一草稿重试复用 RequestID。
// 边界：Markdown 通过正文中的 [[resource:<旧数字ID>]] 保留旧资源；纯文本通过 KeepResourceIds 保留旧附件；隐藏帖编辑由服务端返回 conflict。
// 逻辑流：1. 校验帖子 ID、封面动作与文本上限 => 2. 校验互斥资源与新增本地文件 => 3. 流式 multipart PUT 提交 => 4. 记录操作日志并返回最新状态。
func (service *ForumService) UpdatePost(input api.UpdatePostRequest) (api.UpdatePostResult, error) {
	call, err := forumHelper.IDInput(input.SessionKey, input.PostID)
	if err != nil {
		return api.UpdatePostResult{}, err
	}
	requestID := strings.TrimSpace(input.RequestID)
	title := strings.TrimSpace(input.Title)
	bodyFormat := strings.TrimSpace(input.BodyFormat)
	if bodyFormat == "" {
		bodyFormat = "markdown"
	}
	coverAction := strings.TrimSpace(input.CoverAction)
	limits := forumHelper.ActiveLimits(input.SessionKey)
	if requestID == "" || input.CategoryID == 0 || title == "" || strings.TrimSpace(input.Body) == "" {
		return api.UpdatePostResult{}, forumHelper.InvalidInput("请填写分类、标题和正文后再保存")
	}
	if utf8.RuneCountInString(title) > limits.Post.TitleMaxChars {
		return api.UpdatePostResult{}, forumHelper.InvalidInput("帖子标题不能超过 " + strconv.Itoa(limits.Post.TitleMaxChars) + " 个字符")
	}
	if utf8.RuneCountInString(input.Body) > limits.Post.BodyMaxChars {
		return api.UpdatePostResult{}, forumHelper.InvalidInput("帖子正文不能超过 " + strconv.Itoa(limits.Post.BodyMaxChars) + " 个字符")
	}
	if bodyFormat != "markdown" && bodyFormat != "plain" {
		return api.UpdatePostResult{}, forumHelper.InvalidInput("不支持的正文格式")
	}
	switch coverAction {
	case "keep", "remove":
	case "replace":
		if strings.TrimSpace(input.CoverJPEG) == "" {
			return api.UpdatePostResult{}, forumHelper.InvalidInput("更换封面时请先选择并裁剪封面图片")
		}
	default:
		return api.UpdatePostResult{}, forumHelper.InvalidInput("无效的封面更新方式")
	}
	if input.Blueprint != nil && strings.TrimSpace(input.BlueprintFilePath) != "" {
		return api.UpdatePostResult{}, forumHelper.InvalidInput("不能同时提交内联蓝图编码和蓝图文件")
	}
	if input.Blueprint != nil {
		if strings.TrimSpace(input.Blueprint.Name) == "" || utf8.RuneCountInString(strings.TrimSpace(input.Blueprint.Name)) > 120 {
			return api.UpdatePostResult{}, forumHelper.InvalidInput("请填写不超过 120 字的蓝图名称")
		}
		if strings.TrimSpace(input.Blueprint.BlueprintCode) == "" || int64(len(input.Blueprint.BlueprintCode)) > limits.Files.MaxBlueprintBytes || strings.ContainsRune(input.Blueprint.BlueprintCode, 0) {
			return api.UpdatePostResult{}, forumHelper.InvalidInput("内联蓝图编码无效或超过 " + forumHelper.FormatByteLimit(limits.Files.MaxBlueprintBytes) + " 限制")
		}
	}
	if input.Mod != nil && strings.TrimSpace(input.ModFilePath) != "" {
		return api.UpdatePostResult{}, forumHelper.InvalidInput("不能同时提交模组市场引用和模组文件")
	}

	files := make([]forumHelper.MultipartFilePart, 0, len(input.Media)+4)
	if coverAction == "replace" {
		cover, err := forumHelper.CoverPartWithLimit(input.CoverJPEG, limits.Files.MaxCoverBytes)
		if err != nil {
			return api.UpdatePostResult{}, err
		}
		files = append(files, cover)
	}
	if path := strings.TrimSpace(input.BlueprintFilePath); path != "" {
		inspected, err := forumHelper.InspectLocalFileWithLimits("blueprint", path, limits)
		if err != nil {
			return api.UpdatePostResult{}, err
		}
		files = append(files, forumHelper.MultipartFilePart{FieldName: "blueprintFile", File: inspected})
	}
	if path := strings.TrimSpace(input.ModFilePath); path != "" {
		inspected, err := forumHelper.InspectLocalFileWithLimits("mod", path, limits)
		if err != nil {
			return api.UpdatePostResult{}, err
		}
		files = append(files, forumHelper.MultipartFilePart{FieldName: "modFile", File: inspected})
	}
	if path := strings.TrimSpace(input.SaveFilePath); path != "" {
		inspected, err := forumHelper.InspectLocalFileWithLimits("save", path, limits)
		if err != nil {
			return api.UpdatePostResult{}, err
		}
		files = append(files, forumHelper.MultipartFilePart{FieldName: "save", File: inspected})
	}

	seenSlots := make(map[string]struct{}, len(input.Media))
	for _, slot := range input.Media {
		slotName := strings.TrimSpace(slot.Slot)
		if _, duplicated := seenSlots[slotName]; duplicated {
			return api.UpdatePostResult{}, forumHelper.InvalidInput("存在重复的媒体资源槽位")
		}
		seenSlots[slotName] = struct{}{}

		kind, err := service.mediaKindForSlot(slotName, limits.Post.MaxImages, true)
		if err != nil {
			return api.UpdatePostResult{}, err
		}
		inspected, err := forumHelper.InspectLocalFileWithLimits(kind, slot.Path, limits)
		if err != nil {
			return api.UpdatePostResult{}, err
		}
		files = append(files, forumHelper.MultipartFilePart{FieldName: slotName, File: inspected})
	}

	var keepIDs []uint
	if bodyFormat == "plain" && len(input.KeepResourceIds) > 0 {
		keepIDs = input.KeepResourceIds
	}

	payload := struct {
		RequestID       string                     `json:"requestId"`
		CategoryID      uint                       `json:"categoryId"`
		Title           string                     `json:"title"`
		Body            string                     `json:"body"`
		BodyFormat      string                     `json:"bodyFormat"`
		CoverAction     string                     `json:"coverAction"`
		Blueprint       *api.PublishBlueprintInput `json:"blueprint,omitempty"`
		Mod             *api.PublishModInput       `json:"mod,omitempty"`
		KeepResourceIds []uint                     `json:"keepResourceIds,omitempty"`
	}{
		RequestID:       requestID,
		CategoryID:      input.CategoryID,
		Title:           title,
		Body:            input.Body,
		BodyFormat:      bodyFormat,
		CoverAction:     coverAction,
		Blueprint:       input.Blueprint,
		Mod:             input.Mod,
		KeepResourceIds: keepIDs,
	}

	result, err := forumHelper.DoMultipart[api.UpdatePostResult](service.callerContext(), api.UpdatePostAPI, call, "post", payload, files)
	if err == nil {
		forumHelper.RecordAction("updatePost", "更新论坛帖子", "论坛服务确认帖子更新完成", map[string]interface{}{
			"postId":      result.ID,
			"status":      result.Status,
			"categoryId":  input.CategoryID,
			"coverAction": coverAction,
			"fileCount":   len(files),
		})
	}
	return result, err
}

// DeletePost 删除当前登录作者的指定帖子并释放托管文件配额。
// 职责：调用 DELETE /client/forum/posts/:id 并在成功后记录审计日志。
// 使用：「我的帖子」管理台与帖子详情页删除本人帖子时调用。
// 边界：仅作者本人可删除；服务端幂等处理重复删除，成功后立即失效关联缓存。
func (service *ForumService) DeletePost(input api.DeletePostRequest) (api.IDResult, error) {
	call, err := forumHelper.IDInput(input.SessionKey, input.PostID)
	if err != nil {
		return api.IDResult{}, err
	}
	result, err := forumHelper.DoJSON[api.IDResult](service.callerContext(), api.DeletePostAPI, call)
	if err == nil {
		forumHelper.RecordAction("deletePost", "删除论坛帖子", "论坛服务确认帖子已删除并归还配额", map[string]interface{}{
			"postId": input.PostID,
		})
	}
	return result, err
}
