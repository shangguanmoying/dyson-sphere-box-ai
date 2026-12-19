package apply

// 文件职责：下载、校验并暂存指定 Release 的可执行文件。
// 使用：updater.PrepareAppUpdate 在确认存在更新后调用。
// 边界：不替换当前程序；只有退出交接后的独立进程可以安装暂存文件。

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// PrepareRelease 职责：前置拉取校验清单、流式落盘（支持 HTTP Range 断点续传与单遍 SHA256）、流式解压并暂存新版；使用：系统更新准备流程调用；边界：全程恒定低内存，兼容 300MB/3GB 大包体，返回成功也不修改当前程序。
// 逻辑流：1. 预检目标程序路径并前置拉取校验清单 => 2. 同卷临时文件流式下载（支持 206 续传与停滞恢复）并单遍算 SHA256 => 3. 本地校验摘要 => 4. 磁盘流式解压暂存，结束自动删除临时包。
func PrepareRelease(ctx context.Context, source selfupdate.Source, release *selfupdate.Release, executablePath string, config Config) (*PreparedUpdate, error) {
	target, _, err := validateTargetExecutable(executablePath)
	if err != nil {
		return nil, err
	}
	validationAssets, err := fetchValidationChain(ctx, source, release, config.ChecksumName, config.ValidationTimeout)
	if err != nil {
		return nil, err
	}

	downloadFile, downloadPath, err := createDownloadTempFile(filepath.Dir(target))
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = downloadFile.Close()
		_ = os.Remove(downloadPath)
	}()

	downloadedSize, actualSHA256, err := downloadAssetToFile(ctx, source, release, downloadFile, config)
	if err != nil {
		return nil, err
	}
	if err := validateReleaseAssetDigest(release, actualSHA256, validationAssets, config.ChecksumName); err != nil {
		return nil, err
	}
	executableReader, err := openArchiveExecutable(
		ctx, downloadFile, downloadedSize,
		release.AssetName, archiveExecutableName(config.CommandName), release.OS, release.Arch,
	)
	if err != nil {
		return nil, err
	}
	defer executableReader.Close()

	prepared, err := prepareExecutable(executableReader, target)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		_ = prepared.Discard()
		return nil, err
	}
	return prepared, nil
}

// sizedReader 职责：识别携带 HTTP ContentLength 的下载流；使用：idleTimeoutReader 透传真实总大小；边界：未实现时返回负数。
type sizedReader interface {
	// ContentLength 职责：返回响应总字节数；使用：progress.Copy 计算百分比；边界：负数表示未知。
	ContentLength() int64
}

// idleTimeoutReader 职责：为响应体读取提供无进度停滞看门狗；使用：PrepareRelease 包装主更新包下载流；边界：有字节到达即重置计时器，不影响正常慢速下载。
type idleTimeoutReader struct {
	// reader 职责：底层下载流；使用：Read 与 Close 委托；边界：由本包装器统一关闭。
	reader io.ReadCloser
	// timeout 职责：保存连续无进展的停滞阈值；使用：每次读到数据后重置看门狗；边界：构造时必须大于零。
	timeout time.Duration
	// timer 职责：在连续无字节读取超时后取消本次下载上下文；使用：newIdleTimeoutReader 启动；边界：读取结束或关闭时必须停止。
	timer *time.Timer
	// stalled 职责：区分“停滞看门狗触发”与外部取消；使用：回调置位、Read 读出；边界：采用原子布尔避免竞态。
	stalled atomic.Bool
}

// newIdleTimeoutReader 职责：创建并启动下载停滞看门狗；使用：PrepareRelease；边界：cancel 必须在触发后能打断阻塞的 Read 调用。
func newIdleTimeoutReader(reader io.ReadCloser, timeout time.Duration, cancel context.CancelFunc) *idleTimeoutReader {
	wrapped := &idleTimeoutReader{
		reader:  reader,
		timeout: timeout,
	}
	wrapped.timer = time.AfterFunc(timeout, func() {
		wrapped.stalled.Store(true)
		cancel()
	})
	return wrapped
}

// Read 职责：读取底层字节并在有进展时重置停滞计时器；使用：progress.Copy 驱动；边界：若由看门狗触发中止则返回包含 context.DeadlineExceeded 的错误。
func (reader *idleTimeoutReader) Read(buffer []byte) (int, error) {
	n, err := reader.reader.Read(buffer)
	if n > 0 {
		reader.timer.Reset(reader.timeout)
	}
	if err != nil && reader.stalled.Load() {
		return n, fmt.Errorf("download stalled for %s without progress: %w", reader.timeout, context.DeadlineExceeded)
	}
	return n, err
}

// ContentLength 职责：透传底层下载流的真实响应长度；使用：progress.Copy 获取进度分母；边界：底层未暴露长度时返回 -1。
func (reader *idleTimeoutReader) ContentLength() int64 {
	if sized, ok := reader.reader.(sizedReader); ok {
		return sized.ContentLength()
	}
	return -1
}

// stop 职责：停止看门狗定时器，避免下载结束后在校验或解压阶段误触发；使用：progress.Copy 返回后立即调用；边界：可重复安全调用。
func (reader *idleTimeoutReader) stop() {
	if reader.timer != nil {
		reader.timer.Stop()
	}
}

// Close 职责：停止看门狗并关闭底层响应流；使用：PrepareRelease defer 清理；边界：返回底层流关闭错误。
func (reader *idleTimeoutReader) Close() error {
	reader.stop()
	return reader.reader.Close()
}

// 职责：让解压与暂存读取遵循本次下载期限；使用：PrepareRelease 包装本地读取；边界：不接管底层流的关闭。
type updateContextReader struct {
	// ctx 职责：提供单渠道期限；使用：读前检查取消；边界：不改变原读取器。
	ctx context.Context
	// reader 职责：提供压缩包或程序字节；使用：解压与暂存；边界：底层读取仍同步执行。
	reader io.Reader
}

// Read 职责：检查期限后读取；使用：解压器和暂存文件 copy；边界：正常读取原样返回。
func (reader updateContextReader) Read(buffer []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	return reader.reader.Read(buffer)
}
