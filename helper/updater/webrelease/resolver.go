package webrelease

// 文件职责：在 Gitee 或 GitHub 的 REST API 限流（403/429）或服务异常时，通过公开网页重定向与直链解析 Release 元数据与附件地址。
// 使用：由 Gitee 与 GitHub 更新源在 REST API 返回可回退状态码时调用，实现零 API 配额的检查更新与同版本无缝回退下载。
// 边界：只访问公开只读重定向、checksums.txt、附件 HEAD 探活与可选 Atom 订阅，不绕过任何认证或反爬机制，也不执行实际安装包下载与校验。

import (
	systemAPI "DysonSphereBox/apiDefinition/system"
	"DysonSphereBox/core/diagnostics"
	"DysonSphereBox/utils"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
)

// 公开网页解析常量组限定兜底解析时的响应体积与附加元数据超时。
// 职责：防止异常大响应占满内存，并确保可选 Atom 补充不拖慢更新检查。
// 使用：由 ResolveTag 和 loadAtomMetadata 读取。
// 边界：不限制正式更新包下载体积。
const (
	// maxChecksumResponseBytes 职责：限制 checksums.txt 读取上限；使用：ResolveTag；边界：超出部分直接截断忽略。
	maxChecksumResponseBytes = 1 << 20
	// maxAtomResponseBytes 职责：限制 releases.atom 读取上限；使用：loadAtomMetadata；边界：超出时放弃元数据补充。
	maxAtomResponseBytes = 2 << 20
	// atomMetadataTimeout 职责：限制可选 Atom 订阅拉取耗时；使用：ResolveTag；边界：失败不影响主更新流程。
	atomMetadataTimeout = 3 * time.Second
	// defaultChecksumName 职责：缺省校验文件名；使用：Config.ChecksumName 为空时兜底；边界：与更新器校验清单名一致。
	defaultChecksumName = "checksums.txt"
)

// ErrReleaseNotFound 表示目标标签或匹配平台附件在公开下载路径中不存在（HTTP 404）。
// 职责：区分“远端确实没有该版本”与“网络/服务端错误”，避免回退时降级安装旧版本。
// 使用：ResolveTag 返回，ResolveVersion 据此决定继续尝试其它标签形态或返回空结果。
// 边界：仅用于公开网页直链探测。
var ErrReleaseNotFound = errors.New("public release not found")

// Config 描述公开网页 Release 解析器的运行参数。
// 职责：承载站点根地址、校验清单名、客户端标识、HTTP 客户端与 Atom 元数据开关。
// 使用：由 Gitee/GitHub 更新源构造并传给 ResolveLatest / ResolveVersion。
// 边界：WebBaseURL 为空时解析器直接返回错误，不猜测目标域名。
type Config struct {
	// WebBaseURL 职责：指定托管平台公开站点根地址；使用：拼接 releases/latest 与 releases/download；边界：不含尾部斜杠。
	WebBaseURL string
	// ChecksumName 职责：指定校验清单文件名；使用：拉取并解析附件列表；边界：为空时回退 checksums.txt。
	ChecksumName string
	// UserAgent 职责：设置公开网页请求标识；使用：统一构造 HTTP 请求头；边界：不携带凭据。
	UserAgent string
	// HTTPClient 职责：执行探活和清单读取；使用：复用调用方标准客户端的代理与时限；边界：为空时返回错误。
	HTTPClient *http.Client
	// IncludeAtom 职责：控制是否额外拉取 releases.atom 补全标题、时间与更新说明；使用：GitHub 兜底时开启；边界：失败时静默降级。
	IncludeAtom bool
}

// Asset 描述公开下载路径探活确认存在的一个附件。
// 职责：向 Gitee/GitHub 更新源提供文件名、已知长度与直链地址。
// 使用：由 ResolveTag 返回并映射为各更新源的附件模型。
// 边界：Size 为 0 表示 HEAD 未返回明确长度，下载阶段仍以实际响应头为准。
type Asset struct {
	// Name 职责：记录附件文件名；使用：go-selfupdate 平台匹配与校验；边界：来自 checksums.txt 声明。
	Name string
	// Size 职责：记录 HEAD 响应返回的已知字节数；使用：回退总大小；边界：未知时为 0。
	Size int
	// DownloadURL 职责：记录公开附件直链地址；使用：实际下载请求；边界：不附带 REST API 凭据。
	DownloadURL string
}

