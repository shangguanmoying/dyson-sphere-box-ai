package forum

// 文件职责：绑定论坛 multipart 上传和带完整性校验的下载。
// 使用：发布帖子、带图回复和托管资源导入。
// 边界：传输经全局请求适配器，磁盘、内容校验与临时目录由论坛业务负责。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	api "DysonSphereBox/apiDefinition"
	forumAPI "DysonSphereBox/apiDefinition/forum"
	"DysonSphereBox/core/request"
	"DysonSphereBox/helper/system/account"
)

// MultipartFilePart 职责：绑定一个 multipart 字段与已验文件；使用：发帖与带图回复；边界：按字段顺序流式读取。
type MultipartFilePart struct {
	FieldName string
	Data      []byte
	File      InspectedFile
}

// VerifiedResource 职责：保存已在固定账号会话内实时复核的资源元数据与会话作用域；使用：蓝图读取或导入先区分 inline 与 upload 再按需续用同一会话下载；边界：不暴露凭据，仅用于单次操作内衔接下载。
type VerifiedResource struct {
	// Resource 职责：服务端返回的最新可见资源元数据；使用：业务层校验类型与来源；边界：仅代表本次复核快照。
	Resource forumAPI.Resource
	// session 职责：锁定首次复核时的账号会话作用域；使用：后续流式下载核对未切号或切服；边界：不导出给上层。
	session request.Session
}

// VerifiedDownload 职责：交付经长度与 SHA-256 校验的文件；使用：导入或读取；边界：调用方负责 Cleanup。
type VerifiedDownload struct {
	Resource forumAPI.Resource
	TempDir  string
	FilePath string
}

// Cleanup 职责：删除本次临时目录；使用：导入完成或传输失败；边界：空结果可以安全调用。
func (download *VerifiedDownload) Cleanup() {
	if download == nil || strings.TrimSpace(download.TempDir) == "" {
		return
	}
	_ = os.RemoveAll(download.TempDir)
}

// DoMultipart 职责：流式写入正文和本地文件；使用：论坛发布接口；边界：文件按块读取，结束时关闭写入管道。
func DoMultipart[T any](ctx context.Context, desc *api.ApiDesc, input request.Input, field string, draft any, files []MultipartFilePart) (result T, err error) {
	data, err := json.Marshal(draft)
	jsonLimit := MultipartJSONLimit(ActiveLimits(input.SessionKey))
	if err != nil || len(data) > jsonLimit {
		return result, InvalidInput("提交的正文数据无效或超过 " + FormatByteLimit(int64(jsonLimit)) + " 限制")
	}
	reader, pipe := io.Pipe()
	defer reader.Close()
	writer := multipart.NewWriter(pipe)
	input.Body, input.ContentType = reader, writer.FormDataContentType()
	go func() {
		_ = pipe.CloseWithError(writeMultipart(ctx, writer, field, data, files))
	}()
	result, err = request.Do[T](ctx, account.ServerRequests(), desc, input)
	if err != nil {
		if detail := request.Details(err); detail != nil && detail.Kind == request.TransportFailed {
			return result, failure("requestFailed", "上传失败，请检查网络后重试")
		}
		return result, forumRequestFailure(desc, err)
	}
	return result, nil
}

// writeMultipart 先写正文，再按表单顺序打开并关闭各磁盘文件。
func writeMultipart(ctx context.Context, writer *multipart.Writer, field string, data []byte, files []MultipartFilePart) error {
	body, err := writer.CreateFormField(field)
	if err != nil {
		return err
	}
	if _, err := body.Write(data); err != nil {
		return err
	}
	for _, part := range files {
		if err := streamFilePart(ctx, writer, part); err != nil {
			return err
		}
	}
	return writer.Close()
}

// streamFilePart 一次只打开一个本地文件，关闭管道时复制随即返回。
func streamFilePart(ctx context.Context, writer *multipart.Writer, part MultipartFilePart) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if part.Data != nil {
		field, err := writer.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {mime.FormatMediaType("form-data", map[string]string{"name": part.FieldName, "filename": part.File.Name})},
			"Content-Type":        {part.File.ContentType},
		})
		if err != nil {
			return err
		}
		_, err = field.Write(part.Data)
		return err
	}
	file, err := os.Open(part.File.Path)
	if err != nil {
		return err
	}
	defer file.Close()
	field, err := writer.CreateFormFile(part.FieldName, part.File.Name)
	if err != nil {
		return err
	}
	_, err = io.Copy(field, file)
	return err
}

// VerifyResource 职责：在固定账号会话内实时复核单个可见资源的最新元数据并校验资源类型；使用：蓝图获取、蓝图导入以及托管文件下载前调用；边界：仅发起一次资源元数据查询，不直接下载文件内容。
// 逻辑流：1. 校验资源 ID 并捕获会话 => 2. 调用 ResourceAPI 核对最新元数据 => 3. 校验预期类型并返回绑定会话的复核结果。
func VerifyResource(ctx context.Context, sessionKey string, resourceID uint, expectedType string) (*VerifiedResource, error) {
	input, err := IDInput(sessionKey, resourceID)
	if err != nil {
		return nil, err
	}
	adapter := account.ServerRequests()
	initial, err := adapter.Capture(forumAPI.ResourceAPI, sessionKey)
	if err != nil {
		return nil, forumRequestFailure(forumAPI.ResourceAPI, err)
	}
	input.Session = &initial
	resource, err := DoJSON[forumAPI.Resource](ctx, forumAPI.ResourceAPI, input)
	if err != nil {
		return nil, err
	}
	if expectedType != "" && resource.Type != expectedType {
		return nil, InvalidInput("目标资源类型与当前操作不匹配")
	}
	return &VerifiedResource{Resource: resource, session: initial}, nil
}

