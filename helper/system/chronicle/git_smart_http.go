package chronicle

// 文件职责：通过标准只读 Git Smart HTTP 协议（info/refs + filter tree:0 无树提交包）同步托管平台主分支提交与标签。
// 使用：由 remote.go 的渠道适配器优先调用，适用于已打包正式版与开发态，无需安装本机 git 命令且不消耗 REST API 配额。
// 边界：仅在远端声明支持 filter 能力时拉取无树提交包；强制校验 packfile 体积与 SHA-1 完整性，不支持或失败时交由 REST API 兜底。
// 逻辑流：1. GET info/refs 获取主分支 HEAD、能力与标签 => 2. HEAD 未变时直接校验标签并复用缓存 => 3. POST git-upload-pack (filter tree:0) 拉取纯提交 packfile => 4. 解析提交 DAG 与标签 => 5. 归并贡献者与头像并返回快照。

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	systemAPI "DysonSphereBox/apiDefinition/system"
	"DysonSphereBox/core"
	"DysonSphereBox/utils"
)

// Git Smart HTTP 同步保护常量组限制单次拉取耗时、对象规模与 packfile 内存占用。
// 职责：防止异常响应或超大仓库导致客户端阻塞或内存膨胀。
// 使用：fetchChannelViaGitSmartHTTP 与 packfile 解码函数引用。
// 边界：只约束星纪只读历史拉取，不影响应用其他网络请求。
const (
	// gitSmartHTTPTimeout 职责：限制 Git Smart HTTP 单次请求耗时；使用：创建标准 HTTP 客户端；边界：兼顾国内网络波动与快速失败回退。
	gitSmartHTTPTimeout = 30 * time.Second
	// gitSmartHTTPUserAgent 职责：声明标准 Git 客户端标识；使用：info/refs 与 git-upload-pack 请求头；边界：只读匿名访问，不含凭据。
	gitSmartHTTPUserAgent = "git/2.45.0"
	// gitSmartHTTPMaxInfoRefsBytes 职责：限制引用清单最大读取字节数；使用：读取 info/refs 响应；边界：超出即拒绝解析。
	gitSmartHTTPMaxInfoRefsBytes = 2 * 1024 * 1024
	// gitSmartHTTPMaxPackBytes 职责：限制无树提交包最大读取字节数；使用：读取 git-upload-pack 响应；边界：超出即中止，避免误下大包。
	gitSmartHTTPMaxPackBytes = 16 * 1024 * 1024
	// gitSmartHTTPMaxObjectBytes 职责：限制单个解压/还原 Git 对象最大字节数；使用：zlib 解压与 delta 还原；边界：防止畸形压缩炸弹。
	gitSmartHTTPMaxObjectBytes = 4 * 1024 * 1024
	// gitSmartHTTPMaxObjects 职责：限制单个 packfile 允许解码的对象数上限；使用：解析 pack header；边界：超出即拒绝解析。
	gitSmartHTTPMaxObjects = 20000
	// gitSmartHTTPMaxCommits 职责：限制从主分支 HEAD 回溯收集的最大提交条数；使用：DAG 遍历；边界：保护超大仓库展示性能。
	gitSmartHTTPMaxCommits = 2000
)

// Git packfile v2 对象类型编码常量组对应 Git 协议规范的 3-bit 类型标识。
// 职责：区分提交、树、文件、标签及两种增量编码对象。
// 使用：parsePackfileCommits 解码 pack 对象头时引用。
// 边界：遵循 Git packfile v2 二进制规范，不兼容未知扩展编码。
const (
	gitObjCommit   = 1
	gitObjTree     = 2
	gitObjBlob     = 3
	gitObjTag      = 4
	gitObjOfsDelta = 6
	gitObjRefDelta = 7
)

// gitRemoteRefs 保存 info/refs 解析出的主分支引用、服务端能力与全部标签映射。
// 职责：为快速校验缓存是否最新与构造 upload-pack 请求提供结构化依据。
// 使用：fetchGitRemoteRefs 返回给 fetchChannelViaGitSmartHTTP。
// 边界：只记录主分支与 refs/tags 下的引用，忽略其它特性分支。
type gitRemoteRefs struct {
	masterSHA           string
	supportsFilter      bool
	supportsOfsDelta    bool
	supportsSideBand64k bool
	supportsSideBand    bool
	tags                map[string]string
}

// packObject 表示 packfile 中已还原的单个 Git 原始对象。
// 职责：按偏移与 SHA 索引，供后续 delta 对象还原与提交文本解析复用。
// 使用：parsePackfileCommits 内部使用。
// 边界：只保存解压后的原始字节与类型，不写入磁盘。
type packObject struct {
	objType int
	sha     string
	data    []byte
}

// pendingRefDelta 记录基对象尚未在流中出现的 OBJ_REF_DELTA，待首轮扫描后补齐还原。
// 职责：兼容服务端乱序输出基对象与增量对象的 packfile。
// 使用：parsePackfileCommits 内部使用。
// 边界：若多轮仍无法找到基对象则返回错误。
type pendingRefDelta struct {
	offset  int
	baseSHA string
	delta   []byte
}