// Release 描述通过公开网页入口解析出的单条发布元数据。
// 职责：承载标签、展示名称、发布页链接、可选发布说明与已验证存在的附件集合。
// 使用：由 Gitee/GitHub 更新源适配为 go-selfupdate.SourceRelease。
// 边界：只代表单条稳定发布的公开信息，不含草稿或预发布过滤逻辑以外的业务状态。
type Release struct {
	// TagName 职责：保存远端真实发布标签；使用：语义化版本解析与下载路径拼接；边界：保留原始前缀。
	TagName string
	// Name 职责：保存展示标题；使用：前端更新标题展示；边界：缺省时与 TagName 相同。
	Name string
	// Body 职责：保存可选更新说明；使用：前端发布说明展示；边界：无 Atom 补充时为空串。
	Body string
	// HTMLURL 职责：保存浏览器可打开的 Release 页面地址；使用：前端“发布页面”按钮；边界：基于 WebBaseURL 构造。
	HTMLURL string
	// PublishedAt 职责：保存可选发布时间；使用：前端发布时间展示；边界：无 Atom 补充时为零值。
	PublishedAt time.Time
	// Assets 职责：保存当前平台附件与校验清单；使用：go-selfupdate 资产与校验匹配；边界：至少包含匹配附件与 checksums.txt。
	Assets []Asset
}

// ShouldFallbackToWeb 判断 REST API 状态码是否适合切换至公开网页直链兜底。
// 职责：覆盖 403/429 限流与 5xx 临时故障，避免把 404 仓库不存在误判为限流。
// 使用：Gitee 与 GitHub 更新源在 REST API 返回非 2xx 时调用。
// 边界：只依据状态码决策，不检查响应体或重试网络断连。
func ShouldFallbackToWeb(statusCode int) bool {
	return statusCode == http.StatusForbidden || statusCode == http.StatusTooManyRequests || statusCode >= http.StatusInternalServerError
}

// WithoutRequestURL 剥离标准 HTTP 客户端错误中的完整请求 URL。
// 职责：保留底层连接超时、TLS 握手失败、取消等可读原因，同时避免日志和前端提示泄露 URL 或查询参数。
// 使用：Gitee、GitHub 更新源与公开网页解析器在返回传输错误前调用。
// 边界：非 *url.Error 原样返回；保留 %w 错误链以便 errors.Is 识别。
func WithoutRequestURL(err error) error {
	var requestErr *url.Error
	if errors.As(err, &requestErr) {
		return fmt.Errorf("%s: %w", requestErr.Op, requestErr.Err)
	}
	return err
}

// ResolveLatest 通过公开 `/releases/latest` 重定向解析最新 Release。
// 职责：不消耗任何 REST API 额度，识别仓库最新稳定标签并校验当前平台安装包与 checksums.txt 是否存在。
// 使用：Gitee/GitHub 更新源在 CheckAppUpdate 阶段遇到 REST API 限流时调用。
// 边界：仓库无 Release 时返回 nil, nil；网络错误返回剥离 URL 后的错误。
// 逻辑流：1. HEAD/GET /releases/latest（不跟随跳转） => 2. 从 Location 提取标签 => 3. 调用 ResolveTag 验证 checksums.txt 与平台附件。
func ResolveLatest(ctx context.Context, config Config, owner string, repo string) (*Release, error) {
	baseURL, err := normalizeBaseURL(config.WebBaseURL)
	if err != nil {
		return nil, err
	}
	if config.HTTPClient == nil {
		return nil, errors.New("web release HTTP client is required")
	}
	latestPath, err := utils.ResolveAPIPath(systemAPI.RepositoryLatestReleaseWebPath, systemAPI.RepositoryReleasePathParams{
		Owner: owner, Repo: repo,
	})
	if err != nil {
		return nil, err
	}
	noRedirectClient := cloneWithoutRedirects(config.HTTPClient)
	response, err := doProbeRequest(ctx, noRedirectClient, http.MethodHead, baseURL+latestPath, config.UserAgent)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusMethodNotAllowed {
		_ = response.Body.Close()
		response, err = doProbeRequest(ctx, noRedirectClient, http.MethodGet, baseURL+latestPath, config.UserAgent)
		if err != nil {
			return nil, err
		}
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if response.StatusCode < http.StatusMultipleChoices || response.StatusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("latest release redirect returned HTTP %d", response.StatusCode)
	}
	tag, ok := extractTagFromLocation(response.Header.Get("Location"))
	if !ok {
		return nil, nil
	}
	release, err := ResolveTag(ctx, config, owner, repo, tag)
	if errors.Is(err, ErrReleaseNotFound) {
		return nil, nil
	}
	return release, err
}

