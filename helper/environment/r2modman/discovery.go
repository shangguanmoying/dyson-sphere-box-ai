package r2modman

// 文件职责：检索本机 r2modman 默认及配置的数据目录中的戴森球计划 Profile。
// 使用：一键同步选择器调用，只返回可解析的配置档。
// 边界：限定候选数据根及游戏目录，不递归扫描磁盘，不自动选择或写入 Profile。

import (
	environmentConstant "DysonSphereBox/constant/environment"
	"DysonSphereBox/constant/logging"
	"DysonSphereBox/core/diagnostics"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DiscoverProfiles 职责：查找默认及额外指定数据根中的 Profile；使用：环境服务检索；边界：无安装时返回空列表，不创建目录，单个不可访问数据根记录诊断并跳过以继续扫描其余健康根目录，仅当全部候选根目录均异常且无可扫描目录时返回错误。
// 逻辑流：1. 汇总并去重候选数据根目录 => 2. 逐个扫描 profiles 目录，单根失败记录告警并跳过 => 3. 读取有效 Profile 并去重排序 => 4. 返回结果或全部根目录失败时的错误。
func DiscoverProfiles(extraRoots ...string) ([]Profile, error) {
	roots := append([]string{}, extraRoots...)
	if appData := os.Getenv("APPDATA"); appData != "" {
		roots = append(roots, filepath.Join(appData, "r2modmanPlus-local"), filepath.Join(appData, "Thunderstore Mod Manager", "DataFolder"))
	}
	profiles := []Profile{}
	seenProfiles := map[string]bool{}
	seenRoots := map[string]bool{}
	accessibleOrMissingRoots := 0
	var firstErr error
	for _, root := range roots {
		cleanRoot := strings.TrimSpace(root)
		if cleanRoot == "" {
			continue
		}
		rootKey := strings.ToLower(filepath.Clean(cleanRoot))
		if seenRoots[rootKey] {
			continue
		}
		seenRoots[rootKey] = true

		directory := filepath.Join(cleanRoot, environmentConstant.R2GameDirectory, "profiles")
		entries, err := os.ReadDir(directory)
		if errors.Is(err, os.ErrNotExist) {
			accessibleOrMissingRoots++
			continue
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			diagnostics.Default.Record(logging.Entry{
				Action:    "跳过不可访问的 r2modman 数据根目录",
				Level:     logging.Warn,
				Source:    "backend.environment.r2modman",
				Reason:    "读取 r2modman profiles 目录失败，已跳过该根目录并继续扫描其余候选目录",
				Namespace: "environment.r2modman.discoverRootSkipped",
				Handler:   logging.System,
				Data: map[string]interface{}{
					"root":      cleanRoot,
					"directory": directory,
					"error":     diagnostics.ErrorData(err),
				},
			})
			continue
		}
		accessibleOrMissingRoots++
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			state, err := ReadProfile(filepath.Join(directory, entry.Name()))
			if err != nil {
				continue
			}
			key := strings.ToLower(state.Profile.Path)
			if seenProfiles[key] {
				continue
			}
			seenProfiles[key] = true
			profiles = append(profiles, *state.Profile)
		}
	}
	if len(profiles) == 0 && accessibleOrMissingRoots == 0 && firstErr != nil {
		return nil, firstErr
	}
	sort.Slice(profiles, func(i, j int) bool { return strings.ToLower(profiles[i].Path) < strings.ToLower(profiles[j].Path) })
	return profiles, nil
}
