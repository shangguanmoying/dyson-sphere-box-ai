package cocreator

// 文件职责：读取本人共创状态并管理个人主页资料。
// 使用：作者主页编辑器经 Wails 绑定调用；边界：个人资料不进入日志。

import (
	"context"

	api "DysonSphereBox/apiDefinition/cocreator"
	"DysonSphereBox/core"
	"DysonSphereBox/core/request"
	helper "DysonSphereBox/helper/cocreator"
)

// CoCreatorService 职责：桥接共创与账号治理；使用：服务组注册给 Wails；边界：不持久化远端个人数据。
type CoCreatorService struct{}

// callerContext 职责：获取桌面生命周期；使用：共创远端请求；边界：无窗口上下文时用于独立验证。
func (service *CoCreatorService) callerContext() context.Context {
	if ctx := core.GLOBAL.RuntimeContext; ctx != nil {
		return ctx
	}
	return context.Background()
}

// GetState 职责：读取本人共创状态；使用：主页编辑器；边界：缺失旧路由交付可识别的 unsupported。
func (service *CoCreatorService) GetState() (*api.CoCreatorStateDTO, error) {
	return helper.Do[api.CoCreatorStateDTO](service.callerContext(), api.StateAPI, request.Input{})
}

// GetProfile 职责：读取本人可编辑的主页；使用：主页编辑器；边界：服务器检查定制权益。
func (service *CoCreatorService) GetProfile() (*api.CoCreatorProfileDTO, error) {
	return helper.Do[api.CoCreatorProfileDTO](service.callerContext(), api.ProfileAPI, request.Input{})
}

// UpdateProfile 职责：保存本人定制主页；使用：编辑器保存；边界：服务器复核置顶帖并使本人作者档案快照失效。
func (service *CoCreatorService) UpdateProfile(req api.UpdateCoCreatorProfileRequest) (*api.CoCreatorProfileDTO, error) {
	input, err := helper.NormalizeProfile(req)
	if err != nil {
		return nil, err
	}
	result, err := helper.DoOwnProfileUpdate[api.CoCreatorProfileDTO](service.callerContext(), api.UpdateProfileAPI, input)
	if err == nil {
		helper.RecordWrite("updateProfile", "保存共创定制主页", 0)
	}
	return result, err
}
