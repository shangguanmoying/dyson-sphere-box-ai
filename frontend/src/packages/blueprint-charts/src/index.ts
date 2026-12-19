import {renderFloorplan} from './render'
import type {AnalysisOptions, FloorplanScene, RenderOptions} from './types'

export type * from './types'
export {analyzeFloorplanDocument} from './analyze'
export {summarizeBuildingInventory} from './inventory'
export {summarizeAreaProduction} from './production'
export {defaultFloorplanLayers, NATIVE_SPRITE_PIXELS_PER_GRID, planFloorplanLayout, renderFloorplanTiled} from './render'
export {renderFloorplan}

/** 解码并校验游戏蓝图，返回可供不同图表复用的场景。取消或结束时释放该请求的 Worker。 */
export async function analyzeBlueprint(code: string, options: AnalysisOptions = {}): Promise<FloorplanScene> {
  const {signal, ...settings} = options
  signal?.throwIfAborted()
  const text = code.trim()
  if (!text.startsWith('BLUEPRINT:')) throw new Error('请输入以 BLUEPRINT: 开头的工厂蓝图编码')
  if (text.length > 8 * 1024 * 1024) throw new Error('蓝图编码超过 8 MiB')
  const worker = new Worker(new URL('./analyze.worker.ts', import.meta.url), {type: 'module'})
  let abort: (() => void) | undefined
  try {
    return await new Promise<FloorplanScene>((resolve, reject) => {
      abort = () => reject(signal?.reason ?? new DOMException('已取消蓝图分析', 'AbortError'))
      signal?.addEventListener('abort', abort, {once: true})
      worker.onerror = event => reject(new Error(event.message || '无法启动蓝图分析线程'))
      worker.onmessageerror = () => reject(new Error('无法读取蓝图分析结果'))
      worker.onmessage = ({data}: MessageEvent<{scene: FloorplanScene} | {error: string}>) => {
        if ('error' in data) reject(new Error(data.error))
        else resolve(data.scene)
      }
      worker.postMessage({code: text, options: settings})
    })
  } finally {
    worker.terminate()
    if (abort) signal?.removeEventListener('abort', abort)
  }
}

/** 一步从蓝图编码生成俯视图；返回标准 Canvas，可插入任意宿主或导出 PNG。 */
export async function renderBlueprintFloorplan(code: string, options: AnalysisOptions & RenderOptions = {}): Promise<HTMLCanvasElement> {
  const scene = await analyzeBlueprint(code, {itemId: options.itemId, areaLatitudes: options.areaLatitudes,
    occupancy: options.occupancy, signal: options.signal})
  options.signal?.throwIfAborted()
  return renderFloorplan(scene, options)
}

/** 生成可直接下载、写入文件或放入剪贴板的 PNG。 */
export async function renderBlueprintPng(code: string, options: AnalysisOptions & RenderOptions = {}): Promise<Blob> {
  const canvas = await renderBlueprintFloorplan(code, options)
  return new Promise((resolve, reject) => {
    canvas.toBlob(blob => blob ? resolve(blob) : reject(new Error('PNG 编码失败')), 'image/png')
  })
}
