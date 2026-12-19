package chronicle

// 文件职责：编排星纪同步策略（本地缓存冷却、托管平台并发查询、开发期 Git 引用）。
// 使用：由 service/system/chronicle.go 调用，对外提供 GetCached 与 Sync 两个稳定入口。
// 边界：不直接操作数据库或发送 Wails 事件；网络失败时优先保留本地缓存而非清空已有数据。

import (
	"context"
	"errors"
	"fmt"
	"time"

	systemAPI "DysonSphereBox/apiDefinition/system"
	"DysonSphereBox/core"
)

// 职责：限定线上同步时延；使用：并发收集仓库快照；边界：不影响本地缓存和开发态 Git 回退。
const (
	// chronicleChannelSyncTimeout 职责：限定每个渠道的完整尝试；使用：Smart HTTP、REST 与资料补全共用；边界：父上下文可提前取消。
	chronicleChannelSyncTimeout = 90 * time.Second
	// chroniclePeerGraceTimeout 职责：限制有效快照出现后的比对等待；使用：收集并发结果；边界：失败或落后镜像不触发。
	chroniclePeerGraceTimeout = 12 * time.Second
)

// GetCached 读取本地已落盘的星纪缓存快照。
// 职责：供前端进入页面时先于远端请求快速恢复最近同步结果。
// 使用：ChronicleService.GetCachedChronicle 调用。
// 边界：无缓存时返回 (nil, nil)，由前端回退显示打包期快照。
func GetCached() (*Snapshot, error) {
	return LoadCache()
}

// Sync 执行一次星纪同步并返回主分支快照。
// 职责：非强制刷新且本地缓存仍在冷却期内直接复用缓存，否则并发比对平台快照。
// 使用：ChronicleService.SyncChronicle 在页面打开后台同步或用户手动点击刷新时调用。
// 边界：平台请求均失败后，开发态尝试本地 git，最后回退缓存或打包快照。
// 逻辑流：1. 读取本地缓存 => 2. 非强制且未过期直接返回 => 3. 并发请求托管平台并择优 => 4. 开发态 Git 回退 => 5. 返回快照。
func Sync(ctx context.Context, force bool) (*SyncResult, error) {
	cached, _ := LoadCache()
	devMode := isDevBuild()

	// 已打包正式版在冷却期内复用本地缓存，避免高频切换页面触发 Gitee 限流；
	// 若缓存中存在尚未落盘的头像地址，静默补拉并回写本地缓存，不额外消耗 Gitee API 配额。
	// 开发态未打包时直接拉取主分支，保证本地/远端变更即时可见。
	if !force && !devMode && isCacheFresh(cached, defaultCacheTTL) {
		if HasUnfetchedAvatarURL(cached.Contributors) {
			avatarClient := core.NewHTTPStandardClient(8 * time.Second)
			ResolveMissingContributorAvatars(ctx, avatarClient, cached.Contributors)
			_ = SaveCache(cached)
		}
		return &SyncResult{
			Snapshot: cached,
			Source:   SourceLocalCache,
			Updated:  false,
		}, nil
	}

	prevSHA := ""
	if cached != nil {
		prevSHA = cached.LatestSHA
	}

	channels, remoteErr := systemAPI.RepositoryChannels()
	if remoteErr == nil {
		snapshot, err := fetchRemoteHistory(ctx, channels, cached, LoadPersistedContributors(), newHistorySource)
		remoteErr = err
		if remoteErr == nil {
			_ = SaveCache(snapshot)
			updated := cached == nil || snapshot.LatestSHA != prevSHA || !sameTagRecords(cached.Tags, snapshot.Tags)
			return &SyncResult{
				Snapshot: snapshot,
				Source:   snapshot.Source,
				Updated:  updated,
			}, nil
		}
	}

	if devMode && len(channels) != 0 {
		devSnapshot, gitErr := FetchFromDevGit(ctx, channels[0])
		if gitErr == nil && devSnapshot != nil && !isOlderMirror(cached, devSnapshot) {
			_ = SaveCache(devSnapshot)
			updated := cached == nil || devSnapshot.LatestSHA != prevSHA || !sameTagRecords(cached.Tags, devSnapshot.Tags)
			return &SyncResult{
				Snapshot: devSnapshot,
				Source:   SourceGitRemote,
				Updated:  updated,
				Message:  "开发态已从本地 Git 主分支引用同步",
			}, nil
		}
	}

	if cached != nil {
		return &SyncResult{
			Snapshot: cached,
			Source:   SourceLocalCache,
			Updated:  false,
			Message:  fmt.Sprintf("远端同步暂不可用，已使用本地缓存：%v", remoteErr),
		}, nil
	}

	return &SyncResult{
		Source:  "",
		Updated: false,
		Message: fmt.Sprintf("远端同步暂不可用，已展示内嵌快照：%v", remoteErr),
	}, nil
}

// fetchRemoteHistory 职责：按生产时限选择最新快照；使用：在线同步；边界：已知落后的镜像不覆盖已有快照。
func fetchRemoteHistory(ctx context.Context, channels []systemAPI.RepositoryChannel, cached *Snapshot, existing []ContributorRecord, newSource func(systemAPI.RepositoryChannel) (historySource, error)) (*Snapshot, error) {
	return fetchRemoteHistoryWithTimeouts(ctx, channels, cached, existing, newSource, chronicleChannelSyncTimeout, chroniclePeerGraceTimeout)
}

// 职责：传递单渠道快照或失败；使用：并发历史查询；边界：序号对应原始清单。
type historyOutcome struct {
	// index 职责：记录渠道下标；使用：平局及错误排序；边界：与返回时间无关。
	index int
	// snapshot 职责：保存渠道快照；使用：新旧比较；边界：失败时可以为空。
	snapshot *Snapshot
	// err 职责：保存渠道失败原因；使用：全失败时聚合；边界：落后镜像也按失败处理。
	err error
}

