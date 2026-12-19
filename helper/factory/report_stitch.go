package factory

// 文件职责：实现蓝图工程报告原画材质的无损分块流式 PNG 拼接写入，规避浏览器单画布尺寸与整图内存上限。
// 使用：由 factory 服务在原生保存对话框确认路径后依次调用 Begin -> Append(逐行带从左到右) -> Finish（失败或取消调用 Abort）。
// 边界：仅接受已校验路径的 .png 普通文件，峰值行带缓存严格受控于 32 MiB 以内，写入失败或中止自动清理临时文件，不截断既有目标文件。

import (
	"bytes"
	"compress/zlib"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// 拼接画布安全尺寸与内存上限：允许单边最高 65536 像素、总像素最高 10 亿，覆盖超大型原画蓝图且防止畸形参数。
	minReportStitchEdge   = 240
	maxReportStitchEdge   = 65536
	maxReportStitchPixels = int64(1024) * 1024 * 1024
	// 单块横向步长与单行带内存预算：行带 RGB 缓冲（width * bandH * 3）上限约 24 MiB。
	defaultReportTileWidth = 2048
	minReportBandHeight    = 128
	maxReportBandHeight    = 1024
	maxBandRGBBytes        = 24 * 1024 * 1024
	// 活跃会话数与空闲超时上限，防止前端异常中断后残留未清理临时文件。
	maxActiveStitchSessions = 4
	stitchSessionTTL        = 15 * time.Minute
	idatChunkBufferSize     = 64 * 1024
)

// idatChunkWriter 职责：将 zlib 压缩流按固定块大小打包为合法 PNG IDAT 数据块；使用：streamPNGWriter；边界：不负责关闭底层文件。
type idatChunkWriter struct {
	file    *os.File
	buf     []byte
	written int64
}

func newIDATChunkWriter(f *os.File) *idatChunkWriter {
	return &idatChunkWriter{file: f, buf: make([]byte, 0, idatChunkBufferSize)}
}

func (w *idatChunkWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		space := cap(w.buf) - len(w.buf)
		if space == 0 {
			if err := w.Flush(); err != nil {
				return 0, err
			}
			space = cap(w.buf)
		}
		n := len(p)
		if n > space {
			n = space
		}
		w.buf = append(w.buf, p[:n]...)
		p = p[n:]
	}
	return total, nil
}

func (w *idatChunkWriter) Flush() error {
	if len(w.buf) == 0 {
		return nil
	}
	n, err := writePNGChunk(w.file, "IDAT", w.buf)
	w.written += n
	w.buf = w.buf[:0]
	return err
}

func writePNGChunk(f *os.File, chunkType string, data []byte) (int64, error) {
	var head [8]byte
	binary.BigEndian.PutUint32(head[0:4], uint32(len(data)))
	copy(head[4:8], chunkType)
	if _, err := f.Write(head[:]); err != nil {
		return 0, err
	}
	if len(data) > 0 {
		if _, err := f.Write(data); err != nil {
			return 0, err
		}
	}
	h := crc32.NewIEEE()
	_, _ = h.Write(head[4:8])
	if len(data) > 0 {
		_, _ = h.Write(data)
	}
	var crcBuf [4]byte
	binary.BigEndian.PutUint32(crcBuf[:], h.Sum32())
	if _, err := f.Write(crcBuf[:]); err != nil {
		return 0, err
	}
	return int64(12 + len(data)), nil
}

// streamPNGWriter 职责：按扫描行自上而下无损流式编码 24-bit RGB PNG（Sub 滤波 + BestSpeed zlib）；使用：reportStitchSession；边界：总写入行数必须严格等于 height。
type streamPNGWriter struct {
	file        *os.File
	width       int
	height      int
	rowsWritten int
	idat        *idatChunkWriter
	zw          *zlib.Writer
	filterRow   []byte
	written     int64
}

