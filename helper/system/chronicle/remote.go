package chronicle

// 文件职责：将托管平台的提交、标签和用户资料适配为星纪快照。
// 使用：Sync 按仓库清单尝试在线来源。
// 边界：适配器负责平台鉴权与数据读取，缓存和回退由同步流程处理。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	systemAPI "DysonSphereBox/apiDefinition/system"
	"DysonSphereBox/core"
	"DysonSphereBox/utils"
)

const (
	// remoteRequestTimeout 职责：限制单次 REST API 请求耗时；使用：历史和头像客户端；边界：不作为整个渠道同步时限。
	remoteRequestTimeout = 30 * time.Second
	// remotePerPage 职责：统一读取页大小；使用：提交和标签列表；边界：匹配两平台最大页大小。
	remotePerPage = 100
	// remoteMaxCommitPages 职责：限制提交历史请求次数；使用：提交列表；边界：与构建快照上限一致。
	remoteMaxCommitPages = 5
)

// historySource 职责：抽象线上历史获取；使用：Sync 并发调用；边界：已有快照和贡献者入参仅供读取。
type historySource interface {
	// 职责：生成可持久化快照；使用：渠道查询协程；边界：增量合并分配独立的可写数据。
	fetch(context.Context, *Snapshot, []ContributorRecord) (*Snapshot, error)
}

// channelHistorySource 组合单渠道的 Git Smart HTTP 优先策略与 REST API 兜底能力。
// 职责：优先使用不消耗 REST 配额的无树 Git Smart HTTP 同步主分支，不可用时自动降级到平台 REST API。
// 使用：newHistorySource 为每个仓库渠道构造并返回该组合适配器。
// 边界：两套通道均失败时合并错误，由上层等待其他渠道或回退缓存。
type channelHistorySource struct {
	// api 职责：保存当前渠道的 REST API 适配器与仓库元数据；使用：Smart HTTP 失败时兜底调用；边界：单渠道专用。
	api *remoteAPI
}

// fetch 职责：按「Git Smart HTTP -> 平台 REST API」顺序同步当前渠道主分支快照；使用：fetchRemoteHistory 调用；边界：两种方式均不产出截断历史。
func (s *channelHistorySource) fetch(ctx context.Context, cached *Snapshot, existing []ContributorRecord) (*Snapshot, error) {
	snapshot, gitErr := fetchChannelViaGitSmartHTTP(ctx, s.api.channel, cached, existing)
	if gitErr == nil && snapshot != nil {
		return snapshot, nil
	}
	apiSnapshot, apiErr := s.api.fetch(ctx, cached, existing)
	if apiErr == nil && apiSnapshot != nil {
		return apiSnapshot, nil
	}
	return nil, errors.Join(fmt.Errorf("git-http: %w", gitErr), fmt.Errorf("rest-api: %w", apiErr))
}

// remoteAPI 职责：适配两平台兼容的 REST 响应；使用：加载提交、标签和资料；边界：一次同步使用一个仓库。
type remoteAPI struct {
	// channel 职责：确定仓库和分支；使用：拼接路径与快照元数据；边界：来自内嵌清单。
	channel systemAPI.RepositoryChannel
	// baseURL 职责：保存 API 根地址；使用：所有 JSON 请求；边界：不用于第三方头像下载。
	baseURL string
	// profileHost 职责：标识贡献者主页域名；使用：资料补全；边界：只查询当前平台身份。
	profileHost string
	// authorize 职责：应用平台请求头和凭据；使用：发送 API 请求前；边界：仅应用到当前平台 API。
	authorize func(*http.Request)
	// client 职责：执行 HTTP 请求；使用：历史和公开资料；边界：遵循请求上下文与超时。
	client *http.Client
}

// newHistorySource 职责：选择仓库适配器；使用：在线同步遍历渠道时调用；边界：未知渠道返回明确错误。
func newHistorySource(channel systemAPI.RepositoryChannel) (historySource, error) {
	api := remoteAPI{channel: channel, client: core.NewHTTPStandardClient(remoteRequestTimeout)}
	switch channel.ID {
	case systemAPI.RepositoryGitee:
		api.baseURL = systemAPI.GiteeAPIBaseURL
		api.profileHost = "gitee.com"
		token := strings.TrimSpace(os.Getenv("GITEE_TOKEN"))
		api.authorize = func(req *http.Request) {
			if token != "" {
				query := req.URL.Query()
				query.Set("access_token", token)
				req.URL.RawQuery = query.Encode()
			}
		}
	case systemAPI.RepositoryGitHub:
		api.baseURL = systemAPI.GitHubAPIBaseURL
		api.profileHost = "github.com"
		token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
		api.authorize = func(req *http.Request) {
			req.Header.Set("Accept", "application/vnd.github+json")
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
		}
	default:
		return nil, fmt.Errorf("unsupported chronicle source %q", channel.ID)
	}
	return &channelHistorySource{api: &api}, nil
}

