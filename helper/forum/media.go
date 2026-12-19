package forum

// 文件职责：通过 Wails AssetServer 中间件提供论坛远端媒体鉴权代理与受控本地预览服务。
// 使用：在 main.go 中挂载 MediaProxyMiddleware，供 WebView 的 <img> 和 <video> 读取图片及支持 Range 的 MP4。
// 边界：不向前端暴露 x-token；本地预览仅允许访问经由本应用文件对话框或拖入图片校验登记的令牌路径。

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	api "DysonSphereBox/apiDefinition/forum"
	"DysonSphereBox/core/request"
)

// 媒体中间件拦截路径前缀与本地预览登记表容量上限。
const (
	// remoteMediaPrefix 拦截已发布帖子或回复中的远端图片和 MP4 读取。
	remoteMediaPrefix = "/__dsbox/forum/media/"
	// authorBannerPrefix 拦截指定作者个人主页封面的鉴权图片代理读取。
	authorBannerPrefix = "/__dsbox/forum/author-banner/"
	// authorAvatarProxyPrefix 拦截论坛分享卡片等 Canvas 场景使用的同源作者头像代理读取。
	authorAvatarProxyPrefix = "/__dsbox/forum/avatar-proxy"
	// localPreviewPrefix 拦截编辑器中本地选中图片和 MP4 的受控预览。
	localPreviewPrefix = "/__dsbox/forum/local-preview/"
	// maxLocalPreviewEntries 限制本地预览映射表上限，避免长会话内存增长；需显著大于单帖 32 张图片上限以防草稿编辑误淘汰。
	maxLocalPreviewEntries = 256
)

// localPreviewEntry 保存已登记本地媒体预览文件的元数据。
// 职责：将随机令牌映射到经过校验的本地路径与 MIME 类型。
// 使用：RegisterLocalPreview 写入，serveLocalPreview 读取。
// 边界：只保存来自系统文件对话框并经 InspectLocalFile 校验的路径。
type localPreviewEntry struct {
	// path 职责：本地文件绝对路径；使用：http.ServeContent 打开读取；边界：受控路径。
	path string
	// contentType 职责：图片或视频 MIME 类型；使用：设置响应头；边界：非空。
	contentType string
	// name 职责：文件展示名；使用：ServeContent 辅助；边界：基名。
	name string
}

// localPreviewWriter 职责：固定本地预览的禁止缓存策略；使用：ServeContent；边界：保留原有 Range 响应。
type localPreviewWriter struct{ http.ResponseWriter }

// WriteHeader 职责：在响应提交时重设缓存策略；使用：ServeContent 的成功及错误分支；边界：原状态码不变。
func (writer localPreviewWriter) WriteHeader(status int) {
	writer.Header().Set("Cache-Control", "no-store")
	writer.ResponseWriter.WriteHeader(status)
}

// localPreviewRegistry 维护编辑器待上传媒体的受控本地预览令牌映射。
// 职责：安全隔离前端预览请求与本机文件系统路径。
// 使用：RegisterLocalPreview、RevokeLocalPreviews 与 serveLocalPreview 并发访问。
// 边界：超过上限时按最旧登记顺序淘汰。
var localPreviewRegistry = struct {
	mu       sync.RWMutex
	entries  map[string]localPreviewEntry
	order    []string
	capacity int
}{
	entries:  make(map[string]localPreviewEntry),
	capacity: maxLocalPreviewEntries,
}

// ensureLocalPreviewCapacity 按当前帖子最大图片张数动态扩展本地预览注册表容量，避免高张数配置下预览被过早淘汰。
func ensureLocalPreviewCapacity(maxPostImages int) {
	desired := maxLocalPreviewEntries
	if scaled := maxPostImages * 4; scaled > desired {
		desired = scaled
	}
	localPreviewRegistry.mu.Lock()
	if desired > localPreviewRegistry.capacity {
		localPreviewRegistry.capacity = desired
	}
	localPreviewRegistry.mu.Unlock()
}

