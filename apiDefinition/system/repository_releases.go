package system

// 文件职责：定义仓库发布列表相对路径和 GitHub 响应结构。
// 使用：应用更新源构造查询并解码 GitHub Release 与资产。
// 边界：不处理鉴权、分页决策、缺省 ID 或下载。

import "time"

// 仓库发布路径与站点常量组集中声明应用自更新使用的 API 与公开网页路径模板。
// 职责：统一维护 REST 发布列表路径与公开 Release 重定向、附件直链及 Atom 订阅模板。
// 使用：由 Gitee 与 GitHub 更新源配合 utils.ResolveAPIPath 拼接请求地址。
// 边界：只声明根地址与相对路径模板，不执行 HTTP 请求，也不携带查询参数或鉴权凭据。
const (
	// GiteeWebBaseURL 职责：定位 Gitee 公开站点根地址；使用：REST API 受限时拼接公开 Release 网页与下载直链；边界：只包含站点根路径。
	GiteeWebBaseURL = "https://gitee.com"
	// GitHubWebBaseURL 职责：定位 GitHub 公开站点根地址；使用：REST API 受限时拼接公开 Release 网页、Atom 与下载直链；边界：只包含站点根路径。
	GitHubWebBaseURL = "https://github.com"
	// RepositoryReleasesPath 职责：描述仓库 REST 发布列表地址；使用：交给 ResolveAPIPath；边界：仅包含相对路径。
	RepositoryReleasesPath = "/repos/{{Owner}}/{{Repo}}/releases"
	// RepositoryLatestReleaseWebPath 职责：定位仓库最新 Release 的公开重定向入口；使用：REST API 限流时通过 302 Location 解析最新标签；边界：不跟踪最终页面跳转。
	RepositoryLatestReleaseWebPath = "/{{Owner}}/{{Repo}}/releases/latest"
	// RepositoryReleaseTagWebPath 职责：定位指定标签的公开 Release 页面；使用：构造 CheckResult.ReleaseURL 供浏览器打开；边界：不保证包含全部附件直链。
	RepositoryReleaseTagWebPath = "/{{Owner}}/{{Repo}}/releases/tag/{{Tag}}"
	// RepositoryReleaseDownloadWebPath 职责：定位指定标签下公开 Release 附件直链；使用：探测并下载 checksums.txt 与平台更新包；边界：依赖目标仓库公开可访问。
	RepositoryReleaseDownloadWebPath = "/{{Owner}}/{{Repo}}/releases/download/{{Tag}}/{{Asset}}"
	// RepositoryReleasesAtomPath 职责：定位仓库公开 Release Atom 订阅地址；使用：GitHub REST API 限流时按需补全发布标题、时间与更新说明；边界：仅作最佳努力元数据补充。
	RepositoryReleasesAtomPath = "/{{Owner}}/{{Repo}}/releases.atom"
)

// RepositoryReleasePathParams 职责：提供发布列表与公开入口路径占位参数；使用：ResolveAPIPath 展开仓库路径；边界：查询参数独立组装。
type RepositoryReleasePathParams struct {
	// Owner 职责：标识仓库所有者；使用：展开 Owner 占位符；边界：由路径解析器转义。
	Owner string
	// Repo 职责：标识仓库名称；使用：展开 Repo 占位符；边界：不含所有者前缀。
	Repo string
}

// RepositoryReleaseTagPathParams 职责：提供标签级公开页面路径占位参数；使用：展开 RepositoryReleaseTagWebPath；边界：Tag 保留原始发布标签。
type RepositoryReleaseTagPathParams struct {
	// Owner 职责：标识仓库所有者；使用：展开 Owner 占位符；边界：由路径解析器转义。
	Owner string
	// Repo 职责：标识仓库名称；使用：展开 Repo 占位符；边界：不含所有者前缀。
	Repo string
	// Tag 职责：标识目标发布标签；使用：展开 Tag 占位符；边界：区分是否含 v 前缀。
	Tag string
}

// RepositoryReleaseDownloadPathParams 职责：提供公开附件下载路径占位参数；使用：展开 RepositoryReleaseDownloadWebPath；边界：Asset 为单个文件名而非子路径。
type RepositoryReleaseDownloadPathParams struct {
	// Owner 职责：标识仓库所有者；使用：展开 Owner 占位符；边界：由路径解析器转义。
	Owner string
	// Repo 职责：标识仓库名称；使用：展开 Repo 占位符；边界：不含所有者前缀。
	Repo string
	// Tag 职责：标识目标发布标签；使用：展开 Tag 占位符；边界：需与远端 Release 标签一致。
	Tag string
	// Asset 职责：标识待下载或探测的附件文件名；使用：展开 Asset 占位符；边界：由路径解析器转义。
	Asset string
}

// GitHubReleaseResponse 职责：保存单条 GitHub 发布记录；使用：发布列表解码；边界：保留远端原始数据。
type GitHubReleaseResponse struct {
	// ID 职责：标识发布记录；使用：更新确认关联；边界：缺失时为零。
	ID int64 `json:"id"`
	// TagName 职责：提供发布标签；使用：更新库解析版本；边界：保留原始前缀。
	TagName string `json:"tag_name"`
	// Prerelease 职责：标识预发布；使用：更新库过滤；边界：只反映远端状态。
	Prerelease bool `json:"prerelease"`
	// Draft 职责：标识草稿；使用：更新库过滤；边界：只反映远端状态。
	Draft bool `json:"draft"`
	// Name 职责：提供发布标题；使用：更新提示展示；边界：可能为空。
	Name string `json:"name"`
	// Body 职责：提供发布说明；使用：更新提示展示；边界：保留原文。
	Body string `json:"body"`
	// HTMLURL 职责：提供发布页面；使用：前端打开详情；边界：可能为空。
	HTMLURL string `json:"html_url"`
	// URL 职责：提供 API 资源地址；使用：页面地址缺失时兜底；边界：可能不是浏览器页面。
	URL string `json:"url"`
	// CreatedAt 职责：提供创建时间；使用：没有发布时间时展示；边界：缺失时为零值。
	CreatedAt time.Time `json:"created_at"`
	// PublishedAt 职责：提供发布时间；使用：更新提示展示；边界：缺失时为零值。
	PublishedAt time.Time `json:"published_at"`
	// Assets 职责：承载附件列表；使用：平台匹配和下载；边界：保留完整列表。
	Assets []GitHubReleaseAssetResponse `json:"assets"`
}

// GitHubReleaseAssetResponse 职责：保存 GitHub 附件元数据；使用：发布解析和下载；边界：不携带凭据。
type GitHubReleaseAssetResponse struct {
	// ID 职责：标识附件；使用：缓存关联；边界：缺失时为零。
	ID int64 `json:"id"`
	// Name 职责：提供附件文件名；使用：平台和校验文件匹配；边界：保留远端原值。
	Name string `json:"name"`
	// Size 职责：提供声明的字节数；使用：进度回退值；边界：实际响应长度优先。
	Size int `json:"size"`
	// BrowserDownloadURL 职责：提供公开下载地址；使用：匿名直连；边界：不经过资产 API。
	BrowserDownloadURL string `json:"browser_download_url"`
	// URL 职责：提供附件 API 地址；使用：认证下载；边界：可能重定向到文件托管站点。
	URL string `json:"url"`
}
