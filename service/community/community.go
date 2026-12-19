package community

// 文件职责：提供社区轮播列表与活动详情的 Wails 业务服务入口。
// 使用：Vue 社区页面通过生成的 CommunityService 绑定调用。
// 边界：本文件仅包含 CommunityService 结构体及其方法；HTTP 执行、校验和错误映射由 helper/community 承接。

import (
	"context"

	api "DysonSphereBox/apiDefinition/community"
	"DysonSphereBox/core"
	communityHelper "DysonSphereBox/helper/community"
)

// CommunityService 暴露社区首页相关的 Wails 业务方法。
// 职责：向前端提供社区首页轮播与活动详情读取能力，并隔离底层请求细节。
// 使用：由 service/community/enter.go 注册给 Wails，供 frontend/src/services/community.ts 调用。
// 边界：不缓存账号凭据或用户状态；可见性与排期裁剪以应用服务器裁定为准。
type CommunityService struct{}

// callerContext 返回应用生命周期取消上下文。
// 职责：使在途网络请求在桌面应用关闭时及时取消。
// 使用：CommunityService 内部网络调用方法复用。
// 边界：无桌面运行时上下文时回退为 context.Background()。
func (service *CommunityService) callerContext() context.Context {
	if ctx := core.GLOBAL.RuntimeContext; ctx != nil {
		return ctx
	}
	return context.Background()
}

// Banners 查询社区首页当前生效的轮播列表及下一次排期变更边界。
// 职责：调用 GET /client/community/banners 并返回已通过基础校验的轮播结果。
// 使用：社区首页挂载、激活、到达排期边界或点击失效条目后调用。
// 边界：失效会话拒绝请求；Items 始终返回非 nil 切片，旧版服务器无此接口时返回 unsupported 错误。
func (service *CommunityService) Banners(input api.BannerRequest) (api.BannerListResult, error) {
	result, err := communityHelper.QueryBanners(service.callerContext(), input)
	if err != nil {
		return api.BannerListResult{}, err
	}
	if result.Items == nil {
		result.Items = []api.BannerItem{}
	}
	return result, nil
}

// GetActivity 职责：查询可访问的活动详情；使用：活动承载页与社区轮播；边界：校验 Slug 并保留不可见与旧版服务器错误的区别。
func (service *CommunityService) GetActivity(slug string) (*api.ActivityPageDTO, error) {
	return communityHelper.QueryActivity(service.callerContext(), slug)
}

// InvokeActivityAction 提交当前页面显式触发的操作。
// 使用：前端携带发起时的会话标识和操作载荷；边界：最终权限、字段与幂等性由服务端复核。
func (service *CommunityService) InvokeActivityAction(slug, sessionKey string, input api.ActivityActionRequest) (*api.ActivityActionResult, error) {
	return communityHelper.InvokeActivityAction(service.callerContext(), slug, sessionKey, input)
}
