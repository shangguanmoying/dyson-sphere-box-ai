package diagnostics

// 文件职责：采集共享 HTTP 客户端的失败证据。使用：标准客户端 Transport 包装；边界：不保存认证头或正文，不重试请求。

import (
	"DysonSphereBox/constant/logging"
	"context"
	"errors"
	"net/http"
	"time"
)

// Transport 职责：包装现有网络传输；使用：HTTP 客户端初始化；边界：保持原响应与错误。
type Transport struct{ Base http.RoundTripper }

// 职责：标记只采集传输状态的上下文；使用：隐私敏感接口；边界：不携带原文或请求字段。
type omitErrorDetailsKey struct{}

// WithoutTransportErrorDetails 职责：关闭本次网络请求的底层错误正文采集；使用：请求适配器绑定敏感接口；边界：继续记录方法、地址和状态。
func WithoutTransportErrorDetails(ctx context.Context) context.Context {
	return context.WithValue(ctx, omitErrorDetailsKey{}, true)
}

// RoundTrip 职责：记录网络错误、HTTP 失败和慢请求；使用：http.Client；边界：200 不代表业务成功，响应解析失败由业务边界补充。
func (t Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	begin := time.Now()
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	response, err := base.RoundTrip(r)
	elapsed := time.Since(begin)
	if errors.Is(err, context.Canceled) && errors.Is(r.Context().Err(), context.Canceled) {
		return response, err
	}
	status := 0
	if response != nil {
		status = response.StatusCode
	}
	if err == nil && status >= 200 && status < 400 {
		Default.ResolveNetwork(r.Method, r.URL.String())
	}
	if err == nil && status < 400 && elapsed < 10*time.Second {
		return response, err
	}
	level, reason := logging.Warn, "HTTP 请求耗时超过十秒"
	data := map[string]interface{}{"method": r.Method, "url": r.URL.String(), "statusCode": status, "durationMs": elapsed.Milliseconds()}
	if err != nil {
		level, reason = logging.Error, "HTTP 传输返回错误"
		if r.Context().Value(omitErrorDetailsKey{}) != true {
			data["error"] = ErrorData(err)
		}
		data["result"] = "failed"
	} else if status >= 400 {
		level, reason = logging.Error, "HTTP 返回非成功状态码"
		data["result"] = "failed"
	}
	Default.Record(logging.Entry{Action: "远端请求", Level: level, Source: "backend.http", Reason: reason, Namespace: "system.network.request", Handler: logging.Unknown, Data: data})
	return response, err
}
