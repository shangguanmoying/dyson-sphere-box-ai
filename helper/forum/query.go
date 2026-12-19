package forum

// 文件职责：将论坛读取输入绑定到接口描述，注册论坛的分页与写后缓存失效中间件。
// 使用：分类、列表、详情、回复、作者主页、我的帖子、配额概览、成长中心及论坛写入接口。
// 边界：缓存时限和来源由接口声明决定；查询关键词与状态枚举在联网前做基础合法性校验。

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	api "DysonSphereBox/apiDefinition/forum"
	"DysonSphereBox/core/request"
	"DysonSphereBox/core/requestcache"
	"DysonSphereBox/helper/system/account"
)

// 分页与关键词长度边界沿用服务端论坛契约。
const (
	// defaultPageSize 职责：默认每页条数；使用：分页归一化回退值；边界：与服务端默认 20 一致。
	defaultPageSize = 20
	// defaultChildPageSize 职责：子回复默认每页条数；使用：QueryReplyChildren 与 QueryReplyLocation 默认值；边界：与服务端默认 10 一致。
	defaultChildPageSize = 10
	// defaultMentionPageSize 职责：内联 @ 用户检索默认每页条数；使用：QueryMentionUsers 默认值；边界：与服务端默认 8 一致。
	defaultMentionPageSize = 8
	// maxMentionPageSize 职责：内联 @ 用户检索单页最大条数；使用：QueryMentionUsers 截断上限；边界：与服务端上限 20 一致。
	maxMentionPageSize = 20
	// maxMentionKeywordRunes 职责：限制 @ 用户检索关键词最大 Unicode 字符数；使用：QueryMentionUsers 校验；边界：去空白后 1 到 60 字符。
	maxMentionKeywordRunes = 60
	// maxPageSize 职责：单页最大条数；使用：分页归一化上限；边界：超过 100 时回退默认值。
	maxPageSize = 100
	// maxSearchKeywordRunes 职责：限制标题/正文搜索关键词最大字符数；使用：QueryPosts 与 QueryMyPosts 校验；边界：去首尾空白后不超过 120。
	maxSearchKeywordRunes = 120
)

// init 注册论坛扩展阶段，启动加载器据接口声明选择使用。
// 职责：将分页归一化、公开发布失效和无条件写后失效注册到共享请求加载器。
// 使用：包初始化自动执行。
// 边界：仅注册中间件，不发起网络请求。
func init() {
	loader := account.ServerRequests().Loader
	loader.RegisterBefore(api.NormalizePage, normalizePage)
	loader.RegisterAfter(api.InvalidatePublished, invalidatePublished)
	loader.RegisterAfter(api.InvalidateMutation, invalidateMutation)
}

// QueryCategories 职责：读取论坛分类；使用：列表和发帖表单；边界：Force 跳过进程内视图快照。
func QueryCategories(ctx context.Context, input api.SessionRequest) ([]api.Category, error) {
	return DoJSON[[]api.Category](ctx, api.CategoriesAPI, request.Input{SessionKey: input.SessionKey, Force: input.Force, SnapshotOnly: input.SnapshotOnly})
}

// QueryPosts 职责：按分类、作者、关键词、精华状态与排序查询公开帖子分页。
// 使用：广场列表、社区首页与作者主页。
// 边界：关闭精华筛选时沿用默认缓存键；非法排序或超长关键词在联网前拒绝。
// 逻辑流：1. 校验并组装筛选参数 => 2. 启用精华筛选时添加查询项 => 3. 请求适配器归一化分页并按查询参数读取缓存或发送请求。
func QueryPosts(ctx context.Context, input api.PostListRequest) (api.PostPage, error) {
	query := pageValues(input.Page, input.PageSize)
	target := ""
	if input.CategoryID > 0 {
		target = strconv.FormatUint(uint64(input.CategoryID), 10)
		query.Set("categoryId", target)
	}
	if input.AuthorID > 0 {
		query.Set("authorId", strconv.FormatUint(uint64(input.AuthorID), 10))
	}
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		if utf8.RuneCountInString(keyword) > maxSearchKeywordRunes {
			return api.PostPage{}, InvalidInput("搜索关键词不能超过 120 个字符")
		}
		query.Set("keyword", keyword)
	}
	switch input.Sort {
	case "", "latest":
	case "hot", "replies":
		query.Set("sort", input.Sort)
	default:
		return api.PostPage{}, InvalidInput("不支持的帖子排序方式")
	}
	if input.OnlyFeatured {
		query.Set("onlyFeatured", "true")
	}
	return DoJSON[api.PostPage](ctx, api.PostsAPI, request.Input{
		SessionKey: input.SessionKey, Query: query, Force: input.Force, SnapshotOnly: input.SnapshotOnly, Target: target,
	})
}

