package cocreator

// 文件职责：声明共创计划客户端路径；使用：共创请求目录；边界：仅包含相对路径。
const (
	// PathState 职责：定位本人共创状态；使用：GET；边界：要求登录。
	PathState = "/client/cocreator/state"
	// PathProfile 职责：定位本人定制主页；使用：GET、PUT；边界：主页权益由服务器判定。
	PathProfile = "/client/cocreator/profile"
)
