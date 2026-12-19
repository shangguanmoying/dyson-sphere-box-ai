package forum

// 文件职责：声明论坛页面读取、公开写入、作者主页、创作管理与资源传输的接口策略。
// 使用：论坛 helper 与应用启动的请求目录。
// 边界：回复与私有帖子详情只合并在途读取，其余列表、概览、档案与成长视图启用会话内视图快照，论坛写入后的缓存失效由策略中间件统一触发。

import (
	"net/http"
	"time"

	api "DysonSphereBox/apiDefinition"
	"DysonSphereBox/apiDefinition/cocreator"
	"DysonSphereBox/apiDefinition/community"
)

// 职责：声明论坛请求策略标识和传输限制；使用：论坛接口与失效来源引用；边界：扩展中间件由论坛辅助层注册。
const (
	// PublishPostID 职责：标识发帖写接口，供列表、作者主页与个人创作视图声明失效来源；边界：仅用于请求目录关联。
	PublishPostID = "forum.publishPost"
	// UpdatePostID 职责：标识帖子编辑/重提写接口；使用：写后失效帖子列表、详情、作者主页与我的帖子；边界：仅用于请求目录关联。
	UpdatePostID = "forum.updatePost"
	// DeletePostID 职责：标识删帖写接口；使用：写后失效帖子列表、详情、作者主页与我的帖子；边界：仅用于请求目录关联。
	DeletePostID = "forum.deletePost"
	// PublishReplyID 职责：标识发回复写接口；使用：写后失效帖子列表、详情、回复与作者统计；边界：仅用于请求目录关联。
	PublishReplyID = "forum.publishReply"
	// DeleteReplyID 职责：标识撤回评论写接口；使用：写后失效帖子列表、详情、回复分页、子回复分页、作者档案与个人统计；边界：仅用于请求目录关联。
	DeleteReplyID = "forum.deleteReply"
	// UploadMyBannerID 职责：标识个人主页封面上传写接口；使用：写后立即失效作者公开档案视图缓存；边界：仅用于请求目录关联。
	UploadMyBannerID = "forum.uploadMyBanner"
	// DeleteMyBannerID 职责：标识个人主页封面移除写接口；使用：写后立即失效作者公开档案视图缓存；边界：仅用于请求目录关联。
	DeleteMyBannerID = "forum.deleteMyBanner"
	// EquipMyTitleID 职责：标识头衔佩戴写接口；使用：写入成功后失效当前会话的论坛视图；边界：失效规则无须指定帖子或作者 ID。
	EquipMyTitleID = "forum.equipMyTitle"
	// NormalizePage 职责：标识分页归一化前置中间件；使用：分页查询在生成缓存键前规范 page 与 pageSize；边界：由 helper/forum 注册。
	NormalizePage api.MiddlewareID = "forum.normalizePage"
	// InvalidatePublished 职责：标识公开发布回执失效后置中间件；使用：仅当回执返回正整数 ID 时触发对应失效；边界：由 helper/forum 注册。
	InvalidatePublished api.MiddlewareID = "forum.invalidatePublished"
	// InvalidateMutation 职责：标识写操作无条件失效后置中间件；使用：帖子编辑、删除、封面或佩戴状态写入成功后立即失效依赖视图；边界：由论坛辅助层注册。
	InvalidateMutation = community.InvalidateRelatedViews
	// JSONRequestLimit 职责：限制论坛 JSON 或首段元数据体积为 1 MiB；使用：接口策略统一约束；边界：不含文件流部分。
	JSONRequestLimit = 1 << 20
	// transferTimeout 职责：限制大文件上传与下载的单次传输时限为 15 分钟；使用：发帖、编辑、带图回复与下载策略；边界：不用于普通 JSON 查询。
	transferTimeout = 15 * time.Minute
)

