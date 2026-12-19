package cocreator

// 文件职责：注册共创计划 Wails 服务；使用：根注册器；边界：注册时不访问网络。

// ServiceGroup 职责：保存共创服务实例；使用：根服务组聚合；边界：不持有会话数据。
type ServiceGroup struct {
	CoCreatorService // 共创计划与用户治理共用的绑定实例。
}

// RegisterServices 职责：提供共创绑定对象；使用：根 RegisterServices；边界：运行时按调用获取上下文。
func (group *ServiceGroup) RegisterServices() []interface{} {
	return []interface{}{&group.CoCreatorService}
}