// RegisterLocalPreview 为编辑器选中的本地图片或 MP4 注册受控预览 URL。
// 职责：生成不可预测令牌并返回相对路径 /__dsbox/forum/local-preview/{token}。
// 使用：ForumService.SelectImages 与 SelectVideo 在文件校验通过后调用。
// 边界：仅登记已校验的图片或视频文件；超限时自动淘汰最早条目。
func RegisterLocalPreview(file InspectedFile) (token string, previewURL string) {
	var buf [16]byte
	_, _ = rand.Read(buf[:])
	token = hex.EncodeToString(buf[:])

	localPreviewRegistry.mu.Lock()
	defer localPreviewRegistry.mu.Unlock()
	limit := localPreviewRegistry.capacity
	if limit < maxLocalPreviewEntries {
		limit = maxLocalPreviewEntries
	}
	for len(localPreviewRegistry.order) >= limit {
		evict := localPreviewRegistry.order[0]
		localPreviewRegistry.order = localPreviewRegistry.order[1:]
		delete(localPreviewRegistry.entries, evict)
	}
	localPreviewRegistry.entries[token] = localPreviewEntry{
		path:        file.Path,
		contentType: file.ContentType,
		name:        file.Name,
	}
	localPreviewRegistry.order = append(localPreviewRegistry.order, token)
	return token, localPreviewPrefix + token
}

// RevokeLocalPreviews 释放编辑器不再使用的本地预览令牌。
// 职责：草稿清空、移除附件或页面离开时清理映射项。
// 使用：ForumService.ReleaseLocalPreviews 调用。
// 边界：忽略未知或已失效令牌，不删除用户磁盘文件。
func RevokeLocalPreviews(tokens []string) {
	if len(tokens) == 0 {
		return
	}
	removeSet := make(map[string]struct{}, len(tokens))
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token != "" {
			removeSet[token] = struct{}{}
		}
	}
	if len(removeSet) == 0 {
		return
	}

	localPreviewRegistry.mu.Lock()
	defer localPreviewRegistry.mu.Unlock()
	for token := range removeSet {
		delete(localPreviewRegistry.entries, token)
	}
	nextOrder := localPreviewRegistry.order[:0]
	for _, token := range localPreviewRegistry.order {
		if _, removed := removeSet[token]; !removed {
			nextOrder = append(nextOrder, token)
		}
	}
	localPreviewRegistry.order = nextOrder
}

// InspectAndRegisterImages 批量校验本地图片路径并登记受控本地预览令牌。
// 职责：统一复用 InspectLocalFile 与 RegisterLocalPreview，将有效图片路径转换为前端编辑器槽位 DTO。
// 使用：ForumService.SelectImages 与 ForumService.PrepareImages 调用。
// 边界：限制单次数量不超过 maxCount（不超过当前生效发帖图片上限）；任一文件校验失败时回滚本批次已登记的预览令牌并返回明确错误。
// 逻辑流：1. 清洗空白路径并校验数量上限 => 2. 逐个执行魔数与体积校验 => 3. 登记预览令牌并组装 DTO => 4. 失败时撤销已登记令牌。
func InspectAndRegisterImages(rawPaths []string, maxCount int) ([]api.SelectedLocalFile, error) {
	limits := ActiveLimits("")
	if maxCount <= 0 || maxCount > limits.Post.MaxImages {
		maxCount = limits.Post.MaxImages
	}
	paths := make([]string, 0, len(rawPaths))
	for _, rawPath := range rawPaths {
		if trimmed := strings.TrimSpace(rawPath); trimmed != "" {
			paths = append(paths, trimmed)
		}
	}
	if len(paths) == 0 {
		return []api.SelectedLocalFile{}, nil
	}
	if len(paths) > maxCount {
		return nil, InvalidInput("当前最多还能选择 " + strconv.Itoa(maxCount) + " 张图片")
	}

	selected := make([]api.SelectedLocalFile, 0, len(paths))
	registeredTokens := make([]string, 0, len(paths))
	for _, path := range paths {
		inspected, err := InspectLocalFileWithLimits("image", path, limits)
		if err != nil {
			RevokeLocalPreviews(registeredTokens)
			return nil, err
		}
		token, previewURL := RegisterLocalPreview(inspected)
		registeredTokens = append(registeredTokens, token)
		selected = append(selected, api.SelectedLocalFile{
			Path:         inspected.Path,
			Name:         inspected.Name,
			Size:         inspected.Size,
			Ext:          inspected.Ext,
			ContentType:  inspected.ContentType,
			PreviewURL:   previewURL,
			PreviewToken: token,
		})
	}
	return selected, nil
}

