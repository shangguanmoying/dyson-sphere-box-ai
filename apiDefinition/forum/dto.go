package forum

// 文件职责：定义社区论坛与服务端交互及 Wails 绑定的请求、响应与本地文件/草稿 DTO。
// 使用：由 service/forum、helper/forum 及前端 Wails 生成绑定共同引用。
// 边界：仅承载接口契约与桌面编排数据结构，不声明数据库持久化模型或业务方法。

import "DysonSphereBox/apiDefinition/community"

// PostLimits 描述服务端当前生效的发帖/编辑内容与数量上限。
// 职责：向前端和客户端 Go 层传递标题、正文、图片、表情、提及与富文本样式配额。
// 使用：ForumLimits.Post 字段。
// 边界：所有字段为正整数，缺省由客户端回退内置默认值。
type PostLimits struct {
	TitleMaxChars int `json:"titleMaxChars"`
	BodyMaxChars  int `json:"bodyMaxChars"`
	MaxImages     int `json:"maxImages"`
	MaxEmojis     int `json:"maxEmojis"`
	MaxMentions   int `json:"maxMentions"`
	MaxStyles     int `json:"maxStyles"`
}

// ReplyLimits 描述服务端当前生效的回复内容与数量上限。
// 职责：向前端和客户端 Go 层传递回复正文、图片、表情与提及配额。
// 使用：ForumLimits.Reply 字段。
// 边界：所有字段为正整数，缺省由客户端回退内置默认值。
type ReplyLimits struct {
	BodyMaxChars int `json:"bodyMaxChars"`
	MaxImages    int `json:"maxImages"`
	MaxEmojis    int `json:"maxEmojis"`
	MaxMentions  int `json:"maxMentions"`
}

// FileLimits 描述服务端当前生效的各类论坛文件体积上限与账号托管总配额（精确字节数）。
// 职责：统一驱动客户端选图/拖图/选附件提示、本地体积校验与裁剪导出目标上限。
// 使用：ForumLimits.Files 字段。
// 边界：所有字段为正字节数，缺省由客户端回退内置默认值。
type FileLimits struct {
	MaxImageBytes        int64 `json:"maxImageBytes"`
	MaxVideoBytes        int64 `json:"maxVideoBytes"`
	MaxBlueprintBytes    int64 `json:"maxBlueprintBytes"`
	MaxModBytes          int64 `json:"maxModBytes"`
	MaxSaveBytes         int64 `json:"maxSaveBytes"`
	MaxCoverBytes        int64 `json:"maxCoverBytes"`
	MaxAuthorBannerBytes int64 `json:"maxAuthorBannerBytes"`
	QuotaBytes           int64 `json:"quotaBytes"`
}

// ForumLimits 汇总 GET /client/forum/limits 返回的论坛生效限制配置。
// 职责：作为客户端前后端统一的动态配置快照载体。
// 使用：ForumService.Limits 与 helper/forum.ActiveLimits 返回。
// 边界：旧版服务端返回 404 时由客户端回退内置默认值，不阻塞论坛使用。
type ForumLimits struct {
	Post  PostLimits  `json:"post"`
	Reply ReplyLimits `json:"reply"`
	Files FileLimits  `json:"files"`
	// CoCreatorPrivileges 职责：投影本人创作权益；使用：论坛写作提示；边界：旧服务端可省略。
	CoCreatorPrivileges []string `json:"coCreatorPrivileges,omitempty"`
	// GovernanceCapabilities 职责：投影版务操作可用态；使用：论坛动作；边界：旧服务端可省略。
	GovernanceCapabilities *GovernanceCapabilities `json:"governanceCapabilities,omitempty"`
	// MuteStatus 职责：提供本人禁言状态；使用：发帖和回复入口；边界：旧服务端可省略。
	MuteStatus *MuteStatus `json:"muteStatus,omitempty"`
}

// Category 描述服务端返回的论坛分类。
// 职责：承载分类 ID、编码、名称、排序与启用状态。
// 使用：列表筛选栏和发帖分类选择器渲染。
// 边界：分类列表来自服务端，前端不写死枚举。
type Category struct {
	// ID 职责：分类唯一正整数标识；使用：发帖与筛选传参；边界：正整数。
	ID uint `json:"id"`
	// Code 职责：分类稳定编码；使用：辅助识别；边界：服务端维护。
	Code string `json:"code"`
	// Name 职责：分类展示名称；使用：界面展示；边界：非空文本。
	Name string `json:"name"`
	// Sort 职责：分类排序权重；使用：展示顺序；边界：服务端已排序。
	Sort int `json:"sort"`
	// Enabled 职责：分类是否启用；使用：旧帖可能引用已停用分类；边界：发帖仅可选启用分类。
	Enabled bool `json:"enabled"`
}

// PostSummary 描述论坛列表中的单条帖子摘要。
// 职责：提供列表分页、作者主页和详情页头所需的公共字段。
// 使用：PostPage.List 与各类列表项渲染。
// 边界：不包含正文全文和资源详情，摘要由服务端截断至最多 180 字符。
type PostSummary struct {
	// CoverResourceID 职责：指向可见的独立封面资源；使用：列表缩略图与详情封面展示；边界：旧帖或无封面时省略。
	CoverResourceID uint `json:"coverResourceId,omitempty"`
	// ID 职责：帖子正整数 ID；使用：进入详情、编辑、删除与举报；边界：投稿时即分配稳定正整数。
	ID uint `json:"id"`
	// Category 职责：帖子所属分类；使用：分类徽章展示；边界：可能为已停用分类。
	Category Category `json:"category"`
	// Title 职责：帖子标题；使用：列表与详情标题展示；边界：纯文本展示。
	Title string `json:"title"`
	// IsFeatured 职责：承载服务端精华状态；使用：公开帖子列表展示精华标识；边界：旧服务端缺省时为 false。
	IsFeatured bool `json:"isFeatured"`
	// FeaturedAt 职责：承载设为精华的 RFC3339 UTC 时间；使用：公开列表展示设精时间；边界：未设精或缺省时为空串，序列化时省略。
	FeaturedAt string `json:"featuredAt,omitempty"`
	// AuthorID 职责：发帖作者的数字用户 ID（对应 AccountUser.ID）；使用：跳转作者主页与判断本人归属；边界：正整数。
	AuthorID uint `json:"authorId"`
	// AuthorName 职责：发帖作者展示名；使用：署名展示；边界：服务端返回。
	AuthorName string `json:"authorName"`
	// AuthorAvatar 职责：保存发帖人的头像地址；使用：作者头像展示；边界：未设置时为空串，客户端回退默认头像。
	AuthorAvatar string `json:"authorAvatar,omitempty"`
	// AuthorTitle 职责：承载作者佩戴的头衔；使用：公开帖子列表署名；边界：未佩戴或旧服务端缺省时省略。
	AuthorTitle *TitleBadge `json:"authorTitle,omitempty"`
	// Excerpt 职责：服务端生成的正文纯文本摘要；使用：列表与作者页卡片摘要展示；边界：至多 180 字符。
	Excerpt string `json:"excerpt,omitempty"`
	// CreatedAt 职责：发帖时间 RFC3339 字符串；使用：时间展示；边界：服务端生成。
	CreatedAt string `json:"createdAt"`
	// ReplyCount 职责：可见回复总数；使用：列表与详情计数；边界：非负整数。
	ReplyCount int64 `json:"replyCount"`
	// ResourceTypes 职责：帖子挂载的可用正文资源类型去重列表（按 blueprint/save/mod/video 固定顺序）；使用：列表与卡片资源提示；边界：无资源返回空切片。
	ResourceTypes []string `json:"resourceTypes"`
}

// BodyBlock 描述服务端解析出的 Markdown 正文或资源块。
// 职责：向前端确认正文资源插入点及资源展示状态。
// 使用：帖子详情、回复渲染与编辑回填时按序定位图片、视频、资源卡或下架占位。
// 边界：仅在 bodyFormat 为 markdown 时由服务端返回。
type BodyBlock struct {
	// Type 职责：块类型，取值为 markdown 或 resource；使用：区分正文段和资源插入点；边界：严格按契约值判断。
	Type string `json:"type"`
	// Text 职责：markdown 块的文本内容；使用：辅助核对正文；边界：仅 markdown 块存在。
	Text string `json:"text,omitempty"`
	// ResourceID 职责：资源块关联的资源 ID；使用：在 resources 中查找可见资源；边界：仅 resource 块存在。
	ResourceID uint `json:"resourceId,omitempty"`
	// State 职责：资源块状态，取值为 visible、takenDown 或 unavailable；使用：原位展示资源或下架提示；边界：仅 resource 块存在。
	State string `json:"state,omitempty"`
}

// Resource 描述可见帖、作者私有帖或可见回复携带的单个资源元数据。
// 职责：承载蓝图、模组、存档、图片或视频的展示与获取信息。
// 使用：渲染资源卡、媒体播放器、编辑回填及触发复制、下载、导入或打开市场。
// 边界：下架资源不会出现在列表中，只通过 BodyBlock.State 体现。
type Resource struct {
	// ID 职责：资源正整数 ID；使用：媒体读取、下载、编辑保留与举报；边界：正整数。
	ID uint `json:"id"`
	// Type 职责：资源类型（blueprint/save/mod/image/video）；使用：分发渲染组件与导入逻辑；边界：契约枚举。
	Type string `json:"type"`
	// Source 职责：资源来源（upload/inline/thunderstore）；使用：决定获取方式；边界：契约枚举。
	Source string `json:"source"`
	// Name 职责：资源展示名或原始文件名；使用：卡片展示及导入落盘名；边界：导入前需做安全文件名清理。
	Name string `json:"name"`
	// BlueprintCode 职责：内联蓝图编码；使用：inline 蓝图直接复制或导入；边界：托管文件为空。
	BlueprintCode string `json:"blueprintCode,omitempty"`
	// Size 职责：托管文件字节数；使用：展示体积及下载校验；边界：inline/thunderstore 为 0。
	Size int64 `json:"size,omitempty"`
	// SHA256 职责：托管文件小写十六进制 SHA-256；使用：下载后完整性校验；边界：托管文件非空。
	SHA256 string `json:"sha256,omitempty"`
	// Namespace 职责：Thunderstore 包命名空间；使用：市场定位；边界：仅 thunderstore 来源。
	Namespace string `json:"namespace,omitempty"`
	// PackageName 职责：Thunderstore 包名；使用：市场定位；边界：仅 thunderstore 来源。
	PackageName string `json:"packageName,omitempty"`
	// Version 职责：Thunderstore 指定版本号；使用：存在时按版本定位；边界：普通包页可为空。
	Version string `json:"version,omitempty"`
	// URL 职责：规范化 Thunderstore 链接；使用：展示与外链参考；边界：仅 thunderstore 来源。
	URL string `json:"url,omitempty"`
	// ContentType 职责：图片或视频真实 MIME 类型；使用：媒体展示辅助；边界：仅媒体资源。
	ContentType string `json:"contentType,omitempty"`
}

