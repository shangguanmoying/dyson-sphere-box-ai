package sponsor

// 文件职责：声明赞助核验、创建支付跳链与订单号认领接口的 HTTP 策略与请求目录。
// 使用：由 apiDefinition/boxServer/catalog.go 在启动时装配，供 helper/sponsor 发起请求。
// 边界：只声明策略元数据，不执行网络请求、业务校验或账号状态变更。

import (
	"net/http"
	"time"

	api "DysonSphereBox/apiDefinition"
)

// 赞助接口传输限制与时限常量组。
// 职责：集中约束赞助 POST 请求体体积与普通/平台查询接口超时，与服务端契约保持一致。
// 使用：本文件 VerifyAPI、CheckoutAPI、ClaimAPI 装配策略时引用。
// 边界：不用于大文件上传或流式下载接口。
const (
	// sponsorRequestLimit 约束赞助 POST JSON 请求体上限为 4096 字节，与服务端赞助接口限制一致。
	sponsorRequestLimit = 4096
	// sponsorResponseLimit 约束赞助接口响应外壳上限为 1 MiB。
	sponsorResponseLimit = 1 << 20
	// sponsorQueryTimeout 约束本地账本查询与创建跳链的请求时限。
	sponsorQueryTimeout = 15 * time.Second
	// sponsorClaimTimeout 约束订单认领的请求时限，为服务端反查爱发电预留充裕时间。
	sponsorClaimTimeout = 20 * time.Second
)

// 赞助玩家侧接口策略描述组。
// 职责：统一声明 AuthVerified、SessionUnchanged、CacheOff 与完整外壳及续期策略。
// 使用：helper/sponsor/sponsor.go 通过 request.Do 执行对应接口描述。
// 边界：不缓存赞助状态快照以确保支付回流与认领后实时读取最新账本；RenewOnHTTPError 允许 429 认领限频等协议错误仍接纳令牌续期。
var (
	// CatalogAPI 描述匿名读取赞助公开档位目录的请求策略。
	// 职责：声明 GET /open/sponsor/catalog 的无鉴权、并发在途合并与严格 JSON 对象外壳校验策略。
	// 使用：helper/sponsor.FetchCatalog 调用。
	// 边界：AuthNone 不携带 x-token，也不参与令牌续期；CacheOff 确保改价或下架入库后下次打开立即可见。
	CatalogAPI = publicSponsorEndpoint("sponsor.catalog", "匿名查询赞助档位目录", PathCatalog)

	// AcknowledgmentsAPI 描述匿名分页读取公开赞助致谢名单的请求策略。
	// 职责：声明 GET /open/sponsor/acknowledgments 的无鉴权、并发在途合并与严格 JSON 对象外壳校验策略。
	// 使用：helper/sponsor.FetchAcknowledgments 调用。
	// 边界：AuthNone 不携带 x-token；CacheOff 确保用户修改展示意愿或撤回上榜后立即看到最新公开状态。
	AcknowledgmentsAPI = publicSponsorEndpoint("sponsor.acknowledgments", "匿名查询赞助致谢名单", PathAcknowledgments)

	// MyAcknowledgmentAPI 描述读取当前账号致谢展示资格与设置的请求策略。
	// 职责：声明 GET /client/sponsor/acknowledgment 的已验证会话读取策略。
	// 使用：helper/sponsor.FetchMyAcknowledgment 调用。
	// 边界：普通已登录非赞助账号亦可读取；不缓存结果以保证权益变化即时生效。
	MyAcknowledgmentAPI = sponsorEndpoint("sponsor.myAcknowledgment", "查询本人赞助致谢设置", http.MethodGet, PathMyAcknowledgment, sponsorQueryTimeout, true)

	// UpdateMyAcknowledgmentAPI 描述完整替换当前账号致谢展示设置的请求策略。
	// 职责：声明 PUT /client/sponsor/acknowledgment 的已验证会话写入与 4096 字节上限策略。
	// 使用：helper/sponsor.UpdateMyAcknowledgment 调用。
	// 边界：关闭并发请求合并，严格按用户主动提交执行完整替换。
	UpdateMyAcknowledgmentAPI = sponsorEndpoint("sponsor.updateMyAcknowledgment", "更新本人赞助致谢设置", http.MethodPut, PathMyAcknowledgment, sponsorQueryTimeout, false)

	// VerifyAPI 描述查询当前账号赞助权益与启用档位目录的请求策略。
	// 职责：声明 GET /client/sponsor/verify 的鉴权、并发在途合并与外壳校验策略。
	// 使用：helper/sponsor.Verify 调用。
	// 边界：CacheOff 确保每次焦点回流或手动刷新都直达服务端本地账本，SessionAction 保持 SessionUnchanged。
	VerifyAPI = sponsorEndpoint("sponsor.verify", "查询赞助权益与档位目录", http.MethodGet, PathVerify, sponsorQueryTimeout, true)

	// CheckoutAPI 描述生成爱发电固定档或自选金额付款跳链的请求策略。
	// 职责：声明 POST /client/sponsor/checkout 的鉴权、请求体上限与外壳校验策略。
	// 使用：helper/sponsor.CreateCheckout 调用。
	// 边界：关闭 ShareRequest，每次明确调用都生成独立关联意图，避免隐藏重复创建。
	CheckoutAPI = sponsorEndpoint("sponsor.checkout", "创建爱发电赞助跳链", http.MethodPost, PathCheckout, sponsorQueryTimeout, false)

	// ClaimAPI 描述按爱发电成功订单号手动认领绑定关系的请求策略。
	// 职责：声明 POST /client/sponsor/claim 的鉴权、超时与含 429 续期支持的外壳策略。
	// 使用：helper/sponsor.ClaimOrder 调用。
	// 边界：仅由用户主动提交触发，服务端返回 429 时仍通过 RenewOnHTTPError 接纳续期令牌并透出限频冷却秒数。
	ClaimAPI = sponsorEndpoint("sponsor.claim", "提交爱发电订单号认领", http.MethodPost, PathClaim, sponsorClaimTimeout, false)
)

