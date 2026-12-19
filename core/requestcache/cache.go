package requestcache

// 文件职责：按请求定义复用业务读取，管理会话内缓存、并发共享与写后失效。
// 使用：客户端各业务域提供请求键、读取函数和写入事件。
// 边界：只保存已验证的响应数据，不负责鉴权、HTTP 执行或持久化。

import (
	"bytes"
	"container/list"
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// ErrInvalidated 职责：标识读取期间发生写入失效；使用：由调用方重新读取；边界：旧数据不随错误返回。
var ErrInvalidated = errors.New("query invalidated during read")

// ErrSnapshotMissing 职责：表示仅回读时已无可用快照；使用：前端消费轻事件；边界：不发起网络请求。
var ErrSnapshotMissing = errors.New("query snapshot missing")

// Update 职责：描述一次后台确认的视图变化；使用：轻事件桥；边界：不携带快照正文和凭据。
type Update struct {
	// SessionKey 职责：标识原会话；使用：接收方核对作用域；边界：不含认证令牌。
	SessionKey string `json:"sessionKey"`
	// API 职责：标识读取接口；使用：分发到对应视图；边界：使用接口目录 ID。
	API string `json:"api"`
	// Target 职责：定位目标视图；使用：匹配实体及当前分页；边界：只包含逻辑目标和归一化筛选。
	Target string `json:"target"`
	// Removed 职责：标识服务端确认详情不可见；使用：保留已打开阅读视图；边界：临时错误不产生该标记。
	Removed bool `json:"removed"`
}

// Scope 职责：隔离请求数据和生命周期；使用：传入已验证会话的标识与可取消上下文；边界：标识不包含凭据。
type Scope struct {
	ID      string
	Context context.Context
}

// Source 职责：描述使查询失效的业务写入；使用：读方法声明规则，写方法提供实际目标；边界：规则的空目标匹配同名写入的任意目标。
type Source struct {
	Method string
	Target string
}

// Method 职责：定义读取的身份和复用策略；使用：同名方法使用稳定的策略及已归一化的参数；边界：CacheFor 为零时可共享在途读取。
type Method struct {
	Name         string
	Parameters   string
	CacheFor     time.Duration
	ShareRequest bool
	// RevalidateAfter 职责：设置后台重验冷却期；使用：快照命中时评估；边界：零值保持原有 TTL 复用。
	RevalidateAfter time.Duration
	// Target 职责：定位事件对应的视图；使用：适配器传归一化目标；边界：与缓存键和写后规则各自独立。
	Target string
	// SnapshotOnly 职责：禁止联网；使用：轻事件回读；边界：快照过期或被淘汰时报告未命中。
	SnapshotOnly bool
	// SnapshotEqual 职责：比较视图正文；使用：包含采样时间的接口可比较稳定内容；边界：空值逐字节比较整个业务数据。
	SnapshotEqual func([]byte, []byte) bool
	HitSource     []Source
}

// Result 职责：承载业务成功且校验后的数据与剩余有效期；使用：由读取函数交给 Cache；边界：FreshFor 为零时只交付给本次调用。
type Result struct {
	Data     []byte
	FreshFor time.Duration
	// FetchedAt 职责：记录真实成功读取时间；使用：缓存副本及轮播排期；边界：回读不续期。
	FetchedAt time.Time
	// Removed 职责：传递接口确认的详情不可见信号；使用：load 返回错误时附带；边界：后台重验才发事件。
	Removed bool
}

type scopeKey struct {
	id   string
	done <-chan struct{}
}

func (scope Scope) key() scopeKey {
	return scopeKey{id: scope.ID, done: scope.Context.Done()}
}

type queryKey struct {
	scope      scopeKey
	name       string
	parameters string
}

// 职责：保留单个查询的快照与在途状态；使用：Cache 持锁访问；边界：失效后旧记录不可重新写入。
type query struct {
	key       queryKey
	ctx       context.Context
	hitSource []Source
	data      []byte
	// 职责：保存真实读取、重验和过期边界；使用：Read 判断当前快照；边界：SSE 标脏与失败退避独立于 TTL。
	fetchedAt   time.Time
	staleAt     time.Time
	expiresAt   time.Time
	retryAt     time.Time
	staleMarked bool
	// 职责：追踪网络进行期间收到的标脏；使用：成功落盘时保留新信号；边界：每条查询单独计数。
	markVersion uint64
	// 职责：去重后台重验；使用：有效旧快照命中时占位；边界：与前台在途组分开管理。
	background  bool
	revalidate  bool
	recent      *list.Element
	shared      singleflight.Group
	users       int
	started     uint64
	applied     uint64
	invalidated bool
}

// Cache 职责：管理有容量上限的进程内请求缓存；使用：按应用服务器请求域复用；边界：会话结束后清理对应缓存，数据以副本交付。
type Cache struct {
	mu         sync.Mutex
	queries    map[queryKey]*query
	scopes     map[scopeKey]struct{}
	recent     list.List
	bytes      int
	maxEntries int
	maxBytes   int
	now        func() time.Time
	onUpdate   func(Update)
}

// New 职责：创建带条目和字节上限的缓存；使用：业务读取开始前初始化；边界：任一上限小于等于零时只支持在途共享。
func New(maxEntries, maxBytes int) *Cache {
	return &Cache{
		queries:    make(map[queryKey]*query),
		scopes:     make(map[scopeKey]struct{}),
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		now:        time.Now,
	}
}

// SetOnUpdate 职责：安装轻量事件发布者；使用：桌面运行时启动和退出；边界：回调在锁外执行。
func (cache *Cache) SetOnUpdate(emit func(Update)) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	cache.onUpdate = emit
}