// PostDetail 描述单篇公开帖子的完整阅读数据。
// 职责：组合帖子摘要、作者信息、正文格式/块与可见资源列表。
// 使用：帖子详情页渲染。
// 边界：隐藏或未过审帖由公开接口返回 notFound。
type PostDetail struct {
	// CoverResourceID 职责：指向可见的独立封面资源；使用：详情页封面展示；边界：旧帖或无封面时省略。
	CoverResourceID uint `json:"coverResourceId,omitempty"`
	// ID 职责：帖子正整数 ID；使用：加载回复、编辑、删除与举报；边界：正整数。
	ID uint `json:"id"`
	// Category 职责：帖子所属分类；使用：展示分类标签；边界：允许展示停用分类。
	Category Category `json:"category"`
	// Title 职责：帖子标题；使用：详情页主标题；边界：纯文本。
	Title string `json:"title"`
	// IsFeatured 职责：承载服务端精华状态；使用：公开帖子详情展示精华标识；边界：旧服务端缺省时为 false。
	IsFeatured bool `json:"isFeatured"`
	// FeaturedAt 职责：承载设为精华的 RFC3339 UTC 时间；使用：公开详情展示设精时间；边界：未设精或缺省时为空串，序列化时省略。
	FeaturedAt string `json:"featuredAt,omitempty"`
	// AuthorID 职责：作者数字用户 ID；使用：跳转作者主页与判断本人操作权限；边界：正整数。
	AuthorID uint `json:"authorId"`
	// AuthorName 职责：作者展示名；使用：署名展示；边界：服务端返回。
	AuthorName string `json:"authorName"`
	// AuthorAvatar 职责：作者头像地址；使用：详情页作者署名头像；边界：缺省为空串。
	AuthorAvatar string `json:"authorAvatar,omitempty"`
	// AuthorTitle 职责：承载作者佩戴的头衔；使用：公开帖子详情署名；边界：未佩戴或旧服务端缺省时省略。
	AuthorTitle *TitleBadge `json:"authorTitle,omitempty"`
	// Excerpt 职责：正文纯文本摘要；使用：与摘要保持同构；边界：至多 180 字符。
	Excerpt string `json:"excerpt,omitempty"`
	// CreatedAt 职责：发帖时间 RFC3339 字符串；使用：时间展示；边界：服务端生成。
	CreatedAt string `json:"createdAt"`
	// ReplyCount 职责：可见回复数；使用：回复区计数；边界：非负整数。
	ReplyCount int64 `json:"replyCount"`
	// ResourceTypes 职责：帖子本体挂载的可用正文资源类型去重列表（按 blueprint/save/mod/video 顺序）；使用：与列表摘要保持同构；边界：无资源返回空切片。
	ResourceTypes []string `json:"resourceTypes"`
	// Body 职责：帖子原文（纯文本或已绑定真实 ID 的 Markdown）；使用：全文解析或纯文本渲染；边界：最长 10,000 字符。
	Body string `json:"body"`
	// BodyFormat 职责：正文格式（plain 或 markdown）；使用：决定渲染管线；边界：缺省按 plain 处理。
	BodyFormat string `json:"bodyFormat"`
	// BodyBlocks 职责：Markdown 正文确认后的块序列；使用：按位插入资源与下架提示；边界：plain 帖为空。
	BodyBlocks []BodyBlock `json:"bodyBlocks,omitempty"`
	// Resources 职责：帖子可见资源列表；使用：按 ID 绑定媒体与资源卡，或旧帖附件区展示；边界：不包含已下架资源。
	Resources []Resource `json:"resources"`
	// Mentions 职责：帖子正文中有效的被提及用户最新信息（按首次出现顺序）；使用：阅读态展示最新昵称并跳转作者主页；边界：已不可用账号由服务端省略。
	Mentions []MentionUser `json:"mentions,omitempty"`
}

// MentionUser 描述帖子或回复正文中被 @ 提及用户的最新公开资料。
// 职责：承载被提及用户的稳定 ID、最新昵称、头像与佩戴头衔。
// 使用：PostDetail.Mentions、MyPostDetail.Mentions 与 Reply.Mentions 渲染 @ 胶囊与跳转作者主页。
// 边界：服务端仅返回当前仍可用的账号，缺省账号由前端回退正文中的规范化昵称快照。
type MentionUser struct {
	// UserID 职责：被提及用户的数字主键；使用：与 [[mention:<id>]] 绑定并跳转作者主页；边界：正整数。
	UserID uint `json:"userId"`
	// NickName 职责：被提及用户当前最新昵称；使用：覆盖历史快照文案；边界：纯文本。
	NickName string `json:"nickName"`
	// Avatar 职责：被提及用户头像地址；使用：辅助展示；边界：未设置时为空串。
	Avatar string `json:"avatar,omitempty"`
	// EquippedTitle 职责：被提及用户当前佩戴头衔；使用：辅助展示；边界：未佩戴时省略。
	EquippedTitle *TitleBadge `json:"equippedTitle,omitempty"`
}

// MentionUserCandidate 描述内联 @ 检索器返回的单个候选社区用户。
// 职责：承载候选人的身份资料以及在当前帖子中的角色标识。
// 使用：MentionUserSearchPage.List 供编辑器内联检索浮层排序与展示。
// 边界：仅包含正常未删除账号的公开信息，不含登录名、邮箱或手机号。
type MentionUserCandidate struct {
	// UserID 职责：候选用户数字主键；使用：写入 [[mention:<id>|...]] 标记；边界：正整数。
	UserID uint `json:"userId"`
	// NickName 职责：候选用户当前昵称；使用：候选列表展示与写入快照；边界：非空纯文本。
	NickName string `json:"nickName"`
	// Avatar 职责：候选用户头像地址；使用：候选列表头像展示；边界：未设置时为空串。
	Avatar string `json:"avatar,omitempty"`
	// EquippedTitle 职责：候选用户当前佩戴头衔；使用：候选行区分同名用户；边界：未佩戴时省略。
	EquippedTitle *TitleBadge `json:"equippedTitle,omitempty"`
	// IsPostAuthor 职责：标识候选人是否为当前帖子楼主；使用：候选行展示「楼主」标签；边界：未传 postId 时恒为 false。
	IsPostAuthor bool `json:"isPostAuthor"`
	// IsParticipant 职责：标识候选人是否参与过当前帖子讨论；使用：候选行展示参与标识与置顶排序；边界：未传 postId 时恒为 false。
	IsParticipant bool `json:"isParticipant"`
}

// MentionUserSearchPage 描述内联 @ 昵称检索的分页结果。
// 职责：映射 GET /client/forum/users/search 的响应结构。
// 使用：编辑器内联检索器懒加载候选列表与触底翻页。
// 边界：List 保证初始化为非 nil 切片。
type MentionUserSearchPage struct {
	// Page 职责：当前页码；使用：翻页状态维护；边界：从 1 开始。
	Page int `json:"page"`
	// PageSize 职责：每页条数；使用：翻页步长；边界：默认 8，最大 20。
	PageSize int `json:"pageSize"`
	// Total 职责：符合关键词的候选用户总数；使用：辅助状态判断；边界：非负整数。
	Total int64 `json:"total"`
	// HasMore 职责：标识是否还有下一页候选；使用：驱动列表触底懒加载；边界：由服务端计算。
	HasMore bool `json:"hasMore"`
	// List 职责：当前页候选用户列表；使用：候选浮层渲染；边界：无命中时为空数组。
	List []MentionUserCandidate `json:"list"`
}

// Reply 描述帖子下的单条可见回复（主楼或主楼下的二级子回复）。
// 职责：承载回复上下层归属、作者信息、正文、Markdown 块、本回复图片资源、被提及用户与主楼子回复预览。
// 使用：帖子详情主楼回复分页、子回复分页及提交回复后的返回展示。
// 边界：回复图片仅出现在本回复的 Resources 中；仅顶层主楼携带 SubReplyCount 与 SubReplies。
type Reply struct {
	// ID 职责：回复正整数 ID；使用：列表键、回复目标绑定与举报；边界：正整数。
	ID uint `json:"id"`
	// PostID 职责：所属帖子 ID；使用：归属核对；边界：正整数。
	PostID uint `json:"postId"`
	// RootReplyID 职责：所属顶层主楼回复 ID；使用：区分主楼（0）与二级子回复归属；边界：顶层主楼为 0，子回复为正整数。
	RootReplyID uint `json:"rootReplyId"`
	// ReplyToReplyID 职责：直接回复的目标回复 ID；使用：隐式记录上下层回复链；边界：顶层主楼为 0，子回复为正整数。
	ReplyToReplyID uint `json:"replyToReplyId"`
	// AuthorID 职责：回复作者数字用户 ID；使用：点击回复作者进入主页；边界：正整数。
	AuthorID uint `json:"authorId"`
	// AuthorName 职责：回复作者展示名；使用：署名展示；边界：服务端返回。
	AuthorName string `json:"authorName"`
	// AuthorAvatar 职责：回复作者头像地址；使用：回复列表头像展示；边界：缺省为空串。
	AuthorAvatar string `json:"authorAvatar,omitempty"`
	// AuthorTitle 职责：承载作者佩戴的头衔；使用：回复署名；边界：未佩戴或旧服务端缺省时省略。
	AuthorTitle *TitleBadge `json:"authorTitle,omitempty"`
	// CreatedAt 职责：回复时间 RFC3339 字符串；使用：时间展示；边界：服务端生成。
	CreatedAt string `json:"createdAt"`
	// Body 职责：回复原文；使用：纯文本或 Markdown 全文解析；边界：最长 2,000 字符。
	Body string `json:"body"`
	// BodyFormat 职责：正文格式（plain 或 markdown）；使用：决定渲染方式；边界：缺省按 plain 处理。
	BodyFormat string `json:"bodyFormat"`
	// BodyBlocks 职责：Markdown 回复的块序列；使用：按位插入回复图片或下架占位；边界：plain 回复为空。
	BodyBlocks []BodyBlock `json:"bodyBlocks,omitempty"`
	// Resources 职责：本回复可见图片资源列表；使用：按 ID 绑定回复图片；边界：不包含已下架图片。
	Resources []Resource `json:"resources,omitempty"`
	// Mentions 职责：本回复正文中有效的被提及用户最新信息（按首次出现顺序）；使用：渲染最新 @ 昵称并跳转作者主页；边界：已不可用账号由服务端省略。
	Mentions []MentionUser `json:"mentions,omitempty"`
	// SubReplyCount 职责：顶层主楼下的可见子回复总数；使用：决定是否展示「展开更多回复」；边界：子回复或无子回复时省略按 0 处理。
	SubReplyCount int64 `json:"subReplyCount,omitempty"`
	// SubReplies 职责：顶层主楼默认附带的前若干条预览子回复（最多 3 条，按时间升序）；使用：减少首屏二级请求；边界：子回复或无子回复时省略。
	SubReplies []Reply `json:"subReplies,omitempty"`
	// Review 职责：承载发布后触发审核或人工复核时的审核记录；使用：前端识别待审态并避免误当作已公开回复插入列表；边界：直接公开或普通列表读取时省略。
	Review *PublicationReview `json:"review,omitempty"`
}

