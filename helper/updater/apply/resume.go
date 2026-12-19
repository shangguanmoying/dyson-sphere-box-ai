package apply

// 文件职责：实现支持 HTTP Range 206 断点续传、200 安全重下与停滞恢复的流式资产下载器。
// 使用：PrepareRelease 调用 downloadAssetToFile 将主更新包流式落盘并单遍计算 SHA256。
// 边界：只负责主更新包传输与续传重试，不下载校验清单、不解压归档、不替换可执行文件。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"DysonSphereBox/helper/updater/progress"
	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// 断点续传常量组控制续传进展判定、退避封顶与非 Range 源重下上限。
// 职责：既能让 300MB/3GB 大包体扛住外网反复断流，又避免异常服务端引发无限重下。
// 使用：由 downloadAssetToFile 读取。
// 边界：不限制正常持续下载的整体时长。
const (
	// minResumeProgressBytes 职责：判定一次续传是否取得有效进展的字节门槛（64KB）；使用：达到后清零连续失败计数；边界：避免仅收到几个字节就无限重置失败计数。
	minResumeProgressBytes int64 = 64 * 1024
	// defaultRetryBaseDelay 职责：未显式配置时的默认续传初始退避间隔；使用：downloadAssetToFile；边界：指数增长后受 maxRetryDelay 封顶。
	defaultRetryBaseDelay = 1 * time.Second
	// maxRetryDelay 职责：限制单次续传重试前的最大等待时间；使用：backoffDuration；边界：避免弱网下退避等待过久。
	maxRetryDelay = 8 * time.Second
	// maxFullRestarts 职责：限制不支持 HTTP Range（返回 200 OK）的源在单次准备中从 0 截断重下的最大次数；使用：downloadAssetToFile；边界：防止非 Range 源持续断流导致反复重下。
	maxFullRestarts = 2
)

// rangeDownloadSource 职责：标识支持按字节偏移发起 HTTP Range 下载的更新源；使用：downloadAssetToFile 在 offset>0 时调用；边界：未实现时优雅退化为标准整包下载。
type rangeDownloadSource interface {
	// DownloadReleaseAssetFrom 职责：从 offset 字节处下载附件流；使用：断点续传重试；边界：服务器不支持 Range 时应如实返回 200 状态码。
	DownloadReleaseAssetFrom(ctx context.Context, release *selfupdate.Release, assetID int64, offset int64) (io.ReadCloser, error)
}

// downloadResponseMeta 职责：识别下载流附带的 HTTP 状态码、Content-Range 与响应长度；使用：downloadAssetToFile 校验 206 续传与 200 重下；边界：未实现时按普通流处理。
type downloadResponseMeta interface {
	// ContentLength 职责：返回当前响应体的声明长度；使用：计算完整文件总大小；边界：未知时返回负数。
	ContentLength() int64
	// StatusCode 职责：返回最终 HTTP 状态码（200 或 206）；使用：判断是否命中断点续传；边界：未设置时视为 200。
	StatusCode() int
	// ContentRange 职责：返回 HTTP Content-Range 响应头；使用：严格校验 206 起始偏移与文件总长；边界：200 响应为空串。
	ContentRange() string
}

// localWriteError 职责：区分本地磁盘写入故障与远端网络故障；使用：diskAndHashWriter 包装磁盘错误，downloadAssetToFile 遇到后立即终止而不重试；边界：仅包装本地文件 Write 错误。
type localWriteError struct {
	// err 职责：保存底层磁盘写入错误；使用：错误展示与 Unwrap；边界：非空。
	err error
}

// Error 职责：输出本地磁盘写入失败文本；使用：错误日志与上层提示；边界：保留原始错误说明。
func (err *localWriteError) Error() string {
	return fmt.Sprintf("write local download file: %v", err.err)
}

// Unwrap 职责：暴露底层磁盘错误以便 errors.Is/As 判断；使用：标准错误链解包；边界：原样返回内部 err。
func (err *localWriteError) Unwrap() error {
	return err.err
}

