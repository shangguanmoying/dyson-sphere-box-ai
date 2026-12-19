import {AbortReportStitch, AppendReportTile, BeginReportStitch, Decode, DecodeWorkspaceCode, DescribeDataset, Encode, EncodeWorkspaceCode, ExportBlueprint, ExportReportPNG, ExportWorkspace, FinishReportStitch, Generate, Inspect, ListDatasets, ReadBlueprintChunk, Solve} from '../../../../wailsjs/go/factory/Service'
import {blueprint, build, factorycontract, quant} from '../../../../wailsjs/go/models'
import type {FactoryGenerationProgress} from '../../../types/factory-progress'
import {observeFactoryGeneration} from './factory-progress'

// 职责：统一稳定错误码和大对象分片；使用：量化工作区；边界：不在浏览器重算配方或拼装蓝图。
export interface FactoryFailure {
  readonly code: string
  readonly message: string
  readonly suggestion?: string
  readonly detail?: string
}
export class FactoryError extends Error {
  constructor(readonly code: string, message: string, readonly suggestion?: string, readonly detail?: string) { super(message) }
}
const ready = (): void => {
  const bridge = window as Window & {go?: {factory?: {Service?: unknown}}}
  if (!bridge.go?.factory?.Service) throw new FactoryError('BRIDGE_UNAVAILABLE', '请在戴森球盒子桌面应用中使用量化计算器；单独打开网页没有本机计算服务。')
}
const unwrap = <T>(response: FactoryFailure & {data?: T | null}): T => {
  if (response.code !== 'OK' || response.data == null) throw new FactoryError(response.code, response.message, response.suggestion, response.detail)
  return response.data
}
// =============== 大对象与取消边界 ===============
// 说明：取消既阻止旧结果进入工作区，也立即停止后续分片 RPC；不把缺失内容作为空成功结果返回。
const ensureNotAborted = (signal?: AbortSignal): void => { if (signal?.aborted) throw new FactoryError('GEN_E_CANCELED', '本次蓝图请求已取消') }
const readGenerated = async (value: {blueprint: string; blueprintRef?: string; blueprintLength?: number}, signal?: AbortSignal): Promise<string> => {
  ensureNotAborted(signal)
  if (value.blueprint) return value.blueprint
  if (!value.blueprintRef) throw new FactoryError('BP_E_FORMAT', '生成结果没有蓝图内容，请重新生成')
  const parts: string[] = []
  let offset = 0
  for (let part = 0; part < 64; part++) {
    ensureNotAborted(signal)
    const result = unwrap(await ReadBlueprintChunk(new factorycontract.ChunkRequest({token: value.blueprintRef, offset})))
    ensureNotAborted(signal)
    parts.push(result.text)
    if (result.done) {
      const text = parts.join('')
      if (!text.trim()) throw new FactoryError('BP_E_FORMAT', '生成内容为空，请重新生成')
      return text
    }
    if (result.nextOffset <= offset) throw new FactoryError('BP_E_FORMAT', '生成内容读取没有前进，请重新生成')
    offset = result.nextOffset
  }
  throw new FactoryError('BP_E_TOO_LARGE', '生成内容超过分片读取上限')
}
export const listFactoryDatasets = async (): Promise<quant.DatasetInfo[]> => { ready(); return unwrap(await ListDatasets()) }
export const describeFactoryDataset = async (key: string): Promise<factorycontract.DatasetDetail> => { ready(); return unwrap(await DescribeDataset(key)) }
export const solveFactory = async (request: quant.Request): Promise<quant.Result> => { ready(); return unwrap(await Solve(request)) }
/** 职责：生成蓝图并透传任务内有序事件；使用：调用方通过 request.emitPreviewDeltas 按需订阅差量；边界：不维护预览场景，不执行渲染或动画。 */
export const generateFactory = async (request: build.Request, onProgress?: (progress: FactoryGenerationProgress) => void, signal?: AbortSignal, onTask?: (taskId: string) => void): Promise<build.Result> => {
  ready()
  ensureNotAborted(signal)
  const taskId = crypto.randomUUID()
  onTask?.(taskId)
  const stop = observeFactoryGeneration(taskId, onProgress, signal, request.previewProtocolVersion === 4 && request.emitPreviewDeltas)
  try {
    const response = await Generate(new build.Request({...request, taskId}))
    await stop.drain()
    const result = unwrap(response)
    stop.finish()
    if (result.blueprintRef && !signal?.aborted) onProgress?.({taskId, stage: 'read', message: '正在读取生成的蓝图', current: 0, total: 0})
    result.blueprint = await readGenerated(result, signal)
    return result
  } finally { stop.finish() }
}
export const inspectFactoryBlueprint = async (code: string, dataset: string): Promise<factorycontract.Inspection> => {
  ready(); return unwrap(await Inspect(new factorycontract.InspectRequest({blueprint: code, dataset})))
}
export const decodeFactoryBlueprint = async (code: string, strict = true): Promise<blueprint.Document> => {
  ready(); return unwrap(await Decode(new factorycontract.DecodeRequest({blueprint: code, strict})))
}
export const encodeFactoryBlueprint = async (document: blueprint.Document): Promise<string> => {
  ready()
  const result = unwrap(await Encode(new factorycontract.EncodeRequest({document, envelope: document.envelopeVersion, recompute: true})))
  return readGenerated(result)
}
export const renameFactoryBlueprint = async (code: string, name: string): Promise<string> => {
  const document = await decodeFactoryBlueprint(code)
  if (document.name === name) return code
  document.name = name
  return encodeFactoryBlueprint(document)
}
export const WORKSPACE_CODE_PREFIX = 'DSBPLAN:'
export const isWorkspacePlanCode = (text: string): boolean => text.replace(/^\uFEFF/, '').trimStart().startsWith(WORKSPACE_CODE_PREFIX)
export const exportFactoryBlueprint = async (name: string, code: string): Promise<string> => { ready(); return ExportBlueprint(name, code) }
export const exportFactoryWorkspace = async (request: factorycontract.WorkspaceRequest): Promise<string> => { ready(); return ExportWorkspace(request) }