// 职责：声明论坛各视图的读取策略；使用：论坛辅助层执行读取；边界：论坛快照仅限当前可信会话，支持后台重验和显式强刷。
var (
	// CategoriesAPI 职责：查询论坛启用分类列表（2 分钟冷却与 10 分钟快照）；使用：QueryCategories；边界：Force 可跳过缓存。
	CategoriesAPI = forumQuery("forum.categories", "查询论坛分类", PathCategories, 2*time.Minute, 10*time.Minute, false,
		api.CacheSource{API: EquipMyTitleID})
	// LimitsAPI 职责：查询服务端当前生效的论坛内容与附件限制（2 分钟冷却与 10 分钟快照）；使用：QueryLimits；边界：Force 可跳过缓存。
	LimitsAPI = forumQuery("forum.limits", "读取论坛内容与附件限制", PathLimits, 2*time.Minute, 10*time.Minute, false)
	// PostsAPI 职责：分页查询可见帖子列表（20 秒冷却与 5 分钟快照）；使用：QueryPosts；边界：发布、编辑、删帖、发回复或切换头衔后按规则失效。
	PostsAPI = forumQuery("forum.posts", "查询帖子分页", PathPosts, 20*time.Second, 5*time.Minute, true,
		api.CacheSource{API: SetPostFeaturedID},
		api.CacheSource{API: HideTargetID},
		api.CacheSource{API: WithdrawReplyByModeratorID},
		api.CacheSource{API: PublishPostID, MatchTarget: true},
		api.CacheSource{API: UpdatePostID},
		api.CacheSource{API: DeletePostID},
		api.CacheSource{API: PublishReplyID},
		api.CacheSource{API: DeleteReplyID},
		api.CacheSource{API: EquipMyTitleID})
	// PostDetailAPI 职责：读取单篇公开帖子详情（15 秒冷却与 3 分钟快照）；使用：QueryPostDetail；边界：帖子写入按目标失效，切换头衔失效全部详情。
	PostDetailAPI = postDetailQuery("forum.postDetail", "读取帖子详情", PathPostDetail, 15*time.Second, 3*time.Minute,
		api.CacheSource{API: SetPostFeaturedID, MatchTarget: true},
		api.CacheSource{API: HideTargetID},
		api.CacheSource{API: WithdrawReplyByModeratorID, MatchTarget: true},
		api.CacheSource{API: UpdatePostID, MatchTarget: true},
		api.CacheSource{API: DeletePostID, MatchTarget: true},
		api.CacheSource{API: PublishReplyID, MatchTarget: true},
		api.CacheSource{API: DeleteReplyID, MatchTarget: true},
		api.CacheSource{API: EquipMyTitleID})
	// RepliesAPI 职责：分页查询单帖回复（15 秒冷却与 3 分钟快照）；使用：QueryReplies；边界：新回复、撤回回复、删帖或切换头衔后失效。
	RepliesAPI = forumQuery("forum.replies", "查询回复分页", PathPostReplies, 15*time.Second, 3*time.Minute, true,
		api.CacheSource{API: HideTargetID},
		api.CacheSource{API: WithdrawReplyByModeratorID, MatchTarget: true},
		api.CacheSource{API: PublishReplyID, MatchTarget: true},
		api.CacheSource{API: DeleteReplyID, MatchTarget: true},
		api.CacheSource{API: DeletePostID, MatchTarget: true},
		api.CacheSource{API: EquipMyTitleID})
	// ReplyChildrenAPI 职责：分页查询指定主楼下的全部可见子回复（15 秒冷却与 3 分钟快照）；使用：QueryReplyChildren；边界：同帖新回复、撤回回复、删帖或切换头衔后失效。
	ReplyChildrenAPI = forumQuery("forum.replyChildren", "查询主楼子回复分页", PathPostReplyChildren, 15*time.Second, 3*time.Minute, true,
		api.CacheSource{API: HideTargetID},
		api.CacheSource{API: WithdrawReplyByModeratorID, MatchTarget: true},
		api.CacheSource{API: PublishReplyID, MatchTarget: true},
		api.CacheSource{API: DeleteReplyID, MatchTarget: true},
		api.CacheSource{API: DeletePostID, MatchTarget: true},
		api.CacheSource{API: EquipMyTitleID})
	// AuthorProfileAPI 职责：读取作者公开档案、创作统计和成长摘要（30 秒冷却与 5 分钟快照）；使用：QueryAuthorProfile；边界：内容写入、封面变更或切换头衔后失效。
	AuthorProfileAPI = forumQuery("forum.authorProfile", "读取作者公开档案", PathAuthorProfile, 30*time.Second, 5*time.Minute, false,
		api.CacheSource{API: SetPostFeaturedID},
		api.CacheSource{API: HideTargetID},
		api.CacheSource{API: WithdrawReplyByModeratorID},
		api.CacheSource{API: cocreator.UpdateProfileID, MatchTarget: true},
		api.CacheSource{API: community.MuteUserID, MatchTarget: true},
		api.CacheSource{API: community.UnmuteUserID, MatchTarget: true},
		api.CacheSource{API: community.BanUserID, MatchTarget: true},
		api.CacheSource{API: community.UnbanUserID, MatchTarget: true},
		api.CacheSource{API: PublishPostID},
		api.CacheSource{API: UpdatePostID},
		api.CacheSource{API: DeletePostID},
		api.CacheSource{API: PublishReplyID},
		api.CacheSource{API: DeleteReplyID},
		api.CacheSource{API: UploadMyBannerID},
		api.CacheSource{API: DeleteMyBannerID},
		api.CacheSource{API: EquipMyTitleID})
	// MyPostsAPI 职责：分页查询当前账号全状态帖子列表（15 秒冷却与 5 分钟快照）；使用：QueryMyPosts；边界：仅限当前登录会话，Force 可跳过缓存，发帖、编辑、删帖、回复或切换头衔后失效。
	MyPostsAPI = forumQuery("forum.myPosts", "查询我的帖子分页", PathMyPosts, 15*time.Second, 5*time.Minute, true,
		api.CacheSource{API: SetPostFeaturedID},
		api.CacheSource{API: HideTargetID},
		api.CacheSource{API: WithdrawReplyByModeratorID},
		api.CacheSource{API: PublishPostID},
		api.CacheSource{API: UpdatePostID},
		api.CacheSource{API: DeletePostID},
		api.CacheSource{API: PublishReplyID},
		api.CacheSource{API: DeleteReplyID},
		api.CacheSource{API: EquipMyTitleID})
	// MyPostDetailAPI 职责：读取当前账号私有帖子详情（15 秒冷却与 3 分钟快照）；使用：QueryMyPostDetail；边界：编辑、删除或切换头衔后失效。
	MyPostDetailAPI = postDetailQuery("forum.myPostDetail", "读取我的帖子私有详情", PathMyPostDetail, 15*time.Second, 3*time.Minute,
		api.CacheSource{API: SetPostFeaturedID, MatchTarget: true},
		api.CacheSource{API: HideTargetID},
		api.CacheSource{API: WithdrawReplyByModeratorID, MatchTarget: true},
		api.CacheSource{API: UpdatePostID, MatchTarget: true},
		api.CacheSource{API: DeletePostID, MatchTarget: true},
		api.CacheSource{API: EquipMyTitleID})
	// MyOverviewAPI 职责：读取当前账号托管空间配额与帖子计数（20 秒冷却与 5 分钟快照 + 在途合并）；使用：QueryMyOverview；边界：仅限当前登录会话，Force 可跳过缓存，内容写入、隐藏或切换头衔后失效。
	MyOverviewAPI = forumQuery("forum.myOverview", "读取我的创作概览与配额", PathMyOverview, 20*time.Second, 5*time.Minute, false,
		api.CacheSource{API: HideTargetID},
		api.CacheSource{API: PublishPostID},
		api.CacheSource{API: UpdatePostID},
		api.CacheSource{API: DeletePostID},
		api.CacheSource{API: PublishReplyID},
		api.CacheSource{API: DeleteReplyID},
		api.CacheSource{API: EquipMyTitleID})
	// MyTitlesAPI 职责：读取当前账号完整头衔与成长中心（30 秒冷却与 5 分钟快照）；使用：QueryMyTitles；边界：Force 可跳过缓存，发帖、回复、编辑、删帖或切换头衔后失效。
	MyTitlesAPI = forumQuery("forum.myTitles", "读取我的头衔与成长", PathMyTitles, 30*time.Second, 5*time.Minute, false,
		api.CacheSource{API: PublishPostID},
		api.CacheSource{API: PublishReplyID},
		api.CacheSource{API: DeleteReplyID},
		api.CacheSource{API: UpdatePostID},
		api.CacheSource{API: DeletePostID},
		api.CacheSource{API: EquipMyTitleID})
	// TitleStylesheetAPI 职责：声明头衔样式表的读取策略；使用：QueryTitleStylesheet；边界：2 分钟冷却与 10 分钟快照，支持强制刷新，佩戴变更后失效。
	TitleStylesheetAPI = forumQuery("forum.titleStylesheet", "读取论坛头衔自定义样式表", PathTitleStylesheet, 2*time.Minute, 10*time.Minute, false,
		api.CacheSource{API: EquipMyTitleID})
)