// parsedGitCommit 保存单条 Git 提交的规范化记录与父提交 SHA 列表。
// 职责：支持从主分支 HEAD 沿父指针精确遍历可达历史。
// 使用：parsePackfileCommits 与 collectReachableCommits 内部使用。
// 边界：仅解析头字段与提交正文，不解析 tree 对象。
type parsedGitCommit struct {
	record  CommitRecord
	parents []string
}

// gitSmartHTTPBaseURL 返回指定托管平台渠道对应的公开 Git Smart HTTP 根地址。
// 职责：将仓库渠道 ID 映射到 apiDefinition 中的公开 Git 根地址常量。
// 使用：fetchChannelViaGitSmartHTTP 构造远端地址前调用。
// 边界：未知平台返回 false，由调用方跳过并回退 REST API。
func gitSmartHTTPBaseURL(channelID string) (string, bool) {
	switch channelID {
	case systemAPI.RepositoryGitee:
		return systemAPI.GiteeGitBaseURL, true
	case systemAPI.RepositoryGitHub:
		return systemAPI.GitHubGitBaseURL, true
	default:
		return "", false
	}
}

// fetchChannelViaGitSmartHTTP 通过 Git Smart HTTP 从指定渠道同步主分支提交与标签。
// 职责：先用一次轻量 info/refs 判断 HEAD 与标签变化；未变时零流量续期本地缓存，变化时仅拉取 filter tree:0 提交包。
// 使用：channelHistorySource 优先于 REST API 调用。
// 边界：服务端不支持 filter 或协议解析失败时返回错误，不污染既有本地缓存。
// 逻辑流：1. 解析路径与拉取 info/refs => 2. 命中本地最新 HEAD 时仅同步标签并复用缓存 => 3. 校验 filter 能力并拉取无树 packfile => 4. 解析提交 DAG 与标签 => 5. 归并贡献者与头像。
func fetchChannelViaGitSmartHTTP(
	ctx context.Context,
	channel systemAPI.RepositoryChannel,
	cached *Snapshot,
	existing []ContributorRecord,
) (*Snapshot, error) {
	gitBaseURL, ok := gitSmartHTTPBaseURL(channel.ID)
	if !ok {
		return nil, fmt.Errorf("unsupported git smart http channel %q", channel.ID)
	}

	params := systemAPI.ChronicleRepoPathParams{Owner: channel.Owner, Repo: channel.Repo}
	infoRefsPath, err := utils.ResolveAPIPath(systemAPI.ChronicleGitInfoRefsPath, params)
	if err != nil {
		return nil, fmt.Errorf("resolve git info/refs path: %w", err)
	}
	uploadPackPath, err := utils.ResolveAPIPath(systemAPI.ChronicleGitUploadPackPath, params)
	if err != nil {
		return nil, fmt.Errorf("resolve git upload-pack path: %w", err)
	}

	client := core.NewHTTPStandardClient(gitSmartHTTPTimeout)
	refs, err := fetchGitRemoteRefs(ctx, client, gitBaseURL+infoRefsPath+"?service=git-upload-pack", channel.Branch)
	if err != nil {
		return nil, err
	}

	// 若本地缓存已与远端主分支 HEAD 一致，无需再下载 packfile，仅同步标签并刷新校验时间戳。
	if cached != nil && len(cached.Commits) > 0 && cached.LatestSHA == refs.masterSHA {
		return refreshCachedSnapshotFromRefs(ctx, client, channel, cached, refs), nil
	}

	if !refs.supportsFilter {
		return nil, fmt.Errorf("remote git server does not advertise filter capability")
	}

	reqBody := buildUploadPackRequest(refs.masterSHA, refs)
	rawResp, err := postGitUploadPack(ctx, client, gitBaseURL+uploadPackPath, reqBody)
	if err != nil {
		return nil, err
	}

	useSideBand := refs.supportsSideBand64k || refs.supportsSideBand
	packBytes, err := extractPackFromUploadPack(rawResp, useSideBand)
	if err != nil {
		return nil, err
	}

	commitsBySHA, err := parsePackfileCommits(packBytes)
	if err != nil {
		return nil, err
	}

	commits, commitDateBySHA, err := collectReachableCommits(refs.masterSHA, commitsBySHA)
	if err != nil {
		return nil, err
	}

	tags := buildTagsFromRefs(refs.tags, commitDateBySHA)
	contributors := BuildContributors(commits, existing)
	avatarClient := core.NewHTTPStandardClient(8 * time.Second)
	ResolveMissingContributorAvatars(ctx, avatarClient, contributors)

	return &Snapshot{
		Owner:        channel.Owner,
		Repo:         channel.Repo,
		Branch:       channel.Branch,
		Source:       channel.ID + "-git",
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		LatestSHA:    refs.masterSHA,
		TotalCommits: len(commits),
		Commits:      commits,
		Tags:         tags,
		Contributors: contributors,
	}, nil
}

