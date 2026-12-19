package system

// 职责：定义桌面收件箱 HTTP 契约；使用：通知服务与请求封装；边界：路径相对于已配置的服务器前缀。

// 职责：声明桌面通知路由；使用：按查询、标读和长连接选择；边界：服务端按当前凭据决定账号。
const (
	// APIURLNotificationStream 职责：订阅收件箱变化；使用：应用级 SSE；边界：事件仅提示重新查询。
	APIURLNotificationStream = "/client/notify/stream"
	// APIURLNotificationUnread 职责：查询全局未读；使用：同步角标；边界：只统计桌面可见站内信。
	APIURLNotificationUnread = "/client/notify/inbox/getMyUnreadCount"
	// APIURLNotificationInbox 职责：查询收件箱；使用：消息面板分页；边界：查询不标为已读。
	APIURLNotificationInbox = "/client/notify/inbox/getMyList"
	// APIURLNotificationMarkRead 职责：写入站内信回执；使用：用户选择标读；边界：使用投递 ID。
	APIURLNotificationMarkRead = "/client/notify/inbox/markRead"
)

// NotificationUnread 职责：描述未读汇总；使用：全局角标和分类；边界：不包含旧公告。
type NotificationUnread struct {
	// Total 职责：全局未读条数；使用：标题栏角标；边界：仅当前账号。
	Total int64 `json:"total"`
	// Categories 职责：按分类提供未读数；使用：通知筛选；边界：没有未读的分类可以缺省。
	Categories map[string]int64 `json:"categories"`
}

// NotificationPage 职责：描述远端分页；使用：站内信列表解码；边界：查询参数由调用方校验。
type NotificationPage struct {
	// Page 职责：页码；使用：定位分页结果；边界：从 1 起。
	Page int `json:"page"`
	// PageSize 职责：单页容量；使用：计算页数；边界：由服务端返回实际值。
	PageSize int `json:"pageSize"`
	// Total 职责：可见条数；使用：分页；边界：可随撤回发生变化。
	Total int64 `json:"total"`
	// List 职责：当前页内容；使用：投影到 Wails；边界：投递 ID 保持整数精度。
	List []NotificationEntry `json:"list"`
}

// NotificationDetail 职责：承载收件箱条目的结构化明细投影；使用：桌面站内信详情渲染；边界：仅包含服务端按模板白名单下发的收件人可见字段，缺失时全部省略。
type NotificationDetail struct {
	// Action 职责：标识通知动作的稳定枚举；使用：前端驱动语义色、图标与状态文案；边界：未知枚举回退中性样式。
	Action string `json:"action,omitempty"`
	// ActorName 职责：记录操作人或审核人昵称快照；使用：站内信结构化元信息行；边界：无操作人时为空。
	ActorName string `json:"actorName,omitempty"`
	// ActorAvatar 职责：记录操作人或审核人头像地址；使用：站内信落款头像展示；边界：与论坛 authorAvatar 格式一致，无头像或系统自动操作时为空。
	ActorAvatar string `json:"actorAvatar,omitempty"`
	// Reason 职责：承载收件人可见的原因或说明；使用：站内信结构化元信息区；边界：不含内部审计备注。
	Reason string `json:"reason,omitempty"`
	// ExpiresAt 职责：记录限时处置截止时间；使用：限时禁言等通知展示；边界：RFC3339 格式，永久或无期限时为空。
	ExpiresAt string `json:"expiresAt,omitempty"`
	// Permanent 职责：标识是否永久生效；使用：永久禁言等通知展示；边界：非永久场景为 false 并省略。
	Permanent bool `json:"permanent,omitempty"`
	// TargetTitle 职责：记录关联对象标题；使用：帖子或头衔类通知展示；边界：无关联标题时为空。
	TargetTitle string `json:"targetTitle,omitempty"`
}

// NotificationEntry 职责：描述桌面展示所需的远端投递；使用：收件箱解码；边界：保留完整纯文本 body 供旧端和未覆盖模板兜底，已接入模板额外提供 summary 与 detail。
type NotificationEntry struct {
	// ID 职责：账号的投递 ID；使用：标读；边界：在 Go 内按原始整数解码。
	ID uint64 `json:"ID"`
	// Title 职责：消息标题；使用：收件箱列表；边界：普通文本。
	Title string `json:"title"`
	// Body 职责：消息完整正文；使用：旧版与未覆盖模板兜底展示；边界：普通文本。
	Body string `json:"body"`
	// Summary 职责：干净的主文案摘要；使用：新版结构化通知的折叠预览与展开主文；边界：未覆盖或纯文本消息为空。
	Summary string `json:"summary,omitempty"`
	// TemplateCode 职责：标识服务端通知模板编码；使用：区分共享 bizType 下的具体业务场景与标签；边界：未知模板按默认站内信处理。
	TemplateCode string `json:"templateCode,omitempty"`
	// BizType 职责：跳转类型；使用：匹配受支持的业务页面；边界：未知类型仍可阅读。
	BizType string `json:"bizType"`
	// BizID 职责：业务对象 ID；使用：路由参数；边界：与投递 ID 独立。
	BizID string `json:"bizID"`
	// Detail 职责：携带按模板白名单投影的结构化详情；使用：新版站内信分层排版；边界：未覆盖场景为 nil。
	Detail *NotificationDetail `json:"detail,omitempty"`
	// ReadAt 职责：描述已读时间；使用：识别未读；边界：JSON null 解码为空字符串。
	ReadAt string `json:"readAt"`
	// RecalledAt 职责：描述撤回时间；使用：屏蔽撤回消息操作；边界：JSON null 解码为空字符串。
	RecalledAt string `json:"recalledAt"`
	// CreatedAt 职责：描述投递时间；使用：列表时间信息；边界：保留服务端时间格式。
	CreatedAt string `json:"createdAt"`
}

// NotificationReadRequest 职责：携带待确认投递；使用：markRead POST；边界：服务要求 JSON 整数。
type NotificationReadRequest struct {
	// IDs 职责：指定投递记录；使用：从列表 ID 取得；边界：服务端限制当前账号。
	IDs []uint64 `json:"IDs"`
}

// NotificationReadResult 职责：保留服务端写入结果；使用：按影响行数记录操作；边界：重复标读可返回零。
type NotificationReadResult struct {
	// Affected 职责：本次标读的行数；使用：判断是否产生新回执；边界：零可表示已读或撤回。
	Affected int64 `json:"affected"`
}
