package system

// DeepLinkRuntimeEvent 通知前端消费桌面分享深链；使用：Wails 运行时事件；边界：载荷仅含已校验短码。
const DeepLinkRuntimeEvent = "system:deepLink"

// SingleInstanceID 标识桌面客户端的系统锁；便携目录迁移时保持稳定。
const SingleInstanceID = "com.dysonspherebox.client.single-instance"