// ReplyLocation 描述指定回复在帖子回复分页中的精确坐标。
// 职责：映射 GET /client/forum/posts/:id/replies/:replyId/locate 响应。
// 使用：站内信或审核通知跳转至帖子时一次性定位主楼页码与子回复页码。
// 边界：顶层主楼回复的 RootReplyID 与 ChildPage 均为 0。
type ReplyLocation struct {
	// PostID 职责：目标回复所属帖子 ID；使用：归属核对；边界：正整数。
	PostID uint `json:"postId"`
	// ReplyID 职责：目标回复 ID；使用：高亮聚焦；边界：正整数。
	ReplyID uint `json:"replyId"`
	// RootReplyID 职责：目标子回复所属主楼 ID；使用：定位并展开对应主楼的子回复列表；边界：顶层主楼时为 0。
	RootReplyID uint `json:"rootReplyId"`
	// Page 职责：目标主楼所在的主回复列表页码；使用：直接切换主分页；边界：从 1 开始。
	Page int `json:"page"`
	// ChildPage 职责：目标子回复在主楼子列表中的页码；使用：自动展开并定位子回复页；边界：顶层主楼时为 0，子回复从 1 开始。
	ChildPage int `json:"childPage"`
}

// PostPage 描述帖子分页结果。
// 职责：映射服务端统一分页响应。
// 使用：帖子列表页与作者主页渲染和分页器同步。
// 边界：List 保证初始化为非 nil 切片便于前端遍历。
type PostPage struct {
	// Page 职责：当前页码；使用：分页器同步；边界：从 1 开始。
	Page int `json:"page"`
	// PageSize 职责：每页条数；使用：分页器同步；边界：1 到 100。
	PageSize int `json:"pageSize"`
	// Total 职责：符合条件的可见帖子总数；使用：计算总页数；边界：非负整数。
	Total int64 `json:"total"`
	// List 职责：当前页帖子摘要；使用：列表渲染；边界：无数据时为空数组。
	List []PostSummary `json:"list"`
}

// ReplyPage 描述回复分页结果。
// 职责：映射服务端回复分页响应。
// 使用：帖子详情回复区渲染。
// 边界：List 保证初始化为非 nil 切片。
type ReplyPage struct {
	// Page 职责：当前页码；使用：分页器同步；边界：从 1 开始。
	Page int `json:"page"`
	// PageSize 职责：每页条数；使用：分页器同步；边界：1 到 100。
	PageSize int `json:"pageSize"`
	// Total 职责：可见回复总数；使用：计算总页数；边界：非负整数。
	Total int64 `json:"total"`
	// List 职责：当前页回复列表；使用：回复渲染；边界：无数据时为空数组。
	List []Reply `json:"list"`
}

// AuthorStats 描述作者公开主页的社区创作统计。
// 职责：承载公开帖子数、在公开帖下的公开回复数与公开正文资源数。
// 使用：AuthorProfile.Stats 字段供作者首页成就卡展示。
// 边界：封面与回复附件不计入 ResourceCount。
type AuthorStats struct {
	// PostCount 职责：作者公开帖子总数；使用：作者成就卡展示；边界：非负整数。
	PostCount int64 `json:"postCount"`
	// ReplyCount 职责：作者在公开帖下的公开回复总数；使用：作者成就卡展示；边界：非负整数。
	ReplyCount int64 `json:"replyCount"`
	// ResourceCount 职责：作者公开帖正文可用资源总数（含内联与市场引用）；使用：作者成就卡展示；边界：非负整数。
	ResourceCount int64 `json:"resourceCount"`
}

// AuthorProfile 描述指定作者的公开档案。
// 职责：映射 GET /client/forum/authors/:id 响应。
// 使用：作者首页顶部资料卡与右侧成就卡渲染。
// 边界：不存在或已删除作者由服务端返回 notFound。
type AuthorProfile struct {
	// AuthorID 职责：作者数字用户 ID（对应 AccountUser.ID）；使用：身份核对与帖子查询；边界：正整数。
	AuthorID uint `json:"authorId"`
	// NickName 职责：作者展示昵称；使用：主页标题展示；边界：服务端返回。
	NickName string `json:"nickName"`
	// Avatar 职责：作者头像地址；使用：主页大头像展示；边界：未设置时为空串。
	Avatar string `json:"avatar"`
	// Banner 职责：作者个人主页封面相对路径（含查询版本号）；使用：主页顶部横幅经受控代理展示；边界：未设置时为空串，客户端回退默认渐变。
	Banner string `json:"banner"`
	// JoinedAt 职责：账号创建时间 RFC3339 字符串；使用：加入时间展示；边界：服务端返回。
	JoinedAt string `json:"joinedAt"`
	// Stats 职责：作者公开创作统计；使用：右侧创作成就卡展示；边界：非空结构体。
	Stats AuthorStats `json:"stats"`
	// EquippedTitle 职责：承载当前佩戴的头衔；使用：作者主页署名；边界：未佩戴或旧服务端缺省时省略。
	EquippedTitle *TitleBadge `json:"equippedTitle,omitempty"`
	// Level 职责：承载等级与经验进度；使用：作者主页成长展示；边界：旧服务端缺省时省略。
	Level *AuthorLevelSummary `json:"level,omitempty"`
	// Titles 职责：承载已获得的永久头衔；使用：作者主页成就展示；边界：无条目时允许省略。
	Titles []AuthorTitleItem `json:"titles,omitempty"`
	// CoCreator 职责：承载作者定制资料；使用：作者主页；边界：无展示资格时省略。
	CoCreator *AuthorCoCreator `json:"coCreator,omitempty"`
	// GovernanceTarget 职责：承载访问者可见的治理摘要；使用：作者主页；边界：由服务端裁剪可见性和动作权限。
	GovernanceTarget *AuthorGovernanceTarget `json:"governanceTarget,omitempty"`
}

// 职责：定义论坛头衔、等级和成就的传输契约。
// 使用：作者署名、公开主页和「我的头衔」中心。
// 边界：头衔归属、佩戴状态与经验由服务端判定。

// TitleBadge 描述作者当前佩戴的头衔。
// 职责：承载署名胶囊所需的摘要字段。
// 使用：帖子、回复、作者主页与成长中心展示。
// 边界：由服务端返回当前生效的头衔。
type TitleBadge = community.TitleBadge

// TitleStylesheet 描述服务端聚合编译的头衔自定义样式表。
// 职责：封装样式表内容及其版本。
// 使用：论坛界面读取版本并更新头衔样式。
// 边界：版本和样式内容均由服务端生成。
type TitleStylesheet struct {
	// Version 职责：标识样式表内容的版本；使用：判断是否需要替换样式；边界：按服务端返回的字符串比较。
	Version string `json:"version"`
	// CSS 职责：承载聚合编译后的头衔样式；使用：论坛界面应用样式；边界：允许空字符串表示没有自定义样式。
	CSS string `json:"css"`
}

// AuthorLevelSummary 描述作者的等级与经验进度。
// 职责：承载等级、累计经验和升级门槛。
// 使用：作者主页和成长中心的等级进度展示。
// 边界：达到最高等级时按 IsMax 判断展示方式。
type AuthorLevelSummary struct {
	// Level 职责：标识社区等级；使用：等级展示；边界：由服务端计算。
	Level int `json:"level"`
	// Exp 职责：保存当前累计经验；使用：成长进度；边界：非负整数。
	Exp int64 `json:"exp"`
	// CurrentLevelExp 职责：保存当前等级的经验门槛；使用：进度区间起点；边界：采用累计经验。
	CurrentLevelExp int64 `json:"currentLevelExp"`
	// NextLevelExp 职责：保存下一等级的经验门槛；使用：进度区间终点；边界：满级时以 IsMax 为准。
	NextLevelExp int64 `json:"nextLevelExp"`
	// TitleCode 职责：标识当前等级对应的头衔；使用：关联等级头衔条目；边界：当前佩戴的头衔可与此不同。
	TitleCode string `json:"titleCode"`
	// TitleName 职责：保存当前等级头衔的名称；使用：等级信息展示；边界：由服务端返回。
	TitleName string `json:"titleName"`
	// IsMax 职责：标识是否达到最高等级；使用：满级提示；边界：为真时无需计算升级进度。
	IsMax bool `json:"isMax"`
}

// AuthorTitleItem 描述作者已获得的永久头衔。
// 职责：承载公开头衔的身份、展示信息与获得时间。
// 使用：作者公开主页展示已获得成就。
// 边界：只包含服务端允许公开的条目。
type AuthorTitleItem struct {
	// Code 职责：标识头衔；使用：列表键与头衔关联；边界：由服务端分配。
	Code string `json:"code"`
	// Name 职责：保存头衔名称；使用：条目标题；边界：纯文本。
	Name string `json:"name"`
	// Category 职责：标识头衔类别；使用：类别展示；边界：沿用 TitleBadge.Category 契约。
	Category string `json:"category"`
	// Style 职责：指定头衔样式；使用：胶囊样式映射；边界：沿用 TitleBadge.Style 契约。
	Style string `json:"style"`
	// Icon 职责：透传内置图标标识；使用：作者主页展示头衔图标；边界：沿用 TitleBadge.Icon 契约，空值省略。
	Icon string `json:"icon,omitempty"`
	// Description 职责：保存头衔说明；使用：成就详情展示；边界：纯文本。
	Description string `json:"description"`
	// GrantedAt 职责：记录头衔授予时间；使用：获得时间展示；边界：采用服务端返回的时间字符串。
	GrantedAt string `json:"grantedAt"`
	// CoverImage 职责：透传头衔封面图片地址；使用：作者主页展示头衔封面；边界：沿用 TitleBadge.CoverImage 契约，空值省略。
	CoverImage string `json:"coverImage,omitempty"`
	// OrnamentImage 职责：透传头衔装饰图片地址；使用：作者主页展示头衔装饰；边界：沿用 TitleBadge.OrnamentImage 契约，空值省略。
	OrnamentImage string `json:"ornamentImage,omitempty"`
	// OrnamentPosition 职责：透传装饰图片位置；使用：作者主页布置头衔装饰；边界：沿用 TitleBadge.OrnamentPosition 契约，空值省略。
	OrnamentPosition string `json:"ornamentPosition,omitempty"`
}

// ExpRuleItem 描述一条社区经验获取规则。
// 职责：承载获得经验的条件、数值与限制说明。
// 使用：成长中心的经验规则展示。
// 边界：实际发放由服务端处理。
type ExpRuleItem struct {
	// Key 职责：标识经验规则；使用：列表键；边界：由服务端分配。
	Key string `json:"key"`
	// Label 职责：保存规则名称；使用：规则标题展示；边界：纯文本。
	Label string `json:"label"`
	// Exp 职责：保存经验数值；使用：规则奖励展示；边界：由服务端配置。
	Exp int64 `json:"exp"`
	// Note 职责：保存规则补充说明；使用：展示触发条件或限制；边界：纯文本。
	Note string `json:"note"`
}