// ResolveVersion 直接按目标语义化版本探测对应标签的公开 Release。
// 职责：在下载或同版本回退阶段绕开受限的 REST API，精确查找用户已确认的版本而不触发降级。
// 使用：Gitee/GitHub 更新源在 PrepareAppUpdate 阶段遇到 REST API 限流时调用。
// 边界：仅尝试目标版本对应的候选标签；全部 404 时返回 nil, nil 表示该渠道无此版本。
// 逻辑流：1. 生成 v 前缀与无前缀候选标签 => 2. 依次调用 ResolveTag => 3. 命中返回结果，全 404 返回空。
func ResolveVersion(ctx context.Context, config Config, owner string, repo string, version *semver.Version) (*Release, error) {
	if version == nil {
		return nil, nil
	}
	for _, tag := range CandidateTagsForVersion(version) {
		release, err := ResolveTag(ctx, config, owner, repo, tag)
		if err == nil {
			return release, nil
		}
		if errors.Is(err, ErrReleaseNotFound) {
			continue
		}
		return nil, err
	}
	return nil, nil
}

// ResolveTag 校验指定标签的 checksums.txt 与当前平台安装包，构造公开 Release 元数据。
// 职责：拉取 checksums.txt 并用一次轻量 HEAD 确认平台归档包真实存在于托管平台。
// 使用：由 ResolveLatest 与 ResolveVersion 调用。
// 边界：checksums.txt 或匹配平台附件 404 时返回 ErrReleaseNotFound；Atom 补充失败不影响主结果。
// 逻辑流：1. GET checksums.txt => 2. 解析并排序当前平台候选附件 => 3. HEAD 探测首个真实存在的附件 => 4. 可选拉取 Atom 补充说明。
func ResolveTag(ctx context.Context, config Config, owner string, repo string, tag string) (*Release, error) {
	baseURL, err := normalizeBaseURL(config.WebBaseURL)
	if err != nil {
		return nil, err
	}
	if config.HTTPClient == nil {
		return nil, errors.New("web release HTTP client is required")
	}
	checksumName := strings.TrimSpace(config.ChecksumName)
	if checksumName == "" {
		checksumName = defaultChecksumName
	}
	checksumPath, err := utils.ResolveAPIPath(systemAPI.RepositoryReleaseDownloadWebPath, systemAPI.RepositoryReleaseDownloadPathParams{
		Owner: owner, Repo: repo, Tag: tag, Asset: checksumName,
	})
	if err != nil {
		return nil, err
	}
	checksumURL := baseURL + checksumPath
	checksumResponse, err := doProbeRequest(ctx, config.HTTPClient, http.MethodGet, checksumURL, config.UserAgent)
	if err != nil {
		return nil, err
	}
	defer checksumResponse.Body.Close()
	if checksumResponse.StatusCode == http.StatusNotFound {
		return nil, ErrReleaseNotFound
	}
	if checksumResponse.StatusCode < http.StatusOK || checksumResponse.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("download checksums returned HTTP %d", checksumResponse.StatusCode)
	}
	checksumBody, err := io.ReadAll(io.LimitReader(checksumResponse.Body, maxChecksumResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read checksums: %w", err)
	}

	candidates := SelectPlatformCandidates(ParseChecksumAssetNames(checksumBody), runtime.GOOS, runtime.GOARCH)
	if len(candidates) == 0 {
		return nil, ErrReleaseNotFound
	}
	noRedirectClient := cloneWithoutRedirects(config.HTTPClient)
	var matchedAsset *Asset
	for _, assetName := range candidates {
		assetPath, pathErr := utils.ResolveAPIPath(systemAPI.RepositoryReleaseDownloadWebPath, systemAPI.RepositoryReleaseDownloadPathParams{
			Owner: owner, Repo: repo, Tag: tag, Asset: assetName,
		})
		if pathErr != nil {
			continue
		}
		assetURL := baseURL + assetPath
		exists, size, probeErr := probeAssetExists(ctx, noRedirectClient, assetURL, config.UserAgent)
		if probeErr != nil {
			return nil, probeErr
		}
		if exists {
			matchedAsset = &Asset{Name: assetName, Size: size, DownloadURL: assetURL}
			break
		}
	}
	if matchedAsset == nil {
		return nil, ErrReleaseNotFound
	}

	tagPagePath, err := utils.ResolveAPIPath(systemAPI.RepositoryReleaseTagWebPath, systemAPI.RepositoryReleaseTagPathParams{
		Owner: owner, Repo: repo, Tag: tag,
	})
	if err != nil {
		return nil, err
	}
	release := &Release{
		TagName: tag,
		Name:    tag,
		HTMLURL: baseURL + tagPagePath,
		Assets: []Asset{
			*matchedAsset,
			{Name: checksumName, Size: len(checksumBody), DownloadURL: checksumURL},
		},
	}
	if config.IncludeAtom {
		enrichFromAtomFeed(ctx, config.HTTPClient, baseURL, owner, repo, config.UserAgent, release)
	}
	return release, nil
}