// refreshCachedSnapshotFromRefs 在远端 HEAD 未变时基于 info/refs 更新标签列表与同步时间。
// 职责：既避免重复下载 packfile，又能及时捕捉补打的新版本标签（例如同提交新增 v2.1.6）。
// 使用：fetchChannelViaGitSmartHTTP 命中相同 LatestSHA 时调用。
// 边界：不修改原 cached 切片，返回新快照副本；缺失头像时静默补拉。
func refreshCachedSnapshotFromRefs(
	ctx context.Context,
	client *http.Client,
	channel systemAPI.RepositoryChannel,
	cached *Snapshot,
	refs *gitRemoteRefs,
) *Snapshot {
	commitDateBySHA := make(map[string]string, len(cached.Commits))
	for _, c := range cached.Commits {
		commitDateBySHA[c.SHA] = c.Date
	}
	tags := buildTagsFromRefs(refs.tags, commitDateBySHA)
	if len(tags) == 0 && len(cached.Tags) > 0 {
		tags = append([]TagRecord(nil), cached.Tags...)
	}

	contributors := append([]ContributorRecord(nil), cached.Contributors...)
	if HasUnfetchedAvatarURL(contributors) {
		ResolveMissingContributorAvatars(ctx, client, contributors)
	}

	return &Snapshot{
		Owner:        channel.Owner,
		Repo:         channel.Repo,
		Branch:       channel.Branch,
		Source:       channel.ID + "-git",
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		LatestSHA:    cached.LatestSHA,
		TotalCommits: len(cached.Commits),
		Commits:      append([]CommitRecord(nil), cached.Commits...),
		Tags:         tags,
		Contributors: contributors,
	}
}

// fetchGitRemoteRefs 请求并解析 Git Smart HTTP 的 info/refs 响应。
// 职责：读取主分支最新 SHA、服务端协议能力以及全部标签指向的提交 SHA。
// 使用：fetchChannelViaGitSmartHTTP 第一步调用。
// 边界：非 2xx、超体积限制或找不到目标分支时返回错误。
func fetchGitRemoteRefs(ctx context.Context, client *http.Client, endpoint string, branch string) (*gitRemoteRefs, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create git info/refs request: %w", err)
	}
	req.Header.Set("User-Agent", gitSmartHTTPUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request git info/refs: %w", unwrapURLError(err))
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("git info/refs returned %s", resp.Status)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, gitSmartHTTPMaxInfoRefsBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read git info/refs: %w", err)
	}
	if len(raw) > gitSmartHTTPMaxInfoRefsBytes {
		return nil, fmt.Errorf("git info/refs exceeded %d bytes", gitSmartHTTPMaxInfoRefsBytes)
	}

	return parseGitInfoRefs(raw, branch)
}

// parseGitInfoRefs 解析 pkt-line 编码的 info/refs 响应内容。
// 职责：提取目标分支 HEAD、服务端 filter/side-band/ofs-delta 能力，以及轻量/附注标签解析后的提交哈希。
// 使用：fetchGitRemoteRefs 调用。
// 边界：附注标签优先采用 `^{}` 解引用后的提交哈希；找不到目标分支时返回错误。
func parseGitInfoRefs(raw []byte, branch string) (*gitRemoteRefs, error) {
	refs := &gitRemoteRefs{
		tags: make(map[string]string),
	}
	directTags := make(map[string]string)
	peeledTags := make(map[string]string)
	targetHeadRef := "refs/heads/" + strings.TrimSpace(branch)

	pos := 0
	for pos+4 <= len(raw) {
		pktLen, err := strconv.ParseInt(string(raw[pos:pos+4]), 16, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid git pkt-line length %q", string(raw[pos:pos+4]))
		}
		if pktLen == 0 {
			pos += 4
			continue
		}
		if pktLen < 4 || pos+int(pktLen) > len(raw) {
			return nil, fmt.Errorf("truncated git pkt-line in info/refs")
		}
		payload := raw[pos+4 : pos+int(pktLen)]
		pos += int(pktLen)

		if len(payload) == 0 || payload[0] == '#' {
			continue
		}
		line := strings.TrimRight(string(payload), "\r\n")
		refPart := line
		if nulIdx := strings.IndexByte(line, 0); nulIdx >= 0 {
			refPart = line[:nulIdx]
			for _, capToken := range strings.Fields(line[nulIdx+1:]) {
				switch capToken {
				case "filter":
					refs.supportsFilter = true
				case "ofs-delta":
					refs.supportsOfsDelta = true
				case "side-band-64k":
					refs.supportsSideBand64k = true
				case "side-band":
					refs.supportsSideBand = true
				}
			}
		}

		spaceIdx := strings.IndexByte(refPart, ' ')
		if spaceIdx != 40 {
			continue
		}
		sha := strings.ToLower(refPart[:40])
		refName := strings.TrimSpace(refPart[41:])
		if refName == targetHeadRef {
			refs.masterSHA = sha
			continue
		}
		if strings.HasPrefix(refName, "refs/tags/") {
			tagName := strings.TrimPrefix(refName, "refs/tags/")
			if strings.HasSuffix(tagName, "^{}") {
				peeledTags[strings.TrimSuffix(tagName, "^{}")] = sha
			} else {
				directTags[tagName] = sha
			}
		}
	}

	if refs.masterSHA == "" {
		return nil, fmt.Errorf("branch %s not found in remote refs", branch)
	}
	for name, directSHA := range directTags {
		if peeled := peeledTags[name]; peeled != "" {
			refs.tags[name] = peeled
		} else {
			refs.tags[name] = directSHA
		}
	}
	return refs, nil
}

