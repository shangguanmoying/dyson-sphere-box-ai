package forum

// 文件职责：注册社区论坛领域的本地持久化 GORM 模型。
// 使用：由根 model/enter.go 聚合后交由 core.InitDatabase 自动迁移。
// 边界：仅声明与返回模型指针，不执行数据库读写或业务逻辑。

// ModelGroup 聚合社区论坛领域需要自动迁移的数据库模型。
// 职责：收集本地草稿表等论坛本地模型。
// 使用：model.ModelGroup 嵌入并调用 RegisterModels。
// 边界：不保存运行时状态。
type ModelGroup struct {
	// Draft 职责：嵌入社区论坛本地草稿表模型注册对象；使用：RegisterModels 返回迁移指针；边界：不读写具体草稿。
	Draft
}

// RegisterModels 返回社区论坛领域需要 AutoMigrate 的全部模型指针。
// 职责：交付给根模型注册器用于建表与迁移。
// 使用：model.RegisterModels 调用。
// 边界：不执行迁移，只返回模型切片。
func (modelGroup *ModelGroup) RegisterModels() []interface{} {
	return []interface{}{
		&modelGroup.Draft,
	}
}
