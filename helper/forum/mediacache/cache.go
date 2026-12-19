package mediacache

// 文件职责：保存鉴权论坛图片并合并同会话的在途读取。
// 使用：论坛媒体代理和社区预热共用。边界：调用方负责鉴权，流式响应始终由请求方消费。

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 图片缓存的单文件和保留时限策略。
const (
	// MaxImageBytes 职责：限制缓冲正文；使用：媒体代理与缓存文件读取；边界：超限走原流。
	MaxImageBytes = 4 << 20
	// imageTTL 职责：限制图片从写入起的寿命；使用：内存与磁盘；边界：读取不续期。
	imageTTL = 7 * 24 * time.Hour
)

// ErrInvalidated 职责：表示下载期间封面已更新；使用：代理重新读取；边界：旧响应不会入库。
var ErrInvalidated = errors.New("media cache entry invalidated")

// Key 职责：隔离图片归属；使用：鉴权后的媒体代理；边界：磁盘键无凭据，代次由合流键单独约束。
type Key struct {
	Server, Subject, Kind, Version string
	ID                             uint64
}

// Image 职责：保存完整的图片响应；使用：代理输出 GET 或 HEAD；边界：交付后视为只读。
type Image struct {
	Header http.Header
	Data   []byte
}

// entry 职责：保存热缓存条目；使用：按读写顺序淘汰；边界：过期时间与磁盘一致。
type entry struct {
	name    string
	image   *Image
	expires time.Time
}

// flightKey 职责：区分在途请求；使用：同一图片与可信上下文才合流；边界：不同代次绝不共用在途响应。
type flightKey struct {
	name    string
	session <-chan struct{}
}

// flight 职责：发布首个读取的结果；使用：并发等待同一图片；边界：直通流不可共享，等待方自行回源。
type flight struct {
	done        chan struct{}
	image       *Image
	err         error
	invalidated bool
}

// Cache 职责：管理内存 LRU、便携文件及在途请求；使用：全局媒体加载器；边界：不持锁执行网络操作。
type Cache struct {
	mu                     sync.Mutex
	dir                    string
	memoryLimit, diskLimit int64
	memoryBytes            int64
	recent                 list.List
	entries                map[string]*list.Element
	flights                map[flightKey]*flight
}

// New 职责：创建有界缓存；使用：注入便携目录及容量；边界：空路径时仅使用内存。
func New(dir string, memoryLimit, diskLimit int64) *Cache {
	return &Cache{dir: dir, memoryLimit: memoryLimit, diskLimit: diskLimit,
		entries: make(map[string]*list.Element), flights: make(map[flightKey]*flight)}
}

// groupName 职责：生成同一服务器媒体资源的哈希分组；使用：删除作者封面全部旧版本；边界：文件名只使用十六进制。
func groupName(server, kind string, id uint64) string {
	sum := sha256.Sum256([]byte(strconv.Quote(server) + "/" + kind + "/" + strconv.FormatUint(id, 10)))
	return hex.EncodeToString(sum[:])
}

// name 职责：生成隔离账号及版本的文件名；使用：所有缓存层；边界：可跨重启供同一已验证账号复用。
func (key Key) name() string {
	sum := sha256.Sum256([]byte(strconv.Quote(key.Subject) + "/" + strconv.Quote(key.Version)))
	return groupName(key.Server, key.Kind, key.ID) + "-" + hex.EncodeToString(sum[:]) + ".img"
}

// Lookup 职责：命中已有图片；使用：GET 与 HEAD；边界：未命中交由调用方决定是否回源。
func (c *Cache) Lookup(key Key) *Image {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lookup(key.name())
}

