package forum

// 文件职责：提供社区论坛上传文件校验、安全文件名归一化与下载临时目录管理。
// 使用：由 ForumService 文件选择器、multipart 流式上传与托管资源下载校验调用。
// 边界：只做本地文件探测、格式/体积边界检查与临时目录清理，不发起网络请求或写入游戏目录。

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	api "DysonSphereBox/apiDefinition/forum"
	environmentHelper "DysonSphereBox/helper/environment"
	"DysonSphereBox/helper/modDependence/fileops"
)

// 论坛各类托管文件体积与图片张数上限，与服务端契约保持一致。
const (
	// MaxPostImages 限制单篇帖子正文最多附带 32 张图片（image1..image32）。
	MaxPostImages = 32
	// MaxReplyImages 限制单条回复正文最多附带 4 张图片（image1..image4）。
	MaxReplyImages = 4
	// MaxImageBytes 限制单张正文图片最大为 10 MiB。
	MaxImageBytes int64 = 10 << 20
	// MaxVideoBytes 限制单个正文 MP4 视频最大为 128 MiB。
	MaxVideoBytes int64 = 128 << 20
	// MaxBlueprintBytes 限制单个托管蓝图 .txt 文件最大为 512 KiB。
	MaxBlueprintBytes int64 = 512 << 10
	// MaxModBytes 限制单个托管模组 .zip 文件最大为 256 MiB。
	MaxModBytes int64 = 256 << 20
	// MaxSaveBytes 限制单个托管存档 .dsv 文件最大为 512 MiB。
	MaxSaveBytes int64 = 512 << 20
)

// InspectedFile 描述通过本地校验的待上传文件属性。
// 职责：向选择器和上传器传递规范路径、文件名、体积与识别到的 MIME 类型。
// 使用：InspectLocalFile 返回。
// 边界：不持有打开的文件句柄。
type InspectedFile struct {
	// Path 职责：清理后的绝对路径；使用：后续流式读取或本地预览；边界：指向已验证存在的普通文件。
	Path string
	// Name 职责：安全文件名；使用：界面展示与 multipart 文件名；边界：非空。
	Name string
	// Size 职责：文件字节数；使用：体积展示与上限检查；边界：正整数。
	Size int64
	// Ext 职责：小写扩展名（含点号）；使用：类型展示；边界：与 kind 匹配。
	Ext string
	// ContentType 职责：识别到的真实 MIME 类型；使用：媒体预览与上传校验；边界：非空。
	ContentType string
}

// InspectLocalFile 校验待上传的本地文件类型、魔数与当前生效大小限制。
// 职责：在提交前拦截超限或格式不符的文件，给出清晰错误提示。
// 使用：文件选择对话框回调及草稿恢复调用；需要绑定指定会话限制时请使用 InspectLocalFileWithLimits。
// 边界：仅读取文件头（蓝图文件读取全文检查 UTF-8），不修改原文件。
func InspectLocalFile(kind, rawPath string) (InspectedFile, error) {
	return InspectLocalFileWithLimits(kind, rawPath, ActiveLimits(""))
}

