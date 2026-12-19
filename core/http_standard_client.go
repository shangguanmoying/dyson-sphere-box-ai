package core

// 文件职责：提供项目内直接访问外部 HTTPS 资源时复用的标准 HTTP 客户端构造。
// 使用：helper 或第三方适配器需要直接请求 Thunderstore、Gitee 或下载资源时调用。
// 边界：只配置标准库 http.Client 的通用传输行为，不解析业务响应、不记录业务日志。

import (
	"DysonSphereBox/core/diagnostics"
	"crypto/tls"
	"net"
	"net/http"
	"time"
)

// HTTPTransportTimeouts 描述外部 HTTP 客户端各传输阶段的细分时限。
// 职责：将建连、TLS 握手与响应头等待时限从总请求时限中拆出，便于大文件下载快速发现死连接而不截断正常慢速传输。
// 使用：由需要精细控制网络存活探活的适配器传给 NewHTTPClientWithTimeouts。
// 边界：非正数成员沿用标准库 http.DefaultTransport 的默认配置。
type HTTPTransportTimeouts struct {
	// Dial 职责：限制单次 TCP 建连耗时；使用：避免不可达地址触发系统级 21~30 秒 SYN 等待；边界：非正数沿用默认拨号器。
	Dial time.Duration
	// TLSHandshake 职责：限制 TLS 握手耗时；使用：防止代理异常或对端黑洞导致握手久挂；边界：非正数沿用默认 10 秒。
	TLSHandshake time.Duration
	// ResponseHeader 职责：限制发出请求后等待响应头的耗时；使用：快速判死僵死连接而不限制响应体持续传输；边界：非正数表示不额外设限。
	ResponseHeader time.Duration
}

// NewHTTPStandardClient 创建允许跳过证书校验的标准 HTTP 客户端。
// 职责：统一规避用户网络代理、加速器或拦截软件导致的 x509 unknown authority 错误。
// 使用：盒子服务器与外部资源访问共用标准传输配置。
// 边界：跳过证书校验会降低 HTTPS 身份验证强度；调用方仍需负责 HTTP 状态码、文件完整性和业务响应校验。
func NewHTTPStandardClient(timeout time.Duration) *http.Client {
	return NewHTTPClientWithTimeouts(timeout, HTTPTransportTimeouts{})
}

// NewHTTPDownloadClient 职责：为大文件下载配置总时限和响应头时限；使用：外部资源下载适配器调用。
// 边界：沿用标准客户端的 TLS 兼容和诊断配置；非正响应头时限保留默认传输配置。
func NewHTTPDownloadClient(timeout time.Duration, responseHeaderTimeout time.Duration) *http.Client {
	return NewHTTPClientWithTimeouts(timeout, HTTPTransportTimeouts{ResponseHeader: responseHeaderTimeout})
}

// NewHTTPClientWithTimeouts 职责：构造具备独立建连、握手与响应头时限的标准 HTTP 客户端；使用：需要快速失败切换但保留长传输窗口的下载与元数据适配器调用。
// 边界：沿用标准 TLS 兼容与诊断包装；不处理重试、限流或业务状态码判断。
func NewHTTPClientWithTimeouts(timeout time.Duration, timeouts HTTPTransportTimeouts) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	transport.ForceAttemptHTTP2 = true
	transport.MaxIdleConns = 64
	transport.MaxIdleConnsPerHost = 24
	if timeouts.Dial > 0 {
		dialer := &net.Dialer{
			Timeout:   timeouts.Dial,
			KeepAlive: 30 * time.Second,
		}
		transport.DialContext = dialer.DialContext
	}
	if timeouts.TLSHandshake > 0 {
		transport.TLSHandshakeTimeout = timeouts.TLSHandshake
	}
	if timeouts.ResponseHeader > 0 {
		transport.ResponseHeaderTimeout = timeouts.ResponseHeader
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: diagnostics.Transport{Base: transport},
	}
}