// diskAndHashWriter 职责：将每块已落盘字节同步送入 SHA256 计算器；使用：确保任意中断时刻磁盘字节数与已哈希字节数严格一致；边界：本地写入失败立即返回 localWriteError。
type diskAndHashWriter struct {
	// file 职责：承载流式落盘的临时文件；使用：顺序追加写入；边界：由调用方负责创建、截断与关闭。
	file *os.File
	// hasher 职责：单遍计算已落盘字节的 SHA256；使用：每次写入成功后同步更新；边界：截断重下时必须同步 Reset。
	hasher hash.Hash
}

// Write 职责：先写磁盘再把实际写入的字节送入哈希器；使用：progress.Tracker.CopyFrom；边界：保证 hasher 与文件内容绝对一致。
func (writer *diskAndHashWriter) Write(chunk []byte) (int, error) {
	n, err := writer.file.Write(chunk)
	if n > 0 {
		_, _ = writer.hasher.Write(chunk[:n])
	}
	if err != nil {
		return n, &localWriteError{err: err}
	}
	return n, nil
}

// downloadAssetToFile 将主更新包流式下载到同卷临时文件，同步计算 SHA256，并在网络中断或停滞时按 HTTP Range 自动续传。
// 职责：以恒定 ~64KB 内存下载任意大小更新包（70MB/300MB/3GB），对支持 206 的外网源无缝续传，对忽略 Range 返回 200 的源安全截断重下。
// 使用：PrepareRelease 在校验清单前置拉取成功后调用。
// 边界：本地磁盘错误、上下文取消与 HTTP 4xx 永久错误绝不重试；有备用源时首字节失败（offset=0）立即返回以便秒切备用源。
// 逻辑流：1. 发起首段或 Range 续传请求 => 2. 校验 206 Content-Range 或处理 200 安全重下 => 3. 挂接停滞看门狗并流式落盘与哈希 => 4. 中断时按进展与预算退避续传，完整后切入 verifying 返回总字节与 SHA256。
func downloadAssetToFile(ctx context.Context, source selfupdate.Source, release *selfupdate.Release, downloadFile *os.File, config Config) (int64, string, error) {
	expectedTotal := int64(release.AssetByteSize)
	tracker := progress.NewTracker(expectedTotal, config.DownloadProgress)
	hasher := sha256.New()
	writer := &diskAndHashWriter{file: downloadFile, hasher: hasher}

	rangeSrc, supportsRange := source.(rangeDownloadSource)
	maxConsecutive := config.ResumeRetries
	maxTotalResumes := config.MaxTotalResumes
	if maxTotalResumes <= 0 {
		maxTotalResumes = maxConsecutive
	}
	baseDelay := config.RetryBaseDelay
	if baseDelay <= 0 {
		baseDelay = defaultRetryBaseDelay
	}

	var (
		offset              int64
		consecutiveFailures int
		totalResumes        int
		fullRestarts        int
	)

	for {
		if expectedTotal > 0 && offset >= expectedTotal {
			tracker.MarkVerifying()
			return offset, hex.EncodeToString(hasher.Sum(nil)), nil
		}

		streamCtx, cancelStream := context.WithCancel(ctx)
		var (
			rawReader io.ReadCloser
			openErr   error
		)
		if offset > 0 && supportsRange {
			rawReader, openErr = rangeSrc.DownloadReleaseAssetFrom(streamCtx, release, release.AssetID, offset)
		} else {
			rawReader, openErr = source.DownloadReleaseAsset(streamCtx, release, release.AssetID)
		}
		if openErr != nil {
			cancelStream()
			if shouldRetryAttempt(ctx, openErr, offset, supportsRange, config.AllowInitialRetry, consecutiveFailures, totalResumes, maxConsecutive, maxTotalResumes) {
				consecutiveFailures++
				if offset > 0 {
					totalResumes++
				}
				if err := sleepWithContext(ctx, backoffDuration(baseDelay, consecutiveFailures)); err != nil {
					return 0, "", err
				}
				continue
			}
			return 0, "", fmt.Errorf("download release asset %q: %w", release.AssetName, openErr)
		}

		metaStatus, metaRange, metaLength := readResponseMeta(rawReader)
		if offset > 0 {
			if metaStatus == http.StatusPartialContent {
				rangeStart, rangeEnd, rangeTotal, ok := parseContentRange(metaRange)
				if !ok || rangeStart != offset || rangeEnd < rangeStart || (rangeTotal > 0 && expectedTotal > 0 && rangeTotal != expectedTotal) {
					_ = rawReader.Close()
					cancelStream()
					return 0, "", fmt.Errorf("download release asset %q: invalid Content-Range %q for offset %d", release.AssetName, metaRange, offset)
				}
				if rangeTotal > 0 {
					expectedTotal = rangeTotal
				} else if metaLength > 0 {
					expectedTotal = offset + metaLength
				}
				tracker.SetTotal(expectedTotal)
			} else {
				// 远端忽略 Range 头返回 200 OK（例如 Gitee CDN）：必须安全截断并清零哈希后从头写入，绝不直接追加。
				fullRestarts++
				if fullRestarts > maxFullRestarts {
					_ = rawReader.Close()
					cancelStream()
					return 0, "", fmt.Errorf("download release asset %q: server does not support HTTP range resume after %d restarts", release.AssetName, fullRestarts-1)
				}
				if err := resetDownloadFile(downloadFile, hasher); err != nil {
					_ = rawReader.Close()
					cancelStream()
					return 0, "", err
				}
				offset = 0
				if metaLength > 0 {
					expectedTotal = metaLength
				}
				tracker.Reset(expectedTotal)
			}
		} else if metaLength > 0 {
			expectedTotal = metaLength
			tracker.SetTotal(expectedTotal)
		}

		reader := rawReader
		var watchdog *idleTimeoutReader
		if config.ReadStallTimeout > 0 {
			watchdog = newIdleTimeoutReader(rawReader, config.ReadStallTimeout, cancelStream)
			reader = watchdog
		}

		written, copyErr := tracker.CopyFrom(writer, reader)
		if watchdog != nil {
			watchdog.stop()
		}
		closeErr := reader.Close()
		cancelStream()

		offset += written
		if copyErr == nil && closeErr != nil {
			copyErr = closeErr
		}
		if copyErr == nil && expectedTotal > 0 && offset < expectedTotal {
			copyErr = fmt.Errorf("incomplete download (%d/%d bytes): %w", offset, expectedTotal, io.ErrUnexpectedEOF)
		}
		if copyErr == nil {
			tracker.MarkVerifying()
			return offset, hex.EncodeToString(hasher.Sum(nil)), nil
		}

		var diskErr *localWriteError
		if errors.As(copyErr, &diskErr) {
			return 0, "", fmt.Errorf("read release asset %q: %w", release.AssetName, copyErr)
		}
		if ctx.Err() != nil {
			return 0, "", fmt.Errorf("read release asset %q: %w", release.AssetName, copyErr)
		}
		if written >= minResumeProgressBytes {
			consecutiveFailures = 0
		}
		if shouldRetryAttempt(ctx, copyErr, offset, supportsRange, config.AllowInitialRetry, consecutiveFailures, totalResumes, maxConsecutive, maxTotalResumes) {
			consecutiveFailures++
			if offset > 0 {
				totalResumes++
			}
			if err := sleepWithContext(ctx, backoffDuration(baseDelay, consecutiveFailures)); err != nil {
				return 0, "", err
			}
			continue
		}
		return 0, "", fmt.Errorf("read release asset %q: %w", release.AssetName, copyErr)
	}
}

