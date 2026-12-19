package cocreator

// 文件职责：声明核心共创计划的 HTTP 请求策略。
// 使用：应用请求目录与共创助手；边界：实时读取，不保存个人资料快照。

import (
	"net/http"
	"time"

	api "DysonSphereBox/apiDefinition"
	"DysonSphereBox/apiDefinition/community"
)

// UpdateProfileID 职责：标识主页保存成功；使用：作者档案失效；边界：仅作为缓存来源。
const UpdateProfileID = "cocreator.updateProfile"

// 共创请求使用统一会话、大小限制和业务外壳。
var (
	// StateAPI 职责：读取本人共创状态；使用：主页编辑器；边界：实时校验权限。
	StateAPI = endpoint("cocreator.state", "读取共创状态", http.MethodGet, PathState)
	// ProfileAPI 职责：读取本人主页资料；使用：主页编辑器；边界：服务器校验权益。
	ProfileAPI = endpoint("cocreator.profile", "读取共创主页", http.MethodGet, PathProfile)
	// UpdateProfileAPI 职责：保存本人主页资料；使用：主页编辑器；边界：成功后使作者档案失效。
	UpdateProfileAPI = endpoint(UpdateProfileID, "保存共创主页", http.MethodPut, PathProfile, community.InvalidateRelatedViews)
)

// endpoint 职责：构造共创请求策略；使用：共创主动读写；边界：有界读取，敏感输入不写入传输诊断。
func endpoint(id, description, method, path string, after ...api.MiddlewareID) *api.ApiDesc {
	return &api.ApiDesc{
		ID: id, Description: description, Method: method, URL: path, Auth: api.AuthVerified,
		Timeout: 15 * time.Second, RequestLimit: 32 << 10, Sensitive: true,
		ShareRequest: method == http.MethodGet, AfterMiddleware: after,
		Envelope: api.EnvelopePolicy{RequireMessage: true, ObjectData: true, RenewOnHTTPError: true},
	}
}

// Endpoints 职责：列出所有共创请求；使用：应用启动加载；边界：返回独立切片。
func Endpoints() []*api.ApiDesc {
	return []*api.ApiDesc{StateAPI, ProfileAPI, UpdateProfileAPI}
}
