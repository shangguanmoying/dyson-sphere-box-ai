package progress

// 文件职责：按实际读取字节数汇总更新包下载进度。
// 使用：应用更新资产读取时注入回调；边界：不发送桌面事件、不写入文件、不统计校验清单下载。

import (
	"io"
	"time"
)

// Snapshot 职责：描述本次更新包的下载状态；使用：进度回调与前端展示；边界：verifying 仅表示下载完成，安装结果由服务返回。
type Snapshot struct {
	// Stage 职责：区分 downloading 与 verifying；使用：按钮状态文案；边界：不代表更新成功。
	Stage string `json:"stage"`
	// DownloadedBytes 职责：记录实际读取字节数；使用：计算下载比例；边界：不包含 checksum 内容。
	DownloadedBytes int64 `json:"downloadedBytes"`
	// TotalBytes 职责：承载下载响应或发布元数据中的附件大小；使用：计算百分比；边界：非正数表示大小未知。
	TotalBytes int64 `json:"totalBytes"`
}

// Reporter 职责：接收下载快照；使用：服务注入事件广播；边界：同步调用，不能阻塞下载或修改下载内容。
type Reporter func(Snapshot)

// contentLengthReader 职责：识别带有真实响应长度的下载流；使用：Copy 优先采用该长度；边界：不要求普通 Reader 实现，未知时回退发布元数据。
type contentLengthReader interface {
	// ContentLength 职责：返回响应的实际字节总量；使用：初始化下载快照；边界：非正数表示长度不可用。
	ContentLength() int64
}

// copyBufferBytes 职责：固定流式下载使用的拷贝缓冲区大小；使用：Tracker.CopyFrom 拷贝更新包到本地临时文件与摘要计算器；边界：保持恒定 64KB 内存占用，不随包体（如 300MB/3GB）线性增长。
const copyBufferBytes = 64 * 1024

// Tracker 维护一次支持断点续传的下载进度上下文。
// 职责：跨多次 HTTP Range 续传累计已下载字节数并节流上报进度，确保续传时进度条连续推进而不归零。
// 使用：由 PrepareRelease 在下载循环外创建，每次续传调用 CopyFrom，全量完成后调用 MarkVerifying。
// 边界：非并发安全，仅供单下载协程顺序驱动；总大小未知时保留非正 TotalBytes。
type Tracker struct {
	// snapshot 职责：保存当前累计下载阶段与字节数；使用：CopyFrom 增量更新，Reset 归零，MarkVerifying 切换校验阶段；边界：不代表安装完成。
	snapshot Snapshot
	// report 职责：向外广播进度快照；使用：回调前端进度事件；边界：可为空，为空时静默跳过上报。
	report Reporter
	// lastReport 职责：限制下载中上报频率为每 100ms 最多一次；使用：节流避免刷爆桌面事件通道；边界：起始、重置与结束不受节流限制。
	lastReport time.Time
	// started 职责：标记是否已发送初始下载快照；使用：首次 CopyFrom 自动补发起点；边界：Reset 后可重新上报。
	started bool
}

// NewTracker 创建支持断点续传的下载进度跟踪器。
// 职责：以初始总量和回调初始化 Tracker。
// 使用：PrepareRelease 开始主更新包下载前调用。
// 边界：totalBytes 非正数表示暂未知总量，后续可通过 SetTotal 补齐。
func NewTracker(totalBytes int64, report Reporter) *Tracker {
	return &Tracker{
		snapshot:   Snapshot{Stage: "downloading", TotalBytes: totalBytes},
		report:     report,
		lastReport: time.Now(),
	}
}

// SetTotal 更新当前下载任务的总字节数。
// 职责：在首个 200 响应或 206 Content-Range 给出精确文件大小后同步进度分母。
// 使用：断点续传循环在收到响应头后调用。
// 边界：忽略非正数，不覆盖已确定的有效总大小。
func (tracker *Tracker) SetTotal(totalBytes int64) {
	if totalBytes > 0 {
		tracker.snapshot.TotalBytes = totalBytes
	}
}

