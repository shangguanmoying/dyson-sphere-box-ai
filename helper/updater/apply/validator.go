package apply

// 文件职责：校验已下载的应用更新资产及其校验链。
// 使用：PrepareRelease 在解压和替换可执行文件前调用 validateReleaseAsset。
// 边界：只验证字节内容可信度，不下载主资产、不应用文件、不决定版本新旧。

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"time"

	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// maxValidationAssetBytes 职责：限制单个校验文件的最大读取体积；使用：fetchValidationChain 防止异常响应耗尽内存；边界：checksums.txt 通常不足几 KB。
const maxValidationAssetBytes = 4 << 20

// fetchedValidationAsset 保存前置拉取到本地内存的单个校验链文件。
// 职责：将校验文件的网络拉取与本地 SHA256 校验解耦，避免下载完大安装包后再因校验文件超时白白失败。
// 使用：fetchValidationChain 返回，由 validateReleaseAssetData 在主包下载后依次校验。
// 边界：仅驻留单次更新内存，不落盘缓存。
type fetchedValidationAsset struct {
	// name 职责：保存校验文件名；使用：多层校验链传递和错误定位；边界：与 Release.ValidationChain 一致。
	name string
	// data 职责：保存校验文件完整字节；使用：ChecksumValidator.Validate；边界：不会超出 maxValidationAssetBytes。
	data []byte
}

// fetchValidationChain 在下载主安装包前拉取 Release 校验链文件。
// 职责：先用小文件请求验证目标下载源可达且校验清单完整，避免主包下载完成后在“校验中”阶段长时间卡死。
// 使用：PrepareRelease 在调用 DownloadReleaseAsset 下载主包之前执行。
// 边界：校验链为空、下载失败或超限时直接返回错误，不会放行未校验资产。
// 逻辑流：1. 校验 Release 是否提供校验链 => 2. 为小文件拉取设置独立短超时 => 3. 依次下载并限额读取全部校验文件。
func fetchValidationChain(ctx context.Context, source selfupdate.Source, release *selfupdate.Release, checksumName string, timeout time.Duration) ([]fetchedValidationAsset, error) {
	if len(release.ValidationChain) == 0 {
		return nil, fmt.Errorf("validation file not found: %q", checksumName)
	}
	fetchCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		fetchCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	assets := make([]fetchedValidationAsset, 0, len(release.ValidationChain))
	for _, validationAsset := range release.ValidationChain {
		reader, err := source.DownloadReleaseAsset(fetchCtx, release, validationAsset.ValidationAssetID)
		if err != nil {
			return nil, fmt.Errorf("download validation asset %q: %w", validationAsset.ValidationAssetName, err)
		}

		data, readErr := io.ReadAll(io.LimitReader(reader, maxValidationAssetBytes+1))
		closeErr := reader.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read validation asset %q: %w", validationAsset.ValidationAssetName, readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close validation asset %q: %w", validationAsset.ValidationAssetName, closeErr)
		}
		if len(data) > maxValidationAssetBytes {
			return nil, fmt.Errorf("validation asset %q exceeds size limit", validationAsset.ValidationAssetName)
		}
		assets = append(assets, fetchedValidationAsset{
			name: validationAsset.ValidationAssetName,
			data: data,
		})
	}
	return assets, nil
}

// validateReleaseAssetDigest 使用流式下载阶段同步计算出的 SHA256 摘要校验主更新包完整性。
// 职责：无需把大体积更新包（300MB/3GB）读入内存即可完成与 ChecksumValidator 等价的 SHA256 校验，并继续校验可能存在的多层校验链。
// 使用：PrepareRelease 完成流式落盘与哈希计算后调用。
// 边界：校验链为空、找不到目标文件名条目或摘要不匹配都返回错误，绝不跳过校验。
// 逻辑流：1. 从首层校验清单查找主资产期望摘要 => 2. 常量时间比对实际 SHA256 => 3. 若存在后续校验链则继续验证各小校验文件。
func validateReleaseAssetDigest(release *selfupdate.Release, actualSHA256 string, validationAssets []fetchedValidationAsset, checksumName string) error {
	if len(validationAssets) == 0 {
		return fmt.Errorf("validation file not found: %q", checksumName)
	}
	expectedHash, err := findAssetChecksum(release.AssetName, validationAssets[0].data)
	if err != nil {
		return fmt.Errorf("validate release asset %q: %w", release.AssetName, err)
	}
	if err := compareSHA256Hex(expectedHash, actualSHA256); err != nil {
		return fmt.Errorf("validate release asset %q: %w", release.AssetName, err)
	}

	if len(validationAssets) == 1 {
		return nil
	}
	validator := &selfupdate.ChecksumValidator{UniqueFilename: checksumName}
	validationName := validationAssets[0].name
	validationData := validationAssets[0].data
	for _, nextAsset := range validationAssets[1:] {
		if err := validator.Validate(validationName, validationData, nextAsset.data); err != nil {
			return fmt.Errorf("validate release asset %q: %w", validationName, err)
		}
		validationName = nextAsset.name
		validationData = nextAsset.data
	}
	return nil
}

// findAssetChecksum 职责：从 checksums.txt 内容中按文件名检索对应 64 位 SHA256 摘要；使用：validateReleaseAssetDigest；边界：兼容 CRLF/LF、双空格及带星号二进制标记，格式异常或缺失返回 go-selfupdate 标准校验错误。
func findAssetChecksum(filename string, content []byte) (string, error) {
	normalized := bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
	for _, rawLine := range bytes.Split(normalized, []byte("\n")) {
		line := strings.TrimSpace(string(rawLine))
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return "", selfupdate.ErrIncorrectChecksumFile
		}
		candidateName := strings.TrimPrefix(fields[1], "*")
		candidateName = strings.TrimPrefix(candidateName, "./")
		if candidateName == filename {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("checksum for %q not found: %w", filename, selfupdate.ErrHashNotFound)
}

// compareSHA256Hex 职责：以常量时间比对两条十六进制 SHA256 摘要；使用：validateReleaseAssetDigest；边界：长度非法、非十六进制或字节不一致均返回 ErrChecksumValidationFailed。
func compareSHA256Hex(expectedHex string, actualHex string) error {
	expectedBytes, err := hex.DecodeString(strings.TrimSpace(expectedHex))
	if err != nil || len(expectedBytes) != sha256.Size {
		return fmt.Errorf("invalid expected sha256 %q: %w", expectedHex, selfupdate.ErrChecksumValidationFailed)
	}
	actualBytes, err := hex.DecodeString(strings.TrimSpace(actualHex))
	if err != nil || len(actualBytes) != sha256.Size {
		return fmt.Errorf("invalid calculated sha256 %q: %w", actualHex, selfupdate.ErrChecksumValidationFailed)
	}
	if subtle.ConstantTimeCompare(expectedBytes, actualBytes) != 1 {
		return fmt.Errorf("expected %q, found %q: %w", expectedHex, actualHex, selfupdate.ErrChecksumValidationFailed)
	}
	return nil
}
