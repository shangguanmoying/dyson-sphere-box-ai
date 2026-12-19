package forum

// 文件职责：提供社区论坛本地草稿箱的 SQLite 持久化读写、作用域隔离与本地媒体预览恢复辅助。
// 使用：由 service/forum/drafts.go 在列举、读取、保存和删除本地草稿时调用。
// 边界：按服务器地址与账号主体隔离，不保存令牌或大文件二进制；加载草稿时自动校验本地文件存活性并重建预览令牌。

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	api "DysonSphereBox/apiDefinition/forum"
	"DysonSphereBox/core"
	"DysonSphereBox/helper/system/account"
	forumModel "DysonSphereBox/model/forum"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// 草稿存储约束与纯文本摘要清洗规则。
const (
	// maxLocalDraftExcerptRunes 职责：限制本地草稿列表摘要最大字符数；使用：BuildDraftExcerpt 截断；边界：不超过数据库列长。
	maxLocalDraftExcerptRunes = 160
	// maxLocalDraftBindingsBytes 职责：限制草稿绑定 JSON 快照上限为 1 MiB；使用：SaveLocalDraft 校验；边界：内联蓝图最大 512 KiB。
	maxLocalDraftBindingsBytes = 1 << 20
)

// draftMarkdownNoisePattern 用于生成草稿纯文本摘要时移除正文资源标签。
// 职责：去除独立块级资源占位标记，避免原始标签键暴露在草稿箱列表摘要中。
// 使用：buildDraftExcerpt 内部调用。
// 边界：仅用于列表摘要展示，不修改原始正文。
var draftMarkdownNoisePattern = regexp.MustCompile(`\[\[resource:[A-Za-z0-9_-]+\]\]`)

// draftEmojiTokenPattern 用于识别本地草稿正文中的有效表情短码标签。
// 职责：与服务端及前端共同遵循 [[emoji:<pack>:<id>]] 语法，在提取本地草稿摘要时统一转为 [表情]。
// 使用：buildDraftExcerpt 内部调用。
// 边界：仅用于纯文本摘要展示，不修改原始正文，也不维护本地表情词典。
var draftEmojiTokenPattern = regexp.MustCompile(`\[\[emoji:[a-z][a-z0-9_-]{0,23}:[a-z][a-z0-9_-]{0,31}\]\]`)

// persistedDraftBindings 描述本地草稿中持久化的前端资源绑定 JSON 结构。
// 职责：在读取草稿时按字段重新校验本机文件路径并为图片/视频重新注册受控预览地址。
// 使用：hydrateDraftBindings 编解码草稿 JSON 快照。
// 边界：仅保留与新建帖子相关的本地绑定，不持久化远端已有资源。
type persistedDraftBindings struct {
	// Images 职责：保存 image1..image32 本地文件绑定；使用：恢复预览令牌；边界：文件缺失时剔除并提示。
	Images map[string]*api.SelectedLocalFile `json:"images"`
	// Video 职责：保存单个 MP4 视频本地绑定；使用：恢复预览令牌；边界：文件缺失时清空并提示。
	Video *api.SelectedLocalFile `json:"video"`
	// Blueprint 职责：保存内联或本地蓝图文件绑定；使用：恢复蓝图绑定；边界：本地文件缺失时清空并提示。
	Blueprint *persistedBlueprintDraft `json:"blueprint"`
	// Mod 职责：保存 Thunderstore 引用或本地模组文件绑定；使用：恢复模组绑定；边界：本地文件缺失时清空并提示。
	Mod *persistedModDraft `json:"mod"`
	// Save 职责：保存本地 .dsv 存档绑定；使用：恢复存档绑定；边界：文件缺失时清空并提示。
	Save *api.SelectedLocalFile `json:"save"`
}

// persistedBlueprintDraft 描述草稿快照中的蓝图绑定项。
// 职责：兼容内联蓝图编码与本地 .txt 蓝图文件两种模式。
// 使用：persistedDraftBindings.Blueprint 字段。
// 边界：仅负责 JSON 往返与本地文件存活性检查。
type persistedBlueprintDraft struct {
	// Mode 职责：蓝图来源模式（file 或 inline）；使用：区分文件检查分支；边界：字符串枚举。
	Mode string `json:"mode"`
	// Name 职责：蓝图名称；使用：展示与恢复；边界：纯文本。
	Name string `json:"name"`
	// File 职责：本地 .txt 蓝图文件信息；使用：mode=file 时复核文件存在性；边界：inline 时为空。
	File *api.SelectedLocalFile `json:"file,omitempty"`
	// BlueprintCode 职责：内联蓝图编码；使用：mode=inline 时恢复；边界：file 时为空。
	BlueprintCode string `json:"blueprintCode,omitempty"`
}