// Read 职责：读取有效快照、调度后台重验或共享前台读取；使用：force 跳过已保存的数据；边界：后台与共享读取使用会话上下文。
func (cache *Cache) Read(caller context.Context, scope Scope, method Method, force bool, load func(context.Context) (Result, error)) (Result, error) {
	if err := caller.Err(); err != nil {
		return Result{}, err
	}
	key := queryKey{scope: scope.key(), name: method.Name, parameters: method.Parameters}
	cache.mu.Lock()
	if err := scope.Context.Err(); err != nil {
		cache.mu.Unlock()
		return Result{}, err
	}
	current := cache.queries[key]
	now := cache.now()
	if current != nil && current.recent != nil && !now.Before(current.expiresAt) {
		cache.removeData(current)
	}
	if current != nil && current.recent != nil && method.CacheFor > 0 && !force {
		cache.recent.MoveToFront(current.recent)
		snapshot := Result{Data: bytes.Clone(current.data), FetchedAt: current.fetchedAt}
		if !method.SnapshotOnly && method.RevalidateAfter > 0 && current.users == 0 && !current.background &&
			(current.staleMarked || !now.Before(current.staleAt)) && !now.Before(current.retryAt) {
			current.background = true
			baseline := current.data
			current.shared.DoChan("", func() (any, error) {
				return cache.revalidate(current, method, baseline, load)
			})
		}
		cache.mu.Unlock()
		return snapshot, nil
	}
	if method.SnapshotOnly {
		if current != nil {
			cache.prune(current)
		}
		cache.mu.Unlock()
		return Result{}, ErrSnapshotMissing
	}
	if current == nil {
		cache.watchScope(key.scope, scope.Context)
		current = &query{
			key: key, ctx: scope.Context, hitSource: slices.Clone(method.HitSource),
			revalidate: method.RevalidateAfter > 0,
		}
		cache.queries[key] = current
	}
	current.users++
	defer cache.release(current)

	if !method.ShareRequest && method.RevalidateAfter == 0 {
		cache.mu.Unlock()
		ctx, cancel := context.WithCancel(caller)
		defer cancel()
		stop := context.AfterFunc(scope.Context, cancel)
		defer stop()
		result, err := cache.fetch(ctx, current, method, nil, load)
		return cache.deliver(caller, current, result, err)
	}

	// 每条查询记录持有自己的合并组，写后失效使新读取进入新的组；
	// 仅非强刷读取与后台重验共用 "" 合并组，显式强刷保留独立的 "true" 合并组以确保发出新请求。
	flightKey := strconv.FormatBool(force)
	if method.RevalidateAfter > 0 && !force {
		flightKey = ""
	}
	ready := current.shared.DoChan(flightKey, func() (any, error) {
		return cache.fetch(scope.Context, current, method, nil, load)
	})
	cache.mu.Unlock()
	select {
	case <-caller.Done():
		return Result{}, caller.Err()
	case result := <-ready:
		return cache.deliver(caller, current, result.Val.(Result), result.Err)
	}
}

// MarkStale 职责：保留快照并标记需要重验；使用：可信 SSE 或确认详情下架；边界：只影响指定会话和支持重验的读取。
func (cache *Cache) MarkStale(scope Scope, methods ...string) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	key := scope.key()
	for _, current := range cache.queries {
		if current.key.scope == key && current.revalidate && slices.Contains(methods, current.key.name) {
			current.staleMarked = true
			current.markVersion++
		}
	}
}

