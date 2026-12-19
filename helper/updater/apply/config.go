package apply

// 文件职责：定义应用更新资产应用流程需要的配置契约。
// 使用：updater 根包调用 PrepareRelease 时传入命令名和 checksum 文件名。
// 边界：只保存执行参数，不读取项目全局配置、不访问远端 Release、不修改本地文件。

import (
	"DysonSphereBox/helper/updater/progress"
	"time"
)

// Config 描述 Release 资产应用流程的稳定配置。
// 职责：承载压缩包内命令名、校验清单文件名、下载进度回调、存活性时限及断点续传重试预算。
// 使用：PrepareRelease 下载、校验和解压更新资产时读取。
// 边界：命令名或校验文件名为空会导致校验或解压失败；非正时限或非正重试次数表示不启用对应保护。
type Config struct {
	// DownloadProgress 职责：接收主更新包读取进度；使用：应用更新服务注入；边界：可为空，不统计 checksum 下载。
	DownloadProgress progress.Reporter
	// ValidationTimeout 职责：限制前置拉取校验清单的超时时间；使用：fetchValidationChain；边界：非正数沿用外层上下文期限。
	ValidationTimeout time.Duration
	// ReadStallTimeout 职责：限制主更新包连续无字节读入的停滞超时；使用：读流看门狗；边界：有备用渠道时取短阈值，末位渠道放宽，非正数时不启用停滞中止。
	ReadStallTimeout time.Duration
	// ResumeRetries 职责：限定在未取得有效字节进展前允许的连续断点续传重试次数；使用：downloadAssetToFile；边界：非正数表示不自动续传重试。
	ResumeRetries int
	// MaxTotalResumes 职责：限定单次大包体下载全程累计允许的断点续传总次数；使用：防止弱网下每次前进少量字节导致无限循环；边界：非正数时按 ResumeRetries 兜底。
	MaxTotalResumes int
	// RetryBaseDelay 职责：设定断点续传的初始退避等待时长；使用：连续失败时按指数退避并封顶；边界：非正数时默认 1 秒。
	RetryBaseDelay time.Duration
	// AllowInitialRetry 职责：控制首字节尚未到达（offset=0）失败时是否允许原地重试一次；使用：有备用渠道时为 false 以实现秒切，末位渠道为 true 抗瞬时抖动；边界：不对 HTTP 4xx 永久错误重试。
	AllowInitialRetry bool
	// CommandName 是压缩包内应用可执行文件的基础名称。
	// 职责：让解压逻辑在 Release 资产中找到实际命令文件。
	// 使用：archiveExecutableName 根据平台补齐可执行文件名时读取。
	// 边界：不代表当前进程路径，当前路径由 go-selfupdate 解析。
	CommandName string
	// ChecksumName 是 Release 附带的校验清单文件名。
	// 职责：指定 go-selfupdate 校验链中唯一的 checksum 文件。
	// 使用：validateReleaseAssetDigest 创建校验器并匹配校验链时读取。
	// 边界：缺失时视为更新资产不可信并返回错误，不自动跳过校验。
	ChecksumName string
}
