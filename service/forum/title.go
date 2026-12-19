package forum

// 文件职责：提供成长中心读取、头衔样式表读取和切换佩戴头衔的 Wails 业务入口。
// 使用：论坛界面通过 ForumService 绑定获取头衔样式，「我的头衔」界面通过绑定读取成长中心和切换佩戴。
// 边界：远端鉴权、缓存失效和载荷构造委托给论坛辅助层，成功写入后才记录操作日志。

import (
	api "DysonSphereBox/apiDefinition/forum"
	forumHelper "DysonSphereBox/helper/forum"
)

// MyTitles 查询当前账号的头衔和成长信息。
// 职责：读取成长中心并规范化规则和目录列表。
// 使用：「我的头衔」界面进入或手动刷新时调用。
// 边界：仅查询当前已验证会话，旧服务端未提供接口时返回可识别的错误。
func (service *ForumService) MyTitles(input api.SessionRequest) (api.MyTitleCenter, error) {
	center, err := forumHelper.QueryMyTitles(service.callerContext(), input)
	if err != nil {
		return api.MyTitleCenter{}, err
	}
	return forumHelper.NormalizeMyTitleCenter(center), nil
}

// TitleStylesheet 查询论坛头衔的自定义样式表。
// 职责：将当前会话的样式表读取结果暴露给 Wails。
// 使用：论坛界面加载或强制刷新动态头衔样式时调用。
// 边界：由论坛辅助层核验会话及处理缓存，旧服务端未提供接口时返回 unsupported 错误。
func (service *ForumService) TitleStylesheet(input api.SessionRequest) (api.TitleStylesheet, error) {
	return forumHelper.QueryTitleStylesheet(service.callerContext(), input)
}

// EquipMyTitle 切换当前账号佩戴的头衔。
// 职责：校验编码、提交佩戴变更、记录审计并返回更新后的成长中心。
// 使用：「我的头衔」界面选择已解锁头衔或恢复自动佩戴时调用。
// 边界：去除首尾空白后允许空串，非空编码最多 64 字符；变更失败时保留请求错误且不记录成功操作。
// 逻辑流：1. 校验头衔编码 => 2. 提交变更并在成功后失效视图缓存 => 3. 记录佩戴结果并规范化返回列表。
func (service *ForumService) EquipMyTitle(input api.EquipMyTitleRequest) (api.MyTitleCenter, error) {
	code, err := forumHelper.NormalizeTitleCode(input.TitleCode)
	if err != nil {
		return api.MyTitleCenter{}, err
	}
	center, err := forumHelper.EquipMyTitle(service.callerContext(), input.SessionKey, code)
	if err != nil {
		return api.MyTitleCenter{}, err
	}
	forumHelper.RecordAction("equipMyTitle", "切换论坛头衔", "论坛服务确认佩戴状态已更新", map[string]interface{}{
		"equipMode":         center.EquipMode,
		"equippedTitleCode": center.EquippedTitleCode,
	})
	return forumHelper.NormalizeMyTitleCenter(center), nil
}
