package forum

// 文件职责：代理已验证会话的远端媒体，供 WebView 和社区预热共同读取。
// 使用：媒体中间件与预热协调器。边界：仅缓存完整鉴权图片，既有视频及 Range 响应保持流式转发。

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	boxAPI "DysonSphereBox/apiDefinition"
	api "DysonSphereBox/apiDefinition/forum"
	"DysonSphereBox/core"
	"DysonSphereBox/core/request"
	"DysonSphereBox/helper/environment"
	"DysonSphereBox/helper/forum/mediacache"
	"DysonSphereBox/helper/system/account"
)

// 媒体端点身份用于持久键与写后失效。
const (
	// mediaKind 职责：标识托管媒体；使用：代理与预热；边界：资源 ID 独立于作者 ID。
	mediaKind = "media"
	// authorBannerKind 职责：标识作者封面；使用：代理与写后失效；边界：ID 为作者 ID。
	authorBannerKind = "author-banner"
)

// sharedMediaCache 职责：延迟解析便携目录并构建唯一缓存；使用：媒体读写；边界：目录不可用时保留内存层。
var sharedMediaCache = sync.OnceValue(func() *mediacache.Cache {
	dir, _ := (environment.Resolver{}).LibraryRoot("cache", "community-media")
	return mediacache.New(dir, 24<<20, 150<<20)
})

// remoteMedia 职责：固定代理目标与缓存身份；使用：解析受控路径；边界：请求不能指定上游主机或路径。
type remoteMedia struct {
	kind, version string
	id            uint64
}

// parseRemoteMedia 职责：解析中间件已匹配的远端媒体路径；使用：WebView 请求；边界：拒绝非法资源或作者 ID。
func parseRemoteMedia(target *url.URL) (media remoteMedia, ok bool) {
	rawID, found := strings.CutPrefix(target.Path, remoteMediaPrefix)
	media.kind = mediaKind
	if !found {
		rawID, found = strings.CutPrefix(target.Path, authorBannerPrefix)
		media.kind = authorBannerKind
	}
	if !found {
		return media, false
	}
	media.version = strings.TrimSpace(target.Query().Get("v"))
	id, err := strconv.ParseUint(rawID, 10, strconv.IntSize)
	media.id = id
	return media, err == nil && id > 0
}

// endpoint 职责：选择 GET 或 HEAD 计划；使用：请求适配器；边界：只访问已注册的两组鉴权端点。
func (media remoteMedia) endpoint(method string) *boxAPI.ApiDesc {
	if media.kind == authorBannerKind {
		if method == http.MethodHead {
			return api.AuthorBannerHeadAPI
		}
		return api.AuthorBannerAPI
	}
	if method == http.MethodHead {
		return api.MediaHeadAPI
	}
	return api.MediaAPI
}

// input 职责：绑定已鉴权会话、媒体 ID 与可选版本；使用：缓存和直通加载器；边界：保持托管媒体原有上游路径。
func (media remoteMedia) input(session *request.Session) request.Input {
	input := request.Input{
		PathParams: api.IDPathParams{ID: uint(media.id)},
		Session:    session,
	}
	if media.kind == authorBannerKind && media.version != "" {
		input.Query = url.Values{"v": {media.version}}
	}
	return input
}

// cacheKey 职责：从捕获的会话派生持久键；使用：读写两级缓存；边界：绝不读取全局可变的服务器引用。
func (media remoteMedia) cacheKey(session request.Session) mediacache.Key {
	return mediacache.Key{
		Server:  session.Transport.(*core.HTTPClient).BaseURL(),
		Subject: session.Subject, Kind: media.kind, ID: media.id, Version: media.version,
	}
}