// Reset 将累计已下载字节归零并刷新总量。
// 职责：当远端服务器忽略 Range 头返回 200 OK 从头重传时，使进度条与实际磁盘写入起点保持一致。
// 使用：下载循环截断临时文件从 0 重下时调用。
// 边界：不切换为 verifying 阶段。
func (tracker *Tracker) Reset(totalBytes int64) {
	tracker.snapshot.Stage = "downloading"
	tracker.snapshot.DownloadedBytes = 0
	if totalBytes > 0 {
		tracker.snapshot.TotalBytes = totalBytes
	}
	tracker.started = true
	if tracker.report != nil {
		tracker.report(tracker.snapshot)
		tracker.lastReport = time.Now()
	}
}

// CopyFrom 从本次下载或续传响应流中以固定 64KB 缓冲拷贝数据并持续累计进度。
// 职责：单次或多次续传共用同一累计字节计数，返回本轮实际写入的字节增量与读取/写入错误。
// 使用：PrepareRelease 在每次建立 HTTP 200/206 流后调用。
// 边界：只累计字节并上报 downloading 进度，不在单轮结束时自动报告 verifying。
func (tracker *Tracker) CopyFrom(dst io.Writer, src io.Reader) (int64, error) {
	buffer := make([]byte, copyBufferBytes)
	if tracker.report == nil {
		written, err := io.CopyBuffer(dst, src, buffer)
		tracker.snapshot.DownloadedBytes += written
		return written, err
	}
	if !tracker.started {
		tracker.started = true
		tracker.report(tracker.snapshot)
		tracker.lastReport = time.Now()
	}
	tracked := &trackerReader{reader: src, tracker: tracker}
	written, err := io.CopyBuffer(dst, tracked, buffer)
	tracker.report(tracker.snapshot)
	tracker.lastReport = time.Now()
	return written, err
}

// MarkVerifying 报告主更新包已完整下载并进入本地 SHA256 校验阶段。
// 职责：在全部字节（含断点续传分段）读取完毕且无错误时切换前端状态文案。
// 使用：PrepareRelease 在调用本地摘要校验前调用。
// 边界：未传回调时静默返回；仅表示下载结束，不代表校验通过。
func (tracker *Tracker) MarkVerifying() {
	if tracker.report == nil {
		return
	}
	tracker.snapshot.Stage = "verifying"
	tracker.report(tracker.snapshot)
}

// trackerReader 职责：将单次续传流的读取字节实时汇入 Tracker；使用：Tracker.CopyFrom；边界：不关闭底层流。
type trackerReader struct {
	// reader 职责：底层下载流；使用：Read 消费字节；边界：原样返回读取错误。
	reader io.Reader
	// tracker 职责：接收累计字节增量；使用：节流上报总进度；边界：非空。
	tracker *Tracker
}

// Read 职责：读取底层字节并累加到 Tracker 的总下载量；使用：io.CopyBuffer 驱动；边界：每 100ms 最多触发一次回调。
func (reader *trackerReader) Read(buffer []byte) (int, error) {
	n, err := reader.reader.Read(buffer)
	if n > 0 {
		reader.tracker.snapshot.DownloadedBytes += int64(n)
		if time.Since(reader.tracker.lastReport) >= 100*time.Millisecond {
			reader.tracker.report(reader.tracker.snapshot)
			reader.tracker.lastReport = time.Now()
		}
	}
	return n, err
}

// Copy 职责：以恒定内存将主更新包从单次下载流拷贝至目标写入器并持续报告真实进度；使用：单次非续传流拷贝调用；边界：无回调时直接流式拷贝，失败不报告校验阶段。
// 逻辑流：1. 优先读取响应头长度并创建 Tracker => 2. 用 64KB 固定缓冲区流式拷贝 => 3. 成功后报告校验阶段，失败原样返回错误。
func Copy(dst io.Writer, src io.Reader, totalBytes int64, report Reporter) (int64, error) {
	if sized, ok := src.(contentLengthReader); ok && sized.ContentLength() > 0 {
		totalBytes = sized.ContentLength()
	}
	tracker := NewTracker(totalBytes, report)
	written, err := tracker.CopyFrom(dst, src)
	if err == nil {
		tracker.MarkVerifying()
	}
	return written, err
}