// Load 职责：命中缓存或合并同会话图片读取；使用：代理与预热传入各自的加载器；边界：取消调用者不会阻塞其他等待者。
// 逻辑流：1. 查缓存 => 2. 等待同作用域读取或成为首个读取者 => 3. 仅发布完整图片；直通流和取消由等待者重新读取。
func (c *Cache) Load(ctx, session context.Context, key Key, fetch func(unshare func()) (*Image, error)) (*Image, error) {
	name := key.name()
	keyInFlight := flightKey{name: name, session: session.Done()}
	for {
		if err := session.Err(); err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.mu.Lock()
		if image := c.lookup(name); image != nil {
			c.mu.Unlock()
			return image, nil
		}
		if pending := c.flights[keyInFlight]; pending != nil {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-session.Done():
				return nil, session.Err()
			case <-pending.done:
				if pending.image != nil || (pending.err != nil &&
					!errors.Is(pending.err, context.Canceled) && !errors.Is(pending.err, context.DeadlineExceeded)) {
					return pending.image, pending.err
				}
				// 先前读取未产生可共享的图片，例如视频或调用方取消。
				continue
			}
		}
		pending := &flight{done: make(chan struct{})}
		c.flights[keyInFlight] = pending
		c.mu.Unlock()

		// 流式直通在拷贝正文前释放合流组，其他请求无需等待长视频结束。
		unshare := func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.flights[keyInFlight] == pending {
				delete(c.flights, keyInFlight)
				close(pending.done)
			}
		}
		image, err := fetch(unshare)
		c.mu.Lock()
		if pending.invalidated {
			image, err = nil, ErrInvalidated
		} else if image != nil && err == nil && ctx.Err() == nil && session.Err() == nil {
			item := entry{name: name, image: image, expires: time.Now().Add(imageTTL)}
			c.storeDisk(item)
			c.storeMemory(item)
		}
		if c.flights[keyInFlight] == pending {
			pending.image, pending.err = image, err
			delete(c.flights, keyInFlight)
			close(pending.done)
		}
		c.mu.Unlock()
		return image, err
	}
}

// Invalidate 职责：删除服务器上指定媒体的所有账号及版本副本；使用：作者封面写成功后；边界：在途旧图不能重新写入。
func (c *Cache) Invalidate(server, kind string, id uint64) {
	prefix := groupName(server, kind, id) + "-"
	c.mu.Lock()
	defer c.mu.Unlock()
	for name, element := range c.entries {
		if strings.HasPrefix(name, prefix) {
			c.removeMemory(element)
		}
	}
	for key, pending := range c.flights {
		if strings.HasPrefix(key.name, prefix) {
			pending.invalidated = true
			pending.err = ErrInvalidated
			delete(c.flights, key)
			close(pending.done)
		}
	}
	c.removeDiskGroup(prefix)
}

// lookup 职责：依次查询内存与磁盘并更新热度；使用：持缓存锁；边界：过期条目不交付。
func (c *Cache) lookup(name string) *Image {
	now := time.Now()
	if element := c.entries[name]; element != nil {
		item := element.Value.(entry)
		if now.Before(item.expires) {
			c.recent.MoveToFront(element)
			c.touchDisk(name, now)
			return item.image
		}
		c.removeMemory(element)
	}
	if item, ok := c.readDisk(name, now); ok {
		c.storeMemory(item)
		return item.image
	}
	return nil
}

// storeMemory 职责：写入热缓存并淘汰最久未读的条目；使用：持缓存锁；边界：容量同时限制正文和条目数。
func (c *Cache) storeMemory(item entry) {
	if old := c.entries[item.name]; old != nil {
		c.removeMemory(old)
	}
	size := int64(len(item.image.Data))
	if c.memoryLimit <= 0 || size > c.memoryLimit {
		return
	}
	for c.memoryBytes+size > c.memoryLimit || c.recent.Len() >= 512 {
		c.removeMemory(c.recent.Back())
	}
	c.entries[item.name] = c.recent.PushFront(item)
	c.memoryBytes += size
}

// removeMemory 职责：同步更新热缓存索引与计数；使用：持缓存锁；边界：不改磁盘副本。
func (c *Cache) removeMemory(element *list.Element) {
	item := element.Value.(entry)
	delete(c.entries, item.name)
	c.memoryBytes -= int64(len(item.image.Data))
	c.recent.Remove(element)
}