// QueryPostDetail 职责：读取单篇公开论坛详情；使用：打开详情或强制复核；边界：按帖子 ID 隔离结果。
func QueryPostDetail(ctx context.Context, input api.PostDetailRequest) (api.PostDetail, error) {
	query, err := IDInput(input.SessionKey, input.PostID)
	if err != nil {
		return api.PostDetail{}, err
	}
	query.Force, query.SnapshotOnly = input.Force, input.SnapshotOnly
	return DoJSON[api.PostDetail](ctx, api.PostDetailAPI, query)
}

// QueryReplies 职责：按帖子读取回复分页；使用：详情评论区；边界：同会话内复用回复快照，并支持写后失效。
func QueryReplies(ctx context.Context, input api.ReplyListRequest) (api.ReplyPage, error) {
	query, err := IDInput(input.SessionKey, input.PostID)
	if err != nil {
		return api.ReplyPage{}, err
	}
	query.Query = pageValues(input.Page, input.PageSize)
	query.Force, query.SnapshotOnly = input.Force, input.SnapshotOnly
	return DoJSON[api.ReplyPage](ctx, api.RepliesAPI, query)
}

// QueryReplyChildren 职责：按主楼回复 ID 分页查询该主楼下的全部可见子回复。
// 使用：帖子详情展开更多子回复及定位子回复所在页时调用。
// 边界：PostID 与 ReplyID 必须为正整数；Target 绑定 PostID 使同帖新回复自动失效子回复缓存。
func QueryReplyChildren(ctx context.Context, input api.ReplyChildrenRequest) (api.ReplyPage, error) {
	if input.PostID == 0 || input.ReplyID == 0 {
		return api.ReplyPage{}, InvalidInput("缺少有效的帖子或主楼回复 ID")
	}
	pageSize := input.PageSize
	if pageSize < 1 || pageSize > maxPageSize {
		pageSize = defaultChildPageSize
	}
	return DoJSON[api.ReplyPage](ctx, api.ReplyChildrenAPI, request.Input{
		SessionKey:   input.SessionKey,
		PathParams:   api.ReplyPathParams{PostID: input.PostID, ReplyID: input.ReplyID},
		Query:        pageValues(input.Page, pageSize),
		Force:        input.Force,
		SnapshotOnly: input.SnapshotOnly,
		Target:       strconv.FormatUint(uint64(input.PostID), 10),
	})
}

// QueryReplyLocation 职责：查询单条回复在主楼分页与子回复分页中的精确页码坐标。
// 使用：站内信与审核通知跳转至帖子回复时调用，一次定位避免逐页扫描。
// 边界：PostID 与 ReplyID 必须为正整数；目标不可见或跨帖由服务端返回 notFound。
func QueryReplyLocation(ctx context.Context, input api.ReplyLocateRequest) (api.ReplyLocation, error) {
	if input.PostID == 0 || input.ReplyID == 0 {
		return api.ReplyLocation{}, InvalidInput("缺少有效的帖子或回复 ID")
	}
	pageSize := input.PageSize
	if pageSize < 1 || pageSize > maxPageSize {
		pageSize = defaultPageSize
	}
	childPageSize := input.ChildPageSize
	if childPageSize < 1 || childPageSize > maxPageSize {
		childPageSize = defaultChildPageSize
	}
	query := url.Values{
		"pageSize":      {strconv.Itoa(pageSize)},
		"childPageSize": {strconv.Itoa(childPageSize)},
	}
	return DoJSON[api.ReplyLocation](ctx, api.ReplyLocateAPI, request.Input{
		SessionKey: input.SessionKey,
		PathParams: api.ReplyPathParams{PostID: input.PostID, ReplyID: input.ReplyID},
		Query:      query,
	})
}