// InspectLocalFileWithLimits 按指定生效论坛限制校验待上传的本地文件类型、魔数与大小。
// 职责：支持发帖、编辑与回复在提交前统一按服务端 config.yaml 下发的体积上限校验本地文件。
// 使用：PublishPost、UpdatePost、PublishReply 及文件选择器调用。
// 边界：仅读取文件头（蓝图文件读取全文检查 UTF-8），不修改原文件。
// 逻辑流：1. 校验路径与普通文件状态 => 2. 校验扩展名与动态上限 => 3. 读取文件头识别 MIME/编码 => 4. 返回 InspectedFile。
func InspectLocalFileWithLimits(kind, rawPath string, limits api.ForumLimits) (InspectedFile, error) {
	limits = NormalizeLimits(limits)
	cleanPath := resolveLocalFilePath(kind, rawPath)
	if cleanPath == "" {
		return InspectedFile{}, InvalidInput("请选择有效文件")
	}
	info, err := os.Stat(cleanPath)
	if err != nil {
		base := strings.TrimSpace(filepath.Base(cleanPath))
		if base != "" && base != "." && base != string(filepath.Separator) {
			return InspectedFile{}, InvalidInput(fmt.Sprintf("无法读取所选文件（%s），请确认文件仍然存在", base))
		}
		return InspectedFile{}, InvalidInput("无法读取所选文件，请确认文件仍然存在")
	}
	if info.IsDir() {
		return InspectedFile{}, InvalidInput("不支持选择文件夹，请选择具体文件")
	}
	if info.Size() <= 0 {
		return InspectedFile{}, InvalidInput("文件内容为空，无法上传")
	}

	ext := strings.ToLower(filepath.Ext(info.Name()))
	switch kind {
	case "image", "cropImage":
		// 裁剪原图只供本地预览；头像与封面的导出文件分别执行上传限制。
		if !info.Mode().IsRegular() {
			return InspectedFile{}, InvalidInput("请选择普通图片文件")
		}
		if kind == "image" && info.Size() > limits.Files.MaxImageBytes {
			return InspectedFile{}, InvalidInput("单张图片不能超过 " + FormatByteLimit(limits.Files.MaxImageBytes))
		}
		mimeType, err := detectImageMIME(cleanPath, ext, kind == "cropImage")
		if err != nil {
			return InspectedFile{}, err
		}
		return InspectedFile{Path: cleanPath, Name: info.Name(), Size: info.Size(), Ext: ext, ContentType: mimeType}, nil

	case "video":
		if info.Size() > limits.Files.MaxVideoBytes {
			return InspectedFile{}, InvalidInput("视频不能超过 " + FormatByteLimit(limits.Files.MaxVideoBytes))
		}
		if ext != ".mp4" {
			return InspectedFile{}, InvalidInput("正文视频仅支持 MP4 格式（.mp4）")
		}
		if err := detectMP4Header(cleanPath); err != nil {
			return InspectedFile{}, err
		}
		return InspectedFile{Path: cleanPath, Name: info.Name(), Size: info.Size(), Ext: ext, ContentType: "video/mp4"}, nil

	case "blueprint":
		if info.Size() > limits.Files.MaxBlueprintBytes {
			return InspectedFile{}, InvalidInput("蓝图文件不能超过 " + FormatByteLimit(limits.Files.MaxBlueprintBytes))
		}
		if ext != ".txt" {
			return InspectedFile{}, InvalidInput("托管蓝图文件仅支持 UTF-8 编码的 .txt 文件")
		}
		raw, err := os.ReadFile(cleanPath)
		if err != nil {
			return InspectedFile{}, InvalidInput("读取蓝图文件失败")
		}
		if !utf8.Valid(raw) || strings.TrimSpace(string(raw)) == "" {
			return InspectedFile{}, InvalidInput("蓝图文件必须为非空的 UTF-8 文本")
		}
		return InspectedFile{Path: cleanPath, Name: info.Name(), Size: info.Size(), Ext: ext, ContentType: "text/plain; charset=utf-8"}, nil

	case "mod":
		if info.Size() > limits.Files.MaxModBytes {
			return InspectedFile{}, InvalidInput("模组压缩包不能超过 " + FormatByteLimit(limits.Files.MaxModBytes))
		}
		if ext != ".zip" {
			return InspectedFile{}, InvalidInput("托管模组文件仅支持 .zip 压缩包")
		}
		if err := detectZIPHeader(cleanPath); err != nil {
			return InspectedFile{}, err
		}
		return InspectedFile{Path: cleanPath, Name: info.Name(), Size: info.Size(), Ext: ext, ContentType: "application/zip"}, nil

	case "save":
		if info.Size() > limits.Files.MaxSaveBytes {
			return InspectedFile{}, InvalidInput("存档文件不能超过 " + FormatByteLimit(limits.Files.MaxSaveBytes))
		}
		if ext != ".dsv" {
			return InspectedFile{}, InvalidInput("托管存档仅支持戴森球主存档（.dsv）")
		}
		return InspectedFile{Path: cleanPath, Name: info.Name(), Size: info.Size(), Ext: ext, ContentType: "application/octet-stream"}, nil

	default:
		return InspectedFile{}, InvalidInput("不支持的文件类型")
	}
}

