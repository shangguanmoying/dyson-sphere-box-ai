package community

// 文件职责：协调可信账号会话的社区数据和媒体预热。
// 使用：应用启动后创建观察者，关闭应用时取消并等待退出。
// 边界：只复用现有请求层，单项失败静默结束，并发请求从属于原会话。

import (
	"context"
	"strconv"
	"sync"
	"time"

	communityAPI "DysonSphereBox/apiDefinition/community"
	forumAPI "DysonSphereBox/apiDefinition/forum"
	forumHelper "DysonSphereBox/helper/forum"
	"DysonSphereBox/helper/system/account"

	"golang.org/x/sync/errgroup"
)

// warmupSession 职责：标记当前可预热的作用域与当前账号主体 ID；使用：观察者去重及个人主页预热；边界：不保存凭据。
type warmupSession struct {
	key      string
	authorID uint
	ctx      context.Context
}

// StartWarmup 职责：启动社区会话观察者；使用：应用基础设施就绪时调用；边界：返回的关闭函数取消并等待当前工作结束。
func StartWarmup(parent context.Context) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		watchWarmup(ctx, account.VerifiedSessionChanges, captureWarmupSession, warmCommunity)
	}()
	return func() {
		cancel()
		<-done
	}
}

// captureWarmupSession 职责：为预热固定作用域与当前登录作者 ID；使用：可信会话观察者；边界：不返回 token，主体解析失败时 authorID 为 0。
func captureWarmupSession() warmupSession {
	generation, subject, server, _, ctx, _, ok := account.VerifiedSession()
	if !ok {
		return warmupSession{}
	}
	parsedID, err := strconv.ParseUint(subject, 10, strconv.IntSize)
	var authorID uint
	if err == nil && parsedID > 0 {
		authorID = uint(parsedID)
	}
	return warmupSession{key: account.ScopeKey(generation, subject, server), authorID: authorID, ctx: ctx}
}

// watchWarmup 职责：每个可信作用域启动一次预热；使用：唯一后台观察者；边界：旧任务结束后才能启动新会话工作。
func watchWarmup(ctx context.Context, changes func() <-chan struct{}, capture func() warmupSession, run func(context.Context, warmupSession)) {
	var previous warmupSession
	for ctx.Err() == nil {
		changed := changes()
		session := capture()
		if session.ctx != nil && session.ctx.Err() == nil && session != previous {
			previous = session
			work, cancel := context.WithCancel(ctx)
			stop := context.AfterFunc(session.ctx, cancel)
			run(work, session)
			stop()
			cancel()
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return
		}
	}
}

// warmCommunity 职责：分层预热社区首页、论坛首屏、本人主页创作视图与封面媒体；使用：可信会话首次建立后；边界：L2 最多两个在途请求，单项失败静默跳过。
// 逻辑流：1. 延迟 400ms 避让首屏启动 => 2. L1 并行预热轮播、分类与热议 => 3. L2 限流预热论坛默认列表、本人档案/概览/我的帖子与首屏封面。
func warmCommunity(ctx context.Context, session warmupSession) {
	timer := time.NewTimer(400 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}
	key := session.key
	var home forumAPI.PostPage
	var first sync.WaitGroup
	first.Add(3)
	go func() {
		defer first.Done()
		_, _ = QueryBanners(ctx, communityAPI.BannerRequest{SessionKey: key})
	}()
	go func() {
		defer first.Done()
		_, _ = forumHelper.QueryCategories(ctx, forumAPI.SessionRequest{SessionKey: key})
	}()
	go func() {
		defer first.Done()
		home, _ = forumHelper.QueryPosts(ctx, forumAPI.PostListRequest{
			SessionKey: key, CategoryID: 0, Page: 1, PageSize: 12, Sort: "hot",
		})
	}()
	first.Wait()
	if ctx.Err() != nil {
		return
	}

	var second errgroup.Group
	second.SetLimit(2)
	second.Go(func() error {
		_, _ = forumHelper.QueryPosts(ctx, forumAPI.PostListRequest{
			SessionKey: key, CategoryID: 0, Page: 1, PageSize: 20,
		})
		return nil
	})
	if session.authorID > 0 {
		authorID := session.authorID
		second.Go(func() error {
			_, _ = forumHelper.QueryAuthorProfile(ctx, forumAPI.AuthorProfileRequest{
				SessionKey: key, AuthorID: authorID,
			})
			return nil
		})
	}
	second.Go(func() error {
		_, _ = forumHelper.QueryMyOverview(ctx, forumAPI.SessionRequest{SessionKey: key})
		return nil
	})
	second.Go(func() error {
		_, _ = forumHelper.QueryMyPosts(ctx, forumAPI.MyPostListRequest{
			SessionKey: key, Status: "all", Page: 1, PageSize: 20,
		})
		return nil
	})
	seen := make(map[uint]struct{}, 8)
	for _, post := range home.List {
		if len(seen) == 8 || ctx.Err() != nil {
			break
		}
		id := post.CoverResourceID
		if _, exists := seen[id]; exists || id == 0 {
			continue
		}
		seen[id] = struct{}{}
		second.Go(func() error {
			if ctx.Err() == nil {
				forumHelper.WarmMedia(ctx, key, id)
			}
			return nil
		})
	}
	_ = second.Wait()
}
