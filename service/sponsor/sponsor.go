package sponsor

// 文件职责：提供赞助领域的 Wails 业务服务入口，编排权益核验、爱发电跳链生成与订单号认领。
// 使用：Vue 赞助模块通过生成的 SponsorService 绑定调用，携带前端已验证账号会话键。
// 边界：本文件仅包含 SponsorService 结构体及其方法；HTTP 执行、协议校验与错误映射由 helper/sponsor 承接。

import (
	"context"

	api "DysonSphereBox/apiDefinition/sponsor"
	"DysonSphereBox/core"
	sponsorHelper "DysonSphereBox/helper/sponsor"
)

// SponsorService 暴露赞助相关的 Wails 业务方法。
// 职责：向前端提供赞助档位与权益查询、爱发电付款跳链创建以及手动订单认领能力。
// 使用：由 service/sponsor/enter.go 注册给 Wails，供 frontend/src/services/sponsor.ts 调用。
// 边界：不持有账号凭据或用户缓存，不在服务端之外自行推算权益结果。
type SponsorService struct{}

// callerContext 返回应用生命周期取消上下文。
// 职责：使在途赞助网络请求在桌面应用关闭时及时取消。
// 使用：SponsorService 内部网络调用方法复用。
// 边界：无桌面运行时上下文时回退为 context.Background()。
func (service *SponsorService) callerContext() context.Context {
	if ctx := core.GLOBAL.RuntimeContext; ctx != nil {
		return ctx
	}
	return context.Background()
}

// Catalog 匿名查询服务端当前启用的赞助档位目录。
// 职责：委托 helper/sponsor 请求 GET /open/sponsor/catalog 并返回归一化后的公开档位列表。
// 使用：未登录或账号尚未完成验证时，前端打开赞助卡片展示实时档位与价格时调用。
// 边界：不要求登录会话，不含个人权益状态；旧版服务器未提供该接口时返回 unsupported 错误。
func (service *SponsorService) Catalog() (api.CatalogResult, error) {
	return sponsorHelper.FetchCatalog(service.callerContext())
}

// Acknowledgments 匿名分页查询服务端公开赞助致谢名单。
// 职责：委托 helper/sponsor 请求 GET /open/sponsor/acknowledgments 并返回按档位分区的致谢列表。
// 使用：独立致谢页首屏加载、刷新及分页加载更多赞助者时调用。
// 边界：不要求登录会话；仅返回已同意公开且权益生效的脱敏赞助记录。
func (service *SponsorService) Acknowledgments(input api.AcknowledgmentsRequest) (api.AcknowledgmentsResult, error) {
	return sponsorHelper.FetchAcknowledgments(service.callerContext(), input)
}

// GetMyAcknowledgment 查询当前已验证账号的致谢上榜资格与个人展示意愿。
// 职责：委托 helper/sponsor 请求 GET /client/sponsor/acknowledgment。
// 使用：独立致谢页在已登录状态下展示个人设置条与星际寄语编辑资格时调用。
// 边界：普通非赞助账号亦可调用并返回 Eligible=false、Visibility=hidden。
func (service *SponsorService) GetMyAcknowledgment(input api.MyAcknowledgmentRequest) (api.MyAcknowledgmentResult, error) {
	return sponsorHelper.FetchMyAcknowledgment(service.callerContext(), input)
}

// UpdateMyAcknowledgment 完整替换当前已验证账号的致谢展示方式、公开署名与星际寄语。
// 职责：委托 helper/sponsor 校验文本与模式后请求 PUT /client/sponsor/acknowledgment。
// 使用：用户在独立致谢页保存署名展示、匿名展示或隐藏撤回设置时调用。
// 边界：保存失败时透传 invalidText/sponsorRequired/tributeNotAllowed 等原因码，不覆盖原有设置。
func (service *SponsorService) UpdateMyAcknowledgment(input api.UpdateMyAcknowledgmentRequest) (api.MyAcknowledgmentResult, error) {
	return sponsorHelper.UpdateMyAcknowledgment(service.callerContext(), input)
}

// Verify 查询当前已验证账号的赞助绑定状态、权益快照与当前启用的档位目录。
// 职责：委托 helper/sponsor 请求 GET /client/sponsor/verify 并返回归一化后的结果。
// 使用：前端打开赞助卡片、从浏览器支付回流或手动点击刷新权益时调用。
// 边界：只读服务端本地账本；旧版服务器未提供该接口时返回 unsupported 错误。
func (service *SponsorService) Verify(input api.VerifyRequest) (api.VerificationResult, error) {
	return sponsorHelper.Verify(service.callerContext(), input)
}

// Checkout 为当前账号生成爱发电固定档或自选金额付款跳链。
// 职责：委托 helper/sponsor 校验参数、请求 POST /client/sponsor/checkout 并核验返回链接安全性。
// 使用：用户在赞助卡片选择档位或自选金额点击前往赞助时调用；前端拿到 CheckoutURL 后交给 BrowserOpenURL 打开。
// 边界：固定档位优先传正整数 Level，严禁将档位 code 当作方案参数；每次成功调用都会在服务端创建新的关联意图。
func (service *SponsorService) Checkout(input api.CheckoutRequest) (api.CheckoutResult, error) {
	return sponsorHelper.CreateCheckout(service.callerContext(), input)
}

// Claim 提交爱发电成功订单号，将该订单与付款账号认领绑定到当前登录账号。
// 职责：委托 helper/sponsor 校验订单号格式并调用 POST /client/sponsor/claim，返回最新权益快照。
// 使用：用户自动关联未到账或网页直接付款后，在赞助卡片主动提交爱发电订单号时调用。
// 边界：触发服务端限频时透传 rateLimited 与 RetryAfterSeconds；仅接受平台订单号 outTradeNo。
func (service *SponsorService) Claim(input api.ClaimRequest) (api.VerificationResult, error) {
	return sponsorHelper.ClaimOrder(service.callerContext(), input)
}