// persistedModDraft 描述草稿快照中的模组绑定项。
// 职责：兼容 Thunderstore 市场引用与本地 .zip 模组文件两种模式。
// 使用：persistedDraftBindings.Mod 字段。
// 边界：仅负责 JSON 往返与本地文件存活性检查。
type persistedModDraft struct {
	// Mode 职责：模组来源模式（file 或 thunderstore）；使用：区分文件检查分支；边界：字符串枚举。
	Mode string `json:"mode"`
	// Label 职责：模组展示名；使用：恢复界面展示；边界：纯文本。
	Label string `json:"label"`
	// File 职责：本地 .zip 文件信息；使用：mode=file 时复核文件存在性；边界：thunderstore 时为空。
	File *api.SelectedLocalFile `json:"file,omitempty"`
	// Namespace 职责：Thunderstore 命名空间；使用：市场坐标恢复；边界：可选。
	Namespace string `json:"namespace,omitempty"`
	// PackageName 职责：Thunderstore 包名；使用：市场坐标恢复；边界：可选。
	PackageName string `json:"packageName,omitempty"`
	// Version 职责：Thunderstore 版本号；使用：市场坐标恢复；边界：可选。
	Version string `json:"version,omitempty"`
	// URL 职责：Thunderstore 规范化链接；使用：市场链接恢复；边界：可选。
	URL string `json:"url,omitempty"`
}

// ResolveDraftScope 校验当前已验证账号会话并返回持久化草稿隔离键。
// 职责：使用服务器基址与账号主体 ID 构造跨重启稳定、跨账号隔离的 ScopeKey。
// 使用：service/forum/drafts.go 所有本地草稿读写方法入口调用。
// 边界：未登录、待改密或会话切走时拒绝并返回标准论坛错误；不包含 token 或会话代次。
func ResolveDraftScope(sessionKey string) (string, error) {
	session, err := account.ServerRequests().Capture(api.MyOverviewAPI, sessionKey)
	if err != nil {
		return "", forumRequestFailure(api.MyOverviewAPI, err)
	}
	parts := strings.Split(session.Scope.ID, "\n")
	if len(parts) < 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return "", failure("unauthorized", "请先登录并完成账号验证")
	}
	return strings.TrimSpace(parts[0]) + "\n" + strings.TrimSpace(parts[1]), nil
}

// ListDrafts 按最近更新时间倒序查询当前账号作用域下的全部本地草稿摘要。
// 职责：从 SQLite 读取摘要列表而不传输封面和完整正文。
// 使用：ForumService.ListLocalDrafts 调用。
// 边界：数据库未就绪时返回错误；无记录返回空切片。
func ListDrafts(scopeKey string) ([]api.LocalDraftSummary, error) {
	if core.GLOBAL.DB == nil {
		return nil, failure("unavailable", "本地数据库尚未就绪")
	}
	var rows []forumModel.Draft
	err := core.GLOBAL.DB.
		Select("id", "category_id", "title", "excerpt", "cover_jpeg", "resource_summary", "updated_at").
		Where("scope_key = ?", scopeKey).
		Order("updated_at DESC, id DESC").
		Find(&rows).Error
	if err != nil {
		return nil, failure("requestFailed", "读取本地草稿列表失败")
	}
	items := make([]api.LocalDraftSummary, 0, len(rows))
	for _, row := range rows {
		items = append(items, toLocalDraftSummary(row))
	}
	return items, nil
}

// GetDraft 读取单条本地草稿并重新校验本机文件与媒体预览令牌。
// 职责：返回可直接回填到发帖编辑器的草稿详情及缺失文件清单。
// 使用：ForumService.GetLocalDraft 调用。
// 边界：跨账号作用域的 ID 视为 notFound；不删除磁盘文件。
// 逻辑流：1. 按 scopeKey + ID 查询记录 => 2. 复核已绑本地文件并重建图片/视频预览 => 3. 返回完整 DTO 与缺失提示。
func GetDraft(scopeKey string, id uint64) (api.LocalDraftDetail, error) {
	if core.GLOBAL.DB == nil {
		return api.LocalDraftDetail{}, failure("unavailable", "本地数据库尚未就绪")
	}
	var row forumModel.Draft
	err := core.GLOBAL.DB.Where("scope_key = ? AND id = ?", scopeKey, id).First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.LocalDraftDetail{}, failure("notFound", "本地草稿不存在或已被删除")
		}
		return api.LocalDraftDetail{}, failure("requestFailed", "读取本地草稿失败")
	}

	bindingsJSON, missing := hydrateDraftBindings(row.Bindings)
	if missing == nil {
		missing = []string{}
	}
	return api.LocalDraftDetail{
		ID:           row.ID,
		CategoryID:   row.CategoryID,
		Title:        row.Title,
		Body:         row.Body,
		CoverJPEG:    row.CoverJPEG,
		BindingsJSON: bindingsJSON,
		MissingFiles: missing,
		UpdatedAt:    row.UpdatedAt.Format(time.RFC3339),
	}, nil
}

