package sponsor

// 文件职责：封装赞助权益核验、创建爱发电付款跳链与手动订单号认领的具体实现与安全校验。
// 使用：由 service/sponsor/SponsorService 编排调用。
// 边界：不持有会话令牌，不直接打开系统浏览器，不写入本地数据库；严格校验入参格式与返回的 HTTPS 跳转地址。
// 逻辑流：1. 校验客户端入参并构造协议载荷 => 2. 通过 DoJSON 访问 /client/sponsor/* => 3. 校验外部付款链接安全性并归一化空切片 => 4. 返回前端可用 DTO。

import (
	"context"
	"net/url"
	"strings"

	api "DysonSphereBox/apiDefinition/sponsor"
	"DysonSphereBox/core/request"
)

// 赞助入参格式限制常量组。
// 职责：与服务端契约同步约束 planId 与 outTradeNo 最大长度，避免无效输入触发限频。
// 使用：CreateCheckout 与 ClaimOrder 本地校验入参时引用。
// 边界：仅用于基础格式检查，不替代服务端业务核验。
const (
	// maxSponsorPlanIDLength 限制方案 ID 最大长度为 64 字符。
	maxSponsorPlanIDLength = 64
	// maxOutTradeNoLength 限制爱发电订单号最大长度为 64 字符。
	maxOutTradeNoLength = 64
)

// checkoutWirePayload 描述发往服务端 POST /client/sponsor/checkout 的最小请求体。
// 职责：确保固定档只发送 level 或 planId，自选金额发送空 JSON 对象，绝不误传档位 code。
// 使用：CreateCheckout 构造请求载荷时使用。
// 边界：Level 与 PlanID 互斥，优先发送正整数 Level。
type checkoutWirePayload struct {
	// Level 职责：固定赞助档位正整数编号；使用：固定档建链首选参数；边界：为 0 时省略。
	Level int64 `json:"level,omitempty"`
	// PlanID 职责：爱发电方案 ID；使用：未传 Level 时按方案 ID 建链；边界：为空时省略。
	PlanID string `json:"planId,omitempty"`
}

// claimWirePayload 描述发往服务端 POST /client/sponsor/claim 的请求体。
// 职责：封装已做格式校验的爱发电成功订单号。
// 使用：ClaimOrder 发起认领请求时使用。
// 边界：仅接受平台订单号 outTradeNo，不含会话键。
type claimWirePayload struct {
	// OutTradeNo 职责：爱发电平台成功订单号；使用：服务端反查并绑定当前账号；边界：1-64 位 ASCII 字母、数字、- 或 _。
	OutTradeNo string `json:"outTradeNo"`
}

// FetchCatalog 匿名查询服务端当前启用的公开赞助档位目录。
// 职责：请求 GET /open/sponsor/catalog 并将 nil 切片归一化为空切片。
// 使用：SponsorService.Catalog 在未登录或未验证账号态下加载实时赞助档位时调用。
// 边界：不携带账号令牌，不返回个人绑定或权益信息；旧版服务器返回 404 时由错误映射层收敛为 unsupported。
func FetchCatalog(ctx context.Context) (api.CatalogResult, error) {
	result, err := DoJSON[api.CatalogResult](ctx, api.CatalogAPI, request.Input{})
	if err != nil {
		return api.CatalogResult{}, err
	}
	if result.Levels == nil {
		result.Levels = []api.CatalogLevel{}
	}
	return result, nil
}

// Verify 查询当前已验证账号的赞助绑定、永久权益快照与启用档位目录。
// 职责：请求 GET /client/sponsor/verify 并归一化返回切片字段。
// 使用：SponsorService.Verify 调用。
// 边界：只读服务端本地账本；空目录仍属有效响应，历史会员可保持生效状态。
func Verify(ctx context.Context, input api.VerifyRequest) (api.VerificationResult, error) {
	result, err := DoJSON[api.VerificationResult](ctx, api.VerifyAPI, request.Input{
		SessionKey: input.SessionKey,
	})
	if err != nil {
		return api.VerificationResult{}, err
	}
	return normalizeVerification(result), nil
}

