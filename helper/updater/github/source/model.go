package source

// 文件职责：将 GitHub 发布与附件的响应字段适配到 go-selfupdate。
// 使用：列表读取后交给更新库匹配版本、平台与校验文件。
// 边界：只提供内存中的元数据，不访问网络。

import (
	systemAPI "DysonSphereBox/apiDefinition/system"
	"time"

	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// 职责：提供发布记录的接口视图；使用：列表解码与版本检测；边界：共享 API 响应字段定义。
type githubRelease systemAPI.GitHubReleaseResponse

// GetID 职责：读取发布 ID；使用：下载确认；边界：列表读取时补齐缺省值。
func (release *githubRelease) GetID() int64 { return release.ID }

// GetTagName 职责：读取标签；使用：语义化版本检测；边界：保留原始格式。
func (release *githubRelease) GetTagName() string { return release.TagName }

// GetDraft 职责：读取草稿状态；使用：更新库过滤；边界：不修改状态。
func (release *githubRelease) GetDraft() bool { return release.Draft }

// GetPrerelease 职责：读取预发布状态；使用：更新库过滤；边界：不决定发布策略。
func (release *githubRelease) GetPrerelease() bool { return release.Prerelease }

// GetPublishedAt 职责：读取发布时间；使用：版本展示；边界：缺失时回退创建时间。
func (release *githubRelease) GetPublishedAt() time.Time {
	if release.PublishedAt.IsZero() {
		return release.CreatedAt
	}
	return release.PublishedAt
}

// GetReleaseNotes 职责：读取发布说明；使用：更新提示；边界：返回原文。
func (release *githubRelease) GetReleaseNotes() string { return release.Body }

// GetName 职责：读取发布标题；使用：更新提示；边界：空标题回退标签。
func (release *githubRelease) GetName() string {
	if release.Name == "" {
		return release.TagName
	}
	return release.Name
}

// GetURL 职责：读取发布详情地址；使用：更新提示链接；边界：无页面地址时回退 API 地址。
func (release *githubRelease) GetURL() string {
	if release.HTMLURL == "" {
		return release.URL
	}
	return release.HTMLURL
}

// GetAssets 职责：提供接口类型的附件列表；使用：更新库选择附件；边界：保持远端顺序。
func (release *githubRelease) GetAssets() []selfupdate.SourceAsset {
	assets := make([]selfupdate.SourceAsset, 0, len(release.Assets))
	for i := range release.Assets {
		assets = append(assets, (*githubAsset)(&release.Assets[i]))
	}
	return assets
}

// 职责：提供附件元数据视图；使用：选择资产和下载；边界：不打开网络流。
type githubAsset systemAPI.GitHubReleaseAssetResponse

// GetID 职责：读取附件 ID；使用：缓存查找；边界：列表读取时补齐缺省值。
func (asset *githubAsset) GetID() int64 { return asset.ID }

// GetName 职责：读取文件名；使用：平台及校验匹配；边界：保留原值。
func (asset *githubAsset) GetName() string { return asset.Name }

// GetSize 职责：读取声明字节数；使用：下载进度回退；边界：可能为零。
func (asset *githubAsset) GetSize() int { return asset.Size }

// GetBrowserDownloadURL 职责：读取公开下载地址；使用：更新库记录附件链接；边界：缺失时返回空串。
func (asset *githubAsset) GetBrowserDownloadURL() string { return asset.BrowserDownloadURL }