// buildUploadPackRequest 构造仅拉取提交对象（filter tree:0）的 git-upload-pack 请求体。
// 职责：按 Git Smart HTTP v1 pkt-line 协议拼装 want、filter、flush 与 done 指令。
// 使用：fetchChannelViaGitSmartHTTP 在发起 POST 请求前调用。
// 边界：不请求 thin-pack，确保返回的 packfile 内所有增量基对象完全自包含。
func buildUploadPackRequest(masterSHA string, refs *gitRemoteRefs) []byte {
	caps := []string{"no-progress"}
	if refs.supportsSideBand64k {
		caps = append(caps, "side-band-64k")
	} else if refs.supportsSideBand {
		caps = append(caps, "side-band")
	}
	if refs.supportsOfsDelta {
		caps = append(caps, "ofs-delta")
	}
	caps = append(caps, "filter")

	var buf bytes.Buffer
	writePktLine(&buf, fmt.Sprintf("want %s %s\n", masterSHA, strings.Join(caps, " ")))
	writePktLine(&buf, "filter tree:0\n")
	buf.WriteString("0000")
	writePktLine(&buf, "done\n")
	return buf.Bytes()
}

// writePktLine 按 4 位十六进制总长度前缀将单行命令写入缓冲区。
// 职责：封装 Git pkt-line 编码规则。
// 使用：buildUploadPackRequest 调用。
// 边界：总长度包含前缀本身的 4 字节。
func writePktLine(buf *bytes.Buffer, line string) {
	_, _ = fmt.Fprintf(buf, "%04x%s", len(line)+4, line)
}

// postGitUploadPack 发送只读 git-upload-pack POST 请求并读取原始响应字节。
// 职责：向托管平台拉取无树提交 packfile 响应流。
// 使用：fetchChannelViaGitSmartHTTP 调用。
// 边界：强制限制最大响应体积，防止异常服务端下发超大全量包。
func postGitUploadPack(ctx context.Context, client *http.Client, endpoint string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create git-upload-pack request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-git-upload-pack-request")
	req.Header.Set("Accept", "application/x-git-upload-pack-result")
	req.Header.Set("User-Agent", gitSmartHTTPUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request git-upload-pack: %w", unwrapURLError(err))
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("git-upload-pack returned %s", resp.Status)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, gitSmartHTTPMaxPackBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read git-upload-pack response: %w", err)
	}
	if len(raw) > gitSmartHTTPMaxPackBytes {
		return nil, fmt.Errorf("git-upload-pack response exceeded %d bytes", gitSmartHTTPMaxPackBytes)
	}
	return raw, nil
}

// extractPackFromUploadPack 从 git-upload-pack 响应中解复用出纯二进制 PACK 数据。
// 职责：按 side-band 通道提取通道 1 的 pack 载荷，跳过 NAK 与进度消息，遇通道 3 返回远端错误。
// 使用：fetchChannelViaGitSmartHTTP 在收到 POST 响应后调用。
// 边界：未包含有效 PACK 头时返回错误。
func extractPackFromUploadPack(raw []byte, useSideBand bool) ([]byte, error) {
	if !useSideBand {
		idx := bytes.Index(raw, []byte("PACK"))
		if idx < 0 {
			return nil, fmt.Errorf("pack header not found in git-upload-pack response")
		}
		return raw[idx:], nil
	}

	var packBuf bytes.Buffer
	pos := 0
	for pos+4 <= len(raw) {
		pktLen, err := strconv.ParseInt(string(raw[pos:pos+4]), 16, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid upload-pack pkt-line length %q", string(raw[pos:pos+4]))
		}
		if pktLen == 0 {
			pos += 4
			continue
		}
		if pktLen < 4 || pos+int(pktLen) > len(raw) {
			return nil, fmt.Errorf("truncated upload-pack pkt-line")
		}
		payload := raw[pos+4 : pos+int(pktLen)]
		pos += int(pktLen)

		if len(payload) == 0 {
			continue
		}
		if bytes.HasPrefix(payload, []byte("NAK")) || bytes.HasPrefix(payload, []byte("ACK")) {
			continue
		}
		switch payload[0] {
		case 1:
			packBuf.Write(payload[1:])
		case 2:
			// 服务端进度文本，静默忽略。
		case 3:
			return nil, fmt.Errorf("remote git-upload-pack error: %s", strings.TrimSpace(string(payload[1:])))
		default:
			if bytes.HasPrefix(payload, []byte("PACK")) {
				packBuf.Write(payload)
			}
		}
	}

	pack := packBuf.Bytes()
	if !bytes.HasPrefix(pack, []byte("PACK")) {
		return nil, fmt.Errorf("extracted payload missing PACK header")
	}
	return pack, nil
}

