package source

// 文件职责：下载 GitHub 附件并向进度统计暴露实际响应长度。
// 使用：更新包和校验文件准备流程。
// 边界：资产 ID 来自列表查询；不处理 SHA256 校验、解压或替换。

import (
	"context"
	"fmt"
	"io"

	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// DownloadReleaseAsset 职责：按 ID 从头获取附件字节流；使用：校验和更新包下载；边界：读取方负责关闭返回流。
func (source *Source) DownloadReleaseAsset(ctx context.Context, release *selfupdate.Release, assetID int64) (io.ReadCloser, error) {
	return source.DownloadReleaseAssetFrom(ctx, release, assetID, 0)
}

// DownloadReleaseAssetFrom 职责：按字节偏移获取 GitHub 附件流（支持 HTTP 206 Range 断点续传）；使用：大包体中断恢复；边界：公开附件通过 browser_download_url 直连且会随 302 转发 Range 头至 release-assets CDN。
// 逻辑流：1. 查询附件缓存 => 2. 选择公开直链或认证 API => 3. 附加可选 Range 头发起请求 => 4. 返回携带状态码、长度与 Content-Range 的流。
func (source *Source) DownloadReleaseAssetFrom(ctx context.Context, _ *selfupdate.Release, assetID int64, offset int64) (io.ReadCloser, error) {
	asset, ok := source.assets[assetID]
	if !ok {
		return nil, fmt.Errorf("github release asset not found: %d", assetID)
	}
	endpoint, accept, api := asset.BrowserDownloadURL, "application/octet-stream, */*", false
	if asset.URL != "" && (source.token != "" || endpoint == "") {
		endpoint, accept, api = asset.URL, "application/octet-stream", true
	}
	if endpoint == "" {
		return nil, fmt.Errorf("github release asset %d has no download URL", assetID)
	}
	rangeHeader := ""
	if offset > 0 {
		rangeHeader = fmt.Sprintf("bytes=%d-", offset)
	}
	response, err := source.getWithRange(ctx, source.downloadClient, endpoint, accept, api, rangeHeader)
	if err != nil {
		return nil, fmt.Errorf("download github release asset %d: %w", assetID, err)
	}
	return &assetDownloadReader{
		ReadCloser:    response.Body,
		contentLength: response.ContentLength,
		statusCode:    response.StatusCode,
		contentRange:  response.Header.Get("Content-Range"),
	}, nil
}

// 职责：保留附件响应长度、状态码与 Content-Range；使用：主更新包进度统计与断点续传校验；边界：读取关闭仍委托原始流。
type assetDownloadReader struct {
	// ReadCloser 职责：提供 HTTP 响应流；使用：下载准备读取；边界：不预读内容。
	io.ReadCloser
	// contentLength 职责：保存响应头中的长度；使用：下载进度分母；边界：负数表示未知。
	contentLength int64
	// statusCode 职责：保存最终 HTTP 状态码（200 或 206）；使用：续传逻辑区分断点续传与全量重下；边界：仅 2xx。
	statusCode int
	// contentRange 职责：保存 HTTP Content-Range 响应头；使用：校验 206 起始偏移与总字节数；边界：200 响应为空。
	contentRange string
}

// ContentLength 职责：返回实际响应长度；使用：进度读取器；边界：未知长度保留负数。
func (reader *assetDownloadReader) ContentLength() int64 {
	return reader.contentLength
}

// StatusCode 职责：返回最终 HTTP 状态码；使用：断点续传调度器判断 206/200；边界：原样返回。
func (reader *assetDownloadReader) StatusCode() int {
	return reader.statusCode
}

// ContentRange 职责：返回最终响应的 Content-Range 头；使用：断点续传校验偏移一致性；边界：无该响应头时为空串。
func (reader *assetDownloadReader) ContentRange() string {
	return reader.contentRange
}
