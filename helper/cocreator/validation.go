package cocreator

// 文件职责：校验作者主页的项目、链接、主题和置顶帖子。
// 使用：共创 Wails 服务；边界：帖子所有权、URL 内容和最终权益仍由服务器裁定。

import (
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	api "DysonSphereBox/apiDefinition/cocreator"
)

// 主页展示字段只接受预设类型，不能传入脚本和样式。
var (
	// projectKinds 职责：列出项目分类；使用：主页校验；边界：额外类型由协议升级。
	projectKinds = []string{"mod", "tool", "website", "blueprint", "opensource", "i18n", "other"}
	// socialPlatforms 职责：列出社交平台；使用：主页校验；边界：只校验枚举与外链格式。
	socialPlatforms = []string{"bilibili", "youtube", "douyin", "github", "gitee", "thunderstore", "website", "community"}
	// accentThemes 职责：列出可选强调色；使用：主页校验；边界：不接受自定义 CSS。
	accentThemes = []string{"default", "starlight_gold", "aurora_cyan", "nebula_violet", "amber_flare"}
)

// NormalizeProfile 职责：校验可保存的定制资料；使用：UpdateProfile；边界：空列表显式提交，置顶帖归属由服务器复核。
// 逻辑流：校验文本、数组上限与置顶 ID，再验证各条链接并补齐空数组。
func NormalizeProfile(input api.UpdateCoCreatorProfileRequest) (api.UpdateCoCreatorProfileRequest, error) {
	input.Tagline = strings.TrimSpace(input.Tagline)
	input.Bio = strings.TrimSpace(input.Bio)
	if input.AccentTheme == "" {
		input.AccentTheme = "default"
	}
	if !inTextRange(input.Tagline, 0, 80) || !inTextRange(input.Bio, 0, 300) || !slices.Contains(accentThemes, input.AccentTheme) {
		return input, Invalid("请检查标语、个人简介和强调色。")
	}
	if len(input.SpecialtyTags) > 6 || len(input.Projects) > 6 || len(input.SocialLinks) > 8 {
		return input, Invalid("最多可添加 6 个擅长标签、6 个精选项目及 8 个社交或视频链接。")
	}
	if len(input.PinnedPostIDs) > 2 || slices.Contains(input.PinnedPostIDs, 0) ||
		(len(input.PinnedPostIDs) == 2 && input.PinnedPostIDs[0] == input.PinnedPostIDs[1]) {
		return input, InvalidPinnedPost()
	}
	for index, tag := range input.SpecialtyTags {
		tag = strings.TrimSpace(tag)
		if !inTextRange(tag, 1, 16) {
			return input, Invalid("擅长标签须为 1 至 16 个字符。")
		}
		input.SpecialtyTags[index] = tag
	}
	for index, project := range input.Projects {
		project.Name = strings.TrimSpace(project.Name)
		project.Summary = strings.TrimSpace(project.Summary)
		project.RepoSlug = strings.TrimSpace(project.RepoSlug)
		project.Badge = strings.TrimSpace(project.Badge)
		if !slices.Contains(projectKinds, project.Kind) || !inTextRange(project.Name, 1, 60) ||
			!inTextRange(project.Summary, 0, 140) || !inTextRange(project.RepoSlug, 0, 120) ||
			!inTextRange(project.Badge, 0, 24) || !validHTTPSURL(project.URL) {
			return input, Invalid("请检查精选项目类型、名称、简介和 HTTPS 链接。")
		}
		input.Projects[index] = project
	}
	for index, link := range input.SocialLinks {
		link.Label = strings.TrimSpace(link.Label)
		if !slices.Contains(socialPlatforms, link.Platform) || !inTextRange(link.Label, 1, 40) || !validHTTPSURL(link.URL) {
			return input, Invalid("请检查社交或视频链接的平台、名称和 HTTPS 地址。")
		}
		input.SocialLinks[index] = link
	}
	if input.SpecialtyTags == nil {
		input.SpecialtyTags = []string{}
	}
	if input.Projects == nil {
		input.Projects = []api.CoCreatorProjectDTO{}
	}
	if input.SocialLinks == nil {
		input.SocialLinks = []api.CoCreatorSocialLinkDTO{}
	}
	if input.PinnedPostIDs == nil {
		input.PinnedPostIDs = []uint{}
	}
	return input, nil
}

// inTextRange 职责：按 Unicode 字符计数；使用：表单字段校验；边界：拒绝无效 UTF-8。
func inTextRange(value string, minChars, maxChars int) bool {
	count := utf8.RuneCountInString(value)
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0) && count >= minChars && count <= maxChars
}

// validHTTPSURL 职责：验证协议允许的外链；使用：作者主页；边界：不尝试打开地址。
func validHTTPSURL(raw string) bool {
	if len(raw) > 512 || !strings.HasPrefix(raw, "https://") || !utf8.ValidString(raw) || strings.IndexFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\\' || r == '\ufeff'
	}) >= 0 {
		return false
	}
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil
}
