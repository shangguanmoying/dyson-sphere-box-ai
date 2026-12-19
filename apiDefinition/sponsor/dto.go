package sponsor

// 文件职责：定义赞助模块与盒子服务端交互及 Wails 绑定的请求和响应 DTO。
// 使用：由 service/sponsor、helper/sponsor 以及生成的 Wails 前端绑定共同引用。
// 边界：仅描述传输数据结构，不承载数据库模型、HTTP 执行逻辑或界面状态管理。

// VerifyRequest 描述查询赞助权益与档位目录的客户端入参。
// 职责：携带前端当前已验证账号会话键用于并发切号隔离。
// 使用：SponsorService.Verify 接收前端参数并交给 helper/sponsor 发起请求。
// 边界：SessionKey 仅在本机会话守卫核对，不会透传给应用服务器。
type VerifyRequest struct {
	// SessionKey 职责：前端当前已验证账号作用域键；使用：隔离切号与切服后的迟到响应；边界：不发送到远端。
	SessionKey string `json:"sessionKey"`
}

// CheckoutRequest 描述创建爱发电赞助跳链的客户端入参。
// 职责：承载已验证会话键与可选的固定档位编号或方案 ID。
// 使用：SponsorService.Checkout 接收前端选中的档位或自选金额意图并交由 helper/sponsor 构造请求体。
// 边界：固定档位优先传正整数 Level，严禁将档位业务编码 code 当作方案参数发送；两者均省略时进入自选金额流程。
type CheckoutRequest struct {
	// SessionKey 职责：前端当前已验证账号作用域键；使用：隔离切号与切服后的迟到响应；边界：不发送到远端。
	SessionKey string `json:"sessionKey"`
	// Level 职责：选中的固定赞助档位正整数编号；使用：大于 0 时作为首选固定档位参数传给服务端；边界：小于 0 视为非法入参，0 表示未按档位编号指定。
	Level int64 `json:"level,omitempty"`
	// PlanID 职责：选中的爱发电方案 ID；使用：未指定 Level 时可按方案 ID 发起固定档跳转；边界：最长 64 字符，Level > 0 时服务端优先采用 Level。
	PlanID string `json:"planId,omitempty"`
}

// ClaimRequest 描述提交爱发电订单号认领赞助权益的客户端入参。
// 职责：携带前端会话键与用户手动输入的爱发电成功订单号。
// 使用：SponsorService.Claim 接收前端表单并交由 helper/sponsor 校验后提交。
// 边界：OutTradeNo 必须为爱发电平台成功订单号（1-64 位 ASCII 字母、数字、-、_），不得传入 customOrderId。
type ClaimRequest struct {
	// SessionKey 职责：前端当前已验证账号作用域键；使用：隔离切号与切服后的迟到响应；边界：不发送到远端。
	SessionKey string `json:"sessionKey"`
	// OutTradeNo 职责：爱发电平台成功订单号；使用：作为 claim 请求体 outTradeNo 提交服务端核验绑定；边界：客户端先做格式校验以避免无效请求消耗限频配额。
	OutTradeNo string `json:"outTradeNo"`
}

// CatalogLevel 描述匿名公开目录接口返回的单条启用赞助档位。
// 职责：向未登录或未验证账号的客户端展示实时档位名称、说明、门槛价与可直购状态。
// 使用：CatalogResult.Levels 承载该切片，供前端游客预览与选档记录使用。
// 边界：仅包含服务端公开约定的六个字段，不含 planId、entitlements 或创作者外链。
type CatalogLevel struct {
	// Level 职责：档位稳定编号；使用：列表键与登录后核对续接选档；边界：正整数，可不连续。
	Level int64 `json:"level"`
	// Code 职责：档位稳定业务编码；使用：前端只读标识参考；边界：不得作为 checkout 参数发送。
	Code string `json:"code"`
	// Name 职责：当前档位显示名称；使用：游客方案列表标题展示；边界：随服务端同步目录实时更新。
	Name string `json:"name"`
	// Description 职责：档位方案说明文案；使用：游客方案副标题展示；边界：允许为空字符串。
	Description string `json:"description"`
	// MinAmountCents 职责：该档位当前累计实付门槛（人民币分）；使用：价格展示与登录后价格变更核对；边界：非负整数分。
	MinAmountCents int64 `json:"minAmountCents"`
	// HasPlanID 职责：标识该档位是否可发起固定档爱发电跳转；使用：控制游客态固定档是否可选；边界：布尔值。
	HasPlanID bool `json:"hasPlanId"`
}