// 职责：声明论坛实时读写与传输接口；使用：服务和辅助层发起请求；边界：只有声明失效策略的写接口会更新视图缓存。
var (
	// PublishPostAPI 职责：提交新建帖子 multipart 请求；使用：ForumService.PublishPost；边界：使用长上传时限。
	PublishPostAPI = forumPublication(PublishPostID, "发布帖子", PathPosts)
	// UpdatePostAPI 职责：提交编辑或驳回重提帖子 multipart PUT 请求；使用：ForumService.UpdatePost；边界：成功后无条件失效关联视图缓存。
	UpdatePostAPI = forumMutationUpload(UpdatePostID, "编辑或重提帖子", http.MethodPut, PathPostDetail)
	// DeletePostAPI 职责：提交删除帖子 DELETE 请求；使用：ForumService.DeletePost；边界：仅作者本人可调用，成功后失效关联视图缓存。
	DeletePostAPI = forumMutationJSON(DeletePostID, "删除帖子", http.MethodDelete, PathPostDetail)
	// PublishReplyAPI 职责：提交帖子回复 JSON 或 multipart 请求；使用：ForumService.PublishReply；边界：带图使用长上传时限。
	PublishReplyAPI = forumPublication(PublishReplyID, "发布回复", PathPostReplies)
	// DeleteReplyAPI 职责：提交作者撤回本人评论 DELETE 请求；使用：ForumService.DeleteReply；边界：仅评论作者本人可撤回已公开可见回复，成功后无条件失效关联视图缓存。
	DeleteReplyAPI = forumMutationJSON(DeleteReplyID, "撤回评论", http.MethodDelete, PathPostReplyDetail)
	// EquipMyTitleAPI 职责：提交佩戴头衔或恢复自动佩戴；使用：EquipMyTitle 发送 JSON PUT；边界：不缓存写入结果，成功后立即失效论坛视图。
	EquipMyTitleAPI = forumMutationJSON(EquipMyTitleID, "切换佩戴头衔", http.MethodPut, PathMyTitleEquip)
	// ReportAPI 职责：提交内容举报；使用：ForumService.Report；边界：不失效浏览缓存。
	ReportAPI = forumJSON("forum.report", "提交举报", http.MethodPost, PathReports)
	// CreatePostShareAPI 职责：幂等生成公开帖子短链；使用：用户点击分享；边界：不缓存，限频由服务端执行。
	CreatePostShareAPI = forumJSON("forum.createPostShare", "生成帖子分享链接", http.MethodPost, PathPostShare)
	// ResolvePostShareAPI 职责：实时反查短码；使用：深链与粘贴搜索；边界：不复用结果，以服从撤销与下架。
	ResolvePostShareAPI = forumJSON("forum.resolvePostShare", "解析帖子分享链接", http.MethodGet, PathShareResolve)
	// ReviewAPI 职责：按审核记录 ID 读取作者审核结果；使用：ForumService.PublicationReview；边界：实时读取。
	ReviewAPI = forumJSON("forum.review", "读取作者审核记录", http.MethodGet, PathPublicationReview)
	// ResourceAPI 职责：实时复核单个可见资源的最新元数据；使用：ForumService.GetResource 与下载前复核；边界：不缓存。
	ResourceAPI = forumJSON("forum.resource", "复核资源可用性", http.MethodGet, PathResource)
	// ReplyLocateAPI 职责：按回复 ID 实时定位主楼页码与子回复页码；使用：QueryReplyLocation 供站内信与审核通知精准跳转；边界：不缓存。
	ReplyLocateAPI = forumJSON("forum.replyLocate", "定位回复页码", http.MethodGet, PathPostReplyLocate)
	// MentionUsersSearchAPI 职责：按昵称关键词实时检索可 @ 用户候选；使用：QueryMentionUsers 供编辑器内联检索器懒加载；边界：不缓存。
	MentionUsersSearchAPI = forumJSON("forum.mentionUsersSearch", "检索可提及用户", http.MethodGet, PathMentionUsersSearch)
	// DownloadAPI 职责：流式下载托管文件；使用：DownloadVerifiedFile；边界：使用长传输时限。
	DownloadAPI = forumOSSStream("forum.download", "下载托管文件", http.MethodGet, PathResourceDownload, api.FileResponse, transferTimeout)
	// MediaAPI 职责：流式读取图片或 Range 视频；使用：MediaProxyMiddleware；边界：支持作者私读。
	MediaAPI = forumOSSStream("forum.media", "读取媒体内容", http.MethodGet, PathResourceContent, api.RangeResponse, 0)
	// MediaHeadAPI 职责：读取媒体响应头；使用：MediaProxyMiddleware；边界：不返回响应体。
	MediaHeadAPI = forumOSSStream("forum.mediaHead", "读取媒体响应头", http.MethodHead, PathResourceContent, api.RangeResponse, 0)
	// UploadMyBannerAPI 职责：以 multipart 上传或替换当前登录作者的个人主页封面；使用：helper/forum.UploadMyBanner；边界：成功后无条件失效作者档案缓存。
	UploadMyBannerAPI = forumMutationUpload(UploadMyBannerID, "上传个人主页封面", http.MethodPost, PathMyBanner)
	// DeleteMyBannerAPI 职责：移除当前登录作者的个人主页封面；使用：helper/forum.DeleteMyBanner；边界：可安全重复执行，成功后无条件失效作者档案缓存。
	DeleteMyBannerAPI = forumMutationJSON(DeleteMyBannerID, "移除个人主页封面", http.MethodDelete, PathMyBanner)
	// AuthorBannerAPI 职责：经鉴权流式读取指定作者个人主页封面原图；使用：MediaProxyMiddleware；边界：支持可选 v 版本查询参数与 Range 请求。
	AuthorBannerAPI = forumStream("forum.authorBanner", "读取作者主页封面", http.MethodGet, PathAuthorBanner, api.RangeResponse, 0)
	// AuthorBannerHeadAPI 职责：经鉴权读取指定作者个人主页封面响应头；使用：MediaProxyMiddleware；边界：不返回响应体。
	AuthorBannerHeadAPI = forumStream("forum.authorBannerHead", "读取作者主页封面响应头", http.MethodHead, PathAuthorBanner, api.RangeResponse, 0)
)