// StageAndRegisterDroppedImages 批量暂存无法解析磁盘路径的拖入图片并登记受控本地预览令牌。
// 职责：将前端回退传入的图片 Base64 内容逐张校验落盘并生成统一的编辑器槽位 DTO。
// 使用：ForumService.StageDroppedImages 调用。
// 边界：限制单次数量不超过 maxCount（不超过当前生效发帖图片上限）；任一文件校验失败时撤销本批次预览令牌并清理已创建的临时目录。
// 逻辑流：1. 校验数量上限 => 2. 逐张调用 StageDroppedImageWithLimits 落盘并校验 => 3. 登记预览令牌 => 4. 失败时回滚令牌与临时文件。
func StageAndRegisterDroppedImages(inputs []api.DroppedImageFileInput, maxCount int) ([]api.SelectedLocalFile, error) {
	limits := ActiveLimits("")
	if maxCount <= 0 || maxCount > limits.Post.MaxImages {
		maxCount = limits.Post.MaxImages
	}
	if len(inputs) == 0 {
		return []api.SelectedLocalFile{}, nil
	}
	if len(inputs) > maxCount {
		return nil, InvalidInput("当前最多还能选择 " + strconv.Itoa(maxCount) + " 张图片")
	}

	selected := make([]api.SelectedLocalFile, 0, len(inputs))
	registeredTokens := make([]string, 0, len(inputs))
	stagedDirs := make([]string, 0, len(inputs))
	for _, item := range inputs {
		inspected, err := StageDroppedImageWithLimits(item.Name, item.ContentBase64, limits)
		if err != nil {
			RevokeLocalPreviews(registeredTokens)
			for _, dir := range stagedDirs {
				_ = os.RemoveAll(dir)
			}
			return nil, err
		}
		stagedDirs = append(stagedDirs, filepath.Dir(inspected.Path))
		token, previewURL := RegisterLocalPreview(inspected)
		registeredTokens = append(registeredTokens, token)
		selected = append(selected, api.SelectedLocalFile{
			Path:         inspected.Path,
			Name:         inspected.Name,
			Size:         inspected.Size,
			Ext:          inspected.Ext,
			ContentType:  inspected.ContentType,
			PreviewURL:   previewURL,
			PreviewToken: token,
		})
	}
	return selected, nil
}

// MediaProxyMiddleware 返回挂载在 Wails AssetServer 上的论坛媒体代理中间件。
// 职责：拦截远端论坛媒体代理与编辑器受控本地预览请求，其余路径原样交给默认资源服务器。
// 使用：main.go 配置 assetserver.Options.Middleware 时传入。
// 边界：仅接受 GET 和 HEAD 方法；严禁透传 x-token 或开放任意本地路径读取。
func MediaProxyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		switch {
		case strings.HasPrefix(req.URL.Path, remoteMediaPrefix), strings.HasPrefix(req.URL.Path, authorBannerPrefix):
			serveRemoteMedia(writer, req)
		case req.URL.Path == authorAvatarProxyPrefix:
			serveAvatarProxy(writer, req)
		case strings.HasPrefix(req.URL.Path, localPreviewPrefix):
			serveLocalPreview(writer, req)
		default:
			next.ServeHTTP(writer, req)
		}
	})
}

// mediaErrorStatus 将请求失败映射为 WebView 可处理的本地媒体响应状态。
func mediaErrorStatus(err error) int {
	if detail := request.Details(err); detail != nil {
		switch detail.Kind {
		case request.AuthRequired, request.Unauthorized, request.Stale:
			return http.StatusUnauthorized
		case request.PasswordRequired:
			return http.StatusConflict
		case request.BuildFailed, request.TransportFailed:
			return http.StatusBadGateway
		}
	}
	return http.StatusNotFound
}

// serveLocalPreview 使用 http.ServeContent 提供编辑器本地选中图片或 MP4 的预览（原生支持 Range）。
func serveLocalPreview(writer http.ResponseWriter, req *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(req.URL.Path, localPreviewPrefix)
	localPreviewRegistry.mu.RLock()
	entry, ok := localPreviewRegistry.entries[token]
	localPreviewRegistry.mu.RUnlock()
	if !ok {
		http.NotFound(writer, req)
		return
	}
	file, err := os.Open(entry.path)
	if err != nil {
		http.NotFound(writer, req)
		return
	}
	defer file.Close()

	writer.Header().Set("Content-Type", entry.contentType)
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(localPreviewWriter{writer}, req, entry.name, time.Time{}, file)
}