// CatalogResult 描述 GET /open/sponsor/catalog 返回的匿名公开档位目录。
// 职责：承载按 minAmountCents ASC、level ASC 排序的启用赞助档位列表。
// 使用：SponsorService.Catalog 返回给前端赞助卡片用于游客态实时目录渲染。
// 边界：Levels 保证初始化为非 nil 切片，空目录同样属于有效成功响应。
type CatalogResult struct {
	// Levels 职责：服务端当前启用的公开赞助档位列表；使用：游客选档展示；边界：始终初始化为非 nil 切片。
	Levels []CatalogLevel `json:"levels"`
}

// PublicLevel 描述服务端启用的单个公开赞助档位。
// 职责：承载档位稳定编号、业务编码、名称说明、人民币分门槛、方案 ID 及权益编码列表。
// 使用：前端赞助卡片按服务端返回顺序渲染可选档位与展示信息。
// 边界：档位编号可能不连续且允许同价；HasPlanID 为 false 时仅展示信息，不发起该档固定跳转。
type PublicLevel struct {
	// Level 职责：档位稳定编号；使用：列表键与 checkout 固定档位参数；边界：正整数，可不连续。
	Level int64 `json:"level"`
	// Code 职责：档位稳定业务编码；使用：前端展示映射参考；边界：只读展示，不得作为 checkout 请求参数。
	Code string `json:"code"`
	// Name 职责：当前档位显示名称；使用：卡片方案标题展示；边界：随服务端目录动态更新。
	Name string `json:"name"`
	// Description 职责：档位方案说明文案；使用：方案副标题展示；边界：允许为空字符串。
	Description string `json:"description"`
	// MinAmountCents 职责：当前目录对应该档位的累计实付门槛（人民币分）；使用：格式化价格展示；边界：非负整数分。
	MinAmountCents int64 `json:"minAmountCents"`
	// PlanID 职责：关联的爱发电方案 ID；使用：标识是否已绑定平台方案；边界：未关联时为空字符串。
	PlanID string `json:"planId"`
	// HasPlanID 职责：标识该档位是否可发起固定档爱发电跳转；使用：控制固定档选择与按钮显隐；边界：等价于 PlanID 非空。
	HasPlanID bool `json:"hasPlanId"`
	// Entitlements 职责：该档位配置的权益编码列表；使用：展示与能力参考；边界：无配置时保证归一化为空数组而非 null。
	Entitlements []string `json:"entitlements"`
}

// Binding 描述当前盒子账号与赞助平台的绑定状态。
// 职责：承载是否已绑定、平台标识、爱发电账号 ID/昵称及绑定时间。
// 使用：赞助卡片展示绑定归属状态与补救认领指引。
// 边界：当前仅支持 afdian 且 CanUnbind 恒为 false，不提供自助解绑或换绑入口。
type Binding struct {
	// Bound 职责：标识当前盒子账号是否已一对一绑定爱发电账号；使用：区分未绑定与已绑定状态；边界：布尔值。
	Bound bool `json:"bound"`
	// Provider 职责：赞助平台标识；使用：确认当前渠道来源；边界：当前契约固定为 afdian。
	Provider string `json:"provider"`
	// AfdianUserID 职责：已绑定的爱发电账号 ID；使用：昵称缺失时辅助展示绑定身份；边界：未绑定时为空字符串。
	AfdianUserID string `json:"afdianUserId"`
	// AfdianName 职责：已绑定的爱发电昵称；使用：展示绑定账号信息；边界：未绑定或尚未同步昵称时为空字符串。
	AfdianName string `json:"afdianName"`
	// BoundAt 职责：建立绑定的 RFC 3339 时间字符串；使用：展示绑定时间参考；边界：未绑定时为 nil。
	BoundAt *string `json:"boundAt"`
	// CanUnbind 职责：标识是否支持自助解绑；使用：控制界面不展示解绑入口；边界：当前契约固定为 false。
	CanUnbind bool `json:"canUnbind"`
}