// readResponseMeta 职责：提取下载流携带的 HTTP 状态码、Content-Range 与 Content-Length；使用：downloadAssetToFile；边界：普通 io.ReadCloser 默认视为状态 200 且长度未知。
func readResponseMeta(reader io.ReadCloser) (statusCode int, contentRange string, contentLength int64) {
	statusCode = http.StatusOK
	contentLength = -1
	if meta, ok := reader.(downloadResponseMeta); ok {
		if code := meta.StatusCode(); code > 0 {
			statusCode = code
		}
		contentRange = meta.ContentRange()
		contentLength = meta.ContentLength()
		return statusCode, contentRange, contentLength
	}
	if sized, ok := reader.(sizedReader); ok {
		contentLength = sized.ContentLength()
	}
	return statusCode, contentRange, contentLength
}

// parseContentRange 职责：按 RFC 9110 解析 `bytes <start>-<end>/<total|*>` 响应头；使用：downloadAssetToFile 校验 206 续传偏移；边界：格式不合法或区间倒挂返回 false。
func parseContentRange(header string) (start int64, end int64, total int64, ok bool) {
	trimmed := strings.TrimSpace(header)
	if !strings.HasPrefix(strings.ToLower(trimmed), "bytes ") {
		return 0, 0, 0, false
	}
	spec := strings.TrimSpace(trimmed[len("bytes "):])
	slash := strings.IndexByte(spec, '/')
	if slash <= 0 || slash >= len(spec)-1 {
		return 0, 0, 0, false
	}
	rangePart := strings.TrimSpace(spec[:slash])
	totalPart := strings.TrimSpace(spec[slash+1:])
	dash := strings.IndexByte(rangePart, '-')
	if dash <= 0 || dash >= len(rangePart)-1 {
		return 0, 0, 0, false
	}
	parsedStart, err := strconv.ParseInt(strings.TrimSpace(rangePart[:dash]), 10, 64)
	if err != nil || parsedStart < 0 {
		return 0, 0, 0, false
	}
	parsedEnd, err := strconv.ParseInt(strings.TrimSpace(rangePart[dash+1:]), 10, 64)
	if err != nil || parsedEnd < parsedStart {
		return 0, 0, 0, false
	}
	parsedTotal := int64(-1)
	if totalPart != "*" {
		parsedTotal, err = strconv.ParseInt(totalPart, 10, 64)
		if err != nil || parsedTotal <= parsedEnd {
			return 0, 0, 0, false
		}
	}
	return parsedStart, parsedEnd, parsedTotal, true
}