// SaveDraft 新建或原地更新当前账号作用域下的本地草稿。
// 职责：校验草稿字段与绑定 JSON，落盘 SQLite 并返回最新摘要。
// 使用：ForumService.SaveLocalDraft 调用。
// 边界：ID > 0 但不属于当前作用域时返回 notFound；存储前清除临时预览令牌字段避免脏令牌落库。
// 逻辑流：1. 清洗绑定 JSON 去掉旧 previewToken => 2. 生成纯文本摘要 => 3. 新建或更新 SQLite 记录 => 4. 返回摘要。
func SaveDraft(scopeKey string, input api.SaveLocalDraftRequest) (api.LocalDraftSummary, error) {
	if core.GLOBAL.DB == nil {
		return api.LocalDraftSummary{}, failure("unavailable", "本地数据库尚未就绪")
	}
	cleanedBindings, err := sanitizeDraftBindingsForStorage(input.BindingsJSON, LocalDraftBindingsLimit(ActiveLimits(input.SessionKey)))
	if err != nil {
		return api.LocalDraftSummary{}, err
	}

	now := time.Now()
	title := strings.TrimSpace(input.Title)
	excerpt := buildDraftExcerpt(input.Body)
	summary := strings.TrimSpace(input.ResourceSummary)

	if input.ID == 0 {
		record := forumModel.Draft{
			ScopeKey:        scopeKey,
			CategoryID:      input.CategoryID,
			Title:           title,
			Excerpt:         excerpt,
			Body:            input.Body,
			CoverJPEG:       input.CoverJPEG,
			ResourceSummary: summary,
			Bindings:        datatypes.JSON(cleanedBindings),
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := core.GLOBAL.DB.Create(&record).Error; err != nil {
			return api.LocalDraftSummary{}, failure("requestFailed", "保存本地草稿失败")
		}
		return toLocalDraftSummary(record), nil
	}

	var existing forumModel.Draft
	err = core.GLOBAL.DB.Where("scope_key = ? AND id = ?", scopeKey, input.ID).First(&existing).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.LocalDraftSummary{}, failure("notFound", "要更新的本地草稿不存在")
		}
		return api.LocalDraftSummary{}, failure("requestFailed", "查询本地草稿失败")
	}
	existing.CategoryID = input.CategoryID
	existing.Title = title
	existing.Excerpt = excerpt
	existing.Body = input.Body
	existing.CoverJPEG = input.CoverJPEG
	existing.ResourceSummary = summary
	existing.Bindings = datatypes.JSON(cleanedBindings)
	existing.UpdatedAt = now
	if err := core.GLOBAL.DB.Save(&existing).Error; err != nil {
		return api.LocalDraftSummary{}, failure("requestFailed", "更新本地草稿失败")
	}
	return toLocalDraftSummary(existing), nil
}

// DeleteDraft 删除当前账号作用域下指定 ID 的本地草稿。
// 职责：按作用域安全删除 SQLite 草稿记录。
// 使用：ForumService.DeleteLocalDraft 调用（幂等：记录不存在也视作成功）。
// 边界：不触碰用户本地文件或远端帖子。
func DeleteDraft(scopeKey string, id uint64) error {
	if core.GLOBAL.DB == nil {
		return failure("unavailable", "本地数据库尚未就绪")
	}
	if err := core.GLOBAL.DB.Where("scope_key = ? AND id = ?", scopeKey, id).Delete(&forumModel.Draft{}).Error; err != nil {
		return failure("requestFailed", "删除本地草稿失败")
	}
	return nil
}

// toLocalDraftSummary 将数据库草稿记录转换为前端草稿箱列表项摘要。
// 职责：裁剪大字段，仅暴露摘要与封面存在标记。
// 使用：ListDrafts 与 SaveDraft 复用。
// 边界：纯转换，无副作用。
func toLocalDraftSummary(row forumModel.Draft) api.LocalDraftSummary {
	return api.LocalDraftSummary{
		ID:              row.ID,
		CategoryID:      row.CategoryID,
		Title:           row.Title,
		Excerpt:         row.Excerpt,
		HasCover:        strings.TrimSpace(row.CoverJPEG) != "",
		ResourceSummary: row.ResourceSummary,
		UpdatedAt:       row.UpdatedAt.Format(time.RFC3339),
	}
}