// MyTitleItem 描述成长中心中的一个头衔条目。
// 职责：承载头衔目录、获得状态、佩戴状态和解锁进度。
// 使用：「我的头衔」中心展示条目并决定佩戴入口。
// 边界：是否能够佩戴由服务端验证。
type MyTitleItem struct {
	// Code 职责：标识头衔；使用：列表键和佩戴请求；边界：由服务端分配。
	Code string `json:"code"`
	// Name 职责：保存头衔名称；使用：条目标题；边界：纯文本。
	Name string `json:"name"`
	// Category 职责：标识头衔类别；使用：目录分类；边界：沿用 TitleBadge.Category 契约。
	Category string `json:"category"`
	// Style 职责：指定头衔样式；使用：头衔胶囊样式映射；边界：沿用 TitleBadge.Style 契约。
	Style string `json:"style"`
	// Icon 职责：透传内置图标标识；使用：成长中心展示头衔图标；边界：沿用 TitleBadge.Icon 契约，空值省略。
	Icon string `json:"icon,omitempty"`
	// Description 职责：保存头衔说明；使用：展示头衔来源及解锁条件；边界：纯文本。
	Description string `json:"description"`
	// CoverImage 职责：透传头衔封面图片地址；使用：成长中心展示头衔封面；边界：沿用 TitleBadge.CoverImage 契约，空值省略。
	CoverImage string `json:"coverImage,omitempty"`
	// OrnamentImage 职责：透传头衔装饰图片地址；使用：成长中心展示头衔装饰；边界：沿用 TitleBadge.OrnamentImage 契约，空值省略。
	OrnamentImage string `json:"ornamentImage,omitempty"`
	// OrnamentPosition 职责：透传装饰图片位置；使用：成长中心布置头衔装饰；边界：沿用 TitleBadge.OrnamentPosition 契约，空值省略。
	OrnamentPosition string `json:"ornamentPosition,omitempty"`
	// Unlocked 职责：标识头衔是否解锁；使用：展示已获得状态和佩戴入口；边界：以服务端状态为准。
	Unlocked bool `json:"unlocked"`
	// Equipped 职责：标识头衔当前是否生效；使用：展示佩戴状态；边界：自动佩戴同样可以为真。
	Equipped bool `json:"equipped"`
	// GrantedAt 职责：记录头衔授予时间；使用：获得时间展示；边界：无授予记录时省略。
	GrantedAt string `json:"grantedAt,omitempty"`
	// ProgressCurrent 职责：保存当前解锁进度；使用：展示累计值；边界：由服务端计算。
	ProgressCurrent int64 `json:"progressCurrent"`
	// ProgressTarget 职责：保存解锁门槛；使用：页内进度展示；边界：由服务端配置。
	ProgressTarget int64 `json:"progressTarget"`
	// ProgressUnit 职责：保存进度单位；使用：标注进度含义；边界：无单位时省略。
	ProgressUnit string `json:"progressUnit,omitempty"`
	// Sort 职责：保存目录顺序权重；使用：头衔条目排序；边界：由服务端维护。
	Sort int `json:"sort"`
}

// MyTitleCenter 描述当前账号的完整头衔与成长中心。
// 职责：汇总佩戴模式、生效头衔、等级、经验规则与头衔目录。
// 使用：初次进入成长中心与切换佩戴后的状态同步。
// 边界：仅返回当前已验证账号的数据。
type MyTitleCenter struct {
	// EquipMode 职责：标识头衔佩戴模式；使用：显示自动或手动选择状态；边界：契约值为 auto 或 manual。
	EquipMode string `json:"equipMode"`
	// EquippedTitleCode 职责：标识当前生效头衔；使用：在目录中定位佩戴项；边界：无生效头衔时为空串。
	EquippedTitleCode string `json:"equippedTitleCode"`
	// EquippedTitle 职责：承载当前生效头衔；使用：署名预览；边界：无可展示的头衔时省略。
	EquippedTitle *TitleBadge `json:"equippedTitle,omitempty"`
	// Level 职责：承载当前账号等级与经验；使用：成长进度展示；边界：由服务端计算。
	Level AuthorLevelSummary `json:"level"`
	// ExpRules 职责：承载经验获取规则；使用：规则列表展示；边界：成功返回时无规则用空数组表示。
	ExpRules []ExpRuleItem `json:"expRules"`
	// Items 职责：承载头衔目录及解锁进度；使用：头衔列表展示；边界：成功返回时无条目用空数组表示。
	Items []MyTitleItem `json:"items"`
}

// EquipMyTitleRequest 描述佩戴头衔的桌面端入参。
// 职责：携带当前会话键与目标头衔编码。
// 使用：ForumService.EquipMyTitle 接收佩戴或恢复自动操作。
// 边界：会话键仅供本机校验，远端请求只发送头衔编码。
type EquipMyTitleRequest struct {
	// SessionKey 职责：标识当前账号会话；使用：本机会话核验；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// TitleCode 职责：标识目标头衔；使用：佩戴已解锁的头衔；边界：空串恢复自动跟随最高等级头衔。
	TitleCode string `json:"titleCode"`
}

// AuthorBannerResult 描述上传、替换或移除个人主页封面后的服务端回执。
// 职责：映射 POST/DELETE /client/forum/my/banner 的 data 结构。
// 使用：ForumService.UploadMyBanner 与 DeleteMyBanner 返回给前端同步当前主页横幅。
// 边界：移除或无封面时 Banner 为空字符串；上传成功为带版本参数的根相对路径。
type AuthorBannerResult struct {
	// Banner 职责：更新后的个人主页封面相对路径；使用：触发界面立即刷新横幅；边界：移除封面时为空串。
	Banner string `json:"banner"`
}

// UploadMyBannerRequest 描述上传或替换个人主页封面的桌面端入参。
// 职责：携带当前账号会话键、文件名与纯 Base64 编码的图片内容。
// 使用：ForumService.UploadMyBanner 接收裁剪器或选图器提交的图片数据。
// 边界：支持 JPEG/PNG/WebP、体积不超过 2 MiB、宽高不超过 2560×1024；SessionKey 仅本机校验不透传远端。
type UploadMyBannerRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// FileName 职责：上传图片展示文件名；使用：构造 multipart 文件名；边界：为空时回退默认文件名。
	FileName string `json:"fileName,omitempty"`
	// ContentBase64 职责：图片原始字节的纯 Base64 文本（不含 data URL 前缀）；使用：Go 侧解码校验后以 banner 字段上传；边界：解码后不超过 2 MiB。
	ContentBase64 string `json:"contentBase64"`
}

// MyPostSummary 描述「我的帖子」全生命周期分页中的单条记录。
// 职责：在 PostSummary 基础上补充状态、审核/下架原因、占用体积与操作权限。
// 使用：MyPostPage.List 供创作管理列表渲染。
// 边界：仅当前登录作者可见。
type MyPostSummary struct {
	// CoverResourceID 职责：独立封面资源 ID；使用：管理列表缩略图；边界：无封面时省略。
	CoverResourceID uint `json:"coverResourceId,omitempty"`
	// ID 职责：帖子稳定正整数 ID；使用：查看、编辑与删除；边界：正整数。
	ID uint `json:"id"`
	// Category 职责：所属分类；使用：分类展示；边界：允许展示停用分类。
	Category Category `json:"category"`
	// Title 职责：帖子标题；使用：列表标题展示；边界：纯文本。
	Title string `json:"title"`
	// IsFeatured 职责：承载服务端精华状态；使用：我的帖子列表展示精华标识；边界：旧服务端缺省时为 false。
	IsFeatured bool `json:"isFeatured"`
	// FeaturedAt 职责：承载设为精华的 RFC3339 UTC 时间；使用：创作管理列表展示设精时间；边界：未设精或缺省时为空串，序列化时省略。
	FeaturedAt string `json:"featuredAt,omitempty"`
	// AuthorID 职责：作者数字 ID；使用：归属标识；边界：正整数。
	AuthorID uint `json:"authorId"`
	// AuthorName 职责：作者展示名；使用：署名展示；边界：服务端返回。
	AuthorName string `json:"authorName"`
	// AuthorAvatar 职责：作者头像地址；使用：展示；边界：可为空。
	AuthorAvatar string `json:"authorAvatar,omitempty"`
	// AuthorTitle 职责：承载作者佩戴的头衔；使用：我的帖子列表署名；边界：未佩戴或旧服务端缺省时省略。
	AuthorTitle *TitleBadge `json:"authorTitle,omitempty"`
	// Excerpt 职责：正文纯文本摘要；使用：列表辅助展示；边界：至多 180 字符。
	Excerpt string `json:"excerpt,omitempty"`
	// CreatedAt 职责：首次创建时间 RFC3339；使用：时间展示；边界：服务端返回。
	CreatedAt string `json:"createdAt"`
	// ReplyCount 职责：可见回复数；使用：列表计数；边界：非负整数。
	ReplyCount int64 `json:"replyCount"`
	// ResourceTypes 职责：可用正文资源类型去重列表；使用：附件类型提示；边界：无资源为空切片。
	ResourceTypes []string `json:"resourceTypes"`
	// Status 职责：帖子生命周期状态（published/pending/rejected/hidden）；使用：状态标签与筛选；边界：服务端枚举。
	Status string `json:"status"`
	// Review 职责：当前关联审核记录；使用：展示审核状态与理由；边界：无审核记录时为空。
	Review *PublicationReview `json:"review,omitempty"`
	// ReviewReason 职责：审核未通过理由；使用：行内驳回原因展示；边界：仅存在时非空。
	ReviewReason string `json:"reviewReason,omitempty"`
	// ModerationReason 职责：版务隐藏/下架说明；使用：行内下架说明展示；边界：仅存在时非空。
	ModerationReason string `json:"moderationReason,omitempty"`
	// StorageBytes 职责：该帖托管文件总字节数（含封面）；使用：占用体积与删帖释放提示；边界：非负整数。
	StorageBytes int64 `json:"storageBytes"`
	// UpdatedAt 职责：最近更新时间 RFC3339；使用：按更新倒序与时间展示；边界：服务端返回。
	UpdatedAt string `json:"updatedAt"`
	// CanEdit 职责：当前是否允许编辑或重提；使用：控制编辑按钮；边界：除 hidden 外为 true。
	CanEdit bool `json:"canEdit"`
	// CanDelete 职责：当前是否允许删除；使用：控制删除按钮；边界：作者本人所有状态均为 true。
	CanDelete bool `json:"canDelete"`
}

// MyPostPage 描述「我的帖子」分页结果。
// 职责：映射 GET /client/forum/my/posts 响应。
// 使用：创作管理页面渲染与分页器同步。
// 边界：List 保证初始化为非 nil 切片。
type MyPostPage struct {
	// Page 职责：当前页码；使用：分页器同步；边界：从 1 开始。
	Page int `json:"page"`
	// PageSize 职责：每页条数；使用：分页器同步；边界：1 到 100。
	PageSize int `json:"pageSize"`
	// Total 职责：符合筛选条件的帖子总数；使用：计算总页数；边界：非负整数。
	Total int64 `json:"total"`
	// List 职责：当前页我的帖子摘要列表；使用：列表渲染；边界：无数据时为空数组。
	List []MyPostSummary `json:"list"`
}