// QueryMentionUsers 职责：按昵称关键词检索可供 @ 提及的社区用户候选分页。
// 使用：发帖与回复编辑器的内联 @ 检索器在用户输入非空关键词后防抖调用。
// 边界：空关键词或超过 60 个 Unicode 字符在联网前拒绝；pageSize 截断至 1..20。
func QueryMentionUsers(ctx context.Context, input api.MentionUserSearchRequest) (api.MentionUserSearchPage, error) {
	keyword := strings.TrimSpace(input.Keyword)
	keywordRunes := utf8.RuneCountInString(keyword)
	if keywordRunes == 0 {
		return api.MentionUserSearchPage{}, InvalidInput("请输入用户昵称关键词")
	}
	if keywordRunes > maxMentionKeywordRunes {
		return api.MentionUserSearchPage{}, InvalidInput("搜索关键词不能超过 60 个字符")
	}
	page := max(1, input.Page)
	pageSize := input.PageSize
	if pageSize <= 0 {
		pageSize = defaultMentionPageSize
	} else if pageSize > maxMentionPageSize {
		pageSize = maxMentionPageSize
	}
	query := url.Values{
		"keyword":  {keyword},
		"page":     {strconv.Itoa(page)},
		"pageSize": {strconv.Itoa(pageSize)},
	}
	if input.PostID > 0 {
		query.Set("postId", strconv.FormatUint(uint64(input.PostID), 10))
	}
	return DoJSON[api.MentionUserSearchPage](ctx, api.MentionUsersSearchAPI, request.Input{
		SessionKey: input.SessionKey,
		Query:      query,
	})
}

// QueryAuthorProfile 职责：读取指定作者的公开档案与社区统计；使用：作者主页头部与成就卡；边界：AuthorID 为 0 在联网前拒绝。
func QueryAuthorProfile(ctx context.Context, input api.AuthorProfileRequest) (api.AuthorProfile, error) {
	call, err := IDInput(input.SessionKey, input.AuthorID)
	if err != nil {
		return api.AuthorProfile{}, err
	}
	call.Force, call.SnapshotOnly = input.Force, input.SnapshotOnly
	return DoJSON[api.AuthorProfile](ctx, api.AuthorProfileAPI, call)
}

// QueryMyPosts 职责：分页查询当前登录作者的全状态帖子列表；使用：「我的帖子」管理台筛选与搜索；边界：校验 status 枚举与 keyword 长度。
func QueryMyPosts(ctx context.Context, input api.MyPostListRequest) (api.MyPostPage, error) {
	query := pageValues(input.Page, input.PageSize)
	status := strings.TrimSpace(input.Status)
	switch status {
	case "", "all":
	case "published", "pending", "rejected", "hidden":
		query.Set("status", status)
	default:
		return api.MyPostPage{}, InvalidInput("不支持的帖子状态筛选")
	}
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		if utf8.RuneCountInString(keyword) > maxSearchKeywordRunes {
			return api.MyPostPage{}, InvalidInput("搜索关键词不能超过 120 个字符")
		}
		query.Set("keyword", keyword)
	}
	return DoJSON[api.MyPostPage](ctx, api.MyPostsAPI, request.Input{
		SessionKey: input.SessionKey, Query: query, Force: input.Force, SnapshotOnly: input.SnapshotOnly,
	})
}