// CreateCheckout 为当前账号创建爱发电固定档或自选金额收银台跳链。
// 职责：校验入参、按服务端契约构造固定档或空请求体，并校验返回跳链为安全 HTTPS 地址。
// 使用：SponsorService.Checkout 调用；返回后的 CheckoutURL 由前端原样交给 BrowserOpenURL。
// 边界：Level > 0 时仅发送 level；Level == 0 且 PlanID 非空时发送 planId；两者皆空时发送 {} 进入自选金额；非 HTTPS 或含凭据链接将被拒绝。
func CreateCheckout(ctx context.Context, input api.CheckoutRequest) (api.CheckoutResult, error) {
	if input.Level < 0 {
		return api.CheckoutResult{}, failure("invalid", "赞助档位参数无效")
	}
	payload := checkoutWirePayload{}
	if input.Level > 0 {
		payload.Level = input.Level
	} else if planID := strings.TrimSpace(input.PlanID); planID != "" {
		if len(planID) > maxSponsorPlanIDLength {
			return api.CheckoutResult{}, failure("invalid", "赞助方案参数长度超出限制")
		}
		payload.PlanID = planID
	}

	result, err := DoJSON[api.CheckoutResult](ctx, api.CheckoutAPI, request.Input{
		SessionKey: input.SessionKey,
		Payload:    payload,
	})
	if err != nil {
		return api.CheckoutResult{}, err
	}

	result.CheckoutURL = strings.TrimSpace(result.CheckoutURL)
	result.CustomOrderID = strings.TrimSpace(result.CustomOrderID)
	result.ExpireAt = strings.TrimSpace(result.ExpireAt)
	if !isSafeCheckoutURL(result.CheckoutURL) {
		return api.CheckoutResult{}, failure("requestFailed", "服务端返回的支付链接格式无效")
	}
	return result, nil
}

// ClaimOrder 提交爱发电成功订单号，将订单与付款账号认领绑定到当前登录账号。
// 职责：先在本地校验订单号格式以避免无效请求消耗服务端限频配额，再调用 POST /client/sponsor/claim。
// 使用：SponsorService.Claim 调用；成功后返回的 VerificationResult 可直接刷新卡片状态。
// 边界：仅接受 1-64 位 ASCII 字母、数字、- 或 _；认领成功时账号已绑定，但累计金额可能仍未达首档门槛。
func ClaimOrder(ctx context.Context, input api.ClaimRequest) (api.VerificationResult, error) {
	outTradeNo := strings.TrimSpace(input.OutTradeNo)
	if !isValidOutTradeNo(outTradeNo) {
		return api.VerificationResult{}, failure("invalid", "请输入 1–64 位爱发电订单号（仅支持字母、数字、- 和 _）")
	}

	result, err := DoJSON[api.VerificationResult](ctx, api.ClaimAPI, request.Input{
		SessionKey: input.SessionKey,
		Payload:    claimWirePayload{OutTradeNo: outTradeNo},
	})
	if err != nil {
		return api.VerificationResult{}, err
	}
	return normalizeVerification(result), nil
}

// normalizeVerification 归一化赞助核验响应中的切片与基础文本字段。
// 职责：确保 Levels、Membership.Entitlements 及各档位 Entitlements 均为非 nil 切片。
// 使用：Verify 与 ClaimOrder 返回结果前调用。
// 边界：不改动服务端返回的档位排序、金额分值或可空指针字段语义。
func normalizeVerification(result api.VerificationResult) api.VerificationResult {
	if result.Membership.Entitlements == nil {
		result.Membership.Entitlements = []string{}
	}
	if result.Levels == nil {
		result.Levels = []api.PublicLevel{}
	}
	for index := range result.Levels {
		if result.Levels[index].Entitlements == nil {
			result.Levels[index].Entitlements = []string{}
		}
	}
	return result
}

// isSafeCheckoutURL 校验服务端返回的收银台跳转链接是否安全可用。
// 职责：确保目标链接为带主机名且无内嵌账号凭据、无换行注入的完整 HTTPS 地址。
// 使用：CreateCheckout 返回前核验 CheckoutURL 时调用。
// 边界：拒绝 javascript:、file:、http:、协议相对地址及带 userinfo 的 URL。
func isSafeCheckoutURL(raw string) bool {
	if raw == "" || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\r\n") {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "https") && parsed.Host != "" && parsed.User == nil
}

// isValidOutTradeNo 校验爱发电订单号是否符合服务端 1-64 位 ASCII 字符集约束。
// 职责：在本地拦截空白、中文或非法符号，保护用户的 10 分钟认领限频配额。
// 使用：ClaimOrder 发送网络请求前调用。
// 边界：仅校验字符集与长度，不校验平台订单真实性。
func isValidOutTradeNo(value string) bool {
	if value == "" || len(value) > maxOutTradeNoLength {
		return false
	}
	for i := 0; i < len(value); i++ {
		ch := value[i]
		isDigit := ch >= '0' && ch <= '9'
		isUpper := ch >= 'A' && ch <= 'Z'
		isLower := ch >= 'a' && ch <= 'z'
		if !isDigit && !isUpper && !isLower && ch != '-' && ch != '_' {
			return false
		}
	}
	return true
}
