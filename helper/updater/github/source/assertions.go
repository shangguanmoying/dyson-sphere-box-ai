package source

// 文件职责：编译期检查 GitHub 发布适配器接口契约。
// 使用：构建时随更新源一起编译。
// 边界：不创建实例或发送网络请求。

import selfupdate "github.com/creativeprojects/go-selfupdate"

// 职责：验证更新源、发布和附件接口；使用：编译期约束；边界：无运行时状态。
var (
	_ selfupdate.Source        = (*Source)(nil)
	_ selfupdate.SourceRelease = (*githubRelease)(nil)
	_ selfupdate.SourceAsset   = (*githubAsset)(nil)
)
