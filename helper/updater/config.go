package updater

// 文件职责：集中保存 DysonSphereBox 应用自更新的资产配置与网络时限。
// 使用：更新检查、Release 应用、校验器创建和平台资产解析模块读取这些常量。
// 边界：仅承载当前应用自更新元数据，不用于 Mod 下载、插件安装或其它远端资源。

import "time"

// 应用更新常量组集中描述 DysonSphereBox 自更新所需的校验资源与网络时限。
// 职责：保存校验清单和压缩包内命令名等稳定配置。
// 使用：由检查更新、下载资产、校验文件和解压可执行文件的 helper 共同读取。
// 边界：仅承载当前应用的更新元数据，不用于 Mod 下载、插件安装或其它远端资源。
const (
	// appUpdateCheckTimeout 职责：限定一次渠道元数据检测耗时；使用：检查及确认版本；边界：不限制安装包下载。
	appUpdateCheckTimeout = 15 * time.Second
	// appUpdatePeerGraceTimeout 职责：限制已有有效版本后的比对等待；使用：并发检查；边界：无有效候选时不启动。
	appUpdatePeerGraceTimeout = 4 * time.Second
	// appUpdateValidationTimeout 职责：限制前置拉取 checksums.txt 校验清单的耗时；使用：下载主包前的可用性探活；边界：不限制主安装包下载。
	appUpdateValidationTimeout = 15 * time.Second
	// appUpdateDownloadStallTimeout 职责：存在备用渠道时限定主更新包连续无字节进度的停滞时长；使用：非末位渠道读流看门狗，只要有数据持续流入即重置；边界：断流卡死后 30 秒内触发续传或切备用渠道。
	appUpdateDownloadStallTimeout = 30 * time.Second
	// appUpdateFinalChannelStallTimeout 职责：已处于最后可用渠道时放宽连续无字节停滞时长；使用：末位渠道读流看门狗；边界：避免外网偶发 30~60 秒抖动导致无退路时提前中断。
	appUpdateFinalChannelStallTimeout = 90 * time.Second
	// appUpdateFallbackResumeRetries 职责：仍有备用渠道时，主包已下出字节后允许的连续断点续传重试次数；使用：避免已下载数百 MB 后因瞬断白白重来，同时不拖慢切源；边界：首字节未达时不重试。
	appUpdateFallbackResumeRetries = 2
	// appUpdateFallbackMaxResumes 职责：仍有备用渠道时单渠道累计允许的断点续传总次数；使用：控制单边异常抖动时的总续传上限；边界：超出后无感切换备用渠道。
	appUpdateFallbackMaxResumes = 6
	// appUpdateFinalResumeRetries 职责：最后可用渠道在无有效进展前允许的连续断点续传重试次数；使用：大包体（300MB/3GB）外网弱网续传；边界：每次前进满 64KB 自动清零连续失败计数。
	appUpdateFinalResumeRetries = 5
	// appUpdateFinalMaxResumes 职责：最后可用渠道全程允许的断点续传总次数上限；使用：抗 3GB 外网长传输多次断线重连；边界：防止坏源无限循环。
	appUpdateFinalMaxResumes = 24
	// appUpdateResumeBaseDelay 职责：断点续传重试的初始退避等待时间；使用：指数退避并封顶至 8 秒；边界：等待期间响应上下文取消。
	appUpdateResumeBaseDelay = 1 * time.Second
	// appUpdateChecksum 表示 Release 附带的校验清单文件名。
	// 职责：指定 go-selfupdate 校验链中唯一的 checksum 文件。
	// 使用：client.New 与 apply.PrepareRelease 创建校验器时读取。
	// 边界：缺失时视为更新资产不可信并返回错误，不自动跳过校验。
	appUpdateChecksum = "checksums.txt"
	// appUpdateCommand 表示压缩包内应用可执行文件的基础名称。
	// 职责：让解压逻辑在 Release 资产中找到实际命令文件。
	// 使用：archiveExecutableName 根据平台补齐可执行文件名时读取。
	// 边界：不代表当前进程路径，当前路径由 go-selfupdate 解析。
	appUpdateCommand = "DysonSphereBox"
)