// parsePackfileCommits 解码 Git packfile v2 中的全部提交对象并还原 OFS_DELTA / REF_DELTA 增量对象。
// 职责：先校验 packfile SHA-1 校验和，再顺序解包并计算每个对象的标准 Git SHA-1。
// 使用：fetchChannelViaGitSmartHTTP 提取出 PACK 数据后调用。
// 边界：仅支持 packfile v2；校验和失败、对象数越界或存在无法解析的增量引用时返回错误。
func parsePackfileCommits(pack []byte) (map[string]parsedGitCommit, error) {
	if len(pack) < 32 || string(pack[:4]) != "PACK" {
		return nil, fmt.Errorf("invalid git packfile header")
	}
	version := binary.BigEndian.Uint32(pack[4:8])
	if version != 2 {
		return nil, fmt.Errorf("unsupported git packfile version %d", version)
	}
	objCount := int(binary.BigEndian.Uint32(pack[8:12]))
	if objCount <= 0 || objCount > gitSmartHTTPMaxObjects {
		return nil, fmt.Errorf("invalid git packfile object count %d", objCount)
	}

	bodyLimit := len(pack) - 20
	expectedSum := sha1.Sum(pack[:bodyLimit])
	if !bytes.Equal(expectedSum[:], pack[bodyLimit:]) {
		return nil, fmt.Errorf("git packfile checksum mismatch")
	}

	byOffset := make(map[int]packObject, objCount)
	bySHA := make(map[string]packObject, objCount)
	pending := make([]pendingRefDelta, 0)

	pos := 12
	for i := 0; i < objCount; i++ {
		if pos >= bodyLimit {
			return nil, fmt.Errorf("unexpected EOF in git packfile at object %d", i)
		}
		objOffset := pos
		first := pack[pos]
		pos++
		objType := int((first >> 4) & 0x07)
		b := first
		for b&0x80 != 0 {
			if pos >= bodyLimit {
				return nil, fmt.Errorf("truncated object size header at offset %d", objOffset)
			}
			b = pack[pos]
			pos++
		}

		switch objType {
		case gitObjCommit, gitObjTree, gitObjBlob, gitObjTag:
			data, consumed, err := inflatePackStream(pack[pos:bodyLimit])
			if err != nil {
				return nil, fmt.Errorf("inflate git object at offset %d: %w", objOffset, err)
			}
			pos += consumed
			sha := computeGitObjectSHA(objType, data)
			obj := packObject{objType: objType, sha: sha, data: data}
			byOffset[objOffset] = obj
			bySHA[sha] = obj

		case gitObjOfsDelta:
			negOff, offLen, err := readOfsDeltaOffset(pack[pos:bodyLimit])
			if err != nil {
				return nil, fmt.Errorf("read ofs-delta offset at %d: %w", objOffset, err)
			}
			pos += offLen
			deltaData, consumed, err := inflatePackStream(pack[pos:bodyLimit])
			if err != nil {
				return nil, fmt.Errorf("inflate ofs-delta at offset %d: %w", objOffset, err)
			}
			pos += consumed
			baseOffset := objOffset - int(negOff)
			baseObj, ok := byOffset[baseOffset]
			if !ok {
				return nil, fmt.Errorf("missing ofs-delta base at offset %d", baseOffset)
			}
			resolvedData, err := applyGitDelta(baseObj.data, deltaData)
			if err != nil {
				return nil, fmt.Errorf("apply ofs-delta at offset %d: %w", objOffset, err)
			}
			sha := computeGitObjectSHA(baseObj.objType, resolvedData)
			obj := packObject{objType: baseObj.objType, sha: sha, data: resolvedData}
			byOffset[objOffset] = obj
			bySHA[sha] = obj

		case gitObjRefDelta:
			if pos+20 > bodyLimit {
				return nil, fmt.Errorf("truncated ref-delta base sha at offset %d", objOffset)
			}
			baseSHA := hex.EncodeToString(pack[pos : pos+20])
			pos += 20
			deltaData, consumed, err := inflatePackStream(pack[pos:bodyLimit])
			if err != nil {
				return nil, fmt.Errorf("inflate ref-delta at offset %d: %w", objOffset, err)
			}
			pos += consumed
			if baseObj, ok := bySHA[baseSHA]; ok {
				resolvedData, err := applyGitDelta(baseObj.data, deltaData)
				if err != nil {
					return nil, fmt.Errorf("apply ref-delta at offset %d: %w", objOffset, err)
				}
				sha := computeGitObjectSHA(baseObj.objType, resolvedData)
				obj := packObject{objType: baseObj.objType, sha: sha, data: resolvedData}
				byOffset[objOffset] = obj
				bySHA[sha] = obj
			} else {
				pending = append(pending, pendingRefDelta{
					offset:  objOffset,
					baseSHA: baseSHA,
					delta:   deltaData,
				})
			}

		default:
			return nil, fmt.Errorf("unsupported git pack object type %d at offset %d", objType, objOffset)
		}
	}

	// 兼容少量乱序输出基对象的 packfile，按多轮迭代解析挂起的 REF_DELTA。
	for len(pending) > 0 {
		remaining := pending[:0]
		progressed := false
		for _, item := range pending {
			baseObj, ok := bySHA[item.baseSHA]
			if !ok {
				remaining = append(remaining, item)
				continue
			}
			resolvedData, err := applyGitDelta(baseObj.data, item.delta)
			if err != nil {
				return nil, fmt.Errorf("apply deferred ref-delta at offset %d: %w", item.offset, err)
			}
			sha := computeGitObjectSHA(baseObj.objType, resolvedData)
			obj := packObject{objType: baseObj.objType, sha: sha, data: resolvedData}
			byOffset[item.offset] = obj
			bySHA[sha] = obj
			progressed = true
		}
		if !progressed {
			return nil, fmt.Errorf("unresolved git ref-delta base %s", remaining[0].baseSHA)
		}
		pending = remaining
	}

	commitsBySHA := make(map[string]parsedGitCommit, len(bySHA))
	for _, obj := range bySHA {
		if obj.objType != gitObjCommit {
			continue
		}
		commitsBySHA[obj.sha] = parseRawGitCommit(obj.sha, obj.data)
	}
	return commitsBySHA, nil
}

