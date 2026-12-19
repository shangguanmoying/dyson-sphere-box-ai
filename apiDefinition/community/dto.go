package community

// 文件职责：定义社区首页轮播与服务端交互及 Wails 绑定的请求与响应 DTO。
// 使用：由 service/community、helper/community 及 Wails 前端绑定共同引用。
// 边界：仅声明传输数据结构，不承载数据库模型、网络请求或界面状态逻辑。

// BannerRequest 描述查询社区首页轮播列表的客户端入参。
// 职责：携带前端当前账号会话键与强制刷新意图。
// 使用：CommunityService.Banners 接收前端参数并交由 helper/community 发起查询。
// 边界：SessionKey 仅在本机会话守卫核对，不透传给应用服务器。
type BannerRequest struct {
	// SessionKey 职责：前端当前已验证账号作用域键；使用：隔离切号与切服后的响应；边界：不发送到远端。
	SessionKey string `json:"sessionKey"`
	// Force 职责：显式跳过进程内视图快照；使用：排期到点、回前台校准或目标失效刷新时传 true；边界：仅作用于客户端缓存策略。
	Force bool `json:"force,omitempty"`
	// SnapshotOnly 职责：回读 Go 快照；使用：轻事件投影；边界：未命中不联网。
	SnapshotOnly bool `json:"snapshotOnly,omitempty"`
}

// BannerAction 描述单条轮播点击后的受控跳转动作。
// 职责：按动作类型承载站内帖子 ID、桌面公告 ID、活动标识或外部 HTTPS 链接。
// 使用：社区首页轮播点击分发与按钮文案判断。
// 边界：Type 仅接受 post、announcement、activity、url、none；每种类型仅依赖对应目标字段。
type BannerAction struct {
	// Type 职责：动作类型（post/announcement/activity/url/none）；使用：前端分支分发点击交互；边界：服务端校验枚举。
	Type string `json:"type"`
	// PostID 职责：站内帖子正整数 ID；使用：Type 为 post 时跳转论坛详情；边界：其他类型省略。
	PostID uint `json:"postId,omitempty"`
	// AnnouncementID 职责：桌面公告十进制字符串 ID；使用：Type 为 announcement 时查询单条有效公告详情；边界：保持字符串避免精度丢失。
	AnnouncementID string `json:"announcementId,omitempty"`
	// ActivitySlug 职责：标识目标活动；使用：Type 为 activity 时跳转活动页；边界：其他类型省略。
	ActivitySlug string `json:"activitySlug,omitempty"`
	// URL 职责：外部跳转链接；使用：Type 为 url 时交由系统浏览器打开；边界：仅接受带主机名且无内嵌凭据的 HTTPS 地址。
	URL string `json:"url,omitempty"`
}

// BannerItem 描述社区首页轮播中的单条生效条目。
// 职责：承载轮播展示文案、公开图片地址、实际展示窗口与点击动作。
// 使用：CommunityService.Banners 返回给社区首页渲染 3D 景深轮播。
// 边界：StartsAt 与 EndsAt 表示当前玩家侧实际展示窗口，空边界省略；不包含后台草稿或未生效条目。
type BannerItem struct {
	// ID 职责：轮播正整数唯一标识；使用：前端列表键与状态追踪；边界：正整数。
	ID uint `json:"id"`
	// Kind 职责：轮播类型（news/event/promotion/featured）；使用：渲染角标文案与视觉区分；边界：契约枚举。
	Kind string `json:"kind"`
	// Title 职责：轮播主标题；使用：轮播焦点展示；边界：纯文本渲染。
	Title string `json:"title"`
	// Subtitle 职责：轮播副标题说明；使用：主标题下方补充描述；边界：可为空字符串。
	Subtitle string `json:"subtitle"`
	// ImageURL 职责：公开静态或 CDN 封面地址；使用：前端解析后渲染轮播背景；边界：允许按 ServerAddress 解析的相对路径或 HTTPS URL，不附带 token。
	ImageURL string `json:"imageUrl"`
	// PublishedAt 职责：首次启用时间 UTC RFC3339 字符串；使用：展示发布时间参考；边界：可为空时前端回退展示排期。
	PublishedAt string `json:"publishedAt"`
	// StartsAt 职责：实际生效窗口开始时间（UTC RFC3339）；使用：展示排期区间；边界：无下界时省略。
	StartsAt *string `json:"startsAt,omitempty"`
	// EndsAt 职责：实际生效窗口结束时间（UTC RFC3339）；使用：离线/前台到期本地隐藏判断；边界：无上界时省略。
	EndsAt *string `json:"endsAt,omitempty"`
	// Action 职责：点击轮播后的跳转配置；使用：分发帖子、公告、活动、外链或纯展示；边界：服务端按动作类型校验。
	Action BannerAction `json:"action"`
}

// BannerListResult 描述社区首页轮播查询的完整结果。
// 职责：承载服务端当前时钟、最早排期变更边界与生效轮播切片。
// 使用：社区首页渲染轮播并按 ServerTime 与 NextChangeAt 计算客户端刷新时机。
// 边界：Items 保证为非 nil 切片；无轮播时为空数组，仍可能携带未来排期的 NextChangeAt。
type BannerListResult struct {
	// SnapshotAgeMs 职责：报告 Go 快照年龄；使用：前端用单调时钟计算排期；边界：仅本地桥返回。
	SnapshotAgeMs int64 `json:"snapshotAgeMs"`

	// ServerTime 职责：本次筛选使用的服务端 UTC RFC3339 时间；使用：配合本地单调时钟换算到期与刷新点；边界：必填 UTC 时间。
	ServerTime string `json:"serverTime"`
	// NextChangeAt 职责：严格晚于 ServerTime 的最早已知排期变更边界；使用：收敛客户端缓存与定时重拉；边界：无已知边界时省略。
	NextChangeAt *string `json:"nextChangeAt,omitempty"`
	// Items 职责：按 sort ASC、id ASC 排好序的生效轮播列表；使用：轮播展示；边界：始终初始化为非 nil 切片。
	Items []BannerItem `json:"items"`
}
