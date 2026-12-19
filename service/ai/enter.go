package ai

// 文件职责：注册 AI 规划器 Wails 服务；使用：根服务聚合。
// 边界：注册阶段不访问网络、不初始化模型依赖。

// ServiceGroup 职责：聚合 AI 规划服务实例；使用：根注册器。
type ServiceGroup struct {
	// AIService 职责：保存 AI 规划绑定实例。
	AIService
}

// RegisterServices 职责：返回 AI 域绑定对象；使用：应用启动。
func (g *ServiceGroup) RegisterServices() []interface{} {
	return []interface{}{&g.AIService}
}