// inflatePackStream 从 pack 切片头部解压单个 zlib 流并返回实际消费字节数。
// 职责：借助实现 io.ByteReader 的 bytes.Reader，确保 flate 不多读后续对象字节。
// 使用：parsePackfileCommits 解压每个对象载荷时调用。
// 边界：解压后字节数超过 gitSmartHTTPMaxObjectBytes 时中止并返回错误。
func inflatePackStream(src []byte) ([]byte, int, error) {
	br := bytes.NewReader(src)
	zr, err := zlib.NewReader(br)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = zr.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(zr, gitSmartHTTPMaxObjectBytes+1))
	if err != nil {
		return nil, 0, err
	}
	if len(data) > gitSmartHTTPMaxObjectBytes {
		return nil, 0, fmt.Errorf("inflated object exceeded %d bytes", gitSmartHTTPMaxObjectBytes)
	}
	consumed := len(src) - br.Len()
	return data, consumed, nil
}

// readOfsDeltaOffset 解析 Git OBJ_OFS_DELTA 的负偏移变长编码。
// 职责：按照 Git packfile 规范解码指向基对象的相对负偏移值。
// 使用：parsePackfileCommits 处理 OBJ_OFS_DELTA 时调用。
// 边界：偏移越界或编码截断时返回错误。
func readOfsDeltaOffset(src []byte) (int64, int, error) {
	if len(src) == 0 {
		return 0, 0, fmt.Errorf("empty ofs-delta offset")
	}
	b := src[0]
	negOff := int64(b & 0x7f)
	idx := 1
	for b&0x80 != 0 {
		if idx >= len(src) || idx > 10 {
			return 0, 0, fmt.Errorf("invalid ofs-delta offset encoding")
		}
		b = src[idx]
		idx++
		negOff = ((negOff + 1) << 7) | int64(b&0x7f)
	}
	return negOff, idx, nil
}

// applyGitDelta 将 Git 增量指令流应用到基对象字节并还原目标对象内容。
// 职责：解析源长度、目标长度与 copy/insert 指令，严格校验边界与目标长度。
// 使用：parsePackfileCommits 还原 OFS_DELTA 与 REF_DELTA 对象时调用。
// 边界：目标长度超过上限或指令越界时返回错误。
func applyGitDelta(base []byte, delta []byte) ([]byte, error) {
	srcSize, pos, err := readDeltaVarint(delta, 0)
	if err != nil {
		return nil, fmt.Errorf("read delta src size: %w", err)
	}
	if srcSize != len(base) {
		return nil, fmt.Errorf("delta src size mismatch: expected %d, got %d", len(base), srcSize)
	}
	dstSize, pos, err := readDeltaVarint(delta, pos)
	if err != nil {
		return nil, fmt.Errorf("read delta dst size: %w", err)
	}
	if dstSize < 0 || dstSize > gitSmartHTTPMaxObjectBytes {
		return nil, fmt.Errorf("delta dst size out of range: %d", dstSize)
	}

	out := make([]byte, 0, dstSize)
	for pos < len(delta) {
		cmd := delta[pos]
		pos++
		if cmd&0x80 != 0 {
			var cpOff, cpSize int
			if cmd&0x01 != 0 {
				if pos >= len(delta) {
					return nil, fmt.Errorf("truncated delta copy offset")
				}
				cpOff |= int(delta[pos])
				pos++
			}
			if cmd&0x02 != 0 {
				if pos >= len(delta) {
					return nil, fmt.Errorf("truncated delta copy offset")
				}
				cpOff |= int(delta[pos]) << 8
				pos++
			}
			if cmd&0x04 != 0 {
				if pos >= len(delta) {
					return nil, fmt.Errorf("truncated delta copy offset")
				}
				cpOff |= int(delta[pos]) << 16
				pos++
			}
			if cmd&0x08 != 0 {
				if pos >= len(delta) {
					return nil, fmt.Errorf("truncated delta copy offset")
				}
				cpOff |= int(delta[pos]) << 24
				pos++
			}
			if cmd&0x10 != 0 {
				if pos >= len(delta) {
					return nil, fmt.Errorf("truncated delta copy size")
				}
				cpSize |= int(delta[pos])
				pos++
			}
			if cmd&0x20 != 0 {
				if pos >= len(delta) {
					return nil, fmt.Errorf("truncated delta copy size")
				}
				cpSize |= int(delta[pos]) << 8
				pos++
			}
			if cmd&0x40 != 0 {
				if pos >= len(delta) {
					return nil, fmt.Errorf("truncated delta copy size")
				}
				cpSize |= int(delta[pos]) << 16
				pos++
			}
			if cpSize == 0 {
				cpSize = 0x10000
			}
			if cpOff < 0 || cpOff+cpSize > len(base) {
				return nil, fmt.Errorf("delta copy out of base bounds")
			}
			out = append(out, base[cpOff:cpOff+cpSize]...)
		} else if cmd > 0 {
			litLen := int(cmd)
			if pos+litLen > len(delta) {
				return nil, fmt.Errorf("delta insert out of bounds")
			}
			out = append(out, delta[pos:pos+litLen]...)
			pos += litLen
		} else {
			return nil, fmt.Errorf("invalid delta opcode 0")
		}
	}

	if len(out) != dstSize {
		return nil, fmt.Errorf("delta dst size mismatch: expected %d, got %d", dstSize, len(out))
	}
	return out, nil
}