// fetch 职责：把平台 REST API 历史映射成单个仓库快照，命中既有缓存 HEAD 时提前终止分页并增量合并；使用：Smart HTTP 不可用时的兜底同步；边界：任意分页失败即中止返回错误，绝不产出截断快照。
// 逻辑流：1. 分页读取提交（遇既有 HEAD 提前结束） => 2. 读取标签 => 3. 增量合并既有完整提交并规范化 => 4. 补全该平台的贡献者资料和头像。
func (api *remoteAPI) fetch(ctx context.Context, cached *Snapshot, existing []ContributorRecord) (*Snapshot, error) {
	params := systemAPI.ChronicleRepoPathParams{Owner: api.channel.Owner, Repo: api.channel.Repo}
	commitsPath, err := utils.ResolveAPIPath(systemAPI.ChronicleRepoCommitsPath, params)
	if err != nil {
		return nil, err
	}
	tagsPath, err := utils.ResolveAPIPath(systemAPI.ChronicleRepoTagsPath, params)
	if err != nil {
		return nil, err
	}

	knownHead := ""
	if cached != nil && len(cached.Commits) > 0 {
		knownHead = strings.TrimSpace(cached.LatestSHA)
	}
	matchedKnownHead := false

	rawCommits := make([]systemAPI.ChronicleCommitResponse, 0, remotePerPage*2)
	query := url.Values{"sha": {api.channel.Branch}, "per_page": {strconv.Itoa(remotePerPage)}}
	for page := 1; page <= remoteMaxCommitPages; page++ {
		query.Set("page", strconv.Itoa(page))
		var batch []systemAPI.ChronicleCommitResponse
		if err := api.getJSON(ctx, commitsPath+"?"+query.Encode(), &batch); err != nil {
			return nil, err
		}
		rawCommits = append(rawCommits, batch...)
		if knownHead != "" {
			for _, item := range batch {
				if strings.TrimSpace(item.SHA) == knownHead {
					matchedKnownHead = true
					break
				}
			}
			if matchedKnownHead {
				break
			}
		}
		if len(batch) < remotePerPage {
			break
		}
	}
	if len(rawCommits) == 0 {
		return nil, fmt.Errorf("%s commits returned empty list", api.channel.Branch)
	}

	// 标签列表请求失败时保留缓存标签，不丢弃已成功拉取的提交历史。
	tagQuery := url.Values{"per_page": {strconv.Itoa(remotePerPage)}}
	var rawTags []systemAPI.ChronicleTagResponse
	tagsErr := api.getJSON(ctx, tagsPath+"?"+tagQuery.Encode(), &rawTags)
	var baseCommits []CommitRecord
	if matchedKnownHead && cached != nil {
		baseCommits = cached.Commits
	}
	var fallbackTags []TagRecord
	if tagsErr != nil && cached != nil {
		fallbackTags = cached.Tags
	}
	snapshot := api.buildSnapshot(rawCommits, baseCommits, rawTags, fallbackTags, existing)
	if len(snapshot.Commits) == 0 {
		return nil, fmt.Errorf("%s commits contained no valid SHA", api.channel.Branch)
	}
	enrichContributors(ctx, api, snapshot.Contributors)
	return snapshot, nil
}

// getJSON 职责：读取平台 API 的 JSON；使用：历史与资料请求；边界：错误不暴露含令牌的请求地址。
func (api *remoteAPI) getJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("create chronicle request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "DysonSphereBox-Chronicle")
	api.authorize(req)

	resp, err := api.client.Do(req)
	if err != nil {
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			err = requestErr.Err
		}
		return fmt.Errorf("request chronicle API: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("chronicle API returned %s", resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode chronicle API response: %w", err)
	}
	return nil
}