// normalizeBaseURL 职责：校验并裁剪公开站点根地址；使用：ResolveLatest 与 ResolveTag；边界：拒绝空地址或非 http(s) 地址。
func normalizeBaseURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", errors.New("web release base URL is empty")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return "", errors.New("invalid web release base URL")
	}
	return trimmed, nil
}

// cloneWithoutRedirects 职责：构造不跟随 HTTP 重定向的轻量客户端副本；使用：探测 /releases/latest 与附件存在性；边界：不修改原客户端。
func cloneWithoutRedirects(client *http.Client) *http.Client {
	cloned := *client
	cloned.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &cloned
}

// doProbeRequest 职责：发起公开网页探活或清单读取请求；使用：本包全部 HTTP 请求；边界：不附带任何认证头，并剥离错误中的 URL。
func doProbeRequest(ctx context.Context, client *http.Client, method string, endpoint string, userAgent string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(diagnostics.WithoutTransportErrorDetails(ctx), method, endpoint, nil)
	if err != nil {
		return nil, errors.New("invalid web release request URL")
	}
	if userAgent != "" {
		request.Header.Set("User-Agent", userAgent)
	}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, WithoutRequestURL(err)
	}
	return response, nil
}

// probeAssetExists 职责：通过一次不跟随跳转的 HEAD 请求确认附件在托管平台存在；使用：ResolveTag；边界：2xx/3xx 视为存在，404 视为不存在，其它错误向上返回。
func probeAssetExists(ctx context.Context, noRedirectClient *http.Client, assetURL string, userAgent string) (bool, int, error) {
	response, err := doProbeRequest(ctx, noRedirectClient, http.MethodHead, assetURL, userAgent)
	if err != nil {
		return false, 0, err
	}
	if response.StatusCode == http.StatusMethodNotAllowed {
		_ = response.Body.Close()
		request, reqErr := http.NewRequestWithContext(diagnostics.WithoutTransportErrorDetails(ctx), http.MethodGet, assetURL, nil)
		if reqErr != nil {
			return false, 0, errors.New("invalid web release request URL")
		}
		if userAgent != "" {
			request.Header.Set("User-Agent", userAgent)
		}
		request.Header.Set("Range", "bytes=0-0")
		response, err = noRedirectClient.Do(request)
		if err != nil {
			if ctx.Err() != nil {
				return false, 0, ctx.Err()
			}
			return false, 0, WithoutRequestURL(err)
		}
	}
	defer response.Body.Close()

	switch {
	case response.StatusCode == http.StatusNotFound:
		return false, 0, nil
	case response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusBadRequest:
		size := 0
		if response.StatusCode == http.StatusOK && response.ContentLength > 0 {
			size = int(response.ContentLength)
		}
		return true, size, nil
	default:
		return false, 0, fmt.Errorf("probe release asset returned HTTP %d", response.StatusCode)
	}
}