// readDeltaVarint 解析 Git delta 头部的 7-bit 小端变长整数。
// 职责：读取源/目标对象长度并返回后续指令偏移。
// 使用：applyGitDelta 调用。
// 边界：超过 5 字节或输入截断时返回错误。
func readDeltaVarint(buf []byte, pos int) (int, int, error) {
	var val int
	shift := uint(0)
	for i := 0; i < 5; i++ {
		if pos >= len(buf) {
			return 0, pos, fmt.Errorf("truncated delta varint")
		}
		b := buf[pos]
		pos++
		val |= int(b&0x7f) << shift
		if b&0x80 == 0 {
			return val, pos, nil
		}
		shift += 7
	}
	return 0, pos, fmt.Errorf("delta varint overflow")
}

// computeGitObjectSHA 计算 Git 标准对象头与原始内容拼接后的 40 位十六进制 SHA-1。
// 职责：为 packfile 解包对象生成与 git rev-parse 一致的哈希标识。
// 使用：parsePackfileCommits 索引对象与提交记录时调用。
// 边界：对象类型未知时按 blob 前缀兜底，不影响提交对象精确计算。
func computeGitObjectSHA(objType int, data []byte) string {
	typeName := "blob"
	switch objType {
	case gitObjCommit:
		typeName = "commit"
	case gitObjTree:
		typeName = "tree"
	case gitObjTag:
		typeName = "tag"
	}
	h := sha1.New()
	_, _ = fmt.Fprintf(h, "%s %d\x00", typeName, len(data))
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// parseRawGitCommit 将原始 Git 提交对象文本解析为规范化 CommitRecord 与父节点列表。
// 职责：提取 parent、author/committer 签名时间与提交标题/正文，保留作者本地时区日期。
// 使用：parsePackfileCommits 解码 commit 对象后调用。
// 边界：自动跳过 gpgsig 等空格续行头字段，避免签名文本污染元数据。
func parseRawGitCommit(sha string, raw []byte) parsedGitCommit {
	headerBytes := raw
	messageBytes := []byte(nil)
	if sep := bytes.Index(raw, []byte("\n\n")); sep >= 0 {
		headerBytes = raw[:sep]
		messageBytes = raw[sep+2:]
	}

	var parents []string
	var authorName, authorEmail, authorTS, authorDate string
	var committerName, committerEmail, committerTS, committerDate string

	for _, line := range strings.Split(string(headerBytes), "\n") {
		if line == "" || line[0] == ' ' {
			continue
		}
		switch {
		case strings.HasPrefix(line, "parent "):
			p := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "parent ")))
			if p != "" {
				parents = append(parents, p)
			}
		case strings.HasPrefix(line, "author "):
			authorName, authorEmail, authorTS, authorDate = parseGitIdentityLine(strings.TrimPrefix(line, "author "))
		case strings.HasPrefix(line, "committer "):
			committerName, committerEmail, committerTS, committerDate = parseGitIdentityLine(strings.TrimPrefix(line, "committer "))
		}
	}

	if authorName == "" {
		authorName = committerName
	}
	if authorEmail == "" {
		authorEmail = committerEmail
	}
	if authorTS == "" {
		authorTS = committerTS
		authorDate = committerDate
	}

	subject, body := splitCommitMessage(string(messageBytes))
	return parsedGitCommit{
		record: CommitRecord{
			SHA:         sha,
			Date:        authorDate,
			Timestamp:   authorTS,
			AuthorName:  authorName,
			AuthorEmail: authorEmail,
			Subject:     subject,
			Body:        body,
			ParentCount: len(parents),
		},
		parents: parents,
	}
}

// parseGitIdentityLine 解析 Git 提交中的 `Name <email> <unix> <±HHMM>` 签名行。
// 职责：还原作者姓名、邮箱、带原始时区的 RFC3339 时间戳与 YYYY-MM-DD 日期。
// 使用：parseRawGitCommit 解析 author 与 committer 头时调用。
// 边界：时区缺失或格式异常时回退到 UTC，不抛错中断解析。
func parseGitIdentityLine(value string) (name string, email string, timestamp string, dateOnly string) {
	lt := strings.LastIndexByte(value, '<')
	gt := strings.LastIndexByte(value, '>')
	if lt < 0 || gt <= lt {
		return strings.TrimSpace(value), "", "", ""
	}
	name = strings.TrimSpace(value[:lt])
	email = strings.TrimSpace(value[lt+1 : gt])
	fields := strings.Fields(strings.TrimSpace(value[gt+1:]))
	if len(fields) == 0 {
		return name, email, "", ""
	}
	unixSec, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return name, email, "", ""
	}
	loc := time.UTC
	if len(fields) >= 2 {
		loc = parseGitTimezone(fields[1])
	}
	t := time.Unix(unixSec, 0).In(loc)
	return name, email, t.Format(time.RFC3339), t.Format("2006-01-02")
}

