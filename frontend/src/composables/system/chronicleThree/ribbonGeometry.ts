import * as THREE from 'three'

// =============== 光学丝带几何批处理构造器 ===============
// 说明：将 MAIN 主干实线、3D 驻波双螺旋轨道丝、长间隔引力桥、未来渐隐射线与全部开发者贝塞尔分支，
//       统一离散为沿屏幕法线展宽的三角形条带并合批为单个 BufferGeometry，仅需 1 次 draw call 绘制。
// 使用：由 useAboutChronicleThree.ts 在视口平移、缩放或活跃节点变化时调用 buildRibbonBatch。
// 边界：纯数值运算无 DOM 依赖；对每个采样点计算平滑切线与垂直法线，拐点无尖刺与自交。

export interface RibbonSamplePoint {
  readonly x: number
  readonly y: number
  readonly z: number
  readonly depth: number
  readonly fade: number
}

export interface RibbonSpec {
  readonly points: readonly RibbonSamplePoint[]
  readonly halfWidth: number
  readonly color: THREE.Color
  readonly hot: THREE.Color
  readonly alpha: number
  readonly speed: number
  readonly spacing: number
  readonly kind: 0 | 1 | 2
}

/** 采样与 orbital-timeline.vue 完全同源的光学曲率自适应三次贝塞尔 S 曲线 */
export function sampleAdaptiveSCurve(
  x0: number,
  y0: number,
  x1: number,
  y1: number,
  steps = 26,
  z = 0,
): RibbonSamplePoint[] {
  const dx = x1 - x0
  const absDx = Math.max(1, Math.abs(dx))
  const aspect = Math.abs(y1 - y0) / absDx
  const handleRatio = Math.max(0.41, Math.min(0.52, 0.52 - Math.max(0, aspect - 0.95) * 0.085))
  const cp = dx * handleRatio
  const cx1 = x0 + cp
  const cx2 = x1 - cp

  const out: RibbonSamplePoint[] = []
  for (let i = 0; i <= steps; i++) {
    const t = i / steps
    const inv = 1 - t
    const inv2 = inv * inv
    const t2 = t * t
    const x = inv2 * inv * x0 + 3 * inv2 * t * cx1 + 3 * inv * t2 * cx2 + t2 * t * x1
    const y = inv2 * inv * y0 + 3 * inv2 * t * y0 + 3 * inv * t2 * y1 + t2 * t * y1
    out.push({ x, y, z, depth: 0.25, fade: 1 })
  }
  return out
}

/** 采样一段直线轨道（支持起止渐隐，用于未来射线或平直主轴） */
export function sampleLineSegment(
  x0: number,
  y0: number,
  x1: number,
  y1: number,
  steps = 12,
  z = 0,
  fadeStart = 1,
  fadeEnd = 1,
): RibbonSamplePoint[] {
  const out: RibbonSamplePoint[] = []
  for (let i = 0; i <= steps; i++) {
    const t = i / steps
    out.push({
      x: x0 + (x1 - x0) * t,
      y: y0 + (y1 - y0) * t,
      z,
      depth: 0.3,
      fade: fadeStart + (fadeEnd - fadeStart) * t,
    })
  }
  return out
}

/**
 * 采样绕 MAIN 主轴缠绕的真实 3D 螺旋驻波轨迹：
 * 在每个 MAIN 发版锚点处振幅平滑归零形成驻波波节，z 轴在 [-radius, +radius] 间真实前后环绕。
 */
export function sample3DStandingHelix(
  startWx: number,
  endWx: number,
  mainNodeWxs: readonly number[],
  worldToScreenX: (wx: number) => number,
  my: number,
  radius: number,
  phaseOffset: number,
  viewMinX: number,
  viewMaxX: number,
): RibbonSamplePoint[][] {
  if (endWx <= startWx + 1) return []
  const anchors: number[] = [startWx]
  for (const wx of mainNodeWxs) {
    if (wx > startWx + 6 && wx < endWx - 6) {
      anchors.push(wx)
    }
  }
  anchors.push(endWx)

  const chains: RibbonSamplePoint[][] = []
  let current: RibbonSamplePoint[] = []

  const flush = (): void => {
    if (current.length >= 2) {
      chains.push(current)
    }
    current = []
  }

  for (let i = 0; i < anchors.length - 1; i++) {
    const aWx = anchors[i]
    const bWx = anchors[i + 1]
    const ax = worldToScreenX(aWx)
    const bx = worldToScreenX(bWx)
    if (bx < viewMinX || ax > viewMaxX) {
      flush()
      continue
    }

    const spanWx = bWx - aWx
    const turns = Math.max(1, Math.round(spanWx / 155))
    const segSteps = Math.max(18, Math.min(96, Math.round((bx - ax) / 7)))
    const startIdx = current.length > 0 ? 1 : 0

    for (let s = startIdx; s <= segSteps; s++) {
      const u = s / segSteps
      const wx = aWx + spanWx * u
      const x = worldToScreenX(wx)
      // 驻波包络：在首尾发版锚点处平滑归零，中段圆润展开
      const env = Math.pow(Math.max(0, Math.sin(Math.PI * u)), 0.72)
      const theta = u * turns * Math.PI * 2 + phaseOffset
      const sinT = Math.sin(theta)
      const cosT = Math.cos(theta)
      const y = my + sinT * radius * env
      const z = cosT * radius * env
      current.push({
        x,
        y,
        z,
        depth: cosT * env,
        fade: 0.35 + 0.65 * env,
      })
    }
  }
  flush()
  return chains
}