// MyPostDetail 描述作者私有帖子完整详情。
// 职责：映射 GET /client/forum/my/posts/:id，供预览待审/隐藏帖和回填编辑画布使用。
// 使用：ForumService.MyPostDetail 返回。
// 边界：他人私有详情由服务端返回 notFound；资源下架保留 takenDown 块。
type MyPostDetail struct {
	// CoverResourceID 职责：独立封面资源 ID；使用：编辑态封面回显；边界：无封面时为 0。
	CoverResourceID uint `json:"coverResourceId,omitempty"`
	// ID 职责：帖子稳定正整数 ID；使用：编辑提交与删除；边界：正整数。
	ID uint `json:"id"`
	// Category 职责：所属分类；使用：编辑态板块回填（支持保留已停用分类）；边界：可能为停用分类。
	Category Category `json:"category"`
	// Title 职责：帖子标题；使用：编辑与预览标题；边界：纯文本。
	Title string `json:"title"`
	// IsFeatured 职责：承载服务端精华状态；使用：我的帖子详情展示精华标识；边界：旧服务端缺省时为 false。
	IsFeatured bool `json:"isFeatured"`
	// FeaturedAt 职责：承载设为精华的 RFC3339 UTC 时间；使用：私有预览展示设精时间；边界：未设精或缺省时为空串，序列化时省略。
	FeaturedAt string `json:"featuredAt,omitempty"`
	// AuthorID 职责：作者数字 ID；使用：归属校验；边界：正整数。
	AuthorID uint `json:"authorId"`
	// AuthorName 职责：作者展示名；使用：署名展示；边界：服务端返回。
	AuthorName string `json:"authorName"`
	// AuthorAvatar 职责：作者头像；使用：预览展示；边界：可为空。
	AuthorAvatar string `json:"authorAvatar,omitempty"`
	// AuthorTitle 职责：承载作者佩戴的头衔；使用：私有帖子预览署名；边界：未佩戴或旧服务端缺省时省略。
	AuthorTitle *TitleBadge `json:"authorTitle,omitempty"`
	// Excerpt 职责：正文摘要；使用：辅助展示；边界：至多 180 字符。
	Excerpt string `json:"excerpt,omitempty"`
	// CreatedAt 职责：首次创建时间 RFC3339；使用：时间展示；边界：服务端返回。
	CreatedAt string `json:"createdAt"`
	// ReplyCount 职责：可见回复数；使用：统计展示；边界：非负整数。
	ReplyCount int64 `json:"replyCount"`
	// ResourceTypes 职责：可用正文资源类型列表；使用：同构展示；边界：非 nil 切片。
	ResourceTypes []string `json:"resourceTypes"`
	// Status 职责：帖子状态（published/pending/rejected/hidden）；使用：编辑模式与预览态提示；边界：服务端枚举。
	Status string `json:"status"`
	// Review 职责：当前关联审核记录；使用：展示审核状态与原因；边界：可为空。
	Review *PublicationReview `json:"review,omitempty"`
	// ReviewReason 职责：审核驳回理由；使用：编辑页顶部审核反馈条；边界：可为空。
	ReviewReason string `json:"reviewReason,omitempty"`
	// ModerationReason 职责：版务隐藏说明；使用：隐藏帖私读提示；边界：可为空。
	ModerationReason string `json:"moderationReason,omitempty"`
	// StorageBytes 职责：本帖托管文件总字节数；使用：体积与删除提示；边界：非负整数。
	StorageBytes int64 `json:"storageBytes"`
	// UpdatedAt 职责：最近更新时间 RFC3339；使用：时间展示；边界：服务端返回。
	UpdatedAt string `json:"updatedAt"`
	// CanEdit 职责：是否允许编辑重提；使用：控制编辑入口；边界：hidden 为 false。
	CanEdit bool `json:"canEdit"`
	// CanDelete 职责：是否允许删除；使用：控制删除入口；边界：作者本人为 true。
	CanDelete bool `json:"canDelete"`
	// Body 职责：帖子完整原文；使用：编辑回填与私有预览；边界：最长 10,000 字符。
	Body string `json:"body"`
	// BodyFormat 职责：正文格式（plain 或 markdown）；使用：决定编辑保留策略与渲染管线；边界：缺省按 plain 处理。
	BodyFormat string `json:"bodyFormat"`
	// BodyBlocks 职责：Markdown 正文块序列；使用：还原已有资源及 takenDown 下架占位；边界：plain 帖为空。
	BodyBlocks []BodyBlock `json:"bodyBlocks,omitempty"`
	// Resources 职责：帖子可用资源列表；使用：编辑回填远端媒体/附件与私读展示；边界：不包含已下架资源。
	Resources []Resource `json:"resources"`
	// Mentions 职责：帖子正文中有效的被提及用户最新信息（按首次出现顺序）；使用：私读展示与编辑回填最新昵称；边界：已不可用账号由服务端省略。
	Mentions []MentionUser `json:"mentions,omitempty"`
}

// MyQuota 描述当前账号论坛托管文件存储配额。
// 职责：承载已用字节数与配额上限（2 GiB）。
// 使用：MyOverview.Quota 字段供创作管理左侧空间进度条展示。
// 边界：包括帖子与回复的托管文件；解绑和删帖后立即扣减。
type MyQuota struct {
	// UsedBytes 职责：当前已占用托管字节数；使用：空间展示与进度计算；边界：非负整数。
	UsedBytes int64 `json:"usedBytes"`
	// LimitBytes 职责：账号托管配额上限字节数（2147483648）；使用：空间上限展示；边界：正整数。
	LimitBytes int64 `json:"limitBytes"`
}

// MyPostCounts 描述当前账号各生命周期状态的帖子数量。
// 职责：同步筛选标签计数与本人主页「创作管理」卡片数字。
// 使用：MyOverview.PostCounts 字段。
// 边界：各项均为非负整数。
type MyPostCounts struct {
	// All 职责：全部帖子总数；使用：「全部」标签计数；边界：非负整数。
	All int64 `json:"all"`
	// Published 职责：已发布帖子数；使用：「已发布」计数与主页卡片展示；边界：非负整数。
	Published int64 `json:"published"`
	// Pending 职责：审核中帖子数；使用：「审核中」计数；边界：非负整数。
	Pending int64 `json:"pending"`
	// Rejected 职责：审核未通过帖子数；使用：「未通过」计数与顶栏红点判断；边界：非负整数。
	Rejected int64 `json:"rejected"`
	// Hidden 职责：版务隐藏/已下架帖子数；使用：「已下架」计数；边界：非负整数。
	Hidden int64 `json:"hidden"`
}

// MyOverview 描述当前登录作者的创作概览与配额。
// 职责：映射 GET /client/forum/my/overview 响应。
// 使用：ForumService.MyOverview 返回。
// 边界：仅当前登录会话有效。
type MyOverview struct {
	// Quota 职责：托管空间已用与上限；使用：空间进度条；边界：非空结构体。
	Quota MyQuota `json:"quota"`
	// PostCounts 职责：各状态帖子计数；使用：管理筛选计数与提醒；边界：非空结构体。
	PostCounts MyPostCounts `json:"postCounts"`
}

// IDResult 描述发帖、删帖或举报成功返回的标识结果。
// 职责：统一承载服务端 `{id}` 响应。
// 使用：发帖成功后跳转详情，删帖或举报成功后反馈确认。
// 边界：ID 为正整数。
type IDResult struct {
	// ID 职责：目标帖子或举报的 ID；使用：后续导航或记录；边界：正整数。
	ID uint `json:"id"`
}

// PostShareResult 承载服务端签发的规范短链与复制文案；供公开帖子分享入口使用。
type PostShareResult struct {
	// ShareCode 为保留大小写的 8 位 Base62 短码。
	ShareCode string `json:"shareCode"`
	// PostID 标识分享对应的公开帖子。
	PostID uint `json:"postId"`
	// AuthorUsername 构成官网分享路径的作者段。
	AuthorUsername string `json:"authorUsername"`
	// SharePath 为官网帖子分享的规范相对路径。
	SharePath string `json:"sharePath"`
	// ShareURL 为直接复制和生成二维码使用的规范完整链接。
	ShareURL string `json:"shareUrl"`
	// Title 为生成分享时的帖子标题。
	Title string `json:"title"`
	// CategoryName 为生成分享时的帖子分类名称。
	CategoryName string `json:"categoryName"`
	// CopyText 为可原样写入剪贴板的分享文案。
	CopyText string `json:"copyText"`
}

// ShareResolveResult 承载有效短码关联的公开帖子标识；详情仍经独立接口读取。
type ShareResolveResult struct {
	// ShareCode 是服务端校验过的请求短码。
	ShareCode string `json:"shareCode"`
	// PostID 用于打开公开帖子详情。
	PostID uint `json:"postId"`
	// AuthorUsername 标识规范路径使用的作者账号。
	AuthorUsername string `json:"authorUsername"`
}

// UpdatePostResult 描述编辑或驳回重提帖子后的服务端回执。
// 职责：返回帖子 ID、最新状态及可能新生成的审核记录。
// 使用：ForumService.UpdatePost 返回给前端，据此区分「已直接生效」与「已提交审核」。
// 边界：幂等重放可能返回当前最新状态。
type UpdatePostResult struct {
	// ID 职责：被更新帖子的稳定 ID；使用：导航与缓存定位；边界：正整数。
	ID uint `json:"id"`
	// Status 职责：更新后的帖子状态（首次修改为 published 或 pending，重放可能为任意状态）；使用：决定提示文案与视图跳转；边界：非空字符串。
	Status string `json:"status"`
	// Review 职责：若本次更新触发审核则返回关联审核记录；使用：展示审核状态；边界：直接生效时为空。
	Review *PublicationReview `json:"review,omitempty"`
}

// SessionRequest 描述仅依赖已验证会话的查询请求。
// 职责：携带前端当前账号会话键给 Go 侧会话守卫核对。
// 使用：Categories、MyOverview、ListLocalDrafts 等调用。
// 边界：SessionKey 仅在本机核对，不发送到服务端。
type SessionRequest struct {
	// SessionKey 职责：前端当前已验证账号作用域键；使用：防止切号后错绑旧请求；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// Force 职责：显式刷新读取；使用：Wails 调用方跳过进程内快照；边界：仅用于客户端请求策略。
	Force bool `json:"force,omitempty"`
	// SnapshotOnly 职责：回读 Go 快照；使用：轻事件投影；边界：未命中不联网。
	SnapshotOnly bool `json:"snapshotOnly,omitempty"`
}

