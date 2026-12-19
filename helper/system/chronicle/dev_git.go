package chronicle

// 文件职责：在未打包的开发环境中，作为 Gitee 匿名 API 限流或离线时的兜底，直接通过本地 git 读取 origin/master 提交与标签。
// 使用：SyncSnapshot 仅在 isDevBuild() 为 true 且 Gitee Open API v5 不可用时调用。
// 边界：已注入正式版本号的打包发行版绝不调用外部 git 命令；执行 fetch 时禁止交互式认证弹窗并设严格超时。

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	systemAPI "DysonSphereBox/apiDefinition/system"
	"DysonSphereBox/core"
)

const (
	devGitFetchTimeout = 6 * time.Second
	devGitLogTimeout   = 5 * time.Second
	devGitMaxCommits   = 500
)

// isDevBuild 判断当前是否处于未注入正式版本号的开发态运行。
// 职责：区分「没打包的 wails dev」与「已打包的正式发行版」。
// 使用：SyncSnapshot 决定是否启用本地 git origin/master 兜底时调用。
// 边界：core.Version 默认为 v0.0.0（或 dev），发布构建由 -ldflags 注入正式语义版本号。
func isDevBuild() bool {
	ver := strings.TrimSpace(core.Version)
	return ver == "" || ver == "v0.0.0" || ver == "dev"
}

// FetchFromDevGit 从当前开发仓库读取 Gitee 远端主分支（origin/master）提交与标签。
// 职责：开发期在允许联网时先静默尝试 git fetch origin master --tags，再解析完整提交历史与已合入标签。
// 使用：仅在开发态运行且 Gitee Open API v5 限流/失败时调用。
// 边界：若不在 git 工作树内返回错误；fetch 失败不阻塞读取本地已同步的 origin/master 引用。
func FetchFromDevGit(ctx context.Context, channel systemAPI.RepositoryChannel) (*Snapshot, error) {
	repoRoot, ok := findGitRepoRoot()
	if !ok {
		return nil, fmt.Errorf("git repository not found in workspace")
	}

	fetchCtx, cancel := context.WithTimeout(ctx, devGitFetchTimeout)
	_, _ = runGit(fetchCtx, repoRoot, "fetch", "origin", channel.Branch, "--tags", "--quiet")
	cancel()

	ref := "origin/" + channel.Branch
	checkCtx, checkCancel := context.WithTimeout(ctx, devGitLogTimeout)
	if _, err := runGit(checkCtx, repoRoot, "rev-parse", "--verify", "--quiet", ref); err != nil {
		ref = channel.Branch
	}
	checkCancel()

	logCtx, logCancel := context.WithTimeout(ctx, devGitLogTimeout)
	defer logCancel()

	// 字段分隔符采用不可见 ASCII 分隔符（0x1f / 0x1e），安全承载任意中英文与多行提交正文。
	logOut, err := runGit(
		logCtx,
		repoRoot,
		"log",
		ref,
		fmt.Sprintf("--max-count=%d", devGitMaxCommits),
		"--reverse",
		"--format=%H%x1f%aI%x1f%an%x1f%ae%x1f%P%x1f%s%x1f%b%x1e",
	)
	if err != nil {
		return nil, fmt.Errorf("git log %s: %w", ref, err)
	}

	commits := make([]CommitRecord, 0, 180)
	commitDateBySHA := make(map[string]string, 180)
	for _, entry := range strings.Split(logOut, "\x1e") {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		fields := strings.Split(trimmed, "\x1f")
		if len(fields) < 6 {
			continue
		}
		sha := strings.TrimSpace(fields[0])
		ts := strings.TrimSpace(fields[1])
		if sha == "" {
			continue
		}
		dateOnly := extractDateOnly(ts)
		commitDateBySHA[sha] = dateOnly

		parents := strings.Fields(strings.TrimSpace(fields[4]))
		body := ""
		if len(fields) > 6 {
			body = strings.TrimSpace(fields[6])
		}
		commits = append(commits, CommitRecord{
			SHA:         sha,
			Date:        dateOnly,
			Timestamp:   ts,
			AuthorName:  strings.TrimSpace(fields[2]),
			AuthorEmail: strings.TrimSpace(fields[3]),
			Subject:     strings.TrimSpace(fields[5]),
			Body:        body,
			ParentCount: len(parents),
		})
	}

	if len(commits) == 0 {
		return nil, fmt.Errorf("git log %s returned empty history", ref)
	}

	tagCtx, tagCancel := context.WithTimeout(ctx, devGitLogTimeout)
	defer tagCancel()
	tagOut, _ := runGit(
		tagCtx,
		repoRoot,
		"tag",
		"--merged",
		ref,
		"--format=%(refname:short)%09%(creatordate:short)%09%(*objectname)%09%(objectname)",
	)

	tags := make([]TagRecord, 0, 32)
	for _, line := range strings.Split(tagOut, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 4 {
			continue
		}
		name := strings.TrimSpace(cols[0])
		targetSHA := strings.TrimSpace(cols[2])
		if targetSHA == "" {
			targetSHA = strings.TrimSpace(cols[3])
		}
		if name == "" || targetSHA == "" {
			continue
		}
		dateOnly, ok := commitDateBySHA[targetSHA]
		if !ok {
			continue
		}
		if dateOnly == "" {
			dateOnly = strings.TrimSpace(cols[1])
		}
		tags = append(tags, TagRecord{
			Name: name,
			SHA:  targetSHA,
			Date: dateOnly,
		})
	}

	sort.SliceStable(tags, func(i, j int) bool {
		if tags[i].Date != tags[j].Date {
			return tags[i].Date < tags[j].Date
		}
		return tags[i].Name < tags[j].Name
	})

	contributors := BuildContributors(commits, LoadPersistedContributors())
	avatarClient := core.NewHTTPStandardClient(8 * time.Second)
	ResolveMissingContributorAvatars(ctx, avatarClient, contributors)

	return &Snapshot{
		Owner:        channel.Owner,
		Repo:         channel.Repo,
		Branch:       channel.Branch,
		Source:       SourceGitRemote,
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		LatestSHA:    commits[len(commits)-1].SHA,
		TotalCommits: len(commits),
		Commits:      commits,
		Tags:         tags,
		Contributors: contributors,
	}, nil
}

func findGitRepoRoot() (string, bool) {
	candidates := make([]string, 0, 2)
	if wd, err := os.Getwd(); err == nil && wd != "" {
		candidates = append(candidates, wd)
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		candidates = append(candidates, filepath.Dir(exe))
	}

	for _, start := range candidates {
		dir := start
		for depth := 0; depth < 6; depth++ {
			if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
				return dir, true
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", false
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