// Membership 描述当前账号的赞助权益快照与升级进度基准。
// 职责：承载状态枚举、是否生效与永久标识、当前档位、累计实付、门槛及下一档目标金额。
// 使用：赞助卡片渲染会员状态条、累计金额与升级差额提示。
// 边界：state 为 bound_pending 表示已绑定但当前无生效权益，不得解释为存在待支付订单；nextLevelCents 为 nil 时收起升级目标。
type Membership struct {
	// State 职责：赞助权益状态（unbound/bound_pending/unlocked）；使用：状态标签与分支渲染；边界：严格遵循服务端状态机。
	State string `json:"state"`
	// IsActive 职责：当前账号赞助权益是否生效；使用：主状态判断与功能授权核对；边界：须结合具体权益编码使用。
	IsActive bool `json:"isActive"`
	// IsPermanent 职责：当前权益是否为永久权益；使用：展示永久权益标识；边界：当前实现与 IsActive 同步。
	IsPermanent bool `json:"isPermanent"`
	// Level 职责：当前已生效的档位编号；使用：高亮用户已达档位；边界：未生效时为 0，已取得档位可能不在当前启用目录中。
	Level int64 `json:"level"`
	// LevelCode 职责：当前已生效档位业务编码；使用：视觉或扩展映射；边界：未生效时为空字符串。
	LevelCode string `json:"levelCode"`
	// LevelName 职责：当前已生效档位名称；使用：状态栏等级展示；边界：未生效时为空字符串。
	LevelName string `json:"levelName"`
	// AccumulatedCents 职责：绑定付款人符合统计条件的累计实付金额（分）；使用：展示累计赞助金额与差额计算；边界：未绑定时为 0。
	AccumulatedCents int64 `json:"accumulatedCents"`
	// ThresholdCents 职责：已生效时为取得当前档位的历史门槛，未生效时为首档门槛（分）；使用：进度基准参考；边界：无首档时为 0。
	ThresholdCents int64 `json:"thresholdCents"`
	// NextLevelCents 职责：下一目标档位的门槛金额（分）；使用：计算升级差额 max(nextLevelCents - accumulatedCents, 0)；边界：无更高适用目标时为 nil。
	NextLevelCents *int64 `json:"nextLevelCents"`
	// RemainingCents 职责：首次解锁还差金额（分）；使用：未生效时展示首档差额；边界：权益生效后恒为 0。
	RemainingCents int64 `json:"remainingCents"`
	// Entitlements 职责：当前账号已生效的权益编码列表；使用：权限核对与展示；边界：未生效时保证归一化为空数组。
	Entitlements []string `json:"entitlements"`
	// UnlockedAt 职责：本次永久权益首次生效的 RFC 3339 时间字符串；使用：展示解锁时间参考；边界：未生效时为 nil。
	UnlockedAt *string `json:"unlockedAt"`
}

// VerificationResult 描述 verify 与 claim 接口返回的完整赞助快照。
// 职责：聚合当前用户 ID、平台绑定状态、权益快照以及当前启用的完整赞助档位目录。
// 使用：SponsorService.Verify 与 SponsorService.Claim 返回给前端直接刷新赞助卡片。
// 边界：Levels 允许为空数组，历史会员在目录为空时仍可保持 IsActive=true。
type VerificationResult struct {
	// UserID 职责：当前登录盒子账号 ID；使用：会话主体核对参考；边界：正整数。
	UserID uint64 `json:"userId"`
	// Binding 职责：当前账号与爱发电账号的一对一绑定信息；使用：展示绑定状态；边界：始终为对象。
	Binding Binding `json:"binding"`
	// Membership 职责：当前账号赞助权益快照；使用：展示权益等级、累计金额与升级差额；边界：始终为对象。
	Membership Membership `json:"membership"`
	// Levels 职责：当前启用的公开赞助档位列表；使用：渲染可选赞助方案；边界：始终初始化为非 nil 切片。
	Levels []PublicLevel `json:"levels"`
}

// CheckoutResult 描述创建爱发电支付跳链的响应结果。
// 职责：承载系统浏览器打开目标链接、本次一次性关联标识与关联意图到期时间。
// 使用：前端调用 BrowserOpenURL 原样打开 CheckoutURL，并在有效期内支持同方案重开付款页。
// 边界：CustomOrderID 仅用于自动关联匹配，不得引导用户填入订单认领输入框。
type CheckoutResult struct {
	// CheckoutURL 职责：服务端生成的完整爱发电收银台链接；使用：原样交给 Wails BrowserOpenURL 打开；边界：helper 层校验为安全 HTTPS URL。
	CheckoutURL string `json:"checkoutUrl"`
	// CustomOrderID 职责：本次跳转的一次性关联标识；使用：本地记录本次建链凭证；边界：不可作为 claim 的 outTradeNo。
	CustomOrderID string `json:"customOrderId"`
	// ExpireAt 职责：本次自动关联意图的 RFC 3339 到期时间；使用：判断本地重开付款页链接是否仍在关联有效期内；边界：不代表订单取消或退款。
	ExpireAt string `json:"expireAt"`
}

