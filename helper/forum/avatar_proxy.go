package forum

// 文件职责：为分享卡片等前端 Canvas 场景提供同源头像代理读取与安全校验。
// 使用：由 MediaProxyMiddleware 拦截 /__dsbox/forum/avatar-proxy 请求并交给 serveAvatarProxy 处理。
// 边界：不携带账号令牌，仅允许同服或公网 HTTP(S) 图片且体积不超过 2 MiB，拒绝内网探测与非位图响应。
// 逻辑流：1. 核验会话与代次 => 2. 解析并校验目标头像地址 => 3. 查询或合流拉取并校验图片魔数 => 4. 缓存并输出同源响应。

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	api "DysonSphereBox/apiDefinition/forum"
	"DysonSphereBox/core"
	"DysonSphereBox/helper/forum/mediacache"
	"DysonSphereBox/helper/system/account"
)

// 头像代理缓存类别、体积与重定向限制。
const (
	// authorAvatarKind 职责：标识共享图片缓存中的作者头像条目；使用：构造 mediacache.Key；边界：与托管媒体和主页封面隔离。
	authorAvatarKind = "avatar-proxy"
	// avatarProxyMaxBytes 职责：限制单张代理头像响应体上限为 2 MiB；使用：读取上游响应时限长；边界：与头像上传上限保持一致。
	avatarProxyMaxBytes = 2 << 20
	// avatarProxyMaxRedirects 职责：限制头像请求最大重定向跳数；使用：上游 HTTP 客户端重定向校验；边界：防止循环或越权跳转。
	avatarProxyMaxRedirects = 3
	// legacyDefaultAvatarHost 职责：识别旧版系统公共默认头像域名；使用：拦截并交由前端回退内置默认头像；边界：只匹配特定历史地址。
	legacyDefaultAvatarHost = "qmplusimg.henrongyi.top"
	// legacyDefaultAvatarPath 职责：识别旧版系统公共默认头像路径；使用：配合域名过滤历史占位图；边界：不拦截其它路径。
	legacyDefaultAvatarPath = "/gva_header.jpg"
)

// avatarProxyFetchError 表示头像代理抓取失败对应的固定 HTTP 状态码。
// 职责：将上游非 200、体积超限或非图片内容映射为清晰的本地代理状态码。
// 使用：fetchAvatarImage 返回，serveAvatarProxy 转换为响应状态。
// 边界：不透传底层网络或上游响应明细给前端。
type avatarProxyFetchError struct {
	// status 职责：返回给 WebView 的 HTTP 状态码；使用：serveAvatarProxy 写出错误状态；边界：为标准 4xx/5xx 状态码。
	status int
}

// Error 返回固定错误描述以满足 error 接口。
// 职责：支持标准错误传递与 errors.As 提取。
// 使用：Go 错误链处理。
// 边界：仅输出状态文本，不含敏感地址或凭据。
func (err avatarProxyFetchError) Error() string {
	return http.StatusText(err.status)
}

// sharedAvatarHTTPClient 复用短超时 HTTP 客户端抓取远端头像图片。
// 职责：共享连接池并在死链或慢源时快速失败，避免拖慢分享卡片生成。
// 使用：fetchAvatarImage 克隆并注入目标重定向校验后发起请求。
// 边界：不携带任何账号认证头，不用于论坛业务 API。
var sharedAvatarHTTPClient = sync.OnceValue(func() *http.Client {
	return core.NewHTTPClientWithTimeouts(6*time.Second, core.HTTPTransportTimeouts{
		Dial:           3 * time.Second,
		TLSHandshake:   3 * time.Second,
		ResponseHeader: 4 * time.Second,
	})
})