// resolveLocalFilePath 规范化待检验的本地路径，并兼容历史草稿中相对蓝图库路径（blueprints/...）。
// 职责：将旧版前端误传或草稿落库的相对蓝图库路径安全解析回便携版 appData/blueprints 下的绝对路径。
// 使用：InspectLocalFile 读取文件元数据前调用。
// 边界：仅在 kind 为 blueprint、路径非绝对路径且严格位于 appData/blueprints 子树内时改写，阻止路径穿越。
func resolveLocalFilePath(kind, rawPath string) string {
	cleanPath := strings.TrimSpace(rawPath)
	if cleanPath == "" || filepath.IsAbs(cleanPath) || kind != "blueprint" {
		return cleanPath
	}
	normalized := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(cleanPath)), "./")
	const blueprintsPrefix = "blueprints/"
	if !strings.HasPrefix(strings.ToLower(normalized), blueprintsPrefix) {
		return cleanPath
	}
	relativePath := normalized[len(blueprintsPrefix):]
	if relativePath == "" {
		return cleanPath
	}
	resolver := environmentHelper.Resolver{}
	blueprintsRoot, err := resolver.LibraryRoot("blueprints")
	if err != nil {
		return cleanPath
	}
	candidate := filepath.Join(blueprintsRoot, filepath.FromSlash(relativePath))
	if !fileops.IsSubPath(blueprintsRoot, candidate) {
		return cleanPath
	}
	return candidate
}

// detectImageMIME 校验正文图片与裁剪原图的文件头和扩展名。
// 使用：本地文件检查调用；仅供本地裁剪的原图额外接受 BMP。
// 边界：只检查文件头，完整解码由编辑器负责。
func detectImageMIME(path, ext string, allowBMP bool) (string, error) {
	formatError := "正文图片仅支持 JPEG、PNG、GIF、WebP 格式"
	if allowBMP {
		formatError = "图片原图仅支持 JPEG、PNG、GIF、WebP、BMP 格式"
	}
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
	default:
		if !allowBMP || ext != ".bmp" {
			return "", InvalidInput(formatError)
		}
	}
	header, err := readHeaderBytes(path, 512)
	if err != nil {
		return "", InvalidInput("读取图片文件失败")
	}
	mimeType := http.DetectContentType(header)
	switch mimeType {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return mimeType, nil
	case "image/bmp":
		if allowBMP {
			return mimeType, nil
		}
	}
	return "", InvalidInput("图片文件内容与格式不匹配。" + formatError)
}

// detectMP4Header 校验文件前部是否包含 ISO BMFF ftyp 盒标识。
func detectMP4Header(path string) error {
	header, err := readHeaderBytes(path, 32)
	if err != nil {
		return InvalidInput("读取视频文件失败")
	}
	if len(header) < 12 || string(header[4:8]) != "ftyp" {
		return InvalidInput("视频文件不是有效的 MP4 容器格式")
	}
	return nil
}

// detectZIPHeader 校验文件前部是否具备标准 ZIP 魔数。
func detectZIPHeader(path string) error {
	header, err := readHeaderBytes(path, 4)
	if err != nil {
		return InvalidInput("读取模组压缩包失败")
	}
	if len(header) < 4 || header[0] != 'P' || header[1] != 'K' {
		return InvalidInput("所选模组文件不是有效的 ZIP 压缩包")
	}
	return nil
}

// readHeaderBytes 读取文件开头的最多 n 个字节用于魔数探测。
func readHeaderBytes(path string, n int) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	buf := make([]byte, n)
	readCount, err := file.Read(buf)
	if err != nil && readCount == 0 {
		return nil, err
	}
	return buf[:readCount], nil
}

// SanitizeDownloadFilename 规范化服务端返回的资源展示名，防止路径穿越和 Windows 非法字符。
// 职责：确保下载落盘文件名安全且带有期望扩展名。
// 使用：DownloadVerifiedFile 落盘前调用。
// 边界：不信任任何路径分隔符，仅保留基名并过滤非法字符。
func SanitizeDownloadFilename(rawName, fallbackBase, requiredExt string) string {
	base := strings.TrimSpace(filepath.Base(strings.ReplaceAll(rawName, "\\", "/")))
	if base == "" || base == "." || base == ".." {
		base = fallbackBase
	}
	replacer := strings.NewReplacer(
		"<", "_", ">", "_", ":", "_", "\"", "_", "/", "_", "\\", "_", "|", "_", "?", "_", "*", "_",
	)
	base = strings.TrimSpace(replacer.Replace(base))
	base = strings.Trim(base, ". ")
	if base == "" {
		base = fallbackBase
	}
	if requiredExt != "" && !strings.EqualFold(filepath.Ext(base), requiredExt) {
		base += requiredExt
	}
	return base
}