// sponsorEndpoint 构造赞助领域统一的标准玩家 JSON 接口描述。
// 职责：复用 AuthVerified、SessionUnchanged、CacheOff 及完整外壳校验配置。
// 使用：本文件声明 VerifyAPI、CheckoutAPI、ClaimAPI 时调用。
// 边界：仅适用于返回统一 JSON 对象 data 外壳的赞助玩家接口。
func sponsorEndpoint(id, description, method, path string, timeout time.Duration, shareRequest bool) *api.ApiDesc {
	return &api.ApiDesc{
		ID:            id,
		Description:   description,
		URL:           path,
		Method:        method,
		Auth:          api.AuthVerified,
		SessionAction: api.SessionUnchanged,
		ShareRequest:  shareRequest,
		Timeout:       timeout,
		RequestLimit:  sponsorRequestLimit,
		ResponseLimit: sponsorResponseLimit,
		Response:      api.JSONResponse,
		Cache:         api.CachePolicy{Mode: api.CacheOff},
		Envelope: api.EnvelopePolicy{
			RequireMessage:   true,
			RequireData:      true,
			ObjectData:       true,
			PasswordFlag:     true,
			RenewOnHTTPError: true,
		},
	}
}

// publicSponsorEndpoint 构造赞助领域匿名公开只读 GET 接口描述。
// 职责：复用 AuthNone、SessionUnchanged、ShareRequest 与 CacheOff 的统一策略。
// 使用：本文件声明 CatalogAPI 与 AcknowledgmentsAPI 时调用。
// 边界：不携带账号凭据，也不参与令牌续期。
func publicSponsorEndpoint(id, description, path string) *api.ApiDesc {
	return &api.ApiDesc{
		ID:            id,
		Description:   description,
		URL:           path,
		Method:        http.MethodGet,
		Auth:          api.AuthNone,
		SessionAction: api.SessionUnchanged,
		ShareRequest:  true,
		Timeout:       sponsorQueryTimeout,
		ResponseLimit: sponsorResponseLimit,
		Response:      api.JSONResponse,
		Cache:         api.CachePolicy{Mode: api.CacheOff},
		Envelope: api.EnvelopePolicy{
			RequireMessage: true,
			RequireData:    true,
			ObjectData:     true,
		},
	}
}

// Endpoints 返回赞助领域的全部盒子服务器接口描述。
// 职责：向根请求目录暴露赞助接口列表供应用启动装配校验。
// 使用：apiDefinition/boxServer/catalog.go 的 Endpoints 调用。
// 边界：返回独立切片，调用方修改切片不影响内部变量。
func Endpoints() []*api.ApiDesc {
	return []*api.ApiDesc{
		CatalogAPI,
		AcknowledgmentsAPI,
		MyAcknowledgmentAPI,
		UpdateMyAcknowledgmentAPI,
		VerifyAPI,
		CheckoutAPI,
		ClaimAPI,
	}
}