// forumJSON 复用论坛普通 JSON 的时限、大小和外壳校验。
// 职责：构造已验证会话下的标准论坛 JSON 接口描述。
// 使用：本文件各类论坛查询与写接口构建辅助函数调用。
// 边界：要求响应外壳包含 msg 字段，不处理文件流。
func forumJSON(id, description, method, path string) *api.ApiDesc {
	return &api.ApiDesc{
		ID: id, Description: description, URL: path, Method: method, Auth: api.AuthVerified,
		Timeout: 15 * time.Second, RequestLimit: JSONRequestLimit, ResponseLimit: 8 << 20,
		Envelope: api.EnvelopePolicy{RequireMessage: true},
	}
}

// forumQuery 显式声明视图快照、分页准备和写后失效来源。
// 职责：构造论坛只读查询策略。
// 使用：分类、列表、详情、回复、作者档案与个人创作视图声明。
// 边界：ttl 为 0 时仅合并在途请求，不保留进程内缓存。
func forumQuery(id, description, path string, revalidateAfter, ttl time.Duration, paged bool, sources ...api.CacheSource) *api.ApiDesc {
	desc := forumJSON(id, description, http.MethodGet, path)
	desc.ShareRequest = true
	// 任意活动操作均可能改变账号头衔或权限，客户端不推断处理器。
	desc.Cache.HitSource = append(sources, api.CacheSource{API: community.ActivityActionID})
	if ttl > 0 {
		desc.Cache.Mode, desc.Cache.TTL, desc.Cache.RevalidateAfter = api.ViewSnapshot, ttl, revalidateAfter
	}
	if paged {
		desc.BeforeMiddleware = []api.MiddlewareID{NormalizePage}
	}
	return desc
}

