package mediacache

// 文件职责：维护便携磁盘图片缓存与淘汰策略。
// 使用：Cache 在持锁状态调用。边界：缓存 I/O 失败降级为内存，文件只包含安全响应头与图片。

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// maxMetadataBytes 职责：限制磁盘头；使用：原子文件的首行读写；边界：正文另有独立上限。
const maxMetadataBytes = 8 << 10

// diskMetadata 职责：保存固定过期时间和媒体响应头；使用：磁盘首行；边界：不包含会话或凭据。
type diskMetadata struct {
	Expires time.Time
	Header  http.Header
	Size    int
}

// readDisk 职责：校验并读取完整磁盘条目；使用：热缓存未命中；边界：损坏或过期文件立即淘汰。
func (c *Cache) readDisk(name string, now time.Time) (entry, bool) {
	if c.dir == "" || c.diskLimit <= 0 {
		return entry{}, false
	}
	path := filepath.Join(c.dir, name)
	file, err := os.Open(path)
	if err != nil {
		return entry{}, false
	}
	reader := bufio.NewReaderSize(file, maxMetadataBytes)
	line, err := reader.ReadSlice('\n')
	var metadata diskMetadata
	if err == nil && json.Unmarshal(line, &metadata) == nil && now.Before(metadata.Expires) &&
		metadata.Size > 0 && metadata.Size <= MaxImageBytes {
		data, err := io.ReadAll(io.LimitReader(reader, MaxImageBytes+1))
		if err == nil && len(data) == metadata.Size {
			_ = file.Close()
			c.touchDisk(name, now)
			return entry{name: name, image: &Image{Header: metadata.Header, Data: data}, expires: metadata.Expires}, true
		}
	}
	_ = file.Close()
	_ = os.Remove(path)
	return entry{}, false
}

// touchDisk 职责：记录最近使用时间；使用：内存或磁盘命中；边界：不改变文件内固定过期时间。
func (c *Cache) touchDisk(name string, now time.Time) {
	if c.dir != "" && c.diskLimit > 0 {
		_ = os.Chtimes(filepath.Join(c.dir, name), now, now)
	}
}

// storeDisk 职责：以单文件发布完整响应；使用：图片下载成功后；边界：临时文件与目标同目录，失败不影响交付。
func (c *Cache) storeDisk(item entry) {
	if c.dir == "" || c.diskLimit <= 0 {
		return
	}
	header, err := json.Marshal(diskMetadata{Expires: item.expires, Header: item.image.Header, Size: len(item.image.Data)})
	if err != nil || len(header)+1 > maxMetadataBytes {
		return
	}
	if os.MkdirAll(c.dir, 0700) != nil || !c.makeDiskRoom(int64(len(header)+1+len(item.image.Data))) {
		return
	}
	file, err := os.CreateTemp(c.dir, ".image-*.tmp")
	if err != nil {
		return
	}
	defer os.Remove(file.Name())
	_, err = file.Write(append(header, '\n'))
	if err == nil {
		_, err = file.Write(item.image.Data)
	}
	closeErr := file.Close()
	if err == nil && closeErr == nil {
		_ = os.Rename(file.Name(), filepath.Join(c.dir, item.name))
	}
}

// makeDiskRoom 职责：清理过期及最久未用文件；使用：发布前按实际文件字节估算；边界：只操作本缓存识别的普通文件。
func (c *Cache) makeDiskRoom(size int64) bool {
	files, err := os.ReadDir(c.dir)
	if err != nil || size > c.diskLimit {
		return false
	}
	cutoff := time.Now().Add(-imageTTL)
	var used int64
	var entries []os.FileInfo
	for _, file := range files {
		if !isDiskImage(file) && !strings.HasPrefix(file.Name(), ".image-") {
			continue
		}
		info, err := file.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if info.ModTime().Before(cutoff) && os.Remove(filepath.Join(c.dir, info.Name())) == nil {
			continue
		}
		used += info.Size()
		entries = append(entries, info)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ModTime().Before(entries[j].ModTime()) })
	count := len(entries)
	for _, old := range entries {
		if used+size <= c.diskLimit && count < 2048 {
			break
		}
		// 其他进程正在写的临时文件只计入容量。
		if strings.HasSuffix(old.Name(), ".img") && os.Remove(filepath.Join(c.dir, old.Name())) == nil {
			used -= old.Size()
			count--
		}
	}
	return used+size <= c.diskLimit && count < 2048
}

// removeDiskGroup 职责：清除指定哈希分组；使用：作者封面变更；边界：仅删除缓存格式文件。
func (c *Cache) removeDiskGroup(prefix string) {
	if c.dir == "" || c.diskLimit <= 0 {
		return
	}
	files, _ := os.ReadDir(c.dir)
	for _, file := range files {
		if isDiskImage(file) && strings.HasPrefix(file.Name(), prefix) {
			_ = os.Remove(filepath.Join(c.dir, file.Name()))
		}
	}
}

// isDiskImage 职责：识别缓存自身的文件；使用：容量统计和失效；边界：排除目录、软链接与其他文件。
func isDiskImage(file os.DirEntry) bool {
	name := file.Name()
	if !file.Type().IsRegular() || len(name) != 133 || name[64] != '-' || !strings.HasSuffix(name, ".img") {
		return false
	}
	_, first := hex.DecodeString(name[:64])
	_, second := hex.DecodeString(name[65:129])
	return first == nil && second == nil
}
