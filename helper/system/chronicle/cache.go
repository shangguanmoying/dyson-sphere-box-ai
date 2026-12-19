package chronicle

// 文件职责：读写便携目录 appData 下的星纪本地持久化缓存文件。
// 使用：helper/system/chronicle 在启动冷读、TTL 命中与远端同步成功后调用。
// 边界：数据保存在 exe 同级 appData/chronicle，兼容旧版首次读取。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	chronicleCacheDirName  = "chronicle"
	chronicleCacheFileName = "snapshot.json"
	// legacyCacheFileName 职责：定位单渠道版本的缓存；使用：新缓存缺失时读取；边界：新快照只写入新路径。
	legacyCacheFileName       = "gitee-master.json"
	chronicleContributorsFile = "contributors.json"
	defaultCacheTTL           = 15 * time.Minute
)

// cacheFilePath 解析便携版 appData 下的星纪缓存文件绝对路径。
// 职责：沿用应用便携化约定，将缓存落在可执行文件同级 appData 目录。
// 使用：LoadCache 与 SaveCache 读写前调用。
// 边界：不创建目录，不依赖进程当前工作目录。
func cacheFilePath() (string, error) {
	return chronicleDataFilePath(chronicleCacheFileName)
}

func contributorsFilePath() (string, error) {
	return chronicleDataFilePath(chronicleContributorsFile)
}

func chronicleDataFilePath(fileName string) (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return filepath.Join(filepath.Dir(exePath), "appData", chronicleCacheDirName, fileName), nil
}

// LoadPersistedContributors 读取独立持久化的贡献者档案列表。
// 职责：即使缓存快照缺失或发生离线回退，也能保留已通过 Gitee 补全的贡献者头像、简介与多邮箱归并信息。
// 使用：sync.go 在构建新快照前调用，用于无损合并既有贡献者信息。
// 边界：文件不存在或格式异常时返回 nil，不报错中断同步。
func LoadPersistedContributors() []ContributorRecord {
	path, err := contributorsFilePath()
	if err != nil {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var list []ContributorRecord
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil
	}
	return list
}

// SavePersistedContributors 将自动识别并补全的贡献者档案独立落盘到 appData/chronicle/contributors.json。
// 职责：持久化保存每次同步发现的新贡献者与 Gitee 公开资料。
// 使用：SaveCache 时同步写入。
// 边界：采用临时文件原子替换，写入失败返回错误供上层忽略。
func SavePersistedContributors(contributors []ContributorRecord) error {
	if len(contributors) == 0 {
		return nil
	}
	path, err := contributorsFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create chronicle contributors dir: %w", err)
	}
	encoded, err := json.MarshalIndent(contributors, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal chronicle contributors: %w", err)
	}
	tempPath := path + ".tmp"
	if err := os.WriteFile(tempPath, encoded, 0644); err != nil {
		return fmt.Errorf("write chronicle contributors temp: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("replace chronicle contributors: %w", err)
	}
	return nil
}

// LoadCache 读取本地已缓存的星纪快照。
// 职责：为已打包客户端提供零延迟冷启动数据，以及离线时的最近同步回退。
// 使用：ChronicleService.GetCachedChronicle 与 SyncSnapshot 调用。
// 边界：缓存不存在或 JSON 损坏时返回 (nil, nil)，避免影响页面使用内嵌快照正常渲染。
func LoadCache() (*Snapshot, error) {
	path, err := cacheFilePath()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		legacyPath, pathErr := chronicleDataFilePath(legacyCacheFileName)
		if pathErr != nil {
			return nil, pathErr
		}
		raw, err = os.ReadFile(legacyPath)
	}
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read chronicle cache: %w", err)
	}
	var snapshot Snapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return nil, nil
	}
	if len(snapshot.Commits) == 0 {
		return nil, nil
	}
	if len(snapshot.Contributors) == 0 {
		snapshot.Contributors = BuildContributors(snapshot.Commits, LoadPersistedContributors())
	}
	return &snapshot, nil
}

// SaveCache 将最新星纪快照以临时文件替换方式安全写入本地缓存。
// 职责：持久化最近一次远端同步成功的记录，保证下次离线启动也能展示更新后的时间线。
// 使用：SyncSnapshot 拉取成功后调用。
// 边界：写入失败仅返回错误由调用方降级忽略，不中断前端拿到内存中的最新快照。
func SaveCache(snapshot *Snapshot) error {
	if snapshot == nil || len(snapshot.Commits) == 0 {
		return nil
	}
	path, err := cacheFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create chronicle cache dir: %w", err)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("marshal chronicle cache: %w", err)
	}
	tempPath := path + ".tmp"
	if err := os.WriteFile(tempPath, encoded, 0644); err != nil {
		return fmt.Errorf("write chronicle temp cache: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("replace chronicle cache: %w", err)
	}
	_ = SavePersistedContributors(snapshot.Contributors)
	return nil
}

// isCacheFresh 判断缓存快照是否在自动同步冷却期内。
// 职责：避免短时间内反复切换页面触发高频 Gitee API 请求导致限流。
// 使用：SyncSnapshot 在非强制刷新时判断。
// 边界：时间解析失败一律按过期处理。
func isCacheFresh(snapshot *Snapshot, ttl time.Duration) bool {
	if snapshot == nil || snapshot.GeneratedAt == "" {
		return false
	}
	parsed, err := time.Parse(time.RFC3339, snapshot.GeneratedAt)
	if err != nil {
		return false
	}
	return time.Since(parsed) < ttl
}
