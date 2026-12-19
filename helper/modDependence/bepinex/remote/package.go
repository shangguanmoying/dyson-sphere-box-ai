package remote

// 文件职责：解析并下载 Thunderstore 上的 BepInEx 官方安装包。
// 使用：BepInEx 安装流程需要最新可用包与 zip 缓存路径时调用。
// 边界：只处理远端元数据、版本选择和 zip 下载，不解压、不复制到游戏目录、不修改 Doorstop 配置。

import (
	thunderstoreAPI "DysonSphereBox/apiDefinition/modDependence/thunderstore"
	bepinexConstant "DysonSphereBox/constant/modDependence/bepinex"
	"DysonSphereBox/core"
	"DysonSphereBox/helper/modDependence/bepinex/contract"
	"DysonSphereBox/helper/modDependence/fileops"
	"DysonSphereBox/helper/modDependence/marketplace/thunderstoremeta"
	"DysonSphereBox/utils"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// ResolveLatestBepInExPackage 从 Thunderstore 解析最新可用的 BepInEx 包。
// 职责：定位 BepInEx 包并选择最新 active 版本。
// 使用：InstallBepInEx 在需要下载安装包时调用。
// 边界：只选择 active 版本；远端缺失或没有可用版本时返回错误，不使用本地缓存兜底。
// 逻辑流：1. 查询单包详情 => 2. 详情不可用时查询社区索引 => 3. 转换成安装器需要的包信息。
func ResolveLatestBepInExPackage() (*contract.BepInExPackage, error) {
	return ResolveLatestBepInExPackageWithContext(context.Background())
}

// ResolveLatestBepInExPackageWithContext 解析框架版本并响应取消。
// 职责：使首次框架安装的索引请求可取消；使用：Mod 安装准备阶段；边界：仍只选择官方 active 版本。
func ResolveLatestBepInExPackageWithContext(ctx context.Context) (*contract.BepInExPackage, error) {
	path, err := utils.ResolveAPIPath(thunderstoreAPI.PackageDetailPath, struct{ Owner, Name string }{
		Owner: bepinexConstant.Owner,
		Name:  bepinexConstant.Name,
	})
	if err != nil {
		return nil, err
	}

	var detail thunderstoreAPI.PackageDetail
	err = fetchThunderstoreJSON(ctx, thunderstoreAPI.BaseURL+path, 8*time.Second, &detail)
	version := detail.Latest
	if err != nil || !version.IsActive || version.VersionNumber == "" || version.DownloadURL == "" {
		version, err = resolveVersionFromIndex(ctx)
		if err != nil {
			return nil, fmt.Errorf("无法从 Thunderstore 获取 BepInEx 版本：%w", err)
		}
	}

	return &contract.BepInExPackage{
		Owner:        bepinexConstant.Owner,
		Name:         bepinexConstant.Name,
		FullName:     version.FullName,
		Version:      version.VersionNumber,
		DownloadURL:  version.DownloadURL,
		Dependencies: append([]string(nil), version.Dependencies...),
	}, nil
}

// resolveVersionFromIndex 从社区索引选择 BepInEx 版本。
// 职责：在详情不可用时沿用索引的版本选择；使用：BepInEx 版本解析回退；边界：没有可下载的 active 版本时返回错误。
func resolveVersionFromIndex(ctx context.Context) (thunderstoreAPI.Version, error) {
	var packages []thunderstoreAPI.Package
	if err := fetchThunderstoreJSON(ctx, thunderstoreAPI.IndexURL, 60*time.Second, &packages); err != nil {
		return thunderstoreAPI.Version{}, err
	}

	for _, pkg := range packages {
		if pkg.Owner != bepinexConstant.Owner || pkg.Name != bepinexConstant.Name {
			continue
		}

		version, ok := thunderstoremeta.LatestActiveVersion(pkg.Versions)
		if !ok || version.VersionNumber == "" || version.DownloadURL == "" {
			return thunderstoreAPI.Version{}, fmt.Errorf("没有可下载的 BepInEx 版本")
		}

		return version, nil
	}

	return thunderstoreAPI.Version{}, fmt.Errorf("找不到安装包 %s/%s", bepinexConstant.Owner, bepinexConstant.Name)
}

// fetchThunderstoreJSON 请求并解析 BepInEx 版本查询所需的元数据。
// 职责：统一处理详情和索引的 HTTP 请求；使用：传入响应类型指针与请求时限；边界：响应失败时返回错误，不写缓存。
func fetchThunderstoreJSON(ctx context.Context, url string, timeout time.Duration, result any) error {
	if ctx.Err() != nil {
		return fileops.ErrInstallCancelled
	}
	client := core.NewHTTPStandardClient(timeout)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("Thunderstore 返回 HTTP %d", response.StatusCode)
	}

	return json.NewDecoder(response.Body).Decode(result)
}

// DownloadPackage 下载 BepInEx zip 包到缓存目录。
// 职责：复用有效缓存、清理损坏缓存、以 partial 文件完成原子下载。
// 使用：InstallBepInEx 获取远端包后调用，返回可解压的 zip 路径。
// 边界：HTTP 非 2xx、写入失败或 zip 校验失败时返回错误并尽量删除损坏文件。
// 逻辑流：1. 创建下载目录 => 2. 复用有效 zip 缓存 => 3. 清理损坏/残留 partial => 4. 下载到 partial => 5. 重命名并校验 zip。
func DownloadPackage(bufferDir string, pkg *contract.BepInExPackage) (string, error) {
	return DownloadPackageWithContext(context.Background(), bufferDir, pkg)
}

// DownloadPackageWithContext 下载框架 ZIP 并传递取消上下文。
// 职责：中止网络请求和流式写入；使用：前置安装准备；边界：取消删除 partial，完整缓存仍可复用。
func DownloadPackageWithContext(ctx context.Context, bufferDir string, pkg *contract.BepInExPackage) (string, error) {
	if ctx.Err() != nil {
		return "", fileops.ErrInstallCancelled
	}
	downloadDir := filepath.Join(bufferDir, "downloads")
	if err := os.MkdirAll(downloadDir, 0o755); err != nil {
		return "", err
	}

	zipPath := filepath.Join(downloadDir, fmt.Sprintf("%s-%s-%s.zip", pkg.Owner, pkg.Name, pkg.Version))
	if fileops.IsValidZipFile(zipPath) {
		return zipPath, nil
	}
	if err := os.Remove(zipPath); err != nil && !os.IsNotExist(err) {
		return "", err
	}

	partialPath := zipPath + ".partial"
	if err := os.Remove(partialPath); err != nil && !os.IsNotExist(err) {
		return "", err
	}

	client := core.NewHTTPStandardClient(180 * time.Second)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, pkg.DownloadURL, nil)
	if err != nil {
		return "", err
	}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("download %s/%s returned HTTP %d", pkg.Owner, pkg.Name, response.StatusCode)
	}

	partialFile, err := os.Create(partialPath)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(partialFile, response.Body)
	closeErr := partialFile.Close()
	if copyErr != nil {
		_ = os.Remove(partialPath)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(partialPath)
		return "", closeErr
	}

	if err := os.Rename(partialPath, zipPath); err != nil {
		return "", err
	}
	if !fileops.IsValidZipFile(zipPath) {
		_ = os.Remove(zipPath)
		return "", fmt.Errorf("downloaded file is not a valid zip: %s", zipPath)
	}

	return zipPath, nil
}
