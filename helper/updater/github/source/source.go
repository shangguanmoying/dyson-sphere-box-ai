package source

// 文件职责：构造 GitHub 更新源，读取发布并缓存附件。
// 使用：应用更新检查及下载前的版本确认。
// 边界：每次检查创建单独实例；文件读取和完整性校验由下载及应用流程负责。

import (
	systemAPI "DysonSphereBox/apiDefinition/system"
	"DysonSphereBox/core"
	"DysonSphereBox/core/diagnostics"
	"DysonSphereBox/helper/updater/webrelease"
	"DysonSphereBox/utils"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// 职责：定义请求默认值；使用：GitHub 更新源；边界：自定义客户端控制其传输配置。
const (
	// defaultHTTPTimeout 职责：限制元数据请求；使用：默认列表客户端；边界：不限制大文件下载。
	defaultHTTPTimeout = 15 * time.Second
	// defaultDialTimeout 职责：限制单次 TCP 建连耗时；使用：默认元数据与下载客户端；边界：避免不可达地址卡满系统 21~30 秒 SYN 等待。
	defaultDialTimeout = 8 * time.Second
	// defaultTLSHandshakeTimeout 职责：限制 TLS 握手耗时；使用：默认元数据与下载客户端；边界：快速发现连接被重置或黑洞。
	defaultTLSHandshakeTimeout = 8 * time.Second
	// defaultHTTPHeaderTimeout 职责：限制元数据接口等待响应头耗时；使用：默认元数据客户端；边界：不影响下载客户端。
	defaultHTTPHeaderTimeout = 10 * time.Second
	// defaultDownloadTimeout 职责：附件请求总时限（0 表示不设固定墙钟上限，兼容 300MB/3GB 慢速持续传输）；使用：下载客户端；边界：活性由建连、TLS、响应头超时及读流停滞看门狗控制。
	defaultDownloadTimeout time.Duration = 0
	// defaultDownloadHeaderTimeout 职责：限制响应头等待；使用：默认下载传输；边界：不控制响应体持续传输。
	defaultDownloadHeaderTimeout = 15 * time.Second
	// updaterUserAgent 职责：标识应用更新器；使用：GitHub 请求；边界：不含版本或凭据。
	updaterUserAgent = "DysonSphereBox-Updater"
)

// Config 职责：配置 GitHub 更新源；使用：工厂或本地测试；边界：不绑定具体仓库。
type Config struct {
	// APIBaseURL 职责：指定 API 根地址；使用：构造列表请求；边界：为空时使用 api.github.com。
	APIBaseURL string
	// WebBaseURL 职责：指定 GitHub 公开站点根地址；使用：API 限流或 5xx 时兜底解析公开 Release 与 Atom；边界：使用默认 API 时自动回退 https://github.com。
	WebBaseURL string
	// Token 职责：提供可选的 GitHub 凭据；使用：API 请求 Bearer 头；边界：公开附件可匿名下载。
	Token string
	// HTTPClient 职责：注入代理或测试传输；使用：列表请求及下载客户端克隆；边界：不修改原客户端。
	HTTPClient *http.Client
}

// Source 职责：实现 GitHub Release 和附件访问；使用：每次更新操作创建独立实例；边界：先列出发布再下载资产。
type Source struct {
	// apiBaseURL 职责：保存规范化的 API 地址；使用：列表请求和认证域检查；边界：不包含查询参数。
	apiBaseURL *url.URL
	// webBaseURL 职责：保存规范化的公开站点根地址；使用：REST API 受限时公开直链兜底；边界：为空时禁用网页兜底。
	webBaseURL string
	// token 职责：保存访问凭据；使用：添加到同源 API 请求；边界：不向错误输出或直链请求传递。
	token string
	// httpClient 职责：请求发布元数据与公开网页探活；使用：列表读取；边界：不承担附件长时间传输。
	httpClient *http.Client
	// downloadClient 职责：传输附件；使用：下载更新包及校验文件；边界：独立于列表时限。
	downloadClient *http.Client
	// assets 职责：按 ID 缓存附件数据；使用：下载定位；边界：仅保留最近一次成功查询。
	assets map[int64]githubAsset
}

// httpStatusError 职责：携带 GitHub 非 2xx 状态码与限流标记；使用：ListReleases 判断是否走公开网页兜底及生成准确错误；边界：不暴露响应原文。
type httpStatusError struct {
	// statusCode 职责：保存 HTTP 状态码；使用：回退判断和错误展示；边界：始终为非 2xx 值。
	statusCode int
	// rateLimited 职责：标识是否命中 GitHub 速率限制；使用：输出 rate limit 关键词供前端归类冷却；边界：依据 429、X-RateLimit-Remaining=0 或响应摘要判定。
	rateLimited bool
}

// Error 职责：输出简洁且可被前端错误归类识别的 HTTP 状态文案；使用：错误链展示；边界：不包含请求 URL 或令牌。
func (err *httpStatusError) Error() string {
	if err.rateLimited {
		return fmt.Errorf("github HTTP status %d (rate limit exceeded)", err.statusCode).Error()
	}
	return fmt.Sprintf("github HTTP status %d", err.statusCode)
}

// NewSource 职责：校验 API 与站点地址并初始化更新源；使用：更新客户端工厂；边界：创建时不执行网络请求。
func NewSource(config Config) (*Source, error) {
	base := strings.TrimRight(strings.TrimSpace(config.APIBaseURL), "/")
	if base == "" {
		base = systemAPI.GitHubAPIBaseURL
	}
	apiBaseURL, err := url.Parse(base)
	if err != nil || apiBaseURL.Host == "" || (apiBaseURL.Scheme != "https" && apiBaseURL.Scheme != "http") ||
		apiBaseURL.User != nil || apiBaseURL.RawQuery != "" || apiBaseURL.Fragment != "" {
		return nil, errors.New("invalid github API base URL")
	}
	webBaseURL := strings.TrimRight(strings.TrimSpace(config.WebBaseURL), "/")
	if webBaseURL == "" && base == systemAPI.GitHubAPIBaseURL {
		webBaseURL = systemAPI.GitHubWebBaseURL
	}
	if webBaseURL != "" {
		parsedWeb, webErr := url.Parse(webBaseURL)
		if webErr != nil || parsedWeb.Host == "" || (parsedWeb.Scheme != "https" && parsedWeb.Scheme != "http") {
			return nil, errors.New("invalid github web base URL")
		}
	}
	httpClient := config.HTTPClient
	var downloadClient *http.Client
	if httpClient == nil {
		httpClient = core.NewHTTPClientWithTimeouts(defaultHTTPTimeout, core.HTTPTransportTimeouts{
			Dial:           defaultDialTimeout,
			TLSHandshake:   defaultTLSHandshakeTimeout,
			ResponseHeader: defaultHTTPHeaderTimeout,
		})
		downloadClient = core.NewHTTPClientWithTimeouts(defaultDownloadTimeout, core.HTTPTransportTimeouts{
			Dial:           defaultDialTimeout,
			TLSHandshake:   defaultTLSHandshakeTimeout,
			ResponseHeader: defaultDownloadHeaderTimeout,
		})
	} else {
		cloned := *httpClient
		cloned.Timeout = defaultDownloadTimeout
		downloadClient = &cloned
	}
	return &Source{
		apiBaseURL: apiBaseURL, webBaseURL: webBaseURL, token: strings.TrimSpace(config.Token),
		httpClient: httpClient, downloadClient: downloadClient,
	}, nil
}

// ListReleases 职责：读取发布及其附件，REST API 限流或 5xx 时自动回退公开网页与 Atom；使用：go-selfupdate 检测可用版本；边界：不透传敏感 URL。
func (source *Source) ListReleases(ctx context.Context, repository selfupdate.Repository) ([]selfupdate.SourceRelease, error) {
	return source.listReleases(ctx, repository, nil)
}

// ListReleasesForVersion 职责：按目标语义化版本读取 GitHub Release，并在 API 受限时走公开下载直链；使用：下载准备与同版本回退；边界：找不到目标版本返回空切片。
func (source *Source) ListReleasesForVersion(ctx context.Context, repository selfupdate.Repository, version *semver.Version) ([]selfupdate.SourceRelease, error) {
	return source.listReleases(ctx, repository, version)
}

// listReleases 职责：统一执行 GitHub REST 列表请求与公开网页兜底；使用：ListReleases 与 ListReleasesForVersion；边界：仅在 403/429/5xx 时回退公开网页，网络断连直接失败以便迅速转接 Gitee。
// 逻辑流：1. 构造列表请求 => 2. 2xx 解码元数据 => 3. 403/429/5xx 切换公开网页解析 => 4. 补齐 ID 并更新附件缓存。
func (source *Source) listReleases(ctx context.Context, repository selfupdate.Repository, targetVersion *semver.Version) ([]selfupdate.SourceRelease, error) {
	owner, repo, err := repository.GetSlug()
	if err != nil {
		return nil, err
	}
	path, err := utils.ResolveAPIPath(systemAPI.RepositoryReleasesPath, systemAPI.RepositoryReleasePathParams{Owner: owner, Repo: repo})
	if err != nil {
		return nil, err
	}
	endpoint := source.apiBaseURL.String() + path + "?per_page=100"
	response, err := source.get(ctx, source.httpClient, endpoint, "application/vnd.github+json", true)
	if err != nil {
		var statusErr *httpStatusError
		if source.webBaseURL != "" && errors.As(err, &statusErr) && webrelease.ShouldFallbackToWeb(statusErr.statusCode) {
			return source.listReleasesFromWeb(ctx, owner, repo, targetVersion, fmt.Errorf("list github releases: %w", err))
		}
		return nil, fmt.Errorf("list github releases: %w", err)
	}
	defer response.Body.Close()

	var releases []githubRelease
	if err := json.NewDecoder(response.Body).Decode(&releases); err != nil {
		return nil, errors.New("invalid github releases response")
	}
	return source.cacheAndConvertReleases(releases), nil
}

// listReleasesFromWeb 职责：在 GitHub REST API 限流或 5xx 时通过公开网页入口解析发布记录；使用：listReleases；边界：目标版本不存在时返回空切片，网页兜底失败保留原始限流错误。
func (source *Source) listReleasesFromWeb(ctx context.Context, owner string, repo string, targetVersion *semver.Version, apiErr error) ([]selfupdate.SourceRelease, error) {
	config := webrelease.Config{
		WebBaseURL:  source.webBaseURL,
		UserAgent:   updaterUserAgent,
		HTTPClient:  source.httpClient,
		IncludeAtom: targetVersion == nil,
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
		source.assets = make(map[int64]githubAsset)
		return nil, nil
	}
	assets := make([]systemAPI.GitHubReleaseAssetResponse, 0, len(resolved.Assets))
	for _, asset := range resolved.Assets {
		assets = append(assets, systemAPI.GitHubReleaseAssetResponse{
			Name:               asset.Name,
			Size:               asset.Size,
			BrowserDownloadURL: asset.DownloadURL,
		})
	}
	return source.cacheAndConvertReleases([]githubRelease{{
		TagName:     resolved.TagName,
		Name:        resolved.Name,
		Body:        resolved.Body,
		HTMLURL:     resolved.HTMLURL,
		PublishedAt: resolved.PublishedAt,
		Assets:      assets,
	}}), nil
}

// cacheAndConvertReleases 职责：补齐缺省 ID、刷新附件缓存并转换为 SourceRelease 切片；使用：listReleases 与 listReleasesFromWeb；边界：覆盖旧缓存。
func (source *Source) cacheAndConvertReleases(releases []githubRelease) []selfupdate.SourceRelease {
	assets := make(map[int64]githubAsset)
	result := make([]selfupdate.SourceRelease, 0, len(releases))
	for i := range releases {
		release := &releases[i]
		if release.ID == 0 {
			release.ID = stableID(release.TagName)
		}
		for j := range release.Assets {
			asset := (*githubAsset)(&release.Assets[j])
			if asset.ID == 0 {
				asset.ID = stableID(fmt.Sprintf("%d:%s", release.ID, asset.Name))
			}
			assets[asset.ID] = *asset
		}
		result = append(result, release)
	}
	source.assets = assets
	return result
}

// 职责：发送 GitHub 请求并限制错误输出；使用：元数据与附件读取；边界：仅给同源 API 请求附加凭据，剥离 URL 保留底层网络或限流原因。
// 逻辑流：1. 创建请求并设置头 => 2. 发送请求 => 3. 过滤敏感 URL 并识别状态与限流。
func (source *Source) get(ctx context.Context, client *http.Client, endpoint string, accept string, api bool) (*http.Response, error) {
	return source.getWithRange(ctx, client, endpoint, accept, api, "")
}

// 职责：发送可携带 HTTP Range 头的 GitHub 请求；使用：支持断点续传的大包体附件下载；边界：Range 头不泄露认证信息且会随 302 跳转透传至资产 CDN。
func (source *Source) getWithRange(ctx context.Context, client *http.Client, endpoint string, accept string, api bool, rangeHeader string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(diagnostics.WithoutTransportErrorDetails(ctx), http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("invalid github request URL")
	}
	request.Header.Set("Accept", accept)
	request.Header.Set("User-Agent", updaterUserAgent)
	if rangeHeader != "" {
		request.Header.Set("Range", rangeHeader)
	}
	if api && source.token != "" {
		if !strings.EqualFold(request.URL.Host, source.apiBaseURL.Host) || request.URL.Scheme != source.apiBaseURL.Scheme {
			return nil, errors.New("github asset API URL differs from the configured API origin")
		}
		request.Header.Set("Authorization", "Bearer "+source.token)
	}
	response, err := client.Do(request)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case errors.Is(err, context.DeadlineExceeded):
			return nil, context.DeadlineExceeded
		default:
			return nil, webrelease.WithoutRequestURL(err)
		}
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		rateLimited := response.StatusCode == http.StatusTooManyRequests
		if response.StatusCode == http.StatusForbidden {
			if strings.TrimSpace(response.Header.Get("X-RateLimit-Remaining")) == "0" {
				rateLimited = true
			} else {
				snippet, _ := io.ReadAll(io.LimitReader(response.Body, 256))
				if strings.Contains(strings.ToLower(string(snippet)), "rate limit") {
					rateLimited = true
				}
			}
		}
		_ = response.Body.Close()
		return nil, &httpStatusError{statusCode: response.StatusCode, rateLimited: rateLimited}
	}
	return response, nil
}

// 职责：为远端缺失的 ID 生成稳定替代值；使用：发布和附件缓存；边界：不用于持久化且可能发生哈希碰撞。
func stableID(value string) int64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(value))
	return int64(hash.Sum64() & 0x7fffffffffffffff)
}