// buildDraftExcerpt 从 Markdown 正文提取紧凑纯文本摘要供草稿箱列表展示。
// 职责：去除资源标签、将有效表情短码替换为 [表情] 并清洗常见 Markdown 标点后截断至 maxLocalDraftExcerptRunes。
// 使用：SaveDraft 调用。
// 边界：仅用于摘要展示，空正文返回空串；截断不会拆断原始表情标签。
func buildDraftExcerpt(body string) string {
	cleaned := draftMarkdownNoisePattern.ReplaceAllString(body, " ")
	cleaned = draftEmojiTokenPattern.ReplaceAllString(cleaned, " [表情] ")
	replacer := strings.NewReplacer("#", " ", "`", " ", "*", " ", "_", " ", ">", " ", "\r", " ", "\n", " ", "\t", " ")
	cleaned = strings.Join(strings.Fields(replacer.Replace(cleaned)), " ")
	runes := []rune(cleaned)
	if len(runes) > maxLocalDraftExcerptRunes {
		return string(runes[:maxLocalDraftExcerptRunes]) + "…"
	}
	return cleaned
}

// sanitizeDraftBindingsForStorage 校验并剥离临时预览 URL 与令牌后再持久化草稿绑定 JSON。
// 职责：保证落盘的绑定结构规范且不保存跨重启失效的预览令牌。
// 使用：SaveDraft 调用。
// 边界：空字符串归一化为空绑定对象；超过动态上限返回 invalidInput。
func sanitizeDraftBindingsForStorage(raw string, maxBytes int) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []byte(`{"images":{},"video":null,"blueprint":null,"mod":null,"save":null}`), nil
	}
	if maxBytes < maxLocalDraftBindingsBytes {
		maxBytes = maxLocalDraftBindingsBytes
	}
	if len(trimmed) > maxBytes {
		return nil, InvalidInput("草稿附件信息超过大小限制")
	}
	var parsed persistedDraftBindings
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return nil, InvalidInput("草稿附件数据格式无效")
	}
	if parsed.Images == nil {
		parsed.Images = map[string]*api.SelectedLocalFile{}
	}
	for slot, file := range parsed.Images {
		if file == nil || strings.TrimSpace(file.Path) == "" {
			delete(parsed.Images, slot)
			continue
		}
		file.PreviewURL = ""
		file.PreviewToken = ""
	}
	if parsed.Video != nil {
		if strings.TrimSpace(parsed.Video.Path) == "" {
			parsed.Video = nil
		} else {
			parsed.Video.PreviewURL = ""
			parsed.Video.PreviewToken = ""
		}
	}
	if parsed.Blueprint != nil && parsed.Blueprint.File != nil {
		parsed.Blueprint.File.PreviewURL = ""
		parsed.Blueprint.File.PreviewToken = ""
	}
	if parsed.Mod != nil && parsed.Mod.File != nil {
		parsed.Mod.File.PreviewURL = ""
		parsed.Mod.File.PreviewToken = ""
	}
	if parsed.Save != nil {
		parsed.Save.PreviewURL = ""
		parsed.Save.PreviewToken = ""
	}
	encoded, err := json.Marshal(parsed)
	if err != nil {
		return nil, InvalidInput("序列化草稿附件数据失败")
	}
	return encoded, nil
}