// DownloadCapturedFile 职责：基于 VerifyResource 已复核的资源和锁定会话流式下载并校验托管文件；使用：已核对过 inline/upload 来源的蓝图读取与导入流程；边界：避免重复查询资源元数据，切号或切服时拒绝下载并清理临时目录。
// 逻辑流：1. 校验 upload 来源 => 2. 在原会话作用域内捕获下载凭据 => 3. 流式下载并验证长度与 SHA-256 => 4. 失败清理临时目录，成功返回文件路径。
func DownloadCapturedFile(ctx context.Context, verified *VerifiedResource, requiredExt string) (*VerifiedDownload, error) {
	if verified == nil || verified.Resource.ID == 0 {
		return nil, InvalidInput("缺少有效的资源复核结果")
	}
	resource := verified.Resource
	if resource.Source != "upload" {
		return nil, InvalidInput("该资源不是可下载的托管文件")
	}
	adapter := account.ServerRequests()
	access, err := adapter.Capture(forumAPI.DownloadAPI, verified.session.Scope.ID)
	if err != nil || access.Scope != verified.session.Scope {
		return nil, failure("stale", "账号会话已切换")
	}
	input, err := IDInput(verified.session.Scope.ID, resource.ID)
	if err != nil {
		return nil, err
	}
	input.Session = &access
	var download *VerifiedDownload
	err = streamForumResource(ctx, adapter, forumAPI.DownloadAPI, input, func(resp *http.Response, redirectHeaders http.Header) error {
		var writeErr error
		download, writeErr = saveVerifiedDownload(resp, redirectHeaders, resource, resource.ID, requiredExt)
		return writeErr
	})
	if err != nil {
		download.Cleanup()
		if errors.Is(err, errInvalidOSSLocation) {
			return nil, failure("requestFailed", errInvalidOSSLocation.Error())
		}
		return nil, forumRequestFailure(forumAPI.DownloadAPI, err)
	}
	return download, nil
}

// DownloadVerifiedFile 职责：实时复核并下载托管文件；使用：存档或托管 Mod 导入；边界：复核与下载固定同一会话，允许该会话续期。
func DownloadVerifiedFile(ctx context.Context, sessionKey string, resourceID uint, expectedType, requiredExt string) (*VerifiedDownload, error) {
	verified, err := VerifyResource(ctx, sessionKey, resourceID, expectedType)
	if err != nil {
		return nil, err
	}
	return DownloadCapturedFile(ctx, verified, requiredExt)
}

// saveVerifiedDownload 职责：流式暂存并校验字节数和 SHA-256；使用：托管资源下载；边界：直连摘要仅信任 Slim，校验失败清理暂存目录。
func saveVerifiedDownload(resp *http.Response, redirectHeaders http.Header, resource forumAPI.Resource, resourceID uint, requiredExt string) (result *VerifiedDownload, resultErr error) {
	expectedLength := resp.ContentLength
	if header := strings.TrimSpace(resp.Header.Get("Content-Length")); header != "" {
		parsed, err := strconv.ParseInt(header, 10, 64)
		if err != nil || parsed <= 0 {
			return nil, failure("checksumMismatch", "资源响应长度无效")
		}
		expectedLength = parsed
	}
	if expectedLength <= 0 || expectedLength == math.MaxInt64 {
		return nil, failure("checksumMismatch", "服务端未提供有效的资源长度")
	}
	if resource.Size > 0 && expectedLength != resource.Size {
		return nil, failure("checksumMismatch", "下载文件长度与资源记录不一致")
	}
	shaHeaders := resp.Header
	recordedSHA := resource.SHA256
	if redirectHeaders != nil {
		shaHeaders = redirectHeaders
		recordedSHA = strings.TrimSpace(recordedSHA)
	}
	expectedSHA := strings.ToLower(strings.TrimSpace(shaHeaders.Get("X-Content-SHA256")))
	if redirectHeaders != nil && expectedSHA == "" {
		expectedSHA = strings.ToLower(recordedSHA)
	}
	if expectedSHA == "" {
		return nil, failure("checksumMismatch", "服务端未提供文件校验摘要")
	}
	if recordedSHA != "" && !strings.EqualFold(expectedSHA, recordedSHA) {
		return nil, failure("checksumMismatch", "下载校验摘要与资源记录不一致")
	}
	tempDir, err := CreateDownloadTempDir("dl")
	if err != nil {
		return nil, err
	}
	defer func() {
		if resultErr != nil {
			_ = os.RemoveAll(tempDir)
		}
	}()

	displayName := resource.Name
	for _, headers := range []http.Header{resp.Header, redirectHeaders} {
		if _, params, err := mime.ParseMediaType(headers.Get("Content-Disposition")); err == nil && strings.TrimSpace(params["filename"]) != "" {
			displayName = params["filename"]
			break
		}
	}
	safeName := SanitizeDownloadFilename(displayName, "forum-resource-"+strconv.FormatUint(uint64(resourceID), 10), requiredExt)
	filePath := filepath.Join(tempDir, safeName)
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, failure("requestFailed", "无法创建临时下载文件")
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(file, hasher), io.LimitReader(resp.Body, expectedLength+1))
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		return nil, failure("requestFailed", "下载文件写入失败，请重试")
	}
	if written != expectedLength {
		return nil, failure("checksumMismatch", "下载文件大小不完整，已中止导入")
	}
	if hex.EncodeToString(hasher.Sum(nil)) != expectedSHA {
		return nil, failure("checksumMismatch", "下载文件 SHA-256 校验失败，已中止导入")
	}
	return &VerifiedDownload{Resource: resource, TempDir: tempDir, FilePath: filePath}, nil
}
