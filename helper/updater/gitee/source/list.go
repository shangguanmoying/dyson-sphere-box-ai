package source

// 文件职责：从 Gitee Release API 读取发布列表并刷新附件缓存。
// 使用：go-selfupdate.DetectLatest 通过 Source.ListReleases 检测最新版本时调用。
// 边界：只读取 Release 列表并做 DTO 适配，不下载附件、不应用更新、不决定前端提示。

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	systemAPI "DysonSphereBox/apiDefinition/system"
	"DysonSphereBox/helper/updater/webrelease"
	"DysonSphereBox/utils"

	"github.com/Masterminds/semver/v3"
	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// ListReleases 从 Gitee 读取仓库 Release 列表。
// 职责：优先调用 Gitee Release API，遇到 403/429 限流或 5xx 异常时自动回退至公开网页最新 Release 直链。
// 使用：go-selfupdate.DetectLatest 检测最新版本时调用。
// 边界：会刷新附件缓存，供后续 DownloadReleaseAsset 根据 assetID 下载；API 与网页兜底均失败时返回错误。
func (source *Source) ListReleases(ctx context.Context, repository selfupdate.Repository) ([]selfupdate.SourceRelease, error) {
	return source.listReleases(ctx, repository, nil)
}

// ListReleasesForVersion 按目标语义化版本读取 Gitee Release。
// 职责：优先查询 Gitee REST API，遇到 403/429 限流或 5xx 时直接按目标版本探测公开下载直链，支持 GitHub 失败后无感转接 Gitee。
// 使用：应用更新准备阶段在首选或同版本回退探测时调用。
// 边界：目标版本不存在时返回空切片而非降级到其它版本；刷新后的附件缓存与返回结果保持一致。
func (source *Source) ListReleasesForVersion(ctx context.Context, repository selfupdate.Repository, version *semver.Version) ([]selfupdate.SourceRelease, error) {
	return source.listReleases(ctx, repository, version)
}

// listReleases 执行 Gitee 发布列表查询并在可回退状态码下切换公开直链解析。
// 职责：统一维护 REST API 与公开网页兜底的解码、规范化与附件缓存刷新。
// 使用：由 ListReleases 与 ListReleasesForVersion 共同委托。
// 边界：仅在 HTTP 403/429/5xx 且配置了 webBaseURL 时回退公开网页，网络断连不重复加倍等待。
// 逻辑流：1. 请求 Gitee REST 列表 => 2. 2xx 时解码并刷新缓存 => 3. 403/429/5xx 时切换公开网页解析 => 4. 归一化并刷新缓存返回。
func (source *Source) listReleases(ctx context.Context, repository selfupdate.Repository, targetVersion *semver.Version) ([]selfupdate.SourceRelease, error) {
	owner, repo, err := repository.GetSlug()
	if err != nil {
		return nil, err
	}
	path, err := utils.ResolveAPIPath(systemAPI.RepositoryReleasesPath, systemAPI.RepositoryReleasePathParams{Owner: owner, Repo: repo})
	if err != nil {
		return nil, err
	}
	endpoint := source.apiBaseURL + path + "?per_page=100&direction=desc"
	request, err := source.newRequest(ctx, http.MethodGet, endpoint)
	if err != nil {
		return nil, err
	}
	response, err := source.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request gitee releases: %w", withoutRequestURL(err))
	}
	defer func(Body io.ReadCloser) {
		err := Body.Close()
		if err != nil {
			fmt.Printf("failed to close response body: %s\n", err)
		}
	}(response.Body)
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		apiErr := formatGiteeStatusError(response)
		if source.webBaseURL != "" && webrelease.ShouldFallbackToWeb(response.StatusCode) {
			return source.listReleasesFromWeb(ctx, owner, repo, targetVersion, apiErr)
		}
		return nil, apiErr
	}
	var releases []giteeRelease
	if err := json.NewDecoder(response.Body).Decode(&releases); err != nil {
		return nil, fmt.Errorf("decode gitee releases: %w", err)
	}
	return source.cacheAndConvertReleases(releases), nil
}

// listReleasesFromWeb 在 Gitee REST API 限流或异常时通过公开网页入口解析发布记录。
// 职责：按“最新重定向”或“精确目标版本”拉取 checksums.txt 并探活平台附件，避免 403 限流阻断检查与下载。
// 使用：listReleases 捕获 403/429/5xx 后调用。
// 边界：远端无匹配发布时清空缓存并返回 nil, nil；网页兜底也失败时保留原始 API 错误供上层归类。
func (source *Source) listReleasesFromWeb(ctx context.Context, owner string, repo string, targetVersion *semver.Version, apiErr error) ([]selfupdate.SourceRelease, error) {
	config := webrelease.Config{
		WebBaseURL: source.webBaseURL,
		UserAgent:  "DysonSphereBox-Updater",
		HTTPClient: source.httpClient,
	}
	var (
		resolved *webrelease.Release
		err      error
	)
	if targetVersion != nil {
		resolved, err = webrelease.ResolveVersion(ctx, config, owner, repo, targetVersion)
	} else {
		resolved, err = webrelease.ResolveLatest(ctx, config, owner, repo)
	}
	if err != nil {
		return nil, fmt.Errorf("%w (web fallback: %v)", apiErr, err)
	}
	if resolved == nil {
		source.assets = make(map[int64]giteeAsset)
		return nil, nil
	}
	assets := make([]giteeAsset, 0, len(resolved.Assets))
	for _, asset := range resolved.Assets {
		assets = append(assets, giteeAsset{
			Name:               asset.Name,
			Size:               asset.Size,
			BrowserDownloadURL: asset.DownloadURL,
		})
	}
	return source.cacheAndConvertReleases([]giteeRelease{{
		TagName:     resolved.TagName,
		Name:        resolved.Name,
		Body:        resolved.Body,
		HTMLURL:     resolved.HTMLURL,
		PublishedAt: giteeTime(resolved.PublishedAt),
		Assets:      assets,
	}}), nil
}

// cacheAndConvertReleases 职责：规范化 Gitee 发布记录、重建附件缓存并转换为 SourceRelease 切片；使用：listReleases 与 listReleasesFromWeb；边界：覆盖旧缓存。
func (source *Source) cacheAndConvertReleases(releases []giteeRelease) []selfupdate.SourceRelease {
	source.assets = make(map[int64]giteeAsset)
	sourceReleases := make([]selfupdate.SourceRelease, 0, len(releases))
	for releaseIndex := range releases {
		release := &releases[releaseIndex]
		release.normalize()
		for assetIndex := range release.Assets {
			asset := &release.Assets[assetIndex]
			asset.normalize(release.ID)
			source.assets[asset.ID] = *asset
		}
		sourceReleases = append(sourceReleases, release)
	}
	return sourceReleases
}

// formatGiteeStatusError 职责：从 Gitee 非 2xx 响应中识别限流语义；使用：listReleases 构造错误；边界：最多读取 256 字节响应体且不透传完整响应文本。
func formatGiteeStatusError(response *http.Response) error {
	if response.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("gitee releases API returned HTTP %d (rate limit exceeded)", response.StatusCode)
	}
	if response.StatusCode == http.StatusForbidden {
		snippet, _ := io.ReadAll(io.LimitReader(response.Body, 256))
		if strings.Contains(strings.ToLower(string(snippet)), "rate limit") {
			return fmt.Errorf("gitee releases API returned HTTP %d (rate limit exceeded)", response.StatusCode)
		}
	}
	return fmt.Errorf("gitee releases API returned HTTP %d", response.StatusCode)
}
