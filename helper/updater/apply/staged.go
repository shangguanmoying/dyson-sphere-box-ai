package apply

// 文件职责：保存已经校验、解压的更新文件，交给退出后的安装进程。
// 使用：PrepareRelease 调用 prepareExecutable；系统更新服务持有 PreparedUpdate。
// 边界：准备阶段不替换当前程序；失败只清理本次创建的暂存文件。

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// downloadTempPrefix 与 downloadTempSuffix 标识本模块创建的下载临时包文件命名边界。
// 职责：限定异常退出残留清理只匹配本更新器生成的临时文件。
// 使用：createDownloadTempFile 创建临时文件，cleanupStaleDownloadTempFiles 清理旧残留。
// 边界：绝不匹配用户文件、游戏文件或 `.dsbox-update-*` 暂存目录。
const (
	// downloadTempPrefix 职责：标识下载临时文件前缀；使用：os.CreateTemp 与残留匹配；边界：以点号开头避免干扰目录浏览。
	downloadTempPrefix = ".dsbox-download-"
	// downloadTempSuffix 职责：标识下载临时文件后缀；使用：os.CreateTemp 与残留匹配；边界：仅用于临时归档文件。
	downloadTempSuffix = ".tmp"
)

// PreparedUpdate 职责：描述本轮暂存文件与替换目标；使用：服务退出时交接；边界：路径只由本地准备流程生成，不接受前端路径。
type PreparedUpdate struct {
	// target 职责：保存实际程序路径；使用：退出后替换与重启；边界：准备阶段只读取。
	target string
	// directory 职责：保存本轮独占暂存目录；使用：安装进程清理自身文件；边界：不包含用户资源。
	directory string
}

// validateTargetExecutable 职责：校验并归一化当前运行程序的路径与权限；使用：PrepareRelease 下载前预检与 prepareExecutable 落盘前复核；边界：非普通文件或不存在时直接报错。
func validateTargetExecutable(executablePath string) (string, os.FileMode, error) {
	target, err := filepath.Abs(executablePath)
	if err != nil {
		return "", 0, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", 0, fmt.Errorf("读取当前程序: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", 0, fmt.Errorf("当前程序不是普通文件: %s", target)
	}
	return target, info.Mode().Perm(), nil
}

// createDownloadTempFile 职责：在目标程序所在卷创建独占临时文件承接流式下载；使用：PrepareRelease 避免大包体（300MB/3GB）撑爆内存或系统盘临时目录；边界：调用方负责关闭并删除文件。
func createDownloadTempFile(targetDir string) (*os.File, string, error) {
	cleanupStaleDownloadTempFiles(targetDir)
	file, err := os.CreateTemp(targetDir, downloadTempPrefix+"*"+downloadTempSuffix)
	if err != nil {
		return nil, "", fmt.Errorf("创建更新包临时文件: %w", err)
	}
	return file, file.Name(), nil
}

// cleanupStaleDownloadTempFiles 职责：清理此前进程意外终止遗留的 `.dsbox-download-*.tmp` 临时包；使用：createDownloadTempFile 在互斥更新流程开始前调用；边界：仅删除普通文件，忽略错误且绝不触碰目录或用户文件。
func cleanupStaleDownloadTempFiles(targetDir string) {
	entries, err := os.ReadDir(targetDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, downloadTempPrefix) || !strings.HasSuffix(name, downloadTempSuffix) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || !info.Mode().IsRegular() {
			continue
		}
		_ = os.Remove(filepath.Join(targetDir, name))
	}
}

// prepareExecutable 职责：把已校验的可执行文件写入同盘暂存目录；使用：PrepareRelease 解压后调用；边界：写入、关闭或空文件错误均保留当前程序。
// 逻辑流：1. 检查现有程序 => 2. 创建独占目录并写入新版 => 3. 关闭文件 => 4. 返回交接信息，失败清理本轮文件。
func prepareExecutable(reader io.Reader, executablePath string) (*PreparedUpdate, error) {
	target, perm, err := validateTargetExecutable(executablePath)
	if err != nil {
		return nil, err
	}
	directory, err := os.MkdirTemp(filepath.Dir(target), ".dsbox-update-")
	if err != nil {
		return nil, fmt.Errorf("创建更新暂存目录: %w", err)
	}
	stagedPath := filepath.Join(directory, "update.exe")
	file, err := os.OpenFile(stagedPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		_ = os.Remove(directory)
		return nil, err
	}
	size, writeErr := io.Copy(file, reader)
	closeErr := file.Close()
	if writeErr == nil {
		writeErr = closeErr
	}
	if writeErr == nil && size == 0 {
		writeErr = fmt.Errorf("解压后的更新程序为空")
	}
	if writeErr != nil {
		_ = os.Remove(stagedPath)
		_ = os.Remove(directory)
		return nil, fmt.Errorf("准备更新程序: %w", writeErr)
	}
	return &PreparedUpdate{target: target, directory: directory}, nil
}

// Discard 职责：取消未交接的更新并清理本轮暂存；使用：助手启动失败后由服务调用；边界：不删除当前程序或用户文件，已交接后不得调用。
func (prepared *PreparedUpdate) Discard() error {
	for _, name := range []string{"update.exe", "ready"} {
		if err := os.Remove(filepath.Join(prepared.directory, name)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("清理更新暂存: %w", err)
		}
	}
	if err := os.Remove(prepared.directory); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("清理更新目录: %w", err)
	}
	return nil
}