// extractTagFromLocation 职责：从 `/releases/latest` 的 Location 响应头解析发布标签；使用：ResolveLatest；边界：不含 `/releases/tag/` 时返回 false。
func extractTagFromLocation(location string) (string, bool) {
	location = strings.TrimSpace(location)
	if location == "" {
		return "", false
	}
	parsed, err := url.Parse(location)
	if err != nil {
		return "", false
	}
	const marker = "/releases/tag/"
	index := strings.Index(parsed.Path, marker)
	if index < 0 {
		return "", false
	}
	rawTag := strings.Trim(parsed.Path[index+len(marker):], "/")
	if rawTag == "" || strings.Contains(rawTag, "/") {
		return "", false
	}
	tag, err := url.PathUnescape(rawTag)
	if err != nil || strings.TrimSpace(tag) == "" {
		return "", false
	}
	return tag, true
}

// atomFeed 描述 GitHub `/releases.atom` 的最小 XML 结构。
// 职责：只提取条目的链接、标题、更新时间和 HTML 说明正文。
// 使用：enrichFromAtomFeed 解码订阅文档时使用。
// 边界：忽略未用到的命名空间与作者字段。
type atomFeed struct {
	// Entries 职责：承载发布条目列表；使用：按标签匹配目标 Release；边界：顺序以远端为准。
	Entries []atomEntry `xml:"entry"`
}

// atomEntry 描述 GitHub Atom 订阅中的单条发布记录。
// 职责：保存与目标标签关联的展示标题、发布时间与 HTML 更新说明。
// 使用：enrichFromAtomFeed 遍历匹配。
// 边界：不用于解析附件下载地址。
type atomEntry struct {
	// Title 职责：承载发布标题；使用：回填 Release.Name；边界：可能为空。
	Title string `xml:"title"`
	// Updated 职责：承载 RFC3339 发布时间；使用：回填 Release.PublishedAt；边界：解析失败时忽略。
	Updated string `xml:"updated"`
	// Links 职责：承载条目页面链接；使用：定位对应的 `/releases/tag/<tag>`；边界：通常含 rel=alternate。
	Links []atomLink `xml:"link"`
	// Content 职责：承载发布说明正文（HTML）；使用：回填 Release.Body；边界：前端渲染前仍经 DOMPurify 清洗。
	Content string `xml:"content"`
}

// atomLink 描述 Atom 条目的 link 标签属性。
// 职责：提取 href 以精确匹配发布标签。
// 使用：atomEntry 解析。
// 边界：仅读取 href 属性。
type atomLink struct {
	// Href 职责：保存链接地址；使用：extractTagFromLocation 提取标签；边界：可能为空。
	Href string `xml:"href,attr"`
}

// enrichFromAtomFeed 职责：按最佳努力从公开 Atom 订阅补全发布标题、时间与更新说明；使用：GitHub 网页兜底时调用；边界：独立 3 秒短超时，任何失败均静默忽略。
func enrichFromAtomFeed(ctx context.Context, client *http.Client, baseURL string, owner string, repo string, userAgent string, release *Release) {
	if release == nil {
		return
	}
	atomPath, err := utils.ResolveAPIPath(systemAPI.RepositoryReleasesAtomPath, systemAPI.RepositoryReleasePathParams{
		Owner: owner, Repo: repo,
	})
	if err != nil {
		return
	}
	atomCtx, cancel := context.WithTimeout(ctx, atomMetadataTimeout)
	defer cancel()
	response, err := doProbeRequest(atomCtx, client, http.MethodGet, baseURL+atomPath, userAgent)
	if err != nil {
		return
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAtomResponseBytes))
	if err != nil {
		return
	}
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return
	}
	for _, entry := range feed.Entries {
		if !entryMatchesTag(entry, release.TagName) {
			continue
		}
		if title := strings.TrimSpace(entry.Title); title != "" {
			release.Name = title
		}
		if updated, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(entry.Updated)); parseErr == nil {
			release.PublishedAt = updated
		}
		if content := strings.TrimSpace(entry.Content); content != "" {
			release.Body = content
		}
		return
	}
}

// entryMatchesTag 职责：判断 Atom 条目是否对应指定发布标签；使用：enrichFromAtomFeed；边界：优先按链接标签匹配，其次比对标题。
func entryMatchesTag(entry atomEntry, tag string) bool {
	for _, link := range entry.Links {
		if linkTag, ok := extractTagFromLocation(link.Href); ok && linkTag == tag {
			return true
		}
	}
	return strings.TrimSpace(entry.Title) == tag
}