// buildSnapshot 职责：转换两个平台的兼容响应并与增量基线提交去重合并；使用：远端 REST API 适配器；边界：只保留能关联到当前提交集的标签。
func (api *remoteAPI) buildSnapshot(
	rawCommits []systemAPI.ChronicleCommitResponse,
	baseCommits []CommitRecord,
	rawTags []systemAPI.ChronicleTagResponse,
	fallbackTags []TagRecord,
	existingContributors []ContributorRecord,
) *Snapshot {
	commits := make([]CommitRecord, 0, len(rawCommits)+len(baseCommits))
	commitDateBySHA := make(map[string]string, len(rawCommits)+len(baseCommits))
	seen := make(map[string]struct{}, len(rawCommits)+len(baseCommits))
	latestSHA := ""

	for _, item := range rawCommits {
		sha := strings.TrimSpace(item.SHA)
		if sha == "" {
			continue
		}
		if _, dup := seen[sha]; dup {
			continue
		}
		seen[sha] = struct{}{}
		if latestSHA == "" {
			latestSHA = sha
		}

		ts := strings.TrimSpace(item.Commit.Author.Date)
		if ts == "" {
			ts = strings.TrimSpace(item.Commit.Committer.Date)
		}
		dateOnly := extractDateOnly(ts)
		commitDateBySHA[sha] = dateOnly

		subject, body := splitCommitMessage(item.Commit.Message)
		record := CommitRecord{
			SHA:         sha,
			Date:        dateOnly,
			Timestamp:   ts,
			AuthorName:  strings.TrimSpace(item.Commit.Author.Name),
			AuthorEmail: strings.TrimSpace(item.Commit.Author.Email),
			Subject:     subject,
			Body:        body,
			ParentCount: len(item.Parents),
		}
		if item.Author != nil {
			record.AuthorLogin = strings.TrimSpace(item.Author.Login)
			if record.AuthorName == "" {
				record.AuthorName = strings.TrimSpace(item.Author.Name)
			}
			record.AuthorAvatar = strings.TrimSpace(item.Author.AvatarURL)
			record.AuthorURL = strings.TrimSpace(item.Author.HTMLURL)
			if record.AuthorURL == "" && record.AuthorLogin != "" {
				record.AuthorURL = "https://" + api.profileHost + "/" + url.PathEscape(record.AuthorLogin)
			}
		}
		commits = append(commits, record)
	}

	for _, old := range baseCommits {
		sha := strings.TrimSpace(old.SHA)
		if sha == "" {
			continue
		}
		if _, dup := seen[sha]; dup {
			continue
		}
		seen[sha] = struct{}{}
		commitDateBySHA[sha] = old.Date
		commits = append(commits, old)
	}

	// 展示使用时间升序，HEAD 保留远端提交列表首项以便判断镜像是否滞后。
	sort.SliceStable(commits, func(i, j int) bool {
		return compareCommitTimeAsc(commits[i], commits[j])
	})

	tags := make([]TagRecord, 0, len(rawTags))
	for _, item := range rawTags {
		name := strings.TrimSpace(item.Name)
		sha := strings.TrimSpace(item.Commit.SHA)
		if name == "" || sha == "" {
			continue
		}
		// 仅保留落在主分支提交集里的标签，避免混入未合入的实验标签。
		dateOnly, inBranch := commitDateBySHA[sha]
		if !inBranch {
			continue
		}
		if !item.Commit.Date.IsZero() && dateOnly == "" {
			dateOnly = item.Commit.Date.Format("2006-01-02")
		}
		tags = append(tags, TagRecord{
			Name: name,
			SHA:  sha,
			Date: dateOnly,
		})
	}
	if len(tags) == 0 && len(fallbackTags) > 0 {
		for _, tag := range fallbackTags {
			if _, inBranch := commitDateBySHA[tag.SHA]; inBranch {
				tags = append(tags, tag)
			}
		}
	}

	sort.SliceStable(tags, func(i, j int) bool {
		if tags[i].Date != tags[j].Date {
			return tags[i].Date < tags[j].Date
		}
		return tags[i].Name < tags[j].Name
	})

	return &Snapshot{
		Owner:        api.channel.Owner,
		Repo:         api.channel.Repo,
		Branch:       api.channel.Branch,
		Source:       api.channel.ID + "-api",
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		LatestSHA:    latestSHA,
		TotalCommits: len(commits),
		Commits:      commits,
		Tags:         tags,
		Contributors: BuildContributors(commits, existingContributors),
	}
}

func extractDateOnly(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 10 {
		if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
			return parsed.Format("2006-01-02")
		}
		return trimmed[:10]
	}
	return trimmed
}

func splitCommitMessage(message string) (string, string) {
	normalized := strings.ReplaceAll(strings.TrimSpace(message), "\r\n", "\n")
	if normalized == "" {
		return "", ""
	}
	parts := strings.SplitN(normalized, "\n", 2)
	subject := strings.TrimSpace(parts[0])
	body := ""
	if len(parts) > 1 {
		body = strings.TrimSpace(parts[1])
	}
	return subject, body
}