// CreateDownloadTempDir 在便携版 appData 下创建独立的论坛下载临时目录。
// 职责：为托管资源下载校验提供与游戏目录隔离的临时暂存区并确保目录已创建。
// 使用：DownloadVerifiedFile 下载前调用，调用方使用完毕后需清理返回目录。
// 边界：优先使用 appData/forum/tmp，避免污染用户游戏目录。
func CreateDownloadTempDir(prefix string) (string, error) {
	var randBuf [4]byte
	_, _ = rand.Read(randBuf[:])
	resolver := environmentHelper.Resolver{}
	dir, err := resolver.LibraryRoot("forum", "tmp", fmt.Sprintf("%s-%d-%s", prefix, time.Now().UnixNano(), hex.EncodeToString(randBuf[:])))
	if err != nil {
		return "", failure("requestFailed", "无法创建临时下载目录")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", failure("requestFailed", "无法创建临时下载目录")
	}
	return dir, nil
}

// StageDroppedImage 将无法直接解析磁盘路径的拖入图片安全暂存到便携版临时目录并执行统一图片校验。
// 职责：按当前生效单图体积上限解码并落盘为普通本地文件，供预览和流式上传复用。
// 使用：StageAndRegisterDroppedImages 在前端回退提交 File 二进制时调用。
// 边界：仅接受 JPEG/PNG/GIF/WebP 且体积不超过当前生效单图上限；校验失败自动清理临时目录。
func StageDroppedImage(rawName, contentBase64 string) (InspectedFile, error) {
	return StageDroppedImageWithLimits(rawName, contentBase64, ActiveLimits(""))
}

// StageDroppedImageWithLimits 按指定生效论坛限制暂存并校验拖入的 Base64 图片。
// 逻辑流：1. 清洗并限制 Base64 长度 => 2. 解码并检测 MIME 魔数 => 3. 归一化安全文件名并写入 appData/forum/tmp => 4. 复用 InspectLocalFileWithLimits 复核。
func StageDroppedImageWithLimits(rawName, contentBase64 string, limits api.ForumLimits) (InspectedFile, error) {
	limits = NormalizeLimits(limits)
	maxBytes := limits.Files.MaxImageBytes
	encoded := strings.TrimSpace(contentBase64)
	if idx := strings.Index(encoded, ","); idx >= 0 && strings.HasPrefix(strings.ToLower(encoded[:idx]), "data:") {
		encoded = strings.TrimSpace(encoded[idx+1:])
	}
	if encoded == "" {
		return InspectedFile{}, InvalidInput("文件内容为空，无法上传")
	}
	maxEncodedLen := base64.StdEncoding.EncodedLen(int(maxBytes)) + 16
	if len(encoded) > maxEncodedLen {
		return InspectedFile{}, InvalidInput("单张图片不能超过 " + FormatByteLimit(maxBytes))
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return InspectedFile{}, InvalidInput("无法读取拖入的图片内容，请重试")
	}
	if len(raw) == 0 {
		return InspectedFile{}, InvalidInput("文件内容为空，无法上传")
	}
	if int64(len(raw)) > maxBytes {
		return InspectedFile{}, InvalidInput("单张图片不能超过 " + FormatByteLimit(maxBytes))
	}

	mimeType := http.DetectContentType(raw)
	requiredExt := imageExtForMIME(mimeType)
	if requiredExt == "" {
		return InspectedFile{}, InvalidInput("图片文件内容与格式不匹配，仅支持 JPEG、PNG、GIF、WebP")
	}

	safeName := SanitizeDownloadFilename(rawName, "image", "")
	switch strings.ToLower(filepath.Ext(safeName)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
	default:
		safeName = SanitizeDownloadFilename(rawName, "image", requiredExt)
	}

	tempDir, err := CreateDownloadTempDir("drop-img")
	if err != nil {
		return InspectedFile{}, err
	}
	targetPath := filepath.Join(tempDir, safeName)
	if err := os.WriteFile(targetPath, raw, 0o600); err != nil {
		_ = os.RemoveAll(tempDir)
		return InspectedFile{}, failure("requestFailed", "暂存拖入的图片失败")
	}

	inspected, err := InspectLocalFileWithLimits("image", targetPath, limits)
	if err != nil {
		_ = os.RemoveAll(tempDir)
		return InspectedFile{}, err
	}
	return inspected, nil
}

