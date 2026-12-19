package updater

// 文件职责：检查新版本并准备经过校验的更新文件。
// 使用：系统更新服务调用 PrepareAppUpdate，保存返回的安装准备结果。
// 边界：准备期间不替换当前程序；实际替换由服务在应用退出时交接。

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"

	systemAPI "DysonSphereBox/apiDefinition/system"
	updaterApply "DysonSphereBox/helper/updater/apply"
	updaterClient "DysonSphereBox/helper/updater/client"
	"DysonSphereBox/helper/updater/progress"
	"github.com/Masterminds/semver/v3"
	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// ErrUpdateInProgress 职责：标识下载准备仍在执行；使用：服务和关闭钩子识别忙碌状态；边界：不用于助手交接失败。
var ErrUpdateInProgress = errors.New("更新包正在下载或校验，请完成后再退出")

// 职责：定位发布标签的版本起点；使用：备用渠道兼容更新库可识别的标签前缀；边界：余下文本仍须完整通过语义化版本解析。
var releaseVersionStart = regexp.MustCompile(`\d+\.\d+\.\d+`)

// PrepareAppUpdate 职责：下载并校验用户确认的版本；使用：系统更新服务调用；边界：备用渠道只尝试该版本。
func PrepareAppUpdate(ctx context.Context, channelID string, releaseID string, version string, report progress.Reporter) (*UpdateResult, *updaterApply.PreparedUpdate, error) {
	channels, err := systemAPI.RepositoryChannels()
	if err != nil {
		return nil, nil, err
	}
	return prepareAppUpdate(ctx, channels, channelID, releaseID, version, report, updaterClient.NewSource, selfupdate.ExecutablePath)
}

// versionAwareSource 职责：标识支持按精确语义化版本触发公开直链兜底的更新源；使用：targetReleaseSource 在下载准备与同版本回退时调用；边界：未实现的测试或第三方源自动回退标准 ListReleases。
type versionAwareSource interface {
	// ListReleasesForVersion 职责：列出包含目标版本的发布记录，在 API 受限时直接按目标版本探测公开直链；使用：targetReleaseSource.ListReleases；边界：不降级返回其它版本。
	ListReleasesForVersion(ctx context.Context, repository selfupdate.Repository, version *semver.Version) ([]selfupdate.SourceRelease, error)
}

// targetReleaseSource 职责：将候选限制为用户确认的发布记录或精确语义化版本；使用：下载准备的首选与备用渠道探测；边界：优先按确认 ID 匹配，兼容 API 与公开网页兜底 ID 不一致时的同版本匹配，绝不降级。
type targetReleaseSource struct {
	// Source 职责：提供原始列表与附件；使用：过滤器委托访问；边界：不跨渠道复用缓存。
	selfupdate.Source
	// id 职责：保存首选渠道确认的记录 ID；使用：首选渠道优先匹配；边界：备用渠道为 0。
	id int64
	// version 职责：保存确认的目标语义化版本；使用：精确匹配标签及触发公开直链兜底；边界：保留构建元数据以区分不同产物。
	version *semver.Version
}

// ListReleases 职责：读取并筛选用户确认的发布记录；使用：更新库定位目标资产与校验清单；边界：草稿、预发布和平台适配仍由更新库判断。
// 逻辑流：1. 优先调用支持精确版本兜底的列表接口 => 2. 首选渠道按确认 ID 匹配 => 3. 未命中 ID 或备用渠道时按精确语义化版本匹配。
func (selection targetReleaseSource) ListReleases(ctx context.Context, repository selfupdate.Repository) ([]selfupdate.SourceRelease, error) {
	var (
		releases []selfupdate.SourceRelease
		err      error
	)
	if aware, ok := selection.Source.(versionAwareSource); ok && selection.version != nil {
		releases, err = aware.ListReleasesForVersion(ctx, repository, selection.version)
	} else {
		releases, err = selection.Source.ListReleases(ctx, repository)
	}
	if err != nil {
		return nil, err
	}
	if selection.id != 0 {
		for _, release := range releases {
			if release != nil && release.GetID() == selection.id {
				return []selfupdate.SourceRelease{release}, nil
			}
		}
	}
	matches := make([]selfupdate.SourceRelease, 0, 1)
	for _, release := range releases {
		if release == nil {
			continue
		}
		name := release.GetTagName()
		start := releaseVersionStart.FindStringIndex(name)
		if start == nil {
			continue
		}
		tag, parseErr := semver.NewVersion(name[start[0]:])
		if parseErr == nil && tag.Equal(selection.version) && tag.Metadata() == selection.version.Metadata() {
			matches = append(matches, release)
		}
	}
	return matches, nil
}

// rangeDownloadSource 职责：标识支持按字节偏移续传的底层更新源；使用：targetReleaseSource 透传 HTTP Range 续传请求；边界：未实现时仅允许从 0 下载。
type rangeDownloadSource interface {
	// DownloadReleaseAssetFrom 职责：从指定偏移下载附件流；使用：targetReleaseSource 委托；边界：由底层渠道负责附加 Range 头。
	DownloadReleaseAssetFrom(ctx context.Context, release *selfupdate.Release, assetID int64, offset int64) (io.ReadCloser, error)
}

