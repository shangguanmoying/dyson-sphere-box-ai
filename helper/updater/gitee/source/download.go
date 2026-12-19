package source

// 文件职责：下载 go-selfupdate 已选择的 Gitee Release 附件内容。
// 使用：helper/updater/apply 在应用更新或下载 checksum 校验文件时调用 DownloadReleaseAsset。
// 边界：assetID 必须来自最近一次 ListReleases 缓存；不负责选择资产、不校验 checksum、不落盘文件。

import (
	"context"
	"fmt"
	"io"
	"net/http"

	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// assetDownloadReader 职责：保留下载响应体、状态码、Content-Range 与实际内容长度；使用：下载进度读取器与断点续传调度器读取响应元信息；边界：关闭仍委托原始响应体，不缓存或预读内容。
type assetDownloadReader struct {
	// ReadCloser 职责：承载实际下载流；使用：调用方读取并关闭；边界：不改变原始读取错误。
	io.ReadCloser
	// contentLength 职责：保存最终响应的内容长度；使用：进度统计优先采用；边界：负数表示服务器未提供长度。
	contentLength int64
	// statusCode 职责：记录最终 HTTP 状态码（200 或 206）；使用：断点续传判断是否按 Range 续传；边界：仅包含 2xx 成功响应。
	statusCode int
	// contentRange 职责：保存 HTTP Content-Range 响应头；使用：校验 206 响应偏移与总大小；边界：200 响应通常为空。
	contentRange string
}

// ContentLength 职责：提供最终下载响应的字节总量；使用：进度读取器计算真实比例；边界：未知长度返回负数，不根据已读取量猜测。
func (reader *assetDownloadReader) ContentLength() int64 {
	return reader.contentLength
}

// StatusCode 职责：返回最终下载响应的 HTTP 状态码；使用：断点续传调度区分 206 续传与 200 全量重传；边界：仅反映最终响应。
func (reader *assetDownloadReader) StatusCode() int {
	return reader.statusCode
}

// ContentRange 职责：返回最终下载响应的 Content-Range 响应头；使用：断点续传校验起始偏移与文件总长；边界：200 响应为空串。
func (reader *assetDownloadReader) ContentRange() string {
	return reader.contentRange
}

// DownloadReleaseAsset 下载指定 Gitee Release 附件。
// 职责：根据 go-selfupdate 选中的 assetID 从头下载对应附件内容。
// 使用：applyRelease 和 validateReleaseAsset 通过 Source 下载更新包或校验文件。
// 边界：assetID 必须来自最近一次 ListReleases 建立的缓存；HTTP 非 2xx 会关闭响应体并返回错误。
func (source *Source) DownloadReleaseAsset(ctx context.Context, release *selfupdate.Release, assetID int64) (io.ReadCloser, error) {
	return source.DownloadReleaseAssetFrom(ctx, release, assetID, 0)
}

// DownloadReleaseAssetFrom 从指定字节偏移下载 Gitee Release 附件（支持 HTTP Range 续传）。
// 职责：offset > 0 时附加 `Range: bytes=<offset>-` 请求头，并将响应状态码与 Content-Range 暴露给上层断点续传逻辑。
// 使用：helper/updater/apply 在流式下载中断后尝试同源续传时调用。
// 边界：若 Gitee CDN 忽略 Range 返回 200 OK，通过 StatusCode()=200 如实反馈，由上层决定截断重下。
// 逻辑流：1. 从附件缓存查找 assetID => 2. 校验下载地址 => 3. 构造二进制及可选 Range 请求 => 4. 执行 HTTP 请求 => 5. 返回携带元信息的响应流。
func (source *Source) DownloadReleaseAssetFrom(ctx context.Context, _ *selfupdate.Release, assetID int64, offset int64) (io.ReadCloser, error) {
	asset, ok := source.assets[assetID]
	if !ok {
		return nil, fmt.Errorf("gitee release asset not found: %d", assetID)
	}
	if asset.BrowserDownloadURL == "" {
		return nil, fmt.Errorf("gitee release asset %q has no download url", asset.Name)
	}
	request, err := source.newRequest(ctx, http.MethodGet, asset.BrowserDownloadURL)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/octet-stream, */*")
	if offset > 0 {
		request.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	response, err := source.downloadClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download gitee release asset %q: %w", asset.Name, withoutRequestURL(err))
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		defer func(Body io.ReadCloser) {
			err := Body.Close()
			if err != nil {
				fmt.Printf("failed to close response body: %s\n", err)
			}
		}(response.Body)
		return nil, fmt.Errorf("download gitee release asset %q returned HTTP %d", asset.Name, response.StatusCode)
	}
	return &assetDownloadReader{
		ReadCloser:    response.Body,
		contentLength: response.ContentLength,
		statusCode:    response.StatusCode,
		contentRange:  response.Header.Get("Content-Range"),
	}, nil
}