// AuthorProfileRequest 描述查询作者公开档案的客户端入参。
// 职责：携带会话键与目标作者数字 ID。
// 使用：ForumService.AuthorProfile 调用。
// 边界：AuthorID 必须大于 0。
type AuthorProfileRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// AuthorID 职责：目标作者数字 ID；使用：替换路径模板中的 {{ID}}；边界：必须为正整数。
	AuthorID uint `json:"authorId"`
	// Force 职责：显式跳过短时缓存；使用：手动刷新作者页；边界：仅客户端使用。
	Force bool `json:"force,omitempty"`
	// SnapshotOnly 职责：回读 Go 快照；使用：轻事件投影；边界：未命中不联网。
	SnapshotOnly bool `json:"snapshotOnly,omitempty"`
}

// PostListRequest 描述公开帖子分页查询参数。
// 职责：携带会话键、可选分类 ID、可选作者 ID、可选搜索关键词、排序方式与分页信息。
// 使用：ForumService.Posts 调用（覆盖论坛广场、社区首页与作者主页）。
// 边界：CategoryID 与 AuthorID 为 0 时省略对应 query；Keyword 去首尾空白后最多 120 字符。
type PostListRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// CategoryID 职责：可选分类筛选 ID；使用：0 时不传 query；边界：正整数有效。
	CategoryID uint `json:"categoryId"`
	// AuthorID 职责：可选作者数字 ID；使用：作者主页查询该作者公开帖；边界：0 时不传 query。
	AuthorID uint `json:"authorId,omitempty"`
	// Keyword 职责：可选标题/正文搜索关键词；使用：作者主页及列表搜索；边界：去首尾空白后最多 120 字符。
	Keyword string `json:"keyword,omitempty"`
	// OnlyFeatured 职责：控制公开列表精华筛选；使用：广场开启只看精华时设为 true；边界：false 时省略查询项以沿用默认缓存键。
	OnlyFeatured bool `json:"onlyFeatured,omitempty"`
	// Page 职责：页码；使用：分页查询；边界：小于 1 时归一化为 1。
	Page int `json:"page"`
	// PageSize 职责：每页数量；使用：分页查询；边界：默认 20，最大 100。
	PageSize int `json:"pageSize"`
	// Sort 职责：可选排序方式（空或 latest 为最新发布，hot 为近 7 天热议，replies 为累计回复最多）；使用：排序切换；边界：仅接受空、latest、hot 或 replies。
	Sort string `json:"sort,omitempty"`
	// Force 职责：显式刷新分页；使用：Wails 调用方跳过内存结果；边界：不发送给论坛服务器。
	Force bool `json:"force,omitempty"`
	// SnapshotOnly 职责：回读 Go 快照；使用：轻事件投影；边界：未命中不联网。
	SnapshotOnly bool `json:"snapshotOnly,omitempty"`
}

// MyPostListRequest 描述「我的帖子」分页查询参数。
// 职责：携带会话键、状态筛选、关键词搜索与分页参数。
// 使用：ForumService.MyPosts 调用。
// 边界：Status 仅允许空、all、published、pending、rejected、hidden；Keyword 最多 120 字符。
type MyPostListRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// Status 职责：状态筛选枚举；使用：切换全部/已发布/审核中/未通过/已下架；边界：空按 all 处理。
	Status string `json:"status,omitempty"`
	// Keyword 职责：搜索关键词；使用：按标题/正文过滤我的帖子；边界：去首尾空白后最多 120 字符。
	Keyword string `json:"keyword,omitempty"`
	// Page 职责：页码；使用：分页查询；边界：小于 1 时归一化为 1。
	Page int `json:"page"`
	// PageSize 职责：每页条数；使用：分页查询；边界：默认 20，最大 100。
	PageSize int `json:"pageSize"`
	// Force 职责：显式刷新；使用：客户端控制；边界：不发送给服务端。
	Force bool `json:"force,omitempty"`
	// SnapshotOnly 职责：回读 Go 快照；使用：轻事件投影；边界：未命中不联网。
	SnapshotOnly bool `json:"snapshotOnly,omitempty"`
}

// PostDetailRequest 描述单篇帖子公开或私有详情查询参数。
// 职责：携带会话键和目标帖子 ID。
// 使用：ForumService.PostDetail 与 ForumService.MyPostDetail 调用。
// 边界：PostID 必须大于 0。
type PostDetailRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// PostID 职责：目标帖子 ID；使用：替换路径参数；边界：必须为正整数。
	PostID uint `json:"postId"`
	// Force 职责：显式核对最新详情；使用：资源状态变化后重新读取；边界：仅用于客户端请求策略。
	Force bool `json:"force,omitempty"`
	// SnapshotOnly 职责：回读 Go 快照；使用：轻事件投影；边界：未命中不联网。
	SnapshotOnly bool `json:"snapshotOnly,omitempty"`
}

// DeletePostRequest 描述删除作者自己帖子的请求参数。
// 职责：携带会话键与目标帖子 ID。
// 使用：ForumService.DeletePost 调用。
// 边界：PostID 必须大于 0；服务端校验作者身份。
type DeletePostRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// PostID 职责：待删除帖子 ID；使用：替换路径参数；边界：必须为正整数。
	PostID uint `json:"postId"`
}

// ReplyListRequest 描述回复分页查询参数。
// 职责：携带会话键、帖子 ID 和分页信息。
// 使用：ForumService.Replies 调用。
// 边界：PostID 必须大于 0。
type ReplyListRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// PostID 职责：目标帖子 ID；使用：替换路径参数；边界：必须为正整数。
	PostID uint `json:"postId"`
	// Page 职责：页码；使用：分页查询；边界：小于 1 时归一化为 1。
	Page int `json:"page"`
	// PageSize 职责：每页数量；使用：分页查询；边界：默认 20，最大 100。
	PageSize int `json:"pageSize"`
	// Force 职责：绕过已保存的快照；使用：手动刷新或写后重新读取；边界：不发送给服务端。
	Force bool `json:"force,omitempty"`
	// SnapshotOnly 职责：回读 Go 快照；使用：轻事件投影；边界：未命中不联网。
	SnapshotOnly bool `json:"snapshotOnly,omitempty"`
}

// ReplyChildrenRequest 描述指定顶层主楼下的子回复分页查询参数。
// 职责：携带会话键、帖子 ID、主楼回复 ID 与子回复分页参数。
// 使用：ForumService.ReplyChildren 调用。
// 边界：PostID 与 ReplyID 均必须大于 0，且 ReplyID 必须为顶层主楼 ID。
type ReplyChildrenRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// PostID 职责：所属帖子 ID；使用：替换路径参数与失效范围绑定；边界：必须为正整数。
	PostID uint `json:"postId"`
	// ReplyID 职责：目标顶层主楼回复 ID；使用：替换路径参数；边界：必须为正整数。
	ReplyID uint `json:"replyId"`
	// Page 职责：子回复页码；使用：分页查询；边界：小于 1 时归一化为 1。
	Page int `json:"page"`
	// PageSize 职责：每页子回复数量；使用：分页查询；边界：默认 10，最大 100。
	PageSize int `json:"pageSize"`
	// Force 职责：绕过进程内视图快照；使用：强制刷新子回复；边界：不发送给服务端。
	Force bool `json:"force,omitempty"`
	// SnapshotOnly 职责：仅回读 Go 快照；使用：静默同步；边界：未命中不联网。
	SnapshotOnly bool `json:"snapshotOnly,omitempty"`
}

// ReplyLocateRequest 描述按回复 ID 定位页码的查询参数。
// 职责：携带会话键、帖子 ID、目标回复 ID 以及客户端主分页与子分页大小。
// 使用：ForumService.LocateReply 调用，供站内信与审核通知精准跳至目标回复。
// 边界：PostID 与 ReplyID 均必须大于 0；PageSize 默认 20，ChildPageSize 默认 10。
type ReplyLocateRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// PostID 职责：所属帖子 ID；使用：替换路径参数；边界：必须为正整数。
	PostID uint `json:"postId"`
	// ReplyID 职责：待定位的目标回复 ID（主楼或子回复均可）；使用：替换路径参数；边界：必须为正整数。
	ReplyID uint `json:"replyId"`
	// PageSize 职责：主回复列表每页条数；使用：换算主楼所在页码；边界：1 到 100，默认 20。
	PageSize int `json:"pageSize"`
	// ChildPageSize 职责：子回复列表每页条数；使用：换算子回复所在页码；边界：1 到 100，默认 10。
	ChildPageSize int `json:"childPageSize"`
}

// DeleteReplyRequest 描述作者本人撤回指定评论的客户端入参。
// 职责：携带会话键、所属帖子 ID 与目标回复 ID，供 DELETE /client/forum/posts/:id/replies/:replyId 构造请求。
// 使用：ForumService.DeleteReply 调用。
// 边界：PostID 与 ReplyID 均必须大于 0；仅允许评论作者本人操作已公开可见回复。
type DeleteReplyRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// PostID 职责：所属帖子 ID；使用：替换路径参数并绑定同帖缓存失效目标；边界：必须为正整数。
	PostID uint `json:"postId"`
	// ReplyID 职责：待撤回的评论 ID（主楼或子回复均可）；使用：替换路径参数；边界：必须为正整数。
	ReplyID uint `json:"replyId"`
}

// DeleteReplyResult 描述评论撤回成功后的服务端回执。
// 职责：返回已撤回评论的 ID、所属帖子 ID 与顶层主楼 ID，便于客户端精确收敛主楼或子回复列表状态。
// 使用：ForumService.DeleteReply 返回，供前端刷新对应楼层分页与帖子计数。
// 边界：撤回顶层主楼时 RootReplyID 为 0；同一作者重复撤回同一回复幂等返回相同结果。
type DeleteReplyResult struct {
	// ID 职责：已撤回评论 ID；使用：核对目标与审计日志；边界：正整数。
	ID uint `json:"id"`
	// PostID 职责：所属帖子 ID；使用：核对帖子范围；边界：正整数。
	PostID uint `json:"postId"`
	// RootReplyID 职责：子回复所属顶层主楼 ID；使用：区分撤回子回复与撤回主楼；边界：顶层主楼为 0。
	RootReplyID uint `json:"rootReplyId"`
}

// MentionUserSearchRequest 描述内联 @ 用户昵称检索的客户端入参。
// 职责：携带会话键、非空昵称关键词、可选帖子上下文 ID 与分页信息。
// 使用：ForumService.SearchMentionUsers 调用，驱动编辑器内联 @ 检索器懒加载。
// 边界：Keyword 去首尾空白后必须为 1 到 60 个 Unicode 字符；空关键词不得请求远端。
type MentionUserSearchRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// Keyword 职责：用户昵称搜索关键词；使用：服务端模糊匹配正常账号昵称；边界：去空白后 1 到 60 字符。
	Keyword string `json:"keyword"`
	// PostID 职责：可选当前帖子 ID；使用：服务端按楼主与本帖参与者优先排序；边界：0 时不传 query。
	PostID uint `json:"postId,omitempty"`
	// Page 职责：页码；使用：内联列表触底懒加载；边界：从 1 开始。
	Page int `json:"page"`
	// PageSize 职责：每页候选人数；使用：控制浮层每次返回量；边界：默认 8，上限 20。
	PageSize int `json:"pageSize"`
}

