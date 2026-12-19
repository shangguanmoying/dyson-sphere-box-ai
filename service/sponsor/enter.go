package sponsor

// 文件职责：声明并注册赞助领域的 Wails 绑定服务组。
// 使用：由根 service/enter.go 聚合调用 RegisterServices 统一绑定给前端。
// 边界：仅负责服务实例组装，不在初始化阶段发起网络或数据库操作。

// ServiceGroup 聚合赞助领域的全部 Wails 绑定服务。
// 职责：集中管理赞助业务服务实例。
// 使用：根 service/enter.go 持有该服务组并调用 RegisterServices。
// 边界：不包含业务编排逻辑或自由函数。
type ServiceGroup struct {
	// SponsorService 职责：暴露赞助权益查询、创建支付跳链与订单认领入口；使用：前端赞助服务封装调用；边界：无状态实例。
	SponsorService
}

// RegisterServices 返回赞助领域需要绑定到 Wails 的服务实例列表。
// 职责：向根注册器提供 SponsorService 指针。
// 使用：service/enter.go 启动绑定阶段调用。
// 边界：不依赖数据库或运行时上下文。
func (group *ServiceGroup) RegisterServices() []interface{} {
	return []interface{}{
		&group.SponsorService,
	}
}
