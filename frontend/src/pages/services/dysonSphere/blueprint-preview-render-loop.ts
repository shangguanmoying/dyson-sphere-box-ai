// 职责：暂停随包蓝图渲染器的帧循环，让缓存页面保留画布与 GPU 资源。
// 使用：预览桥接在页面失活时暂停，在激活时恢复；边界：集中校验当前 ESM 构建的内部接口。

interface RenderCore {
  rafId: number | null
  lastTimestamp: number | null
  startLoop(): void
}

interface PreviewRenderLoop {
  pause(): void
  resume(): void
}

function isRenderCore(value: unknown): value is RenderCore {
  return typeof value === 'object' && value !== null
    && 'rafId' in value && (typeof value.rafId === 'number' || value.rafId === null)
    && 'lastTimestamp' in value && (typeof value.lastTimestamp === 'number' || value.lastTimestamp === null)
    && 'startLoop' in value && typeof value.startLoop === 'function'
}

/** 获取当前随包渲染器的暂停与恢复操作。库内部接口变化时由桥接释放实例。 */
export function getBlueprintPreviewRenderLoop(viewer: object): PreviewRenderLoop | null {
  if (!('core' in viewer) || !isRenderCore(viewer.core)) return null
  const core = viewer.core
  return {
    pause(): void {
      if (core.rafId === null) return
      window.cancelAnimationFrame(core.rafId)
      core.rafId = null
      core.lastTimestamp = null
    },
    resume(): void {
      if (core.rafId === null) core.startLoop()
    },
  }
}
