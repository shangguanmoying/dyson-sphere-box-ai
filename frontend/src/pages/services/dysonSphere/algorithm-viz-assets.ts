import {shallowRef} from 'vue'
import basisTranscoderJs from 'three/examples/jsm/libs/basis/basis_transcoder.js?url'
import basisTranscoderWasm from 'three/examples/jsm/libs/basis/basis_transcoder.wasm?url'
import type {factorycontract} from '../../../../wailsjs/go/models'
import {ALGORITHM_VIZ_MODEL_KEYS, type AlgoVizIconGroup, type AlgoVizIconSheet} from '../../../packages/algorithm-viz/src'
import {encyclopediaManifest} from '../encyclopedia/catalog'
import {describeFactoryDataset} from './factory'

// =============== 平面预览共享资产与数据集缓存 ===============
// 说明：集中管理 @dyson/algorithm-viz 所需的建筑模型、涂装遮罩、发光贴图、Basis 转码器、图鉴精灵规格与原版物品配方数据集。
// 使用：量化与蓝图页（algorithm-stage.vue）及论坛蓝图直接预览组件（forum-blueprint-planar-preview.vue）共用同一份静态映射，避免重复打包 glob。
// 边界：模型与贴图按需加载，缺失时由渲染包回退几何体占位；原版数据集首次按需加载后常驻进程内存，加载失败允许后续重试。

const modelFiles = import.meta.glob<string>([
  '../../../data/models/*.glb',
  '!**/belt-*.glb',
  '!**/*-drone.glb',
  '!**/logistic-vessel.glb',
  '!**/rocket.glb',
  '!**/space-capsule.glb',
  '!**/stone-wall.glb',
  '!**/energy-exchanger-1.glb',
  '!**/energy-exchanger-2.glb',
], {query: '?url', import: 'default', eager: true})

// 涂装遮罩：游戏只把材质颜色染在贴图 alpha 通道标出的涂装区，GLB 的贴图没有保留这个通道，单独以图片提供。
const maskFiles = import.meta.glob<string>('../../../data/models/masks/mask-*.png', {query: '?url', import: 'default', eager: true})
const maskUrls: Record<string, string> = {}
for (const [path, url] of Object.entries(maskFiles)) {
  maskUrls[path.slice(path.lastIndexOf('mask-') + 'mask-'.length, -'.png'.length)] = url
}

// 发光与特效图沿用遮罩的按需加载和回收机制，保留原图的透明通道。
const lightFiles = import.meta.glob<string>('../../../data/models/lighting/light-*.webp', {query: '?url', import: 'default', eager: true})
for (const [path, url] of Object.entries(lightFiles)) {
  maskUrls[path.slice(path.lastIndexOf('/') + 1, -'.webp'.length)] = url
}

// 能量枢纽拆分为多姿态模型文件后，平面预览不携带蓝图运行参数，默认复用基础姿态 energy-exchanger-0。
const modelFileKeyAliases: Readonly<Record<string, string>> = {
  'energy-exchanger-0': 'energy-exchanger',
}

const knownModelKeys = new Set(ALGORITHM_VIZ_MODEL_KEYS)
const modelUrls: Record<string, string> = {}
for (const [path, url] of Object.entries(modelFiles)) {
  const fileKey = path.slice(path.lastIndexOf('/') + 1, -'.glb'.length)
  const key = modelFileKeyAliases[fileKey] ?? fileKey
  if (knownModelKeys.has(key)) modelUrls[key] = url
}

export const algorithmVizModelUrls: Readonly<Record<string, string>> = modelUrls
export const algorithmVizMaskUrls: Readonly<Record<string, string>> = maskUrls
export const algorithmVizTranscoderUrls = {
  js: basisTranscoderJs,
  wasm: basisTranscoderWasm,
} as const

const sprite = encyclopediaManifest.sprite
export const algorithmVizIconSheet: AlgoVizIconSheet = {
  url: sprite.path,
  width: sprite.width,
  height: sprite.height,
  cell: sprite.cell,
}

// =============== 图标显示偏好持久化 ===============
// 说明：量化与蓝图页和论坛平面预览共享同一份本机图标开关偏好，勾选状态跨视图保持一致；兼容旧版单一 belt 键迁移。
const ICON_PREFS_KEY = 'dsbox.algoviz.icons'

export function readAlgorithmVizIconPrefs(): Record<AlgoVizIconGroup, boolean> {
  try {
    const saved = JSON.parse(localStorage.getItem(ICON_PREFS_KEY) ?? '{}') as Record<string, unknown>
    const legacyBelt = saved.belt !== false
    return {
      beltInput: typeof saved.beltInput === 'boolean' ? saved.beltInput : legacyBelt,
      beltOutput: typeof saved.beltOutput === 'boolean' ? saved.beltOutput : legacyBelt,
      building: saved.building !== false,
    }
  } catch {
    return {beltInput: true, beltOutput: true, building: true}
  }
}

export function saveAlgorithmVizIconPrefs(value: Record<AlgoVizIconGroup, boolean>): void {
  try {
    localStorage.setItem(ICON_PREFS_KEY, JSON.stringify({
      beltInput: value.beltInput,
      beltOutput: value.beltOutput,
      building: value.building,
    }))
  } catch {
    // 存储不可用时只保留本次会话
  }
}

// =============== 原版物品与配方数据集按需缓存 ===============
// 说明：供不挂载量化工作区的独立平面预览查询物品中文名、建筑功率与配方产物，支持悬停提示、世界图标与建筑详情窗口。
// 边界：并发调用共享同一在途请求；失败后清理在途句柄以便下次重试，不影响蓝图建筑的几何渲染。
export const factoryVanillaDataset = shallowRef<factorycontract.DatasetDetail | null>(null)
let datasetPending: Promise<factorycontract.DatasetDetail | null> | null = null

export async function ensureFactoryVanillaDataset(): Promise<factorycontract.DatasetDetail | null> {
  if (factoryVanillaDataset.value) return factoryVanillaDataset.value
  if (!datasetPending) {
    datasetPending = describeFactoryDataset('Vanilla')
      .then((detail) => {
        factoryVanillaDataset.value = detail
        return detail
      })
      .catch(() => null)
      .finally(() => {
        datasetPending = null
      })
  }
  return datasetPending
}
