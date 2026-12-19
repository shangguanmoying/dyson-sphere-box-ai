package forum

// 文件职责：维护社区论坛的桌面客户端相对接口路径模板。
// 使用：由论坛 helper 结合 utils.ResolveAPIPath 构造请求路径。
// 边界：仅声明玩家侧相对路径，不包含后台版务路由或服务器基址。

// 社区论坛玩家接口路径仅用于已验证账号会话。
const (
	// PathCategories 查询启用的论坛分类列表。
	PathCategories = "/client/forum/categories"
	// PathLimits 查询服务端当前生效的论坛内容与附件限制配置。
	PathLimits = "/client/forum/limits"
	// PathPosts 分页查询可见帖子（支持分类、作者、关键词与排序）或发布新帖子。
	PathPosts = "/client/forum/posts"
	// PathPostDetail 查询单篇帖子详情、提交编辑更新或删除帖子。
	PathPostDetail = "/client/forum/posts/{{ID}}"
	// PathPostShare 生成或获取公开可见帖子的分享短链。
	PathPostShare = "/client/forum/posts/{{ID}}/share"
	// PathShareResolve 按有效分享短码定位公开可见帖子。
	PathShareResolve = "/client/forum/shares/{{Code}}"
	// PathPostReplies 分页查询或提交指定帖子的回复。
	PathPostReplies = "/client/forum/posts/{{ID}}/replies"
	// PathPostReplyDetail 撤回当前登录作者本人发布的单条可见回复（主楼或二级子回复）。
	PathPostReplyDetail = "/client/forum/posts/{{PostID}}/replies/{{ReplyID}}"
	// PathPostReplyChildren 分页查询指定主楼下的全部可见子回复。
	PathPostReplyChildren = "/client/forum/posts/{{PostID}}/replies/{{ReplyID}}/children"
	// PathPostReplyLocate 定位指定回复所属的主楼页码与子回复页码。
	PathPostReplyLocate = "/client/forum/posts/{{PostID}}/replies/{{ReplyID}}/locate"
	// PathMentionUsersSearch 按昵称关键词检索可供 @ 提及的社区用户。
	PathMentionUsersSearch = "/client/forum/users/search"
	// PathAuthorProfile 查询指定作者的公开档案与创作统计。
	PathAuthorProfile = "/client/forum/authors/{{ID}}"
	// PathAuthorBanner 经鉴权读取指定作者的个人主页封面原图（支持可选 v 版本查询串与 Range 请求）。
	PathAuthorBanner = "/client/forum/authors/{{ID}}/banner"
	// PathMyBanner 上传/替换（POST multipart）或移除（DELETE）当前登录作者的个人主页封面。
	PathMyBanner = "/client/forum/my/banner"
	// PathMyPosts 分页查询当前登录作者的全生命周期帖子列表。
	PathMyPosts = "/client/forum/my/posts"
	// PathMyPostDetail 查询当前登录作者单篇帖子（含待审、驳回与隐藏）的私有详情。
	PathMyPostDetail = "/client/forum/my/posts/{{ID}}"
	// PathMyOverview 查询当前登录作者的托管空间配额与各状态帖子计数。
	PathMyOverview = "/client/forum/my/overview"
	// PathMyTitles 职责：定位当前账号的头衔与成长中心；使用：MyTitlesAPI 的 GET 请求；边界：仅为相对路径。
	PathMyTitles = "/client/forum/my/titles"
	// PathMyTitleEquip 职责：定位当前账号的头衔佩戴接口；使用：EquipMyTitleAPI 的 PUT 请求；边界：仅为相对路径。
	PathMyTitleEquip = "/client/forum/my/title"
	// PathTitleStylesheet 职责：定位服务端聚合编译的头衔样式表；使用：TitleStylesheetAPI 的 GET 请求；边界：仅为相对路径。
	PathTitleStylesheet = "/client/forum/titles/stylesheet"
	// PathPublicationReview 职责：查询作者可见的审核详情；使用：审核通知带审核记录 ID 调用；边界：相对于应用服务器前缀。
	PathPublicationReview = "/client/forum/reviews/{{ID}}"
	// PathReports 提交对帖子、回复或资源的举报。
	PathReports = "/client/forum/reports"
	// PathResource 查询并复核单个可见资源的最新元数据。
	PathResource = "/client/forum/resources/{{ID}}"
	// PathResourceDownload 经鉴权下载托管蓝图、模组或存档文件。
	PathResourceDownload = "/client/forum/resources/{{ID}}/download"
	// PathResourceContent 经鉴权读取正文图片或支持 Range 的 MP4 视频（对帖子作者放行私有状态媒体）。
	PathResourceContent = "/client/forum/resources/{{ID}}/content"
)

// IDPathParams 描述仅包含单个正整数资源标识的路径模板参数。
// 职责：为 utils.ResolveAPIPath 提供与 {{ID}} 匹配的导出字段。
// 使用：解析帖子详情、作者档案、回复列表、资源查询、下载与媒体路径时传入。
// 边界：调用方需先校验 ID 大于 0。
type IDPathParams struct {
	// ID 职责：保存帖子、作者或资源的正整数 ID；使用：替换路径模板中的 {{ID}}；边界：必须为正整数。
	ID uint
}

// ShareCodePathParams 为反查接口提供路径参数；使用前由服务校验 8 位 Base62 短码。
type ShareCodePathParams struct {
	// Code 替换路径中的 {{Code}}，保留原始大小写。
	Code string
}

// ReplyPathParams 描述包含帖子与回复双正整数标识的路径模板参数。
// 职责：为 utils.ResolveAPIPath 提供与 {{PostID}}、{{ReplyID}} 匹配的导出字段。
// 使用：解析主楼子回复分页与回复定位路径时传入。
// 边界：调用方需先校验 PostID 与 ReplyID 均大于 0。
type ReplyPathParams struct {
	// PostID 职责：保存所属帖子的正整数 ID；使用：替换路径模板中的 {{PostID}}；边界：必须为正整数。
	PostID uint
	// ReplyID 职责：保存目标主楼或待定位回复的正整数 ID；使用：替换路径模板中的 {{ReplyID}}；边界：必须为正整数。
	ReplyID uint
}