// 职责：为帖子详情启用不可见检测；使用：公开与私读详情声明；边界：只有确认下架的后台重验发移除事件。
func postDetailQuery(id, description, path string, revalidateAfter, ttl time.Duration, sources ...api.CacheSource) *api.ApiDesc {
	desc := forumQuery(id, description, path, revalidateAfter, ttl, false, sources...)
	desc.Cache.RemoveOnNotFound = true
	return desc
}

// forumPublication 为 JSON 和 multipart 提交共用可见性回执，上传时读取独立长时限。
// 职责：构造新建发帖与发表回复的接口策略。
// 使用：PublishPostAPI 与 PublishReplyAPI 声明。
// 边界：是否触发失效由 InvalidatePublished 检查回执决定。
func forumPublication(id, description, path string) *api.ApiDesc {
	desc := forumJSON(id, description, http.MethodPost, path)
	desc.UploadTimeout = transferTimeout
	desc.AfterMiddleware = []api.MiddlewareID{InvalidatePublished}
	return desc
}

// forumMutationUpload 构造带大文件上传且成功后必触发缓存失效的写接口策略。
// 职责：为 PUT 编辑/重提帖子提供长上传时限与无条件失效中间件。
// 使用：UpdatePostAPI 声明。
// 边界：即使编辑后转入 pending，也必须失效公开列表与详情缓存。
func forumMutationUpload(id, description, method, path string) *api.ApiDesc {
	desc := forumJSON(id, description, method, path)
	desc.UploadTimeout = transferTimeout
	desc.AfterMiddleware = []api.MiddlewareID{InvalidateMutation}
	return desc
}