// resetDownloadFile 职责：在远端不支持 Range 返回 200 重下时安全清空临时文件并重置 SHA256 计算器；使用：downloadAssetToFile；边界：失败时返回本地磁盘错误。
func resetDownloadFile(file *os.File, hasher hash.Hash) error {
	if err := file.Truncate(0); err != nil {
		return &localWriteError{err: err}
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return &localWriteError{err: err}
	}
	hasher.Reset()
	return nil
}

// shouldRetryAttempt 职责：判断是否应在当前渠道执行断点续传或首字节重试；使用：downloadAssetToFile；边界：绝不对取消、本地磁盘错或 401/403/404/410 重试，有备用源时首字节失败立即放行切源。
func shouldRetryAttempt(ctx context.Context, err error, offset int64, supportsRange bool, allowInitialRetry bool, consecutiveFailures int, totalResumes int, maxConsecutive int, maxTotalResumes int) bool {
	if err == nil || ctx.Err() != nil || isPermanentHTTPFailure(err) {
		return false
	}
	if offset == 0 {
		return allowInitialRetry && consecutiveFailures == 0
	}
	if !supportsRange || maxConsecutive <= 0 || maxTotalResumes <= 0 {
		return false
	}
	return consecutiveFailures < maxConsecutive && totalResumes < maxTotalResumes
}

// isPermanentHTTPFailure 职责：识别不应原地重试的 HTTP 4xx 永久拒绝错误；使用：shouldRetryAttempt；边界：429 限流与 5xx 仍允许短暂退避重试或切源。
func isPermanentHTTPFailure(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{"http 401", "http status 401", "http 403", "http status 403", "http 404", "http status 404", "http 410", "http status 410", "http 416", "http status 416"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

// backoffDuration 职责：按连续失败次数计算指数退避间隔并限制上限；使用：downloadAssetToFile；边界：attempt<=1 返回 baseDelay，最大不超过 maxRetryDelay。
func backoffDuration(baseDelay time.Duration, attempt int) time.Duration {
	if attempt <= 1 {
		return baseDelay
	}
	delay := baseDelay
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= maxRetryDelay {
			return maxRetryDelay
		}
	}
	return delay
}

// sleepWithContext 职责：在退避等待期间响应上下文取消；使用：downloadAssetToFile；边界：delay<=0 立即返回。
func sleepWithContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
