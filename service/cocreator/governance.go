package cocreator

// 文件职责：编排管理员查询、禁言、解禁、封禁和解封。
// 使用：论坛作者主页与治理工具；边界：服务端作最终授权并记录治理留痕。

import (
	api "DysonSphereBox/apiDefinition"
	"DysonSphereBox/apiDefinition/community"
	helper "DysonSphereBox/helper/cocreator"
)

// GetUserGovernanceStatus 职责：读取目标账号状态和近期记录；使用：治理详情；边界：服务器校验调用者权限。
func (service *CoCreatorService) GetUserGovernanceStatus(userID uint) (*community.UserGovernanceStatusDTO, error) {
	input, err := helper.GovernanceInput(userID)
	if err != nil {
		return nil, err
	}
	return helper.Do[community.UserGovernanceStatusDTO](service.callerContext(), community.UserGovernanceStatusAPI, input)
}

// MuteUser 职责：提交限时或永久禁言；使用：账号治理；边界：服务器保护本人及受保护账号。
func (service *CoCreatorService) MuteUser(userID uint, durationSeconds int64, reason string) (*community.UserGovernanceStatusDTO, error) {
	if !helper.ValidMuteDuration(durationSeconds) {
		return nil, helper.Invalid("禁言时长须为 10 分钟至 365 天，或选择永久禁言。")
	}
	return service.governanceWrite(community.MuteUserAPI, userID, reason, &durationSeconds)
}

// UnmuteUser 职责：解除目标禁言；使用：账号治理；边界：仅服务器更新当前禁言记录。
func (service *CoCreatorService) UnmuteUser(userID uint, reason string) (*community.UserGovernanceStatusDTO, error) {
	return service.governanceWrite(community.UnmuteUserAPI, userID, reason, nil)
}

// BanUser 职责：封禁目标账号；使用：账号治理；边界：服务器校验独立封禁权限。
func (service *CoCreatorService) BanUser(userID uint, reason string) (*community.UserGovernanceStatusDTO, error) {
	return service.governanceWrite(community.BanUserAPI, userID, reason, nil)
}

// UnbanUser 职责：解封目标账号；使用：账号治理；边界：服务器校验独立封禁权限。
func (service *CoCreatorService) UnbanUser(userID uint, reason string) (*community.UserGovernanceStatusDTO, error) {
	return service.governanceWrite(community.UnbanUserAPI, userID, reason, nil)
}

// governanceWrite 职责：组装用户处置请求并记录成功摘要；使用：四种账号治理动作；边界：日志不包含处置理由。
func (service *CoCreatorService) governanceWrite(desc *api.ApiDesc, userID uint, rawReason string, durationSeconds *int64) (*community.UserGovernanceStatusDTO, error) {
	input, err := helper.GovernanceInput(userID)
	if err != nil {
		return nil, err
	}
	reason, err := helper.GovernanceReason(rawReason)
	if err != nil {
		return nil, err
	}
	input.Payload = community.GovernanceReasonRequest{Reason: reason}
	if durationSeconds != nil {
		input.Payload = community.MuteUserRequest{DurationSeconds: *durationSeconds, Reason: reason}
	}
	result, err := helper.Do[community.UserGovernanceStatusDTO](service.callerContext(), desc, input)
	if err == nil {
		helper.RecordWrite(desc.ID, desc.Description, userID)
	}
	return result, err
}
