package community

// 文件职责：声明社区首页相关玩家接口的 HTTP 策略与请求目录。
// 使用：由 apiDefinition/boxServer/catalog.go 统一装配，供 helper/community 发起请求。
// 边界：只声明策略元数据，不执行网络请求或业务校验。

import (
	"net/http"
	"time"

	api "DysonSphereBox/apiDefinition"
)

// 社区首页轮播接口策略常量与描述组。
// 职责：配置轮播读取的认证门槛、3 分钟视图快照上限及并发请求合并。
// 使用：helper/community/banners.go 调用 BannersAPI；排期到点时由调用方传 Force 跳过快照。
// 边界：服务端响应带 no-store，快照仅限同已验证会话内存内复用，切号自动失效。
var (
	// BannersAPI 描述社区首页轮播列表查询策略。
	// 职责：声明 GET /client/community/banners 的鉴权、超时、外壳校验与短时视图快照。
	// 使用：helper/community.QueryBanners 发起请求时引用。
	// 边界：默认快照上限 3 分钟；若服务端返回更早的 nextChangeAt，调用方应在边界处传 Force 刷新。
	BannersAPI = &api.ApiDesc{
		ID:           "community.banners",
		Description:  "查询社区首页轮播",
		URL:          PathBanners,
		Method:       http.MethodGet,
		Auth:         api.AuthVerified,
		ShareRequest: true,
		Timeout:      10 * time.Second,
		Cache: api.CachePolicy{
			Mode:            api.ViewSnapshot,
			TTL:             3 * time.Minute,
			RevalidateAfter: 45 * time.Second,
		},
		Envelope: api.EnvelopePolicy{
			RequireMessage: true,
			ObjectData:     true,
		},
	}
)

// Endpoints 返回社区首页领域的全部盒子服务器接口描述。
// 职责：向根请求目录暴露社区首页接口列表供启动装配校验。
// 使用：apiDefinition/boxServer/catalog.go 的 Endpoints 调用。
// 边界：返回独立切片，调用方修改切片不影响内部变量。
func Endpoints() []*api.ApiDesc {
	return []*api.ApiDesc{BannersAPI, ActivityDetailAPI, ActivityActionAPI, UserGovernanceStatusAPI, MuteUserAPI, UnmuteUserAPI, BanUserAPI, UnbanUserAPI}
}