// serveAvatarProxy 以同源方式代理已验证会话请求的用户头像图片。
// 职责：消除 WebView Canvas 绘制跨域头像时的 CORS 污染与加载失败，复用社区两级图片缓存。
// 使用：MediaProxyMiddleware 命中 authorAvatarProxyPrefix 时调用。
// 边界：仅支持 GET/HEAD 且必须校验当前会话代次；绝不附加 x-token，非法地址或非图片内容返回 404/415。
// 逻辑流：1. 校验请求方法、已验证会话与代次 => 2. 解析并安全校验 src 地址 => 3. 命中或合流抓取图片 => 4. 复核会话后输出缓存头。
func serveAvatarProxy(writer http.ResponseWriter, req *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	adapter := account.ServerRequests()
	session, err := adapter.Capture(api.MediaAPI, "")
	if err != nil {
		http.Error(writer, "unauthorized", http.StatusUnauthorized)
		return
	}
	query := req.URL.Query()
	if query.Has("g") {
		expected, parseErr := strconv.ParseUint(query.Get("g"), 10, 64)
		if parseErr != nil || expected != session.Generation {
			http.Error(writer, "stale session", http.StatusUnauthorized)
			return
		}
	}

	baseURL := session.Transport.(*core.HTTPClient).BaseURL()
	targetURL, serverHost, err := resolveAvatarProxyTarget(query.Get("src"), baseURL)
	if err != nil {
		http.NotFound(writer, req)
		return
	}

	key := mediacache.Key{
		Server:  baseURL,
		Subject: session.Subject,
		Kind:    authorAvatarKind,
		Version: targetURL,
	}

	var image *mediacache.Image
	if req.Method == http.MethodHead {
		image = sharedMediaCache().Lookup(key)
		if image == nil {
			image, err = fetchAvatarImage(req.Context(), targetURL, serverHost)
		}
	} else {
		image, err = sharedMediaCache().Load(req.Context(), session.Scope.Context, key, func(_ func()) (*mediacache.Image, error) {
			return fetchAvatarImage(req.Context(), targetURL, serverHost)
		})
	}
	if err != nil {
		var fetchErr avatarProxyFetchError
		if errors.As(err, &fetchErr) {
			http.Error(writer, http.StatusText(fetchErr.status), fetchErr.status)
			return
		}
		if session.Scope.Context.Err() != nil && errors.Is(err, context.Canceled) {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		http.Error(writer, "bad gateway", http.StatusBadGateway)
		return
	}
	if image == nil {
		http.NotFound(writer, req)
		return
	}
	if session.Scope.Context.Err() != nil || session.Current() != nil {
		http.Error(writer, "stale session", http.StatusUnauthorized)
		return
	}
	if req.Context().Err() == nil {
		writeImage(writer, req.Method, image, true)
	}
}

// resolveAvatarProxyTarget 将头像原始路径解析为经过安全校验的绝对 HTTP(S) 地址。
// 职责：支持应用服务器相对路径与外部绝对地址，并拦截旧占位图及未授权私网目标。
// 使用：serveAvatarProxy 发起抓取前调用。
// 边界：拒绝协议相对地址、带账号信息 URL 与非同服私网/本机主机名。
func resolveAvatarProxyTarget(rawSrc, baseURL string) (targetURL string, serverHost string, err error) {
	trimmed := strings.TrimSpace(rawSrc)
	if trimmed == "" || strings.HasPrefix(trimmed, "//") {
		return "", "", errors.New("empty avatar url")
	}
	baseParsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || baseParsed.Scheme == "" || baseParsed.Host == "" {
		return "", "", errors.New("invalid server base url")
	}
	srcParsed, err := url.Parse(trimmed)
	if err != nil || srcParsed.User != nil {
		return "", "", errors.New("invalid avatar url")
	}
	resolved := srcParsed
	if !srcParsed.IsAbs() {
		resolved = baseParsed.ResolveReference(srcParsed)
	}
	serverHost = baseParsed.Hostname()
	if err := validateAvatarTargetURL(resolved, serverHost); err != nil {
		return "", "", err
	}
	return resolved.String(), serverHost, nil
}

// validateAvatarTargetURL 校验头像目标 URL 的协议、主机安全边界与历史占位图规则。
// 职责：统一约束初始请求与每次重定向跳点，避免代理被滥用于内网探测。
// 使用：resolveAvatarProxyTarget 与 fetchAvatarImage 重定向回调共同调用。
// 边界：仅允许 http/https；除当前应用服务器同主机外，禁止访问本机或私网地址。
func validateAvatarTargetURL(target *url.URL, serverHost string) error {
	if target == nil || target.User != nil {
		return errors.New("invalid target")
	}
	scheme := strings.ToLower(target.Scheme)
	if (scheme != "http" && scheme != "https") || target.Host == "" {
		return errors.New("unsupported scheme")
	}
	if strings.EqualFold(target.Host, legacyDefaultAvatarHost) && target.Path == legacyDefaultAvatarPath {
		return errors.New("legacy placeholder")
	}
	host := strings.ToLower(strings.TrimSuffix(target.Hostname(), "."))
	if host == "" {
		return errors.New("empty host")
	}
	if serverHost != "" && strings.EqualFold(host, strings.TrimSuffix(serverHost, ".")) {
		return nil
	}
	if isLocalForumHost(host) {
		return errors.New("forbidden local host")
	}
	if ip := net.ParseIP(host); ip != nil && !isPublicAvatarIP(ip) {
		return errors.New("forbidden private ip")
	}
	return nil
}

// isLocalForumHost 职责：识别常用本机域名；使用：头像与 OSS 跳点校验；边界：调用方先规范化大小写和末尾圆点。
func isLocalForumHost(host string) bool {
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local")
}

// isPublicAvatarIP 判断字面量 IP 是否属于公网可路由地址。
// 职责：拦截回环、私网、链路本地、组播及未指定地址。
// 使用：校验非同服头像目标及 OSS 直连地址。
// 边界：仅基于标准库 IP 段语义判断。
func isPublicAvatarIP(ip net.IP) bool {
	return !ip.IsLoopback() &&
		!ip.IsPrivate() &&
		!ip.IsLinkLocalUnicast() &&
		!ip.IsLinkLocalMulticast() &&
		!ip.IsMulticast() &&
		!ip.IsUnspecified()
}

// fetchAvatarImage 请求上游头像二进制内容并校验位图格式与体积上限。
// 职责：在无认证头条件下抓取头像，限制重定向与字节数并封装为可缓存的 mediacache.Image。
// 使用：serveAvatarProxy 缓存未命中时调用。
// 边界：仅接受 HTTP 200 且经魔数验证的静态位图（JPEG/PNG/GIF/WebP/BMP/AVIF），拒绝 SVG 或网页内容。
func fetchAvatarImage(ctx context.Context, targetURL, serverHost string) (*mediacache.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, avatarProxyFetchError{status: http.StatusBadRequest}
	}
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,image/gif,*/*;q=0.5")

	clientCopy := *sharedAvatarHTTPClient()
	clientCopy.CheckRedirect = func(nextReq *http.Request, via []*http.Request) error {
		if len(via) >= avatarProxyMaxRedirects {
			return avatarProxyFetchError{status: http.StatusBadGateway}
		}
		if validateErr := validateAvatarTargetURL(nextReq.URL, serverHost); validateErr != nil {
			return avatarProxyFetchError{status: http.StatusForbidden}
		}
		return nil
	}

	resp, err := clientCopy.Do(req)
	if err != nil {
		var fetchErr avatarProxyFetchError
		if errors.As(err, &fetchErr) {
			return nil, fetchErr
		}
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound {
			return nil, avatarProxyFetchError{status: http.StatusNotFound}
		}
		return nil, avatarProxyFetchError{status: http.StatusBadGateway}
	}
	if resp.ContentLength > avatarProxyMaxBytes {
		return nil, avatarProxyFetchError{status: http.StatusRequestEntityTooLarge}
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, avatarProxyMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, avatarProxyFetchError{status: http.StatusNotFound}
	}
	if len(data) > avatarProxyMaxBytes {
		return nil, avatarProxyFetchError{status: http.StatusRequestEntityTooLarge}
	}

	contentType, ok := detectSafeAvatarMIME(data, resp.Header.Get("Content-Type"))
	if !ok {
		return nil, avatarProxyFetchError{status: http.StatusUnsupportedMediaType}
	}

	header := make(http.Header)
	header.Set("Content-Type", contentType)
	header.Set("Content-Length", strconv.Itoa(len(data)))
	return &mediacache.Image{Header: header, Data: data}, nil
}

// detectSafeAvatarMIME 基于文件魔数校验响应正文是否为安全位图图片。
// 职责：防止恶意或错误上游返回 HTML、JSON 或含脚本的 SVG 被直接透传或缓存。
// 使用：fetchAvatarImage 写入缓存前调用。
// 边界：只放行 JPEG、PNG、GIF、WebP、BMP 与 AVIF 位图。
func detectSafeAvatarMIME(data []byte, declared string) (string, bool) {
	detected := http.DetectContentType(data)
	switch detected {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp":
		return detected, true
	}
	mediaType, _, _ := mime.ParseMediaType(declared)
	if mediaType == "image/avif" && len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")) {
		brand := string(data[8:12])
		if brand == "avif" || brand == "avis" || brand == "mif1" {
			return "image/avif", true
		}
	}
	return "", false
}