// DownloadReleaseAssetFrom 职责：将按字节偏移续传的下载请求透传给底层渠道源；使用：apply.PrepareRelease 执行 HTTP Range 断点续传时调用；边界：底层源不支持 Range 且 offset>0 时返回明确错误。
func (selection targetReleaseSource) DownloadReleaseAssetFrom(ctx context.Context, release *selfupdate.Release, assetID int64, offset int64) (io.ReadCloser, error) {
	if rangeSrc, ok := selection.Source.(rangeDownloadSource); ok {
		return rangeSrc.DownloadReleaseAssetFrom(ctx, release, assetID, offset)
	}
	if offset > 0 {
		return nil, errors.New("update source does not support range resume")
	}
	return selection.Source.DownloadReleaseAsset(ctx, release, assetID)
}

// 职责：依次准备首选和同版本镜像资产；使用：应用更新与本地测试；边界：有备用渠道时采用紧凑停滞阈值快速切源，末位渠道放宽停滞宽容与断点续传预算。
// 逻辑流：1. 验证确认参数 => 2. 首选渠道查找并前置拉取校验清单后下载 => 3. 首选失败后重置进度并按精确版本转接备用渠道 => 4. 下载校验并合并展示元数据返回实际来源或聚合错误。
func prepareAppUpdate(ctx context.Context, channels []systemAPI.RepositoryChannel, channelID, releaseID, version string, report progress.Reporter, newSource sourceFactory, executablePath func() (string, error)) (*UpdateResult, *updaterApply.PreparedUpdate, error) {
	id, parseErr := strconv.ParseInt(releaseID, 10, 64)
	target, versionErr := semver.NewVersion(version)
	if channelID == "" || versionErr != nil || parseErr != nil || id == 0 {
		return nil, nil, errors.New("请先检查并确认要下载的更新版本")
	}
	var selected systemAPI.RepositoryChannel
	for _, channel := range channels {
		if channel.ID == channelID {
			selected = channel
			break
		}
	}
	if selected.ID == "" {
		return nil, nil, fmt.Errorf("未知更新渠道 %q", channelID)
	}
	attempts := []systemAPI.RepositoryChannel{selected}
	for _, channel := range channels {
		if channel.ID != selected.ID {
			attempts = append(attempts, channel)
		}
	}

	var (
		failures        []error
		primaryCheck    *CheckResult
		progressEmitted bool
	)
	trackedReport := report
	if report != nil {
		trackedReport = func(snapshot progress.Snapshot) {
			progressEmitted = true
			report(snapshot)
		}
	}
	for index, channel := range attempts {
		if ctx.Err() != nil {
			failures = append(failures, ctx.Err())
			break
		}
		if index > 0 && progressEmitted && report != nil {
			report(progress.Snapshot{Stage: "downloading", DownloadedBytes: 0, TotalBytes: 0})
		}
		matchID := int64(0)
		if index == 0 {
			matchID = id
		}
		attemptFactory := func(channelName string) (selfupdate.Source, error) {
			source, err := newSource(channelName)
			if err != nil {
				return nil, err
			}
			return targetReleaseSource{Source: source, id: matchID, version: target}, nil
		}
		release, source, err := detectRelease(ctx, channel, attemptFactory)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if release == nil || release.Version() != version {
			failures = append(failures, fmt.Errorf("%s 上的版本 %s 已不可用", channel.ID, version))
			continue
		}
		check := buildCheckResult(channel.ID, release)
		if index == 0 {
			copied := *check
			primaryCheck = &copied
		} else {
			mergeCheckDisplayMetadata(check, primaryCheck)
		}
		if !check.HasUpdate {
			return &UpdateResult{TargetVersion: version, Message: "当前已经是最新版本。", Check: *check}, nil, nil
		}
		path, err := executablePath()
		if err != nil {
			return nil, nil, fmt.Errorf("resolve executable path: %w", err)
		}
		isLastChannel := index == len(attempts)-1
		stallTimeout := appUpdateDownloadStallTimeout
		resumeRetries := appUpdateFallbackResumeRetries
		maxTotalResumes := appUpdateFallbackMaxResumes
		if isLastChannel {
			stallTimeout = appUpdateFinalChannelStallTimeout
			resumeRetries = appUpdateFinalResumeRetries
			maxTotalResumes = appUpdateFinalMaxResumes
		}
		prepared, err := updaterApply.PrepareRelease(ctx, source, release, path, updaterApply.Config{
			CommandName:       appUpdateCommand,
			ChecksumName:      appUpdateChecksum,
			DownloadProgress:  trackedReport,
			ValidationTimeout: appUpdateValidationTimeout,
			ReadStallTimeout:  stallTimeout,
			ResumeRetries:     resumeRetries,
			MaxTotalResumes:   maxTotalResumes,
			RetryBaseDelay:    appUpdateResumeBaseDelay,
			AllowInitialRetry: isLastChannel,
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("%s 准备更新失败: %w", channel.ID, err))
			continue
		}
		return &UpdateResult{
			Prepared: true, TargetVersion: release.Version(),
			Message: "更新包已下载并校验，5 秒后将自动退出安装并重新打开应用。", Check: *check,
		}, prepared, nil
	}
	return nil, nil, fmt.Errorf("无法准备版本 %s 的更新：%w", version, errors.Join(failures...))
}
