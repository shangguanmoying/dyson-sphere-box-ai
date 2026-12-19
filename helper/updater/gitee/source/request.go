package source

// 文件职责：统一构造 Gitee API 与附件下载请求。
// 使用：ListReleases 和 DownloadReleaseAsset 在发起 HTTP 请求前调用 newRequest。
// 边界：只创建请求和填充头/query，不执行网络请求、不解析响应、不记录 token。

import (
	"DysonSphereBox/core/diagnostics"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// newRequest 构造 Gitee API 或附件下载请求。
// 职责：统一设置上下文、基础请求头和可选 access_token。
// 使用：ListReleases 和 DownloadReleaseAsset 在发起 HTTP 请求前调用。
// 边界：不会执行请求；token 以 query 形式附加，只用于 Gitee 相关 URL。
func (source *Source) newRequest(ctx context.Context, method string, requestURL string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(diagnostics.WithoutTransportErrorDetails(ctx), method, requestURL, nil)
	if err != nil {
		return nil, errors.New("invalid gitee request URL")
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "DysonSphereBox-Updater")
	apiBase, _ := url.Parse(source.apiBaseURL)
	if source.token != "" && request.URL.Host == apiBase.Host && request.URL.Scheme == apiBase.Scheme {
		query := request.URL.Query()
		query.Set("access_token", source.token)
		request.URL.RawQuery = query.Encode()
	}
	return request, nil
}

// 职责：剥离标准客户端错误中的请求 URL；使用：列表与附件请求失败；边界：保留底层取消及超时错误链。
func withoutRequestURL(err error) error {
	var requestErr *url.Error
	if errors.As(err, &requestErr) {
		return fmt.Errorf("%s: %w", requestErr.Op, requestErr.Err)
	}
	return err
}
