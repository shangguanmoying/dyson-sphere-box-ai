package sponsor

// 文件职责：维护赞助模块桌面客户端使用的服务端相对接口路径常量。
// 使用：由 apiDefinition/sponsor/endpoints.go 装配 ApiDesc 时引用。
// 边界：仅声明玩家侧相对路径，不包含后台管理路由、爱发电回调地址或服务器基址。

// 赞助玩家接口路径常量组。
// 职责：集中定义赞助核验、创建支付跳链与订单号认领的相对路径，避免在 helper/service 中散布魔法字符串。
// 使用：apiDefinition/sponsor/endpoints.go 装配接口描述时读取。
// 边界：仅面向已验证玩家会话，不负责查询参数拼接、请求体构造或错误处理。
const (
	// PathCatalog 匿名查询服务端本地已同步的启用赞助档位目录。
	// 职责：声明 GET /open/sponsor/catalog 公开只读相对路径。
	// 使用：CatalogAPI 装配游客态赞助目录请求时使用。
	// 边界：不要求账号登录，仅返回选档展示所需公开字段，不含个人权益或认领能力。
	PathCatalog = "/open/sponsor/catalog"

	// PathAcknowledgments 匿名分页查询已同意公开展示的赞助致谢名单。
	// 职责：声明 GET /open/sponsor/acknowledgments 公开只读相对路径。
	// 使用：AcknowledgmentsAPI 装配独立致谢页公开赞助名单查询时使用。
	// 边界：不要求账号登录，按档位门槛降序分区返回脱敏公开信息，不包含个人 ID、邮箱或支付账号。
	PathAcknowledgments = "/open/sponsor/acknowledgments"

	// PathMyAcknowledgment 查询或完整替换当前登录账号的个人致谢展示意愿与寄语设置。
	// 职责：声明 GET / PUT /client/sponsor/acknowledgment 相对路径。
	// 使用：MyAcknowledgmentAPI 与 UpdateMyAcknowledgmentAPI 装配个人致谢设置请求时使用。
	// 边界：仅作用于当前已验证会话账号，写操作为完整替换语义。
	PathMyAcknowledgment = "/client/sponsor/acknowledgment"

	// PathVerify 查询当前登录账号的赞助账本状态与启用档位目录。
	// 职责：声明 GET /client/sponsor/verify 相对路径。
	// 使用：VerifyAPI 装配赞助权益核验请求时使用。
	// 边界：只读服务端本地账本，不触发爱发电远端对账。
	PathVerify = "/client/sponsor/verify"

	// PathCheckout 为当前登录账号生成爱发电固定档或自选金额付款跳链。
	// 职责：声明 POST /client/sponsor/checkout 相对路径。
	// 使用：CheckoutAPI 装配创建跳链请求时使用。
	// 边界：仅创建自动关联意图并返回跳链，不直接扣款或返回订单列表。
	PathCheckout = "/client/sponsor/checkout"

	// PathClaim 提交爱发电成功订单号并认领关联到当前登录账号。
	// 职责：声明 POST /client/sponsor/claim 相对路径。
	// 使用：ClaimAPI 装配手动订单认领请求时使用。
	// 边界：服务端对认领接口实施账号与 IP 限频，仅在用户主动提交时调用。
	PathClaim = "/client/sponsor/claim"
)