func newStreamPNGWriter(f *os.File, width, height int) (*streamPNGWriter, error) {
	if _, err := f.Write(pngSignature); err != nil {
		return nil, err
	}
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], uint32(width))
	binary.BigEndian.PutUint32(ihdr[4:8], uint32(height))
	ihdr[8] = 8 // 8-bit 通道深度
	ihdr[9] = 2 // 24-bit Truecolour RGB（工程图纸底色全不透明，无损且省 25% 体积与内存）
	ihdr[10] = 0
	ihdr[11] = 0
	ihdr[12] = 0
	n, err := writePNGChunk(f, "IHDR", ihdr[:])
	if err != nil {
		return nil, err
	}
	idat := newIDATChunkWriter(f)
	zw, err := zlib.NewWriterLevel(idat, zlib.BestSpeed)
	if err != nil {
		return nil, err
	}
	return &streamPNGWriter{
		file:      f,
		width:     width,
		height:    height,
		idat:      idat,
		zw:        zw,
		filterRow: make([]byte, 1+width*3),
		written:   int64(len(pngSignature)) + n,
	}, nil
}

// WriteRGBRows 职责：将一段连续 RGB 像素行（每行 width*3 字节）以 PNG Sub 滤波写入流式压缩器；使用：行带提交时；边界：不可超过声明的总高度。
func (w *streamPNGWriter) WriteRGBRows(rgb []byte, rowCount int) error {
	stride := w.width * 3
	if rowCount < 0 || w.rowsWritten+rowCount > w.height {
		return fmt.Errorf("工程报告拼接行数越界（已写 %d + %d，总高 %d）", w.rowsWritten, rowCount, w.height)
	}
	if len(rgb) < rowCount*stride {
		return fmt.Errorf("工程报告行带缓冲长度不足")
	}
	dst := w.filterRow
	dst[0] = 1 // PNG Filter Type 1 (Sub, bpp=3)
	for r := 0; r < rowCount; r++ {
		src := rgb[r*stride : (r+1)*stride]
		if stride >= 3 {
			dst[1] = src[0]
			dst[2] = src[1]
			dst[3] = src[2]
			for i := 3; i < stride; i++ {
				dst[1+i] = src[i] - src[i-3]
			}
		}
		if _, err := w.zw.Write(dst); err != nil {
			return err
		}
	}
	w.rowsWritten += rowCount
	return nil
}

func (w *streamPNGWriter) Close() (int64, error) {
	if w.rowsWritten != w.height {
		return 0, fmt.Errorf("工程报告拼接未完整（已写入 %d / %d 行）", w.rowsWritten, w.height)
	}
	if err := w.zw.Close(); err != nil {
		return 0, err
	}
	if err := w.idat.Flush(); err != nil {
		return 0, err
	}
	n, err := writePNGChunk(w.file, "IEND", nil)
	if err != nil {
		return 0, err
	}
	return w.written + w.idat.written + n, nil
}

type reportStitchSession struct {
	id         string
	target     string
	tempPath   string
	file       *os.File
	writer     *streamPNGWriter
	width      int
	height     int
	tileWidth  int
	bandHeight int
	curBandY   int
	curBandH   int
	bandBuf    []byte
	updatedAt  time.Time
}

func (s *reportStitchSession) cleanup() {
	if s.file != nil {
		_ = s.file.Close()
		s.file = nil
	}
	if s.tempPath != "" {
		_ = os.Remove(s.tempPath)
		s.tempPath = ""
	}
	s.bandBuf = nil
}

func (s *reportStitchSession) flushCurrentBand() error {
	if s.curBandH <= 0 {
		return nil
	}
	if err := s.writer.WriteRGBRows(s.bandBuf, s.curBandH); err != nil {
		return err
	}
	s.curBandY += s.curBandH
	s.curBandH = 0
	return nil
}

func (s *reportStitchSession) initBand(bandY int) {
	rem := s.height - bandY
	h := s.bandHeight
	if rem < h {
		h = rem
	}
	need := s.width * h * 3
	if len(s.bandBuf) < need {
		s.bandBuf = make([]byte, need)
	} else {
		clear(s.bandBuf[:need])
	}
	s.curBandY = bandY
	s.curBandH = h
}

// ReportStitchStore 职责：管理并发有界的工程报告分块拼接会话；使用：factory.Service 零值嵌入；边界：线程安全，过期或失败自动删除临时文件。
type ReportStitchStore struct {
	mu       sync.Mutex
	sessions map[string]*reportStitchSession
}

func (st *ReportStitchStore) pruneLocked(now time.Time) {
	for id, s := range st.sessions {
		if now.Sub(s.updatedAt) > stitchSessionTTL {
			s.cleanup()
			delete(st.sessions, id)
		}
	}
}