// 职责：在指定时限内并发拉取并择优；使用：星纪同步及单元测试；边界：来源只读取共享缓存和既有贡献者档案。
// 逻辑流：1. 为每个渠道独立限时拉取 => 2. 排除失败和落后镜像 => 3. 比较快照并等待有限宽限 => 4. 返回胜出快照或聚合错误。
func fetchRemoteHistoryWithTimeouts(ctx context.Context, channels []systemAPI.RepositoryChannel, cached *Snapshot, existing []ContributorRecord, newSource func(systemAPI.RepositoryChannel) (historySource, error), channelTimeout, graceTimeout time.Duration) (*Snapshot, error) {
	if len(channels) == 0 {
		return nil, errors.New("没有配置星纪历史渠道")
	}
	peerCtx, cancelPeers := context.WithCancel(ctx)
	defer cancelPeers()
	outcomes := make(chan historyOutcome, len(channels))
	for index, channel := range channels {
		go func() {
			channelCtx, cancel := context.WithTimeout(peerCtx, channelTimeout)
			defer cancel()
			source, err := newSource(channel)
			var snapshot *Snapshot
			if err == nil {
				snapshot, err = source.fetch(channelCtx, cached, existing)
			}
			if err == nil {
				switch {
				case snapshot == nil || snapshot.LatestSHA == "":
					err = errors.New("渠道未返回可用的主分支快照")
				case isOlderMirror(cached, snapshot):
					err = errors.New("镜像还未同步到本地已有提交")
				}
			}
			outcomes <- historyOutcome{index: index, snapshot: snapshot, err: err}
		}()
	}

	failures := make([]error, len(channels))
	var best historyOutcome
	var grace <-chan time.Time
collect:
	for pending := len(channels); pending > 0; pending-- {
		select {
		case outcome := <-outcomes:
			if outcome.err != nil {
				failures[outcome.index] = fmt.Errorf("%s: %w", channels[outcome.index].ID, outcome.err)
				continue
			}
			if best.snapshot == nil && pending > 1 {
				timer := time.NewTimer(graceTimeout)
				defer timer.Stop()
				grace = timer.C
			}
			if best.snapshot == nil || isNewerChronicleSnapshot(outcome.snapshot, best.snapshot, outcome.index, best.index) {
				best = outcome
			}
		case <-grace:
			cancelPeers()
			break collect
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if best.snapshot != nil {
		return best.snapshot, nil
	}
	return nil, errors.Join(failures...)
}

// isOlderMirror 职责：识别落后于缓存的远端历史；使用：缓存替换前；边界：相同 HEAD 仍可同步标签。
func isOlderMirror(cached *Snapshot, candidate *Snapshot) bool {
	if cached == nil || cached.LatestSHA == candidate.LatestSHA {
		return false
	}
	ahead, behind := containsChronicleSHA(candidate, cached.LatestSHA), containsChronicleSHA(cached, candidate.LatestSHA)
	if ahead != behind {
		return behind
	}
	cachedTime, candidateTime := chronicleHeadTime(cached), chronicleHeadTime(candidate)
	return !cachedTime.IsZero() && !candidateTime.IsZero() && candidateTime.Before(cachedTime)
}

// 职责：判断候选快照优先级；使用：并发同步比较两条有效结果；边界：最终平局采用清单顺序。
// 逻辑流：1. 不同 HEAD 先判祖先再比提交时间、历史长度 => 2. 比标签数和历史长度 => 3. 按渠道顺序裁决。
func isNewerChronicleSnapshot(candidate, best *Snapshot, candidateIdx, bestIdx int) bool {
	if candidate.LatestSHA != best.LatestSHA {
		ahead, behind := containsChronicleSHA(candidate, best.LatestSHA), containsChronicleSHA(best, candidate.LatestSHA)
		if ahead != behind {
			return ahead
		}
		candidateTime, bestTime := chronicleHeadTime(candidate), chronicleHeadTime(best)
		if !candidateTime.IsZero() && !bestTime.IsZero() && !candidateTime.Equal(bestTime) {
			return candidateTime.After(bestTime)
		}
		if candidate.TotalCommits != best.TotalCommits {
			return candidate.TotalCommits > best.TotalCommits
		}
	}
	if len(candidate.Tags) != len(best.Tags) {
		return len(candidate.Tags) > len(best.Tags)
	}
	if candidate.TotalCommits != best.TotalCommits {
		return candidate.TotalCommits > best.TotalCommits
	}
	return candidateIdx < bestIdx
}

// 职责：检查快照是否包含目标提交；使用：领先或滞后判定；边界：截断历史可能缺少真实祖先。
func containsChronicleSHA(snapshot *Snapshot, sha string) bool {
	for _, commit := range snapshot.Commits {
		if commit.SHA == sha {
			return true
		}
	}
	return false
}

// 职责：读取快照 HEAD 的提交时间；使用：无法根据祖先判断时比较；边界：缺失 HEAD 时读末条，无法解析返回零值。
func chronicleHeadTime(snapshot *Snapshot) time.Time {
	for _, commit := range snapshot.Commits {
		if commit.SHA == snapshot.LatestSHA {
			parsed, _ := time.Parse(time.RFC3339, commit.Timestamp)
			return parsed
		}
	}
	if len(snapshot.Commits) == 0 {
		return time.Time{}
	}
	parsed, _ := time.Parse(time.RFC3339, snapshot.Commits[len(snapshot.Commits)-1].Timestamp)
	return parsed
}