// =============== 蓝图工程报告 PNG 导出 ===============
// 说明：桌面端优先通过 Go 原生保存对话框原子落盘；纯浏览器开发模式自动回退为标准文件下载，避免阻断界面调试。
const blobToDataUrl = (blob: Blob): Promise<string> =>
  new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      if (typeof reader.result === 'string') resolve(reader.result)
      else reject(new Error('无法读取工程报告图片数据'))
    }
    reader.onerror = () => reject(reader.error ?? new Error('读取工程报告图片失败'))
    reader.readAsDataURL(blob)
  })

const sanitizePngFileName = (name: string): string => {
  const base = name.trim().replace(/[<>:"/\\|?*]/g, '_').replace(/\.png$/i, '').slice(0, 96).replace(/[\s.]+$/, '')
  return `${base || '蓝图工程报告'}.png`
}

export const exportFactoryReportPNG = async (name: string, blob: Blob): Promise<string> => {
  const bridge = window as Window & {go?: {factory?: {Service?: {ExportReportPNG?: unknown}}}}
  if (typeof bridge.go?.factory?.Service?.ExportReportPNG === 'function') {
    const dataUrl = await blobToDataUrl(blob)
    return ExportReportPNG(name, dataUrl)
  }
  const fileName = sanitizePngFileName(name)
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = fileName
  try {
    link.click()
  } finally {
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
  return fileName
}

// =============== 原画材质蓝图工程报告分块拼接桥接 ===============
// 说明：桌面端通过 Go 逐行带流式无损 PNG 拼接直写磁盘，避免浏览器单画布尺寸上限与整图内存放大。
export const hasDesktopReportStitchBridge = (): boolean => {
  const bridge = window as Window & {go?: {factory?: {Service?: {BeginReportStitch?: unknown; AppendReportTile?: unknown; FinishReportStitch?: unknown}}}}
  return typeof bridge.go?.factory?.Service?.BeginReportStitch === 'function'
    && typeof bridge.go?.factory?.Service?.AppendReportTile === 'function'
    && typeof bridge.go?.factory?.Service?.FinishReportStitch === 'function'
}

export const beginFactoryReportStitch = async (name: string, width: number, height: number): Promise<factorycontract.ReportStitchSession> =>
  BeginReportStitch(name, width, height)

export const appendFactoryReportTile = async (sessionId: string, x: number, y: number, blob: Blob): Promise<void> => {
  const dataUrl = await blobToDataUrl(blob)
  return AppendReportTile(sessionId, x, y, dataUrl)
}

export const finishFactoryReportStitch = async (sessionId: string): Promise<string> =>
  FinishReportStitch(sessionId)

export const abortFactoryReportStitch = async (sessionId: string): Promise<void> => {
  if (!sessionId) return
  try {
    await AbortReportStitch(sessionId)
  } catch {
    /* 清理失败不影响错误上抛 */
  }
}
export const encodeFactoryWorkspaceCode = async (request: factorycontract.WorkspaceCodeEncodeRequest): Promise<factorycontract.WorkspaceCodeEncodeResult> => {
  ready()
  return unwrap(await EncodeWorkspaceCode(request))
}
export const decodeFactoryWorkspaceCode = async (code: string): Promise<factorycontract.WorkspaceCodeDecodeResult> => {
  ready()
  return unwrap(await DecodeWorkspaceCode(new factorycontract.WorkspaceCodeDecodeRequest({code})))
}