func computeReportBandHeight(width, height int) int {
	bandH := maxBandRGBBytes / (width * 3)
	if bandH > maxReportBandHeight {
		bandH = maxReportBandHeight
	}
	if bandH < minReportBandHeight {
		bandH = minReportBandHeight
	}
	if bandH > height {
		bandH = height
	}
	return bandH
}

func newStitchSessionID() (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// Begin 职责：校验目标路径与画布尺寸并初始化流式 PNG 临时文件会话；使用：BeginReportStitch；边界：拒绝非 .png 扩展或非常规目标文件。
func (st *ReportStitchStore) Begin(target string, width, height int) (sessionID string, tileWidth, bandHeight int, err error) {
	if width < minReportStitchEdge || width > maxReportStitchEdge || height < minReportStitchEdge || height > maxReportStitchEdge {
		return "", 0, 0, fmt.Errorf("工程报告拼接单边尺寸须在 %d 到 %d 像素之间", minReportStitchEdge, maxReportStitchEdge)
	}
	if int64(width)*int64(height) > maxReportStitchPixels {
		return "", 0, 0, fmt.Errorf("工程报告总像素超过 10 亿上限，请拆分分区导出")
	}
	if !strings.EqualFold(filepath.Ext(target), ".png") {
		return "", 0, 0, fmt.Errorf("请选择 .png 文件")
	}
	if info, statErr := os.Lstat(target); statErr == nil {
		if !info.Mode().IsRegular() {
			return "", 0, 0, fmt.Errorf("导出目标必须是普通文件")
		}
	} else if !os.IsNotExist(statErr) {
		return "", 0, 0, statErr
	}

	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	st.pruneLocked(now)
	if len(st.sessions) >= maxActiveStitchSessions {
		return "", 0, 0, fmt.Errorf("同时进行的工程报告拼接任务过多，请等待现有导出完成")
	}

	f, err := os.CreateTemp(filepath.Dir(target), ".dsbox-report-stitch-*.tmp")
	if err != nil {
		return "", 0, 0, err
	}
	tempPath := f.Name()
	writer, err := newStreamPNGWriter(f, width, height)
	if err != nil {
		_ = f.Close()
		_ = os.Remove(tempPath)
		return "", 0, 0, err
	}
	id, err := newStitchSessionID()
	if err != nil {
		_ = f.Close()
		_ = os.Remove(tempPath)
		return "", 0, 0, err
	}

	bandH := computeReportBandHeight(width, height)
	tileW := defaultReportTileWidth
	if tileW > width {
		tileW = width
	}
	sess := &reportStitchSession{
		id:         id,
		target:     target,
		tempPath:   tempPath,
		file:       f,
		writer:     writer,
		width:      width,
		height:     height,
		tileWidth:  tileW,
		bandHeight: bandH,
		updatedAt:  now,
	}
	sess.initBand(0)
	if st.sessions == nil {
		st.sessions = make(map[string]*reportStitchSession)
	}
	st.sessions[id] = sess
	return id, tileW, bandH, nil
}

// AppendTile 职责：解码单片分块 PNG 并写入当前行带缓冲，换带时自动将已完成行带流式落盘；使用：AppendReportTile；边界：要求前端严格按行带自上而下送图，防止乱序造成缺失行。
func (st *ReportStitchStore) AppendTile(sessionID string, tileX, tileY int, pngBase64 string) error {
	raw, err := DecodePNGPayload(pngBase64)
	if err != nil {
		return err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("解码工程报告分块失败：%w", err)
	}
	bounds := img.Bounds()
	tw := bounds.Dx()
	th := bounds.Dy()
	if tw <= 0 || th <= 0 {
		return fmt.Errorf("工程报告分块尺寸无效")
	}

	st.mu.Lock()
	defer st.mu.Unlock()
	sess, ok := st.sessions[sessionID]
	if !ok {
		return fmt.Errorf("工程报告拼接会话不存在或已结束")
	}
	sess.updatedAt = time.Now()

	if tileX < 0 || tileY < 0 || tileX+tw > sess.width || tileY+th > sess.height {
		return fmt.Errorf("分块坐标 (%d,%d,%dx%d) 超出总画布 (%dx%d)", tileX, tileY, tw, th, sess.width, sess.height)
	}
	if tileY == sess.curBandY+sess.curBandH {
		if err := sess.flushCurrentBand(); err != nil {
			return err
		}
		sess.initBand(tileY)
	}
	if tileY != sess.curBandY || th != sess.curBandH {
		return fmt.Errorf("分块行带不连续：期望 y=%d h=%d，收到 y=%d h=%d", sess.curBandY, sess.curBandH, tileY, th)
	}

	blitImageRGB(sess.bandBuf, sess.width, tileX, img)
	return nil
}

// blitImageRGB 职责：将已解码分块无损拷贝至行带 RGB 缓冲；使用：AppendTile；边界：快速路径覆盖 NRGBA/RGBA，其余图像格式退回标准颜色接口。
func blitImageRGB(dst []byte, dstWidth, dstX int, img image.Image) {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	dstStride := dstWidth * 3

	switch src := img.(type) {
	case *image.NRGBA:
		for y := 0; y < h; y++ {
			so := src.PixOffset(b.Min.X, b.Min.Y+y)
			do := y*dstStride + dstX*3
			for x := 0; x < w; x++ {
				dst[do] = src.Pix[so]
				dst[do+1] = src.Pix[so+1]
				dst[do+2] = src.Pix[so+2]
				so += 4
				do += 3
			}
		}
	case *image.RGBA:
		for y := 0; y < h; y++ {
			so := src.PixOffset(b.Min.X, b.Min.Y+y)
			do := y*dstStride + dstX*3
			for x := 0; x < w; x++ {
				a := src.Pix[so+3]
				if a == 255 || a == 0 {
					dst[do] = src.Pix[so]
					dst[do+1] = src.Pix[so+1]
					dst[do+2] = src.Pix[so+2]
				} else {
					af := uint32(a)
					dst[do] = uint8(min(255, (uint32(src.Pix[so])*255+af/2)/af))
					dst[do+1] = uint8(min(255, (uint32(src.Pix[so+1])*255+af/2)/af))
					dst[do+2] = uint8(min(255, (uint32(src.Pix[so+2])*255+af/2)/af))
				}
				so += 4
				do += 3
			}
		}
	default:
		for y := 0; y < h; y++ {
			do := y*dstStride + dstX*3
			for x := 0; x < w; x++ {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				dst[do] = uint8(r >> 8)
				dst[do+1] = uint8(g >> 8)
				dst[do+2] = uint8(bl >> 8)
				do += 3
			}
		}
	}
}

// Finish 职责：提交末行带、写入 PNG 尾块并原子替换目标文件；使用：FinishReportStitch；边界：无论成功失败均移除会话并清理未落盘临时文件。
func (st *ReportStitchStore) Finish(sessionID string) (target string, writtenBytes int64, err error) {
	st.mu.Lock()
	sess, ok := st.sessions[sessionID]
	if ok {
		delete(st.sessions, sessionID)
	}
	st.mu.Unlock()
	if !ok {
		return "", 0, fmt.Errorf("工程报告拼接会话不存在或已结束")
	}

	defer func() {
		if err != nil {
			sess.cleanup()
		}
	}()

	if err = sess.flushCurrentBand(); err != nil {
		return "", 0, err
	}
	writtenBytes, err = sess.writer.Close()
	if err != nil {
		return "", 0, err
	}
	if err = sess.file.Sync(); err != nil {
		return "", 0, err
	}
	if err = sess.file.Close(); err != nil {
		sess.file = nil
		return "", 0, err
	}
	sess.file = nil
	if err = os.Rename(sess.tempPath, sess.target); err != nil {
		return "", 0, err
	}
	sess.tempPath = ""
	sess.bandBuf = nil
	return sess.target, writtenBytes, nil
}

// Abort 职责：中止并清理指定拼接会话及临时文件；使用：前端取消或异常回滚；边界：幂等，已关闭会话不报错。
func (st *ReportStitchStore) Abort(sessionID string) {
	if sessionID == "" {
		return
	}
	st.mu.Lock()
	sess, ok := st.sessions[sessionID]
	if ok {
		delete(st.sessions, sessionID)
	}
	st.mu.Unlock()
	if ok {
		sess.cleanup()
	}
}