// serveRemoteMedia 职责：鉴权后读取远端媒体；使用：Wails 中间件；边界：未携带代次的旧 URL 鉴权直通，避免 WebView 复用不含会话标识的 URL。
// 逻辑流：1. 捕获并核验代次 => 2. Range/旧 URL 直通，HEAD 可命中元数据 => 3. GET 合流 => 4. 再验会话并交付。
func serveRemoteMedia(writer http.ResponseWriter, req *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	media, ok := parseRemoteMedia(req.URL)
	if !ok {
		http.NotFound(writer, req)
		return
	}
	adapter := account.ServerRequests()
	desc := media.endpoint(req.Method)
	session, err := adapter.Capture(desc, "")
	if err != nil {
		http.Error(writer, "unauthorized", http.StatusUnauthorized)
		return
	}
	query := req.URL.Query()
	hasGeneration := query.Has("g")
	if hasGeneration {
		expected, err := strconv.ParseUint(query.Get("g"), 10, 64)
		if err != nil || expected != session.Generation {
			http.Error(writer, "stale session", http.StatusUnauthorized)
			return
		}
	}

	input := media.input(&session)
	input.Range, input.IfRange = req.Header.Get("Range"), req.Header.Get("If-Range")
	started := false
	pass := func(resp *http.Response) error {
		started = true
		return writeMedia(writer, req.Method, resp, false)
	}
	var image *mediacache.Image
	switch {
	case !hasGeneration || len(req.Header.Values("Range")) > 0 || (desc.OSSRedirect && input.IfRange != ""):
	case req.Method == http.MethodHead:
		image = sharedMediaCache().Lookup(media.cacheKey(session))
	default:
		image, err = media.loadImage(req.Context(), session, pass)
		if errors.Is(err, mediacache.ErrInvalidated) && !started {
			image, err = media.loadImage(req.Context(), session, pass)
		}
	}
	if !started && err == nil {
		if image != nil {
			if session.Scope.Context.Err() != nil || session.Current() != nil {
				http.Error(writer, "stale session", http.StatusUnauthorized)
				return
			}
			if req.Context().Err() == nil {
				// 无版本的作者封面必须经过 Go 层，才能观察到上传或删除后的失效。
				writeImage(writer, req.Method, image, media.kind != authorBannerKind || media.version != "")
			}
			return
		}
		err = streamForumResource(req.Context(), adapter, desc, input, func(resp *http.Response, _ http.Header) error {
			return pass(resp)
		})
	}
	if err != nil && !started {
		status := mediaErrorStatus(err)
		if session.Scope.Context.Err() != nil && errors.Is(err, context.Canceled) {
			status = http.StatusUnauthorized
		}
		if errors.Is(err, errInvalidOSSLocation) {
			http.Error(writer, errInvalidOSSLocation.Error(), http.StatusBadGateway)
			return
		}
		http.Error(writer, http.StatusText(status), status)
	}
}

// loadImage 职责：只合流并保存完整的小图片；使用：带代次的 GET 和后台预热；边界：无法缓存的正文由原调用方直通或丢弃。
func (media remoteMedia) loadImage(ctx context.Context, session request.Session, pass func(*http.Response) error) (*mediacache.Image, error) {
	return sharedMediaCache().Load(ctx, session.Scope.Context, media.cacheKey(session), func(unshare func()) (*mediacache.Image, error) {
		var image *mediacache.Image
		err := streamForumResource(ctx, account.ServerRequests(), media.endpoint(http.MethodGet), media.input(&session), func(resp *http.Response, _ http.Header) error {
			passThrough := func() error {
				unshare()
				if pass != nil {
					return pass(resp)
				}
				return nil
			}
			mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
			if resp.StatusCode != http.StatusOK || !strings.HasPrefix(mediaType, "image/") ||
				resp.ContentLength > mediacache.MaxImageBytes {
				return passThrough()
			}
			data, err := io.ReadAll(io.LimitReader(resp.Body, mediacache.MaxImageBytes+1))
			if err != nil {
				return &request.Error{Kind: request.TransportFailed}
			}
			if len(data) == 0 || len(data) > mediacache.MaxImageBytes {
				original := resp.Body
				resp.Body = struct {
					io.Reader
					io.Closer
				}{io.MultiReader(bytes.NewReader(data), original), original}
				return passThrough()
			}
			header := make(http.Header)
			copyMediaHeaders(header, resp.Header)
			header.Set("Content-Length", strconv.Itoa(len(data)))
			image = &mediacache.Image{Header: header, Data: data}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return image, nil
	})
}

// WarmMedia 职责：为已验证会话预拉一张帖子图片；使用：社区 L2 队列；边界：超时、视频和其他失败静默结束。
func WarmMedia(ctx context.Context, sessionKey string, id uint) {
	media := remoteMedia{kind: mediaKind, id: uint64(id)}
	session, err := account.ServerRequests().Capture(api.MediaAPI, sessionKey)
	if err == nil {
		ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		_, _ = media.loadImage(ctx, session, nil)
	}
}

// writeImage 职责：输出缓存中的完整图片或 HEAD 元数据；使用：交付前已核对会话；边界：不可修改共享图片。
func writeImage(writer http.ResponseWriter, method string, image *mediacache.Image, cacheable bool) {
	_ = writeMedia(writer, method, &http.Response{
		StatusCode: http.StatusOK, Header: image.Header, Body: io.NopCloser(bytes.NewReader(image.Data)),
	}, cacheable)
}

// copyMediaHeaders 职责：按白名单复制媒体头；使用：代理响应与磁盘元数据；边界：禁止透传认证头。
func copyMediaHeaders(dst, src http.Header) {
	for _, header := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Content-Disposition"} {
		if value := src.Get(header); value != "" {
			dst.Set(header, value)
		}
	}
}

// writeMedia 职责：回写流或图片；使用：媒体代理；边界：只有已鉴权且符合缓存条件的图片允许 WebView 缓存。
func writeMedia(writer http.ResponseWriter, method string, resp *http.Response, cacheable bool) error {
	copyMediaHeaders(writer.Header(), resp.Header)
	writer.Header().Set("Cache-Control", "no-store")
	if cacheable {
		writer.Header().Set("Cache-Control", "private, max-age=300")
	}
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.WriteHeader(resp.StatusCode)
	if method != http.MethodHead {
		_, err := io.Copy(writer, resp.Body)
		return err
	}
	return nil
}