// forumMutationJSON 构造无文件上传且成功后必触发缓存失效的 JSON 写接口策略。
// 职责：为 DELETE 删帖等写操作绑定无条件失效中间件。
// 使用：DeletePostAPI、EquipMyTitleAPI 等接口声明。
// 边界：仅适用于普通 JSON 写响应。
func forumMutationJSON(id, description, method, path string) *api.ApiDesc {
	desc := forumJSON(id, description, method, path)
	desc.AfterMiddleware = []api.MiddlewareID{InvalidateMutation}
	return desc
}

// forumStream 复用论坛鉴权外壳，仅将合法流式响应交给文件或媒体处理。
// 职责：构造托管文件下载与媒体流代理策略。
// 使用：托管资源和作者封面接口声明。
// 边界：不进入 JSON 外壳成功解码。
func forumStream(id, description, method, path string, mode api.ResponseMode, timeout time.Duration) *api.ApiDesc {
	desc := forumJSON(id, description, method, path)
	desc.Response, desc.Timeout = mode, timeout
	return desc
}

// forumOSSStream 职责：声明支持 OSS 直连的托管资源流；使用：媒体与下载端点；边界：作者封面沿用普通流策略。
func forumOSSStream(id, description, method, path string, mode api.ResponseMode, timeout time.Duration) *api.ApiDesc {
	desc := forumStream(id, description, method, path, mode, timeout)
	desc.OSSRedirect = true
	return desc
}

// Endpoints 职责：提供论坛请求目录；使用：应用启动加载；边界：返回独立列表。
func Endpoints() []*api.ApiDesc {
	return []*api.ApiDesc{
		CategoriesAPI, LimitsAPI, PostsAPI, PostDetailAPI, RepliesAPI, ReplyChildrenAPI,
		AuthorProfileAPI, MyPostsAPI, MyPostDetailAPI, MyOverviewAPI, MyTitlesAPI, TitleStylesheetAPI,
		PublishPostAPI, UpdatePostAPI, DeletePostAPI, PublishReplyAPI, DeleteReplyAPI,
		UploadMyBannerAPI, DeleteMyBannerAPI, EquipMyTitleAPI,
		CreatePostShareAPI, ResolvePostShareAPI,
		ReportAPI, ReviewAPI, ResourceAPI, ReplyLocateAPI, MentionUsersSearchAPI, DownloadAPI, MediaAPI, MediaHeadAPI,
		AuthorBannerAPI, AuthorBannerHeadAPI,
		SetPostFeaturedAPI, HideTargetAPI, WithdrawReplyByModeratorAPI,
	}
}