// AcknowledgmentsRequest 描述分页查询公开赞助致谢名单的客户端入参。
// 职责：传递可选页码与每页人数上限。
// 使用：SponsorService.Acknowledgments 接收前端分页参数并交由 helper/sponsor 组装查询串。
// 边界：零值表示使用服务端默认值（第 1 页、每页 20 人），每页最大 100 人。
type AcknowledgmentsRequest struct {
	// Page 职责：页码（从 1 开始）；使用：分页加载更多赞助者；边界：0 表示使用服务端默认第 1 页，负数视为非法。
	Page int64 `json:"page,omitempty"`
	// PageSize 职责：每页人数上限；使用：控制单次拉取规模；边界：0 使用默认 20，最大 100。
	PageSize int64 `json:"pageSize,omitempty"`
}

// AcknowledgmentSponsor 描述致谢名单中单条已同意公开展示的赞助者记录。
// 职责：承载纯文本公开署名、公开头像地址、匿名标志与高档位专属寄语。
// 使用：致谢墙按档位展示赞助者卡片及左侧用户头像。
// 边界：不包含账号 ID、支付平台资料或联系方式；匿名条目必须清空 Avatar 与 Message；署名与寄语须按纯文本渲染。
type AcknowledgmentSponsor struct {
	// DisplayName 职责：公开展示署名；使用：名单与寄语卡片标题；边界：匿名条目固定为“匿名赞助者”。
	DisplayName string `json:"displayName"`
	// Avatar 职责：具名赞助者的公开头像地址（可为相对路径或完整 URL）；使用：致谢墙赞助卡片左侧头像展示；边界：匿名或未设置头像时为空字符串，前端回退默认头像。
	Avatar string `json:"avatar,omitempty"`
	// Anonymous 职责：标识该条目是否为匿名致谢；使用：区分具名与匿名视觉样式；边界：匿名时 Avatar 与 Message 均为空字符串。
	Anonymous bool `json:"anonymous"`
	// Message 职责：高档位赞助者设置的单行纯文本自定义寄语；使用：致谢墙卡片寄语展示；边界：未设置或无资格时为空字符串。
	Message string `json:"message"`
}

// AcknowledgmentTierGroup 描述公开致谢名单中的单个赞助档位分区。
// 职责：承载该档位元数据、跨页总公开人数以及当前页落在该分区的赞助者列表。
// 使用：致谢页按服务端返回顺序（门槛降序、同价 level 升序）展示分区并支持跨页按 level 合并。
// 边界：Sponsors 保证归一化为非 nil 切片，可能含尚有公开会员的历史档位。
type AcknowledgmentTierGroup struct {
	// Level 职责：档位稳定编号；使用：列表键与跨页分区合并主键；边界：正整数。
	Level int64 `json:"level"`
	// Code 职责：档位稳定业务编码；使用：只读标识参考；边界：字符串。
	Code string `json:"code"`
	// Name 职责：档位显示名称；使用：致谢分区标题；边界：随同步目录或历史快照提供。
	Name string `json:"name"`
	// MinAmountCents 职责：档位门槛金额（人民币分）；使用：分区门槛标签展示；边界：非负整数分。
	MinAmountCents int64 `json:"minAmountCents"`
	// TotalSponsors 职责：该分区跨页公开赞助总人数；使用：分区计数展示；边界：非负整数。
	TotalSponsors int64 `json:"totalSponsors"`
	// Sponsors 职责：当前页落在该分区的赞助者切片；使用：渲染名单与寄语；边界：始终初始化为非 nil 切片。
	Sponsors []AcknowledgmentSponsor `json:"sponsors"`
}

