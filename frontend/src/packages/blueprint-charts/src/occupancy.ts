import type {GridRect} from './types'

// 按真实凸多边形与格子的正面积交叠登记占用。重复叠层只占同一格一次。
export class OccupancyGrid {
  readonly step: number
  private readonly columns: number
  private readonly rows: number
  private readonly cells: Uint8Array
  occupiedArea = 0

  constructor(private readonly width: number, private readonly height: number) {
    this.step = Math.max(1, Math.ceil(Math.max(width, height) / 1024))
    this.columns = Math.ceil(width / this.step)
    this.rows = Math.ceil(height / this.step)
    this.cells = new Uint8Array(this.columns * this.rows)
  }

  clear(): void {
    this.cells.fill(0)
    this.occupiedArea = 0
  }

  // 相同 Area 的所有栅格共用尺寸和采样步长；调用方用相同索引同步记录全区与选定类别的并集。
  coverCell(index: number, area: number): void {
    if (this.cells[index]) return
    this.cells[index] = 1
    this.occupiedArea += area
  }

  mark(polygon: readonly number[], onNewCell?: (index: number, area: number) => void): void {
    if (polygon.length < 6) return
    let left = Infinity, right = -Infinity, bottom = Infinity, top = -Infinity
    const axes: {x: number; y: number; min: number; max: number}[] = []
    for (let i = 0; i < polygon.length; i += 2) {
      const x = polygon[i], y = polygon[i + 1], next = (i + 2) % polygon.length
      left = Math.min(left, x); right = Math.max(right, x)
      bottom = Math.min(bottom, y); top = Math.max(top, y)
      const dx = y - polygon[next + 1], dy = polygon[next] - x, length = Math.hypot(dx, dy)
      if (!length) continue
      const nx = dx / length, ny = dy / length
      let min = Infinity, max = -Infinity
      for (let j = 0; j < polygon.length; j += 2) {
        const projection = nx * polygon[j] + ny * polygon[j + 1]
        min = Math.min(min, projection); max = Math.max(max, projection)
      }
      axes.push({x: nx, y: ny, min, max})
    }
    const step = this.step, epsilon = 1e-8
    const endX = Math.min(this.columns, Math.ceil((right - epsilon) / step))
    const endY = Math.min(this.rows, Math.ceil((top - epsilon) / step))
    for (let y = Math.max(0, Math.floor((bottom + epsilon) / step)); y < endY; y++) {
      for (let x = Math.max(0, Math.floor((left + epsilon) / step)); x < endX; x++) {
        const index = y * this.columns + x
        if (this.cells[index]) continue
        const w = Math.min(step, this.width - x * step), h = Math.min(step, this.height - y * step)
        if (axes.some(axis => {
          const center = (x * step + w / 2) * axis.x + (y * step + h / 2) * axis.y
          const half = (w * Math.abs(axis.x) + h * Math.abs(axis.y)) / 2
          return center + half <= axis.min + epsilon || center - half >= axis.max - epsilon
        })) continue
        this.coverCell(index, w * h)
        onNewCell?.(index, w * h)
      }
    }
  }

  // 每行按柱高的单调栈求最大空矩形，再屏蔽已选区域寻找次级空框。边界用实际格宽高裁剪。
  emptyRects(limit = 6): GridRect[] {
    const result: GridRect[] = []
    const mask = this.cells.slice()
    const heights = new Uint16Array(this.columns), starts = new Int32Array(this.columns), levels = new Int32Array(this.columns)
    for (let pass = 0; pass < limit; pass++) {
      let best: GridRect | undefined, area = 0
      heights.fill(0)
      for (let row = 0; row < this.rows; row++) {
        let depth = 0
        for (let x = 0; x <= this.columns; x++) {
          let height = 0, start = x
          if (x < this.columns) {
            height = mask[row * this.columns + x] ? 0 : heights[x] + 1
            heights[x] = height
          }
          while (depth && levels[depth - 1] > height) {
            depth--
            start = starts[depth]
            const left = start * this.step, bottom = (row + 1 - levels[depth]) * this.step
            const w = Math.min(this.width, x * this.step) - left
            const h = Math.min(this.height, (row + 1) * this.step) - bottom
            if (w * h > area) {
              area = w * h
              best = {x: left, y: bottom, width: w, height: h}
            }
          }
          if (height && (!depth || levels[depth - 1] < height)) {
            starts[depth] = start; levels[depth] = height; depth++
          }
        }
      }
      if (!best) break
      result.push(best)
      const endX = Math.ceil((best.x + best.width) / this.step)
      for (let y = best.y / this.step; y * this.step < best.y + best.height; y++) {
        mask.fill(1, y * this.columns + best.x / this.step, y * this.columns + endX)
      }
    }
    return result
  }
}
