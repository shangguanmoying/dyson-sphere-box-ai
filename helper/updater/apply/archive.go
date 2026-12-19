package apply

// 文件职责：从落盘的更新包文件中以流式方式打开目标可执行文件，避免将大体积压缩包（300MB/3GB）整体读入内存。
// 使用：PrepareRelease 在完成临时文件下载与 SHA256 校验后调用 openArchiveExecutable。
// 边界：只负责读取归档并定位目标可执行流，不下载、不校验哈希、不负责删除临时归档文件。

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// archiveSemverPattern 职责：与 go-selfupdate 保持一致的语义化版本匹配片段；使用：matchArchiveExecutableName 识别带版本号的可执行文件名；边界：仅用于文件名匹配，不做版本比较。
const archiveSemverPattern = `(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+([0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?`

// openArchiveExecutable 从已落盘的临时文件流式打开待安装的可执行文件。
// 职责：对 `.zip` 使用 archive/zip.NewReader 直接按磁盘偏移读取中央目录与目标条目，彻底绕开 go-selfupdate 的整包 io.ReadAll；对其它归档格式从文件头顺序流式解压。
// 使用：PrepareRelease 校验通过后调用，调用方负责关闭返回的 ReadCloser。
// 边界：archiveFile 必须支持随机读与 Seek；若归档中未找到匹配命令则返回包装后的 ErrExecutableNotFoundInArchive。
// 逻辑流：1. 识别 .zip 并走磁盘随机读流式解压 => 2. 非 .zip 回到文件起点委托 go-selfupdate 流式解压 => 3. 包装上下文取消检查并返回。
func openArchiveExecutable(ctx context.Context, archiveFile *os.File, archiveSize int64, assetName string, commandName string, targetOS string, targetArch string) (io.ReadCloser, error) {
	if strings.HasSuffix(strings.ToLower(assetName), ".zip") {
		return openZipExecutable(ctx, archiveFile, archiveSize, commandName, targetOS, targetArch)
	}
	if _, err := archiveFile.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek downloaded archive: %w", err)
	}
	reader, err := selfupdate.DecompressCommand(
		updateContextReader{ctx: ctx, reader: archiveFile},
		assetName, commandName, targetOS, targetArch,
	)
	if err != nil {
		return nil, err
	}
	if closer, ok := reader.(io.ReadCloser); ok {
		return &contextReadCloser{ctx: ctx, reader: closer}, nil
	}
	return io.NopCloser(updateContextReader{ctx: ctx, reader: reader}), nil
}

// openZipExecutable 职责：基于磁盘文件句柄流式定位并打开 .zip 内的目标可执行文件；使用：openArchiveExecutable；边界：支持 ZIP64（>4GB）且只占用常量内存，不解压无关条目。
func openZipExecutable(ctx context.Context, archiveFile *os.File, archiveSize int64, commandName string, targetOS string, targetArch string) (io.ReadCloser, error) {
	zipReader, err := zip.NewReader(archiveFile, archiveSize)
	if err != nil {
		return nil, fmt.Errorf("%w zip file: %v", selfupdate.ErrCannotDecompressFile, err)
	}
	for _, entry := range zipReader.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		_, name := filepath.Split(entry.Name)
		if !matchArchiveExecutableName(commandName, targetOS, targetArch, name) {
			continue
		}
		stream, openErr := entry.Open()
		if openErr != nil {
			return nil, fmt.Errorf("%w zip entry %q: %v", selfupdate.ErrCannotDecompressFile, entry.Name, openErr)
		}
		return &contextReadCloser{ctx: ctx, reader: stream}, nil
	}
	return nil, fmt.Errorf("%w in zip file: %q", selfupdate.ErrExecutableNotFoundInArchive, commandName)
}

// matchArchiveExecutableName 职责：复用与 go-selfupdate 一致的可执行文件命名匹配规则；使用：openZipExecutable 定位更新目标；边界：只匹配文件名基名，不含目录。
func matchArchiveExecutableName(commandName string, targetOS string, targetArch string, entryName string) bool {
	baseCmd := strings.TrimSuffix(commandName, ".exe")
	pattern := regexp.MustCompile(
		fmt.Sprintf(
			`^%s([_-]v?%s)?([_-]%s[_-]%s)?(\.exe)?$`,
			regexp.QuoteMeta(baseCmd),
			archiveSemverPattern,
			regexp.QuoteMeta(targetOS),
			regexp.QuoteMeta(targetArch),
		),
	)
	return pattern.MatchString(entryName)
}

// contextReadCloser 职责：为解压流附加每次读取前的上下文取消检查；使用：openArchiveExecutable 返回给 prepareExecutable；边界：Close 委托给底层流。
type contextReadCloser struct {
	// ctx 职责：传递取消信号；使用：Read 前检查；边界：不关闭流。
	ctx context.Context
	// reader 职责：底层解压输出流；使用：Read 与 Close 委托；边界：调用方负责关闭。
	reader io.ReadCloser
}

// Read 职责：先检查上下文状态再从底层解压流读取；使用：prepareExecutable 拷贝新版程序；边界：取消时立即中止解压。
func (wrapped *contextReadCloser) Read(buffer []byte) (int, error) {
	if err := wrapped.ctx.Err(); err != nil {
		return 0, err
	}
	return wrapped.reader.Read(buffer)
}

// Close 职责：关闭底层解压流；使用：PrepareRelease defer 释放资源；边界：原样返回底层关闭错误。
func (wrapped *contextReadCloser) Close() error {
	return wrapped.reader.Close()
}