// AcknowledgmentsResult 描述 GET /open/sponsor/acknowledgments 的分页响应结果。
// 职责：聚合分页元信息、公开赞助总人数、按档位排序的分区列表以及服务端读取时间。
// 使用：SponsorService.Acknowledgments 返回给独立致谢页渲染与翻页合并。
// 边界：List 保证归一化为非 nil 切片；隐藏、未绑定或吊销账号均不计入 Total。
type AcknowledgmentsResult struct {
	// Page 职责：当前返回页码；使用：翻页状态追踪；边界：正整数。
	Page int64 `json:"page"`
	// PageSize 职责：当前每页人数上限；使用：判断是否还有下一页；边界：正整数。
	PageSize int64 `json:"pageSize"`
	// Total 职责：全站同意公开且权益生效的赞助总人数；使用：顶部统计与加载更多计算；边界：非负整数。
	Total int64 `json:"total"`
	// List 职责：按门槛降序、同价 level 升序排列的档位分区列表；使用：致谢页主展示区；边界：始终初始化为非 nil 切片。
	List []AcknowledgmentTierGroup `json:"list"`
	// AsOf 职责：本次读取的服务端 UTC RFC 3339 时间；使用：展示数据更新时间；边界：字符串。
	AsOf string `json:"asOf"`
}

// MyAcknowledgmentRequest 描述查询当前账号个人致谢展示设置的客户端入参。
// 职责：携带已验证会话键以隔离切号与切服后的迟到响应。
// 使用：SponsorService.GetMyAcknowledgment 调用。
// 边界：SessionKey 仅在本机会话守卫核对，不发送到远端。
type MyAcknowledgmentRequest struct {
	// SessionKey 职责：前端当前已验证账号作用域键；使用：会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
}

// UpdateMyAcknowledgmentRequest 描述完整替换当前账号致谢展示设置的客户端入参。
// 职责：承载会话键、展示模式（hidden/named/anonymous）以及署名模式下的公开署名与星际寄语。
// 使用：SponsorService.UpdateMyAcknowledgment 接收表单并交由 helper/sponsor 校验后提交。
// 边界：PUT 为完整替换语义；hidden 与 anonymous 模式发送时省略旧文本，署名最多 24 字、寄语最多 80 字且为单行纯文本。
type UpdateMyAcknowledgmentRequest struct {
	// SessionKey 职责：前端当前已验证账号作用域键；使用：会话隔离；边界：不透传远端。
	SessionKey string `json:"sessionKey"`
	// Visibility 职责：目标展示意愿（hidden/named/anonymous）；使用：控制隐藏、署名上榜或匿名上榜；边界：仅接受约定三个枚举值。
	Visibility string `json:"visibility"`
	// DisplayName 职责：署名模式下的公开展示昵称；使用：named 模式可选提交，留空由服务端按当前盒子昵称快照兜底；边界：最多 24 个 Unicode 码点、单行纯文本。
	DisplayName string `json:"displayName,omitempty"`
	// Message 职责：署名且具备寄语权益时的专属星际寄语；使用：named 模式可选提交；边界：最多 80 个 Unicode 码点、单行纯文本。
	Message string `json:"message,omitempty"`
}

// MyAcknowledgmentResult 描述个人致谢展示资格与当前保存设置。
// 职责：向致谢页提供是否具备赞助上榜资格、是否具备星际寄语资格、当前是否对外展示以及保存的署名和寄语。
// 使用：SponsorService.GetMyAcknowledgment 与 UpdateMyAcknowledgment 返回给前端渲染个人设置条。
// 边界：普通非赞助账号也可查询，返回 Eligible=false、Visibility=hidden；寄语资格以服务端 CanSetMessage 为准。
type MyAcknowledgmentResult struct {
	// Eligible 职责：当前账号是否已绑定且永久赞助权益生效、具备加入致谢名单资格；使用：控制开启署名/匿名按钮可用性；边界：布尔值。
	Eligible bool `json:"eligible"`
	// CanSetMessage 职责：当前有效权益是否包含星际寄语权限（sponsor_l3 或 sponsor.tribute）；使用：控制寄语输入框显隐与可编辑性；边界：不按前端档位编号自行推断。
	CanSetMessage bool `json:"canSetMessage"`
	// Listed 职责：当前账号是否正出现在公开致谢名单中；使用：渲染实时上榜状态徽标；边界：布尔值。
	Listed bool `json:"listed"`
	// Visibility 职责：当前保存的展示意愿（hidden/named/anonymous）；使用：同步三态切换器；边界：默认 hidden。
	Visibility string `json:"visibility"`
	// DisplayName 职责：当前保存的公开署名；使用：回填署名输入框；边界：未设置时为空字符串。
	DisplayName string `json:"displayName"`
	// Message 职责：当前保存且有资格展示的星际寄语；使用：回填寄语输入框；边界：无资格或未设置时为空字符串。
	Message string `json:"message"`
}