// PublishBlueprintInput 描述发帖或编辑时以内联编码提交的蓝图信息。
// 职责：对应 post JSON 中可选的 blueprint 字段。
// 使用：用户选择以蓝图编码方式插入蓝图时传入。
// 边界：与 BlueprintFilePath 互斥。
type PublishBlueprintInput struct {
	// Name 职责：蓝图展示名称；使用：资源卡与导入命名；边界：非空。
	Name string `json:"name"`
	// BlueprintCode 职责：蓝图编码文本；使用：服务端校验与保存；边界：非空。
	BlueprintCode string `json:"blueprintCode"`
}

// PublishModInput 描述发帖或编辑时以 Thunderstore 市场引用提交的模组信息。
// 职责：对应 post JSON 中可选的 mod 字段。
// 使用：从市场选择或填写 Thunderstore 链接时传入。
// 边界：与 ModFilePath 互斥；传 URL 时不应同时传 Namespace/PackageName。
type PublishModInput struct {
	// Namespace 职责：Thunderstore 命名空间；使用：坐标提交；边界：与 URL 互斥。
	Namespace string `json:"namespace,omitempty"`
	// PackageName 职责：Thunderstore 包名；使用：坐标提交；边界：与 URL 互斥。
	PackageName string `json:"packageName,omitempty"`
	// URL 职责：Thunderstore 包页、版本页或官方下载链接；使用：链接提交；边界：必须为 thunderstore.io HTTPS 链接。
	URL string `json:"url,omitempty"`
	// Version 职责：可选指定版本号；使用：指定版本定位；边界：需满足 x.y.z 语义版本。
	Version string `json:"version,omitempty"`
}

// PublishMediaSlot 描述发帖、编辑或回复中绑定的单个本地媒体文件槽位。
// 职责：把正文标签键（如 image1、video）映射到本机文件路径。
// 使用：PublishPostRequest.Media、UpdatePostRequest.Media 与 PublishReplyRequest.Images 传入。
// 边界：Go 侧按槽位名写入 multipart 字段并从磁盘流式读取。
type PublishMediaSlot struct {
	// Slot 职责：multipart 字段名及正文标签键（image1..image32 或 video）；使用：绑定正文标签；边界：不可重复。
	Slot string `json:"slot"`
	// Path 职责：用户通过本机对话框选择的绝对文件路径；使用：Go 侧流式读取上传；边界：需存在且符合大小与格式限制。
	Path string `json:"path"`
}

// PublishPostRequest 描述发布论坛帖子的完整客户端入参。
// 职责：聚合发帖元数据、内联资源、本机待上传文件路径及会话键。
// 使用：ForumService.PublishPost 接收前端草稿并构造 multipart 请求。
// 边界：同一草稿重试应复用 RequestID；不直接透传本机路径给服务端。
type PublishPostRequest struct {
	// CoverJPEG 职责：保存裁剪后的 JPEG Base64；使用：桌面桥传递独立封面；边界：≤ 1 MiB、960×540。
	CoverJPEG string `json:"coverJpeg,omitempty"`
	// SessionKey 职责：前端当前账号会话键；使用：本机会话守卫；边界：不发送到服务端。
	SessionKey string `json:"sessionKey"`
	// RequestID 职责：幂等请求 UUID；使用：失败重试防重复建帖；边界：必填。
	RequestID string `json:"requestId"`
	// CategoryID 职责：目标启用分类 ID；使用：服务端校验分类；边界：必须为正整数。
	CategoryID uint `json:"categoryId"`
	// Title 职责：帖子标题；使用：发帖表单提交；边界：非空且不超过 120 字符。
	Title string `json:"title"`
	// Body 职责：帖子正文；使用：含正文标签的 Markdown 或纯文本；边界：非空且不超过 10,000 字符。
	Body string `json:"body"`
	// BodyFormat 职责：正文格式，默认 markdown；使用：告知服务端启用标签绑定；边界：plain 或 markdown。
	BodyFormat string `json:"bodyFormat"`
	// Blueprint 职责：可选内联蓝图编码；使用：与 BlueprintFilePath 二选一；边界：不可同时提供。
	Blueprint *PublishBlueprintInput `json:"blueprint,omitempty"`
	// BlueprintFilePath 职责：可选本地 .txt 蓝图路径；使用：以 blueprintFile 字段流式上传；边界：最大 512 KiB。
	BlueprintFilePath string `json:"blueprintFilePath,omitempty"`
	// Mod 职责：可选 Thunderstore 市场引用；使用：与 ModFilePath 二选一；边界：不可同时提供。
	Mod *PublishModInput `json:"mod,omitempty"`
	// ModFilePath 职责：可选本地 .zip 模组路径；使用：以 modFile 字段流式上传；边界：最大 256 MiB。
	ModFilePath string `json:"modFilePath,omitempty"`
	// SaveFilePath 职责：可选本地 .dsv 存档路径；使用：以 save 字段流式上传；边界：最大 512 MiB。
	SaveFilePath string `json:"saveFilePath,omitempty"`
	// Media 职责：可选图片（image1..image32）和视频（video）槽位；使用：仅 markdown 格式下流式上传；边界：单图 10 MiB、视频 128 MiB。
	Media []PublishMediaSlot `json:"media,omitempty"`
}

// UpdatePostRequest 描述编辑已发布帖子或修改重提待审/驳回帖的客户端入参。
// 职责：承载增量更新所需的元数据、封面三态操作、纯文本保留资源 ID 列表及新增本地文件。
// 使用：ForumService.UpdatePost 接收前端编辑草稿并构造 multipart PUT 请求。
// 边界：Markdown 通过正文中的 `[[resource:<旧数字ID>]]` 保留旧资源，新资源走槽位键；仅 coverAction=replace 时上传 CoverJPEG。
type UpdatePostRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话守卫；边界：不发送到服务端。
	SessionKey string `json:"sessionKey"`
	// PostID 职责：目标帖子稳定 ID；使用：替换路径参数；边界：必须为正整数。
	PostID uint `json:"postId"`
	// RequestID 职责：同一帖内幂等请求 UUID；使用：失败重试防重复提交；边界：必填。
	RequestID string `json:"requestId"`
	// CategoryID 职责：目标分类 ID；使用：可保留原已停用分类，但不可改选到其他已停用分类；边界：正整数。
	CategoryID uint `json:"categoryId"`
	// Title 职责：帖子标题；使用：表单提交；边界：非空且不超过 120 字符。
	Title string `json:"title"`
	// Body 职责：帖子正文（可含旧数字资源标签与新槽位标签）；使用：正文更新；边界：非空且不超过 10,000 字符。
	Body string `json:"body"`
	// BodyFormat 职责：正文格式（markdown 或 plain）；使用：告知服务端解析模式；边界：缺省按 markdown。
	BodyFormat string `json:"bodyFormat"`
	// CoverAction 职责：封面更新动作（keep/replace/remove）；使用：控制是否沿用、替换或移除封面；边界：必填枚举。
	CoverAction string `json:"coverAction"`
	// CoverJPEG 职责：仅 coverAction=replace 时提交的裁剪后 JPEG Base64；使用：覆盖原封面；边界：960×540、≤ 1 MiB。
	CoverJPEG string `json:"coverJpeg,omitempty"`
	// Blueprint 职责：可选新增/替换内联蓝图编码；使用：与 BlueprintFilePath 互斥；边界：不可同时提供。
	Blueprint *PublishBlueprintInput `json:"blueprint,omitempty"`
	// BlueprintFilePath 职责：可选新增/替换本地 .txt 蓝图路径；使用：以 blueprintFile 流式上传；边界：最大 512 KiB。
	BlueprintFilePath string `json:"blueprintFilePath,omitempty"`
	// Mod 职责：可选新增/替换 Thunderstore 引用；使用：与 ModFilePath 互斥；边界：不可同时提供。
	Mod *PublishModInput `json:"mod,omitempty"`
	// ModFilePath 职责：可选新增/替换本地 .zip 模组路径；使用：以 modFile 流式上传；边界：最大 256 MiB。
	ModFilePath string `json:"modFilePath,omitempty"`
	// SaveFilePath 职责：可选新增/替换本地 .dsv 存档路径；使用：以 save 流式上传；边界：最大 512 MiB。
	SaveFilePath string `json:"saveFilePath,omitempty"`
	// KeepResourceIds 职责：纯文本帖子保留的已有蓝图/存档/模组资源 ID 列表；使用：plain 编辑保留附件；边界：仅 plain 格式有效。
	KeepResourceIds []uint `json:"keepResourceIds,omitempty"`
	// Media 职责：新增图片（image1..image32）与视频（video）槽位；使用：仅 markdown 格式下流式上传；边界：与保留旧资源合计不超上限。
	Media []PublishMediaSlot `json:"media,omitempty"`
}

// PublishReplyRequest 描述提交帖子回复的客户端入参。
// 职责：承载回复正文、幂等 UUID 与可选图片槽位（image1..image4）。
// 使用：ForumService.PublishReply 无图走 JSON，带图走 multipart。
// 边界：重试时复用同一 RequestID。
type PublishReplyRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话守卫；边界：不发送到服务端。
	SessionKey string `json:"sessionKey"`
	// PostID 职责：目标帖子 ID；使用：替换路径参数；边界：必须为正整数。
	PostID uint `json:"postId"`
	// RequestID 职责：幂等请求 UUID；使用：带图或无图重试防重；边界：必填。
	RequestID string `json:"requestId"`
	// Body 职责：回复正文；使用：Markdown 或纯文本；边界：非空且不超过 2,000 字符。
	Body string `json:"body"`
	// BodyFormat 职责：正文格式，默认 markdown；使用：带图时必须为 markdown；边界：plain 或 markdown。
	BodyFormat string `json:"bodyFormat"`
	// ReplyToReplyID 职责：可选直接回复的目标回复 ID；使用：隐式绑定回复上下层关系并由服务端推导主楼归属；边界：0 或省略表示发布顶层主楼。
	ReplyToReplyID uint `json:"replyToReplyId,omitempty"`
	// Images 职责：可选图片槽位（最多 image1..image4）；使用：带图时以 multipart 上传；边界：每张最多 10 MiB。
	Images []PublishMediaSlot `json:"images,omitempty"`
}

// ReportRequest 描述提交内容举报的客户端入参。
// 职责：举报帖子、回复或资源。
// 使用：ForumService.Report 接收前端举报弹窗提交。
// 边界：TargetType 仅允许 post、reply、resource。
type ReportRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话守卫；边界：不发送到服务端。
	SessionKey string `json:"sessionKey"`
	// TargetType 职责：举报目标类型（post/reply/resource）；使用：服务端定位目标；边界：必填枚举。
	TargetType string `json:"targetType"`
	// TargetID 职责：举报目标正整数 ID；使用：服务端定位目标；边界：必须为正整数。
	TargetID uint `json:"targetId"`
	// Reason 职责：举报理由；使用：版务审核依据；边界：非空。
	Reason string `json:"reason"`
}