// parseGitTimezone 将 Git 的 `+0800` / `-0500` 时区偏移文本转换为 time.Location。
// 职责：确保按作者提交时的本地日期归组，与 git log --format=%aI 保持一致。
// 使用：parseGitIdentityLine 调用。
// 边界：非法格式回退 time.UTC。
func parseGitTimezone(raw string) *time.Location {
	if len(raw) != 5 || (raw[0] != '+' && raw[0] != '-') {
		return time.UTC
	}
	hours, errH := strconv.Atoi(raw[1:3])
	mins, errM := strconv.Atoi(raw[3:5])
	if errH != nil || errM != nil || hours > 23 || mins > 59 {
		return time.UTC
	}
	offset := hours*3600 + mins*60
	if raw[0] == '-' {
		offset = -offset
	}
	return time.FixedZone("", offset)
}

// collectReachableCommits 从主分支 HEAD 出发沿父提交收集全部可达提交并按时间升序排列。
// 职责：排除 packfile 中无关对象，保证返回历史与主分支真实提交图一致。
// 使用：fetchChannelViaGitSmartHTTP 解析完 packfile 后调用。
// 边界：找不到 HEAD 或结果为空时返回错误。
func collectReachableCommits(masterSHA string, commitsBySHA map[string]parsedGitCommit) ([]CommitRecord, map[string]string, error) {
	if _, ok := commitsBySHA[masterSHA]; !ok {
		return nil, nil, fmt.Errorf("master head %s missing from decoded packfile", masterSHA)
	}

	visited := make(map[string]struct{}, len(commitsBySHA))
	queue := []string{masterSHA}
	visited[masterSHA] = struct{}{}

	commits := make([]CommitRecord, 0, len(commitsBySHA))
	commitDateBySHA := make(map[string]string, len(commitsBySHA))

	for len(queue) > 0 && len(commits) < gitSmartHTTPMaxCommits {
		sha := queue[0]
		queue = queue[1:]
		item, ok := commitsBySHA[sha]
		if !ok {
			continue
		}
		commits = append(commits, item.record)
		commitDateBySHA[sha] = item.record.Date
		for _, parentSHA := range item.parents {
			if _, seen := visited[parentSHA]; seen {
				continue
			}
			visited[parentSHA] = struct{}{}
			queue = append(queue, parentSHA)
		}
	}

	if len(commits) == 0 {
		return nil, nil, fmt.Errorf("no reachable commits decoded for %s", masterSHA)
	}

	sort.SliceStable(commits, func(i, j int) bool {
		return compareCommitTimeAsc(commits[i], commits[j])
	})
	return commits, commitDateBySHA, nil
}

// compareCommitTimeAsc 按提交实际时刻升序比较两条提交记录。
// 职责：兼容不同时区偏移字符串（如 +08:00 与 Z），确保时间线严格由旧到新。
// 使用：collectReachableCommits 与增量合并排序时调用。
// 边界：无法按 RFC3339 解析时退回字典序，并以 SHA 兜底稳定排序。
func compareCommitTimeAsc(a CommitRecord, b CommitRecord) bool {
	ta, errA := time.Parse(time.RFC3339, a.Timestamp)
	tb, errB := time.Parse(time.RFC3339, b.Timestamp)
	if errA == nil && errB == nil && !ta.Equal(tb) {
		return ta.Before(tb)
	}
	if a.Timestamp != b.Timestamp {
		return a.Timestamp < b.Timestamp
	}
	return a.SHA < b.SHA
}

// buildTagsFromRefs 将 info/refs 中的标签映射过滤并排序为规范化 TagRecord 列表。
// 职责：仅保留落在主分支提交集内的标签，避免混入未合入分支的实验标签。
// 使用：fetchChannelViaGitSmartHTTP 与 refreshCachedSnapshotFromRefs 调用。
// 边界：按日期升序、名称升序排列，与 REST API 分支输出口径一致。
func buildTagsFromRefs(refTags map[string]string, commitDateBySHA map[string]string) []TagRecord {
	tags := make([]TagRecord, 0, len(refTags))
	for name, sha := range refTags {
		dateOnly, inBranch := commitDateBySHA[sha]
		if !inBranch {
			continue
		}
		tags = append(tags, TagRecord{
			Name: name,
			SHA:  sha,
			Date: dateOnly,
		})
	}
	sort.SliceStable(tags, func(i, j int) bool {
		if tags[i].Date != tags[j].Date {
			return tags[i].Date < tags[j].Date
		}
		return tags[i].Name < tags[j].Name
	})
	return tags
}

// sameTagRecords 判断两份已排序的标签列表是否完全一致。
// 职责：识别同 HEAD 下补打或更新版本标签的变化，驱动前端即时更新节点里程碑。
// 使用：sync.go 计算 SyncResult.Updated 时调用。
// 边界：逐项比较 Name、SHA 与 Date。
func sameTagRecords(a []TagRecord, b []TagRecord) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// unwrapURLError 剥离 url.Error 包装以避免在报错文本中泄露完整请求 URL。
// 职责：保持与 remote.go 一致的安全错误脱敏风格。
// 使用：fetchGitRemoteRefs 与 postGitUploadPack 处理 HTTP 错误时调用。
// 边界：非 url.Error 原样返回。
func unwrapURLError(err error) error {
	var requestErr *url.Error
	if errors.As(err, &requestErr) {
		return requestErr.Err
	}
	return err
}