/** 采样长间隔段上的柔缓三维引力波弦 */
export function sampleGapGravityWave(
  x0: number,
  x1: number,
  my: number,
  amp: number,
  sign: 1 | -1,
  steps = 28,
): RibbonSamplePoint[] {
  const out: RibbonSamplePoint[] = []
  const span = x1 - x0
  for (let i = 0; i <= steps; i++) {
    const t = i / steps
    const x = x0 + span * t
    const env = Math.sin(Math.PI * t)
    const y = my + Math.sin(t * Math.PI * 2) * amp * sign * env
    const z = Math.cos(t * Math.PI * 2) * amp * 0.5 * env
    out.push({
      x,
      y,
      z,
      depth: Math.cos(t * Math.PI * 2) * 0.5,
      fade: 0.55 + 0.45 * env,
    })
  }
  return out
}

/** 采样向未来渐隐的柔和螺旋波尾 */
export function sampleFutureHelixTail(
  x0: number,
  x1: number,
  my: number,
  amp: number,
  phaseOffset: number,
  steps = 24,
): RibbonSamplePoint[] {
  const out: RibbonSamplePoint[] = []
  const span = x1 - x0
  for (let i = 0; i <= steps; i++) {
    const t = i / steps
    const x = x0 + span * t
    const fade = Math.pow(1 - t, 1.35)
    const env = Math.sin(Math.PI * Math.min(1, t * 1.15)) * (1 - t * 0.65)
    const theta = t * Math.PI * 2.2 + phaseOffset
    const y = my + Math.sin(theta) * amp * env
    const z = Math.cos(theta) * amp * env
    out.push({
      x,
      y,
      z,
      depth: Math.cos(theta) * env,
      fade,
    })
  }
  return out
}

/** 将多条光学丝带合批写入一个共享的 THREE.BufferGeometry，自动复用或扩容缓冲 */
export function writeRibbonBatchGeometry(
  geometry: THREE.BufferGeometry,
  specs: readonly RibbonSpec[],
): void {
  let totalVerts = 0
  let totalIndices = 0
  for (const spec of specs) {
    const n = spec.points.length
    if (n < 2) continue
    totalVerts += n * 2
    totalIndices += (n - 1) * 6
  }

  if (totalVerts === 0) {
    geometry.setDrawRange(0, 0)
    return
  }

  const positions = new Float32Array(totalVerts * 3)
  const params = new Float32Array(totalVerts * 4)
  const styles = new Float32Array(totalVerts * 4)
  const colors = new Float32Array(totalVerts * 3)
  const hots = new Float32Array(totalVerts * 3)
  const indices = totalVerts > 65535 ? new Uint32Array(totalIndices) : new Uint16Array(totalIndices)

  let vCursor = 0
  let iCursor = 0

  for (const spec of specs) {
    const pts = spec.points
    const n = pts.length
    if (n < 2) continue

    const baseVert = vCursor
    let dist = 0

    for (let i = 0; i < n; i++) {
      const p = pts[i]
      if (i > 0) {
        const prev = pts[i - 1]
        dist += Math.hypot(p.x - prev.x, p.y - prev.y)
      }

      // 在屏幕 XY 平面计算平滑切线与垂直法线，保证条带宽度均匀无折角塌陷
      const prev = pts[Math.max(0, i - 1)]
      const next = pts[Math.min(n - 1, i + 1)]
      let tx = next.x - prev.x
      let ty = next.y - prev.y
      const len = Math.hypot(tx, ty)
      if (len > 1e-4) {
        tx /= len
        ty /= len
      } else {
        tx = 1
        ty = 0
      }
      const nx = -ty * spec.halfWidth
      const ny = tx * spec.halfWidth

      for (let sideIdx = 0; sideIdx < 2; sideIdx++) {
        const side = sideIdx === 0 ? -1 : 1
        const vi = vCursor++
        const v3 = vi * 3
        const v4 = vi * 4

        positions[v3] = p.x + nx * side
        positions[v3 + 1] = p.y + ny * side
        positions[v3 + 2] = p.z

        params[v4] = side
        params[v4 + 1] = dist
        params[v4 + 2] = p.depth
        params[v4 + 3] = spec.alpha

        styles[v4] = spec.speed
        styles[v4 + 1] = spec.spacing
        styles[v4 + 2] = p.fade
        styles[v4 + 3] = spec.kind

        colors[v3] = spec.color.r
        colors[v3 + 1] = spec.color.g
        colors[v3 + 2] = spec.color.b

        hots[v3] = spec.hot.r
        hots[v3 + 1] = spec.hot.g
        hots[v3 + 2] = spec.hot.b
      }
    }

    for (let i = 0; i < n - 1; i++) {
      const k = baseVert + i * 2
      indices[iCursor++] = k
      indices[iCursor++] = k + 1
      indices[iCursor++] = k + 2
      indices[iCursor++] = k + 1
      indices[iCursor++] = k + 3
      indices[iCursor++] = k + 2
    }
  }

  geometry.setAttribute('position', new THREE.BufferAttribute(positions, 3))
  geometry.setAttribute('aParams', new THREE.BufferAttribute(params, 4))
  geometry.setAttribute('aStyle', new THREE.BufferAttribute(styles, 4))
  geometry.setAttribute('aColor', new THREE.BufferAttribute(colors, 3))
  geometry.setAttribute('aHot', new THREE.BufferAttribute(hots, 3))
  geometry.setIndex(new THREE.BufferAttribute(indices, 1))
  geometry.setDrawRange(0, totalIndices)
}
