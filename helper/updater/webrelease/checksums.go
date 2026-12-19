package webrelease

// 文件职责：解析 Release 附带的 checksums.txt 文件名并按当前运行平台排序候选附件。
// 使用：由 webrelease.ResolveTag 在 REST API 限流兜底时筛选需要探活的平台安装包。
// 边界：只做纯文本解析和候选排序，不发起网络请求、不计算 SHA256 哈希，也不替代 go-selfupdate 的校验链。

import (
	"bufio"
	"bytes"
	"strings"

	"github.com/Masterminds/semver/v3"
)

// ParseChecksumAssetNames 从 checksums.txt 内容中提取合法的附件文件名列表。
// 职责：按标准 sha256sum 行格式读取每行第二个字段，过滤非法路径和重复项。
// 使用：ResolveTag 读取远端 checksums.txt 后调用，以获知该 Release 声明的附件集合。
// 边界：只校验每行前缀为 64 位十六进制摘要且文件名不含路径分隔符，不在此处校验文件内容。
func ParseChecksumAssetNames(body []byte) []string {
	scanner := bufio.NewScanner(bytes.NewReader(body))
	seen := make(map[string]struct{})
	names := make([]string, 0, 4)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || !isHexSHA256(fields[0]) {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = strings.TrimPrefix(name, "./")
		if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}

// SelectPlatformCandidates 从附件清单中选出匹配目标系统与架构的候选文件，压缩包排在前面。
// 职责：避免在 Gitee/GitHub 仅上传 ZIP 未上传裸 EXE 时先命中 404 的 EXE 候选。
// 使用：ResolveTag 逐个 HEAD 探测远端真实存在的更新包时调用。
// 边界：只按文件名约定做匹配与排序，不保证候选文件在远端一定存在。
func SelectPlatformCandidates(names []string, goos string, goarch string) []string {
	osTokens := platformOSTokens(goos)
	archTokens := platformArchTokens(goarch)
	archives := make([]string, 0, 2)
	others := make([]string, 0, 2)
	for _, name := range names {
		lower := strings.ToLower(name)
		if !containsAnyToken(lower, osTokens) || !containsAnyToken(lower, archTokens) {
			continue
		}
		if isArchiveFilename(lower) {
			archives = append(archives, name)
		} else {
			others = append(others, name)
		}
	}
	return append(archives, others...)
}

// CandidateTagsForVersion 为指定语义化版本生成按优先级排列的候选发布标签。
// 职责：兼容常见的 v 前缀标签与无前缀标签。
// 使用：ResolveVersion 按确认版本号直接探测公开下载路径时调用。
// 边界：version 为空时返回 nil；不猜测自定义业务前缀。
func CandidateTagsForVersion(version *semver.Version) []string {
	if version == nil {
		return nil
	}
	candidates := make([]string, 0, 3)
	appendUnique := func(tag string) {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			return
		}
		for _, existing := range candidates {
			if existing == tag {
				return
			}
		}
		candidates = append(candidates, tag)
	}
	appendUnique("v" + version.String())
	appendUnique(version.Original())
	appendUnique(version.String())
	return candidates
}

// isHexSHA256 职责：判断字符串是否为 64 位十六进制 SHA256 摘要；使用：ParseChecksumAssetNames 过滤无效行；边界：不区分大小写。
func isHexSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// platformOSTokens 职责：返回操作系统在附件命名中的常见标识；使用：SelectPlatformCandidates；边界：仅覆盖常见桌面发布命名。
func platformOSTokens(goos string) []string {
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "windows":
		return []string{"windows", "win"}
	case "darwin":
		return []string{"darwin", "macos", "osx"}
	case "linux":
		return []string{"linux"}
	default:
		if goos == "" {
			return nil
		}
		return []string{strings.ToLower(goos)}
	}
}

// platformArchTokens 职责：返回 CPU 架构在附件命名中的常见标识；使用：SelectPlatformCandidates；边界：避免把 arm64 误判为 amd64。
func platformArchTokens(goarch string) []string {
	switch strings.ToLower(strings.TrimSpace(goarch)) {
	case "amd64":
		return []string{"amd64", "x86_64", "x64"}
	case "arm64":
		return []string{"arm64", "aarch64"}
	case "386":
		return []string{"386", "i386", "x86"}
	default:
		if goarch == "" {
			return nil
		}
		return []string{strings.ToLower(goarch)}
	}
}

// containsAnyToken 职责：检查小写文件名是否命中任意平台标识；使用：SelectPlatformCandidates；边界：按词边界分隔符校验，减少子串误匹配。
func containsAnyToken(lowerName string, tokens []string) bool {
	for _, token := range tokens {
		if token != "" && hasTokenSegment(lowerName, token) {
			return true
		}
	}
	return false
}

// hasTokenSegment 职责：判断 token 是否以常见分隔符独立出现在文件名中；使用：containsAnyToken；边界：空串始终返回 false。
func hasTokenSegment(name string, token string) bool {
	for offset := 0; offset <= len(name)-len(token); {
		index := strings.Index(name[offset:], token)
		if index < 0 {
			return false
		}
		start := offset + index
		end := start + len(token)
		leftOK := start == 0 || isAssetSeparator(name[start-1])
		rightOK := end == len(name) || isAssetSeparator(name[end])
		if leftOK && rightOK {
			return true
		}
		offset = start + 1
	}
	return false
}

// isAssetSeparator 职责：识别附件文件名中的分隔符；使用：hasTokenSegment；边界：将非字母数字视作分隔符。
func isAssetSeparator(ch byte) bool {
	return !((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9'))
}

// isArchiveFilename 职责：判断附件是否为更新器优先使用的归档压缩包；使用：SelectPlatformCandidates 排序；边界：只识别常见归档后缀。
func isArchiveFilename(lowerName string) bool {
	for _, suffix := range []string{".zip", ".tar.gz", ".tgz", ".tar.xz", ".gz"} {
		if strings.HasSuffix(lowerName, suffix) {
			return true
		}
	}
	return false
}