// imageExtForMIME 将受支持的图片 MIME 类型映射为规范扩展名。
// 职责：为无扩展名或非标准扩展名的拖入图片补全与魔数一致的扩展名。
// 使用：StageDroppedImage 落盘前调用。
// 边界：仅支持 JPEG、PNG、GIF、WebP，其余类型返回空串。
func imageExtForMIME(mimeType string) string {
	switch mimeType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	default:
		return ""
	}
}

// pngMagicHeader 表示标准 PNG 文件的 8 字节文件头魔数。
// 职责：在导出分享卡片 PNG 前校验内容真实性。
// 使用：DecodeShareCardPNG 校验解码后的二进制头部。
// 边界：只读字节切片，禁止修改。
var pngMagicHeader = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// DecodeShareCardPNG 解码并校验前端导出的帖子分享卡片 PNG Base64 数据。
// 职责：去除可选 dataURL 前缀、限制上限 10 MiB 并核对 PNG 魔数，防止写入损坏或非 PNG 内容。
// 使用：ForumService.SaveShareCardImage 在打开保存对话框前调用。
// 边界：空数据、超限或非 PNG 魔数均返回 invalidInput 错误。
func DecodeShareCardPNG(contentBase64 string) ([]byte, error) {
	encoded := strings.TrimSpace(contentBase64)
	if idx := strings.Index(encoded, ","); idx >= 0 && strings.HasPrefix(strings.ToLower(encoded[:idx]), "data:") {
		encoded = strings.TrimSpace(encoded[idx+1:])
	}
	if encoded == "" {
		return nil, InvalidInput("分享卡片图片内容为空，请重新生成后再保存")
	}
	maxEncodedLen := base64.StdEncoding.EncodedLen(int(MaxImageBytes)) + 16
	if len(encoded) > maxEncodedLen {
		return nil, InvalidInput("分享卡片图片超过 10 MiB 大小限制")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, InvalidInput("分享卡片图片编码无效，请重试")
	}
	if len(raw) < len(pngMagicHeader) || !bytes.Equal(raw[:len(pngMagicHeader)], pngMagicHeader) {
		return nil, InvalidInput("导出内容不是有效的 PNG 图片")
	}
	if int64(len(raw)) > MaxImageBytes {
		return nil, InvalidInput("分享卡片图片超过 10 MiB 大小限制")
	}
	return raw, nil
}

// WriteShareCardPNG 将校验通过的分享卡片 PNG 原子写入用户指定的目标文件。
// 职责：通过同目录临时文件落盘后原子重命名，避免写入中断损坏已有文件。
// 使用：ForumService.SaveShareCardImage 在用户确认保存路径后调用。
// 边界：仅允许 .png 普通文件；重命名失败自动清理临时文件。
// 逻辑流：1. 校验 .png 后缀与目标普通文件状态 => 2. 同目录创建临时文件并写入同步 => 3. 原子重命名替换目标路径。
func WriteShareCardPNG(target string, data []byte) error {
	cleanTarget := strings.TrimSpace(target)
	if cleanTarget == "" || !strings.EqualFold(filepath.Ext(cleanTarget), ".png") {
		return InvalidInput("请选择 .png 图片保存路径")
	}
	if info, err := os.Lstat(cleanTarget); err == nil {
		if !info.Mode().IsRegular() {
			return InvalidInput("保存目标必须是普通文件")
		}
	} else if !os.IsNotExist(err) {
		return failure("requestFailed", "无法访问目标保存路径")
	}
	tmp, err := os.CreateTemp(filepath.Dir(cleanTarget), ".dsbox-share-*.tmp")
	if err != nil {
		return failure("requestFailed", "无法在目标目录创建图片文件")
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return failure("requestFailed", "写入分享卡片图片失败")
	}
	if err := tmp.Close(); err != nil {
		return failure("requestFailed", "保存分享卡片图片失败")
	}
	if err := os.Rename(tmpPath, cleanTarget); err != nil {
		return failure("requestFailed", "保存分享卡片图片失败，请确认目标文件未被占用")
	}
	return nil
}