// ResourceActionRequest 描述针对单个论坛资源的读取或导入请求。
// 职责：在获取或导入前按当前会话重新向服务端核对资源可用性。
// 使用：GetResource、FetchBlueprintCode、ImportBlueprint、ImportSave、ImportMod 调用。
// 边界：ResourceID 必须为正整数。
type ResourceActionRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：本机会话守卫；边界：不发送到服务端。
	SessionKey string `json:"sessionKey"`
	// ResourceID 职责：目标资源 ID；使用：复核可用性与下载；边界：必须为正整数。
	ResourceID uint `json:"resourceId"`
}

// BlueprintCodeResult 描述提取出的蓝图名称和编码。
// 职责：供前端复制内联或托管 .txt 蓝图编码到剪贴板。
// 使用：ForumService.FetchBlueprintCode 返回。
// 边界：托管文件已经过长度、SHA-256 与 UTF-8 校验。
type BlueprintCodeResult struct {
	// Name 职责：蓝图展示名；使用：提示文案；边界：非空。
	Name string `json:"name"`
	// BlueprintCode 职责：蓝图编码正文；使用：写入剪贴板；边界：UTF-8 文本。
	BlueprintCode string `json:"blueprintCode"`
}

// ResourceImportResult 描述蓝图、存档或模组导入本地环境的结果。
// 职责：向前端反馈导入成功提示或资源信息。
// 使用：ImportBlueprint、ImportSave、ImportMod 返回。
// 边界：冲突或校验失败通过错误返回并保留原本地文件。
type ResourceImportResult struct {
	// Message 职责：用户可读的结果说明；使用：界面提示；边界：非空中文消息。
	Message string `json:"message"`
	// Name 职责：导入的资源展示名；使用：界面反馈；边界：来自服务端资源名。
	Name string `json:"name"`
	// Type 职责：资源类型（blueprint/save/mod）；使用：前端区分后续跳转；边界：契约枚举。
	Type string `json:"type"`
	// Source 职责：资源来源；使用：诊断与提示；边界：契约枚举。
	Source string `json:"source"`
}

// SelectedLocalFile 描述用户通过系统对话框选中的单个待上传本地文件。
// 职责：向编辑器返回展示所需的元数据与受控本地预览地址。
// 使用：SelectImages、SelectVideo、SelectResourceFile 及本地草稿恢复预览时返回给编辑器。
// 边界：不包含文件内容字节，避免大文件跨 IPC 复制。
type SelectedLocalFile struct {
	// Path 职责：本地文件绝对路径；使用：发帖或编辑时传回 Go 流式上传；边界：仅在桌面端本机使用。
	Path string `json:"path"`
	// Name 职责：文件基名；使用：编辑器展示；边界：非空。
	Name string `json:"name"`
	// Size 职责：文件字节数；使用：展示体积；边界：已通过类型上限校验。
	Size int64 `json:"size"`
	// Ext 职责：小写扩展名（含点号）；使用：界面展示；边界：如 .png、.mp4、.dsv。
	Ext string `json:"ext"`
	// ContentType 职责：识别到的 MIME 类型；使用：预览与辅助展示；边界：图片和视频非空。
	ContentType string `json:"contentType"`
	// PreviewURL 职责：仅图片和视频具备的受控本地预览相对 URL；使用：编辑实时预览；边界：需通过 ReleaseLocalPreviews 释放。
	PreviewURL string `json:"previewUrl,omitempty"`
	// PreviewToken 职责：本地预览令牌；使用：释放预览句柄；边界：无预览时为空。
	PreviewToken string `json:"previewToken,omitempty"`
}

// MediaSelectionResult 描述系统文件选择对话框或拖入图片校验的返回结果。
// 职责：统一表达取消选择或成功选中一个或多个文件。
// 使用：编辑器插入图片、视频、蓝图、模组或存档时读取。
// 边界：用户取消时 Canceled 为 true 且 Files 为空数组。
type MediaSelectionResult struct {
	// Files 职责：通过校验的本地文件列表；使用：绑定到编辑器槽位；边界：取消时为空数组。
	Files []SelectedLocalFile `json:"files"`
	// Canceled 职责：用户是否取消了对话框；使用：前端区分取消与失败；边界：无文件选中时为 true。
	Canceled bool `json:"canceled"`
}

// DroppedImageFileInput 描述前端在无法直接解析磁盘路径时提交的单张拖入图片数据。
// 职责：向后端传递拖入图片的原始文件名与 Base64 编码二进制内容。
// 使用：ForumService.StageDroppedImages 在回退路径中暂存并校验图片时接收。
// 边界：单张原始体积受 MaxImageBytes（10 MiB）与图片格式魔数双重校验。
type DroppedImageFileInput struct {
	// Name 职责：拖入图片的原始文件名；使用：暂存落盘命名与编辑器展示；边界：经安全文件名清洗。
	Name string `json:"name"`
	// ContentBase64 职责：图片二进制内容的标准 Base64 编码；使用：后端解码并落盘校验；边界：不含超出 10 MiB 的内容。
	ContentBase64 string `json:"contentBase64"`
}

// StageDroppedImagesRequest 描述无法解析磁盘路径时批量暂存拖入图片的入参。
// 职责：限定本次最多接收的图片张数并承载拖入图片内容列表。
// 使用：ForumService.StageDroppedImages 接收。
// 边界：MaxCount 限制在 1..32 之间，Files 数量不得超过 MaxCount。
type StageDroppedImagesRequest struct {
	// Files 职责：待暂存并校验的图片列表；使用：逐张解码写盘并注册本地预览；边界：非空且不超过 MaxCount。
	Files []DroppedImageFileInput `json:"files"`
	// MaxCount 职责：当前编辑器允许继续插入的图片上限；使用：后端复核张数；边界：1..32，缺省按 32 处理。
	MaxCount int `json:"maxCount"`
}

// LocalDraftSummary 描述客户端 SQLite 本地草稿箱中的单条摘要。
// 职责：向「我的帖子 -> 草稿箱」提供标题、摘要、封面缩略与保存时间。
// 使用：ForumService.ListLocalDrafts 与 SaveLocalDraft 返回。
// 边界：按账号与服务器隔离，仅存于本机数据库。
type LocalDraftSummary struct {
	// ID 职责：本地草稿主键；使用：加载与删除草稿；边界：正整数。
	ID uint64 `json:"id"`
	// CategoryID 职责：草稿所选分类 ID；使用：分类名称映射；边界：未选时为 0。
	CategoryID uint `json:"categoryId"`
	// Title 职责：草稿标题；使用：草稿列表展示；边界：可为空，前端回退「未命名草稿」。
	Title string `json:"title"`
	// Excerpt 职责：草稿正文纯文本摘要；使用：列表辅助预览；边界：最多 160 字符。
	Excerpt string `json:"excerpt"`
	// HasCover 职责：草稿是否已选封面；使用：辅助标识；边界：不回传完整 Base64 以减小列表负载。
	HasCover bool `json:"hasCover"`
	// ResourceSummary 职责：已绑资源简短文案（如「2 张图片、1 份蓝图」）；使用：列表辅助展示；边界：可为空。
	ResourceSummary string `json:"resourceSummary"`
	// UpdatedAt 职责：最近保存时间 RFC3339；使用：倒序展示；边界：本机时间。
	UpdatedAt string `json:"updatedAt"`
}

// LocalDraftDetail 描述本地草稿完整内容，供恢复到发帖编辑器使用。
// 职责：承载标题、正文、封面与前端绑定的 JSON 序列化快照。
// 使用：ForumService.GetLocalDraft 返回。
// 边界：已绑本地图片/视频在读取时由后端重新校验并注册本地预览令牌；已缺失文件自动忽略并在 MissingFiles 告知。
type LocalDraftDetail struct {
	// ID 职责：本地草稿主键；使用：继续保存时原地更新；边界：正整数。
	ID uint64 `json:"id"`
	// CategoryID 职责：草稿所选分类 ID；使用：回填分类；边界：0 表示未选。
	CategoryID uint `json:"categoryId"`
	// Title 职责：草稿标题；使用：回填标题输入框；边界：纯文本。
	Title string `json:"title"`
	// Body 职责：草稿 Markdown 正文；使用：回填编辑器；边界：纯文本。
	Body string `json:"body"`
	// CoverJPEG 职责：已裁剪封面 JPEG Base64；使用：回填封面预览；边界：无封面为空串。
	CoverJPEG string `json:"coverJpeg,omitempty"`
	// BindingsJSON 职责：恢复受控本地预览后的资源绑定 JSON；使用：前端还原 DraftBindings；边界：合法 JSON 对象文本。
	BindingsJSON string `json:"bindingsJson"`
	// MissingFiles 职责：读取草稿时本机已不存在或失效的文件名提示列表；使用：友好提醒用户重新选择；边界：全部存在时为空切片。
	MissingFiles []string `json:"missingFiles"`
	// UpdatedAt 职责：最近保存时间 RFC3339；使用：状态提示；边界：本机时间。
	UpdatedAt string `json:"updatedAt"`
}

// SaveLocalDraftRequest 描述保存或更新本地草稿的请求入参。
// 职责：把当前发帖编辑器中的标题、正文、封面与资源绑定快照写入本地 SQLite。
// 使用：ForumService.SaveLocalDraft 调用。
// 边界：ID 为 0 时新建，大于 0 时仅更新当前账号作用域内的对应草稿。
type SaveLocalDraftRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：核对并隔离本机草稿作用域；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// ID 职责：已有本地草稿 ID；使用：0 为新建，正整数为更新；边界：非负整数。
	ID uint64 `json:"id"`
	// CategoryID 职责：所选分类 ID；使用：保存草稿分类；边界：允许为 0。
	CategoryID uint `json:"categoryId"`
	// Title 职责：草稿标题；使用：持久化；边界：不超过 120 字符。
	Title string `json:"title"`
	// Body 职责：草稿正文；使用：持久化；边界：不超过 10,000 字符。
	Body string `json:"body"`
	// CoverJPEG 职责：封面 JPEG Base64；使用：持久化；边界：可选，≤ 1 MiB。
	CoverJPEG string `json:"coverJpeg,omitempty"`
	// BindingsJSON 职责：前端资源绑定 JSON 字符串；使用：保存本地文件路径及内联/市场引用；边界：不保存二进制文件内容。
	BindingsJSON string `json:"bindingsJson"`
	// ResourceSummary 职责：前端生成的已绑资源简短文案；使用：草稿列表展示；边界：可为空。
	ResourceSummary string `json:"resourceSummary"`
}

// LocalDraftIDRequest 描述按主键读取或删除本地草稿的请求入参。
// 职责：绑定会话键与本地草稿 ID。
// 使用：ForumService.GetLocalDraft 与 DeleteLocalDraft 调用。
// 边界：ID 必须大于 0。
type LocalDraftIDRequest struct {
	// SessionKey 职责：前端当前账号会话键；使用：作用域隔离校验；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// ID 职责：目标本地草稿主键；使用：定位记录；边界：必须为正整数。
	ID uint64 `json:"id"`
}