// hydrateDraftBindings 在读取本地草稿时重新核验已绑定的本机文件并注册受控媒体预览。
// 职责：确保重启后打开草稿时图片和视频可正常预览，缺失文件通过 missing 列表告知前端。
// 使用：GetDraft 调用。
// 边界：文件已移动或损坏时从绑定中移除，不阻断草稿正文恢复。
func hydrateDraftBindings(raw datatypes.JSON) (string, []string) {
	fallback := `{"images":{},"video":null,"blueprint":null,"mod":null,"save":null}`
	if len(raw) == 0 {
		return fallback, []string{}
	}
	var parsed persistedDraftBindings
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fallback, []string{}
	}
	if parsed.Images == nil {
		parsed.Images = map[string]*api.SelectedLocalFile{}
	}
	missing := make([]string, 0)

	for slot, file := range parsed.Images {
		if file == nil {
			delete(parsed.Images, slot)
			continue
		}
		inspected, err := InspectLocalFile("image", file.Path)
		if err != nil {
			missing = append(missing, fallbackFileName(file.Name, slot))
			delete(parsed.Images, slot)
			continue
		}
		token, previewURL := RegisterLocalPreview(inspected)
		parsed.Images[slot] = &api.SelectedLocalFile{
			Path:         inspected.Path,
			Name:         inspected.Name,
			Size:         inspected.Size,
			Ext:          inspected.Ext,
			ContentType:  inspected.ContentType,
			PreviewURL:   previewURL,
			PreviewToken: token,
		}
	}

	if parsed.Video != nil {
		inspected, err := InspectLocalFile("video", parsed.Video.Path)
		if err != nil {
			missing = append(missing, fallbackFileName(parsed.Video.Name, "视频"))
			parsed.Video = nil
		} else {
			token, previewURL := RegisterLocalPreview(inspected)
			parsed.Video = &api.SelectedLocalFile{
				Path:         inspected.Path,
				Name:         inspected.Name,
				Size:         inspected.Size,
				Ext:          inspected.Ext,
				ContentType:  inspected.ContentType,
				PreviewURL:   previewURL,
				PreviewToken: token,
			}
		}
	}

	if parsed.Blueprint != nil && parsed.Blueprint.Mode == "file" && parsed.Blueprint.File != nil {
		inspected, err := InspectLocalFile("blueprint", parsed.Blueprint.File.Path)
		if err != nil {
			missing = append(missing, fallbackFileName(parsed.Blueprint.File.Name, "蓝图文件"))
			parsed.Blueprint = nil
		} else {
			parsed.Blueprint.File = &api.SelectedLocalFile{
				Path:        inspected.Path,
				Name:        inspected.Name,
				Size:        inspected.Size,
				Ext:         inspected.Ext,
				ContentType: inspected.ContentType,
			}
		}
	}

	if parsed.Mod != nil && parsed.Mod.Mode == "file" && parsed.Mod.File != nil {
		inspected, err := InspectLocalFile("mod", parsed.Mod.File.Path)
		if err != nil {
			missing = append(missing, fallbackFileName(parsed.Mod.File.Name, "模组文件"))
			parsed.Mod = nil
		} else {
			parsed.Mod.File = &api.SelectedLocalFile{
				Path:        inspected.Path,
				Name:        inspected.Name,
				Size:        inspected.Size,
				Ext:         inspected.Ext,
				ContentType: inspected.ContentType,
			}
		}
	}

	if parsed.Save != nil {
		inspected, err := InspectLocalFile("save", parsed.Save.Path)
		if err != nil {
			missing = append(missing, fallbackFileName(parsed.Save.Name, "存档文件"))
			parsed.Save = nil
		} else {
			parsed.Save = &api.SelectedLocalFile{
				Path:        inspected.Path,
				Name:        inspected.Name,
				Size:        inspected.Size,
				Ext:         inspected.Ext,
				ContentType: inspected.ContentType,
			}
		}
	}

	encoded, err := json.Marshal(parsed)
	if err != nil {
		return fallback, missing
	}
	return string(encoded), missing
}

// fallbackFileName 在本地文件名缺失时回退到槽位名称。
// 职责：为缺失文件提示列表提供可读名称。
// 使用：hydrateDraftBindings 内部调用。
// 边界：纯字符串处理。
func fallbackFileName(name, fallback string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed != "" {
		return trimmed
	}
	return fallback
}

// ValidateDraftTextLengths 校验草稿标题与正文是否满足当前生效论坛字符数上限。
// 职责：为 SaveLocalDraft 提供与发帖一致的动态文本长度边界校验。
// 使用：ForumService.SaveLocalDraft 调用。
// 边界：允许草稿标题或正文为空（方便写作中途暂存），仅拦截超长。
func ValidateDraftTextLengths(title, body string) error {
	return ValidateDraftTextLengthsWithLimits(title, body, ActiveLimits(""))
}

// ValidateDraftTextLengthsWithLimits 按指定生效论坛限制校验草稿标题与正文长度。
func ValidateDraftTextLengthsWithLimits(title, body string, limits api.ForumLimits) error {
	limits = NormalizeLimits(limits)
	if utf8.RuneCountInString(strings.TrimSpace(title)) > limits.Post.TitleMaxChars {
		return InvalidInput("草稿标题不能超过 " + strconv.Itoa(limits.Post.TitleMaxChars) + " 个字符")
	}
	if utf8.RuneCountInString(body) > limits.Post.BodyMaxChars {
		return InvalidInput("草稿正文不能超过 " + strconv.Itoa(limits.Post.BodyMaxChars) + " 个字符")
	}
	return nil
}