// Invalidate 职责：丢弃同一会话匹配写入来源的查询；使用：业务写入成功后调用；边界：失效前的在途响应不能填充新缓存。
func (cache *Cache) Invalidate(scope Scope, source Source) {
	if source.Method == "" {
		return
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	key := scope.key()
	for _, current := range cache.queries {
		if current.key.scope != key {
			continue
		}
		for _, rule := range current.hitSource {
			if rule.Method == source.Method && (rule.Target == "" || rule.Target == source.Target) {
				cache.discard(current)
				break
			}
		}
	}
}

// watchScope 让会话取消时清除本作用域的数据，调用方持有缓存锁。
func (cache *Cache) watchScope(scope scopeKey, ctx context.Context) {
	if _, exists := cache.scopes[scope]; exists {
		return
	}
	cache.scopes[scope] = struct{}{}
	context.AfterFunc(ctx, func() {
		cache.mu.Lock()
		defer cache.mu.Unlock()
		for _, current := range cache.queries {
			if current.key.scope == scope {
				cache.discard(current)
			}
		}
		delete(cache.scopes, scope)
	})
}

// 职责：在会话上下文执行一次后台重验；使用：Read 已占用重验标记后；边界：退出后释放空查询。
func (cache *Cache) revalidate(current *query, method Method, baseline []byte, load func(context.Context) (Result, error)) (Result, error) {
	defer func() {
		cache.mu.Lock()
		defer cache.mu.Unlock()
		current.background = false
		cache.prune(current)
	}()
	return cache.fetch(current.ctx, current, method, &baseline, load)
}

// 职责：执行真实读取并提交仍有效的结果；使用：前台与后台共用；边界：旧会话、写后失效和已被更新覆盖的响应不发布。
// 逻辑流：1. 记录请求顺序与标脏代次 => 2. 锁外联网 => 3. 锁内提交快照、退避或移除 => 4. 锁外发布变化。
func (cache *Cache) fetch(ctx context.Context, current *query, method Method, baseline *[]byte, load func(context.Context) (Result, error)) (Result, error) {
	cache.mu.Lock()
	if cache.queries[current.key] != current {
		cache.mu.Unlock()
		return Result{}, ErrInvalidated
	}
	current.users++
	current.started++
	order, markVersion := current.started, current.markVersion
	cache.mu.Unlock()
	defer cache.release(current)

	result, err := load(ctx)
	result.FetchedAt = cache.now()
	changed := false
	if err == nil && baseline != nil {
		equal := method.SnapshotEqual
		if equal == nil {
			equal = bytes.Equal
		}
		changed = !equal(*baseline, result.Data)
	}

	cache.mu.Lock()
	var emit func(Update)
	if !current.invalidated && current.ctx.Err() == nil && ctx.Err() == nil && order > current.applied {
		current.applied = order
		switch {
		case err == nil:
			cache.save(current, result, method)
			current.staleMarked = current.markVersion != markVersion
			if changed && current.recent != nil {
				emit = cache.onUpdate
			}
		case result.Removed:
			cache.removeData(current)
			if baseline != nil {
				emit = cache.onUpdate
			}
		case method.RevalidateAfter > 0:
			current.retryAt = result.FetchedAt.Add(5 * time.Second)
		default:
			cache.removeData(current)
		}
	}
	cache.mu.Unlock()
	if emit != nil && current.ctx.Err() == nil {
		emit(Update{SessionKey: current.key.scope.id, API: method.Name, Target: method.Target, Removed: result.Removed})
	}
	return result, err
}

// 职责：交付原查询的独立结果副本；使用：前台调用等待结束后；边界：失效或结束的会话不能交付旧数据。
func (cache *Cache) deliver(caller context.Context, current *query, result Result, err error) (Result, error) {
	if err := caller.Err(); err != nil {
		return Result{}, err
	}
	if err != nil {
		return Result{}, err
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if err := current.ctx.Err(); err != nil {
		return Result{}, err
	}
	if current.invalidated {
		return Result{}, ErrInvalidated
	}
	result.Data = bytes.Clone(result.Data)
	return result, nil
}

// 职责：保存已验证快照和分离的新鲜与过期边界；使用：成功提交时持锁调用；边界：按最近使用顺序淘汰超限条目。
func (cache *Cache) save(current *query, result Result, method Method) {
	cache.removeData(current)
	ttl := min(method.CacheFor, result.FreshFor)
	if ttl <= 0 || cache.maxEntries <= 0 || cache.maxBytes <= 0 || len(result.Data) > cache.maxBytes {
		return
	}
	for cache.recent.Len() >= cache.maxEntries || len(result.Data) > cache.maxBytes-cache.bytes {
		oldest := cache.recent.Back().Value.(*query)
		cache.removeData(oldest)
		cache.prune(oldest)
	}
	current.data = result.Data
	current.fetchedAt = result.FetchedAt
	current.staleAt = result.FetchedAt.Add(method.RevalidateAfter)
	current.expiresAt = result.FetchedAt.Add(ttl)
	current.retryAt = time.Time{}
	current.recent = cache.recent.PushFront(current)
	cache.bytes += len(result.Data)
}

// removeData 移除缓存数据，保留还在执行的读取。
func (cache *Cache) removeData(current *query) {
	if current.recent == nil {
		return
	}
	cache.recent.Remove(current.recent)
	cache.bytes -= len(current.data)
	current.recent = nil
	current.data = nil
}

// prune 清理无缓存且无活动请求的记录，旧请求不能删除新记录。
func (cache *Cache) prune(current *query) {
	if current.users == 0 && !current.background && current.recent == nil && cache.queries[current.key] == current {
		delete(cache.queries, current.key)
	}
}

// release 结束一次读取或等待，在最后一个使用方离开时回收空记录。
func (cache *Cache) release(current *query) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	current.users--
	cache.prune(current)
}

// discard 断开旧查询供后续读取开始新请求，保留旧记录供等待者发现失效。
func (cache *Cache) discard(current *query) {
	current.invalidated = true
	cache.removeData(current)
	delete(cache.queries, current.key)
}
