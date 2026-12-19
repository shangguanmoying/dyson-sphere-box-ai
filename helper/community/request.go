package community

// 文件职责：将社区首页接口接入盒子服务器请求适配器并收敛统一前端错误契约。
// 使用：helper/community/banners.go 等读接口经 DoJSON 发起已验证会话请求。
// 边界：不持有账号令牌或缓存业务视图，底层网络细节全部映射为受控提示。

import (
	"context"
	"errors"
	"net/http"

	api "DysonSphereBox/apiDefinition"
	"DysonSphereBox/core/request"
	"DysonSphereBox/core/requestcache"
	"DysonSphereBox/helper/system/account"
)

// DoJSON 执行社区首页接口描述并解码业务响应数据。
// 职责：复用全局 ServerRequests 适配器执行鉴权、超时、外壳解包与进程内视图快照。
// 使用：helper/community 内部查询方法调用。
// 边界：所有底层错误均经 communityRequestFailure 映射为稳定前端错误。
func DoJSON[T any](ctx context.Context, desc *api.ApiDesc, input request.Input) (T, error) {
	result, err := request.Do[T](ctx, account.ServerRequests(), desc, input)
	if err != nil {
		return result, communityRequestFailure(err)
	}
	return result, nil
}

// communityRequestFailure 将请求管道错误映射为社区首页前端可处理的稳定错误。
// 职责：区分取消、超时、鉴权失效、旧服务器不支持与普通请求失败。
// 使用：DoJSON 错误返回路径调用。
// 边界：404 视为旧版服务器尚未提供社区首页能力（unsupported），不误报账号失效。
func communityRequestFailure(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return failure("timeout", "社区首页请求超时，请稍后重试")
	case errors.Is(err, context.Canceled):
		return failure("canceled", "社区首页请求已取消")
	case errors.Is(err, requestcache.ErrInvalidated):
		return failure("requestFailed", "社区首页数据已更新，请重新加载")
	}
	if detail := request.Details(err); detail != nil {
		switch detail.Kind {
		case request.AuthRequired:
			return failure("unauthorized", "请先登录并完成账号验证")
		case request.Unauthorized:
			return failure("unauthorized", "登录已失效，请重新登录")
		case request.PasswordRequired:
			return failure("passwordRequired", "请先修改账号密码")
		case request.Stale:
			return failure("stale", "账号会话或凭据已更新")
		case request.InvalidInput:
			return failure("invalid", "社区首页请求参数无效")
		case request.TransportFailed:
			return failure("requestFailed", "无法连接社区服务，请稍后重试")
		case request.ReadFailed:
			return failure("requestFailed", "社区首页响应读取失败")
		case request.InvalidEnvelope, request.InvalidData:
			return failure("requestFailed", "社区首页响应格式无效")
		case request.HTTPFailed:
			if detail.Status == http.StatusNotFound {
				return failure("unsupported", "当前服务器暂未提供社区首页轮播功能")
			}
		case request.BusinessFailed:
			return failure("requestFailed", "读取社区首页失败，请稍后重试")
		}
	}
	var domain *requestError
	if errors.As(err, &domain) {
		return domain
	}
	return failure("requestFailed", "社区首页请求失败，请稍后重试")
}