// QueryMyPostDetail 职责：读取当前登录作者单篇帖子（含待审、驳回、隐藏）完整详情；使用：编辑回填与私有预览；边界：PostID 为 0 在联网前拒绝。
func QueryMyPostDetail(ctx context.Context, input api.PostDetailRequest) (api.MyPostDetail, error) {
	call, err := IDInput(input.SessionKey, input.PostID)
	if err != nil {
		return api.MyPostDetail{}, err
	}
	call.Force, call.SnapshotOnly = input.Force, input.SnapshotOnly
	return DoJSON[api.MyPostDetail](ctx, api.MyPostDetailAPI, call)
}

// QueryMyOverview 职责：读取当前登录作者托管空间配额与各状态帖子计数；使用：创作管理台空间条、状态计数与本人主页创作卡；边界：仅限当前已验证会话。
func QueryMyOverview(ctx context.Context, input api.SessionRequest) (api.MyOverview, error) {
	return DoJSON[api.MyOverview](ctx, api.MyOverviewAPI, request.Input{SessionKey: input.SessionKey, Force: input.Force, SnapshotOnly: input.SnapshotOnly})
}

// IDInput 职责：绑定正整数资源、作者或帖子 ID；使用：论坛动态路由和失效目标；边界：零 ID 在联网前拒绝。
func IDInput(sessionKey string, id uint) (request.Input, error) {
	if id == 0 {
		return request.Input{}, InvalidInput("缺少有效的目标 ID")
	}
	return request.Input{SessionKey: sessionKey, PathParams: api.IDPathParams{ID: id}, Target: strconv.FormatUint(uint64(id), 10)}, nil
}

// pageValues 提供原始分页值，加载的请求准备阶段负责归一化。
// 职责：构造基础分页查询参数。
// 使用：QueryPosts、QueryReplies、QueryMyPosts 复用。
// 边界：不在此处截断，由 normalizePage 统一归一化。
func pageValues(page, pageSize int) url.Values {
	return url.Values{"page": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(pageSize)}}
}

// normalizePage 在构造缓存键前归一化省略、非法或越界的分页值。
// 职责：保证同一页的不同入参命中同一缓存键。
// 使用：注册为 NormalizePage 前置中间件。
// 边界：永不返回错误。
func normalizePage(_ context.Context, input *request.Parameters) error {
	page, _ := strconv.Atoi(input.Query.Get("page"))
	size, _ := strconv.Atoi(input.Query.Get("pageSize"))
	if size < 1 || size > maxPageSize {
		size = defaultPageSize
	}
	input.Query.Set("page", strconv.Itoa(max(1, page)))
	input.Query.Set("pageSize", strconv.Itoa(size))
	return nil
}

// invalidatePublished 根据发布回执使依赖的论坛视图失效。
// 职责：在发帖或回复成功后解析回执 ID 与审核状态，仅在内容已公开生效时发出缓存失效来源。
// 使用：注册为 InvalidatePublished 后置中间件，帖子视图、作者档案与成长中心按各自策略失效。
// 边界：回执无正整数 ID 或审核记录未通过时（如 pending/manual review）不失效公开列表快照。
func invalidatePublished(_ context.Context, result request.Success) []requestcache.Source {
	var receipt struct {
		ID     uint                   `json:"id"`
		Review *api.PublicationReview `json:"review,omitempty"`
	}
	if json.Unmarshal(result.Data, &receipt) != nil || receipt.ID == 0 {
		return nil
	}
	if receipt.Review != nil && receipt.Review.Status != "" && receipt.Review.Status != "approved" {
		return nil
	}
	return []requestcache.Source{{Method: result.API, Target: result.Target}}
}

// invalidateMutation 在写入成功后发出不依赖回执字段的缓存失效来源。
// 职责：让编辑、删除、封面变更和头衔切换后的读取使用最新数据。
// 使用：注册为 InvalidateMutation 后置中间件，依赖视图由各接口的缓存来源声明决定。
// 边界：仅由成功写入触发；全局署名变化由头衔接口声明为不限目标的失效来源。
func invalidateMutation(_ context.Context, result request.Success) []requestcache.Source {
	return []requestcache.Source{{Method: result.API, Target: result.Target}}
}
