import {computed, ref} from 'vue'
import {GetConfig, SetConfig} from '../../../wailsjs/go/system/ConfigurationService'
import {
  DEFAULT_INTERACTION,
  DEFAULT_PARAMS,
  QUALITY_PRESETS,
  type DysonInteraction,
  type DysonQuality,
  type DysonSphereParams,
} from '../../packages/dyson-sphere/src'
import {formatErrorMessage} from '../../utils/format'

// =============== 首页戴森球参数配置 ===============
// 说明：集中维护首页 3D 戴森球场景的可调参数、默认值、校验裁剪与防抖持久化（SQLite Home/SphereSceneParams）。
// 使用：由 SphereScene 初始化读取，由首页与右侧抽屉实时修改并即时驱动渲染。
// 边界：配置读取或反序列化失败时安全回退默认参数，不阻塞场景渲染；滑块拖动期间防抖写入，避免高频写库。

export interface HomeSphereConfig {
  readonly quality: DysonQuality
  readonly autoProgress: boolean
  readonly manualProgress: number
  readonly shellLevel: number
  readonly orbitLayers: number
  readonly autoParticles: boolean
  readonly particleCount: number
  readonly spinSpeed: number
  readonly starColor: string
  readonly starPulse: number
  readonly bloomStrength: number
  readonly bloomThreshold: number
  readonly starCount: number
  readonly nebulaIntensity: number
  readonly attractStrength: number
  readonly attractRadius: number
  readonly returnSpeed: number
  readonly wheelZoom: boolean
  readonly orbitDrag: boolean
  readonly pointerAttract: boolean
}

export interface StarColorPreset {
  readonly label: string
  readonly color: string
}

const CONFIG_GROUP = 'Home'
const CONFIG_KEY = 'SphereSceneParams'
const DEFAULT_ORBIT_LAYERS = 2
const MIN_PARTICLE_RATIO = 0.1
const SAVE_DEBOUNCE_MS = 320
const HEX_COLOR_RE = /^#[0-9a-fA-F]{6}$/

export const SHELL_LEVEL_COUNTS: readonly number[] = [92, 162, 362, 642, 1002]

export const STAR_COLOR_PRESETS: readonly StarColorPreset[] = [
  {label: 'G 型黄星', color: '#ffc46b'},
  {label: 'O 型蓝巨星', color: '#6ec6ff'},
  {label: 'A 型白星', color: '#eef4ff'},
  {label: 'M 型红巨星', color: '#ff7340'},
  {label: '青绿光谱', color: '#5ef2c8'},
  {label: '脉冲紫星', color: '#b58cff'},
]

export const DEFAULT_HOME_SPHERE_CONFIG: Readonly<HomeSphereConfig> = Object.freeze({
  quality: DEFAULT_PARAMS.quality,
  autoProgress: true,
  manualProgress: DEFAULT_PARAMS.progress,
  shellLevel: DEFAULT_PARAMS.shellLevel,
  orbitLayers: DEFAULT_ORBIT_LAYERS,
  autoParticles: true,
  particleCount: QUALITY_PRESETS[DEFAULT_PARAMS.quality].particleCount,
  spinSpeed: DEFAULT_PARAMS.spinSpeed,
  starColor: DEFAULT_PARAMS.starColor,
  starPulse: DEFAULT_PARAMS.starPulse,
  bloomStrength: DEFAULT_PARAMS.bloomStrength,
  bloomThreshold: DEFAULT_PARAMS.bloomThreshold,
  starCount: DEFAULT_PARAMS.starCount,
  nebulaIntensity: DEFAULT_PARAMS.nebulaIntensity,
  attractStrength: DEFAULT_PARAMS.attractStrength,
  attractRadius: DEFAULT_PARAMS.attractRadius,
  returnSpeed: DEFAULT_PARAMS.returnSpeed,
  wheelZoom: DEFAULT_INTERACTION.wheelZoom,
  orbitDrag: DEFAULT_INTERACTION.orbitDrag,
  pointerAttract: DEFAULT_INTERACTION.pointerAttract,
})

// =============== 模块级共享状态 ===============
const configState = ref<HomeSphereConfig>({...DEFAULT_HOME_SPHERE_CONFIG})
const configLoaded = ref(false)
const configError = ref('')
let loadPromise: Promise<void> | null = null
let pendingSave: Promise<void> = Promise.resolve()
let saveTimer: number | null = null

function clampNum(value: unknown, min: number, max: number, fallback: number, round = false): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) return fallback
  const clamped = Math.min(max, Math.max(min, value))
  return round ? Math.round(clamped) : clamped
}

function isQuality(value: unknown): value is DysonQuality {
  return value === 'low' || value === 'mid' || value === 'high'
}

/** 按进度与画质档位计算自动太阳帆粒子数（10%~100%，按 1% 步进防抖重建）。 */
export function resolveAutoParticleCount(progress: number, quality: DysonQuality): number {
  const maxCount = QUALITY_PRESETS[quality].particleCount
  const clamped = Math.min(Math.max(progress, 0), 1)
  const ratio = MIN_PARTICLE_RATIO + (1 - MIN_PARTICLE_RATIO) * clamped
  const step = maxCount / 100
  return Math.round((maxCount * ratio) / step) * step
}

/** 归一化未知配置补丁，确保所有数值、枚举与色值处于渲染引擎合法范围。 */
export function normalizeHomeSphereConfig(
  raw: Partial<Record<keyof HomeSphereConfig, unknown>>,
  base: HomeSphereConfig = DEFAULT_HOME_SPHERE_CONFIG,
): HomeSphereConfig {
  const quality = isQuality(raw.quality) ? raw.quality : base.quality
  const starColor = typeof raw.starColor === 'string' && HEX_COLOR_RE.test(raw.starColor.trim())
    ? raw.starColor.trim().toLowerCase()
    : base.starColor

  return {
    quality,
    autoProgress: typeof raw.autoProgress === 'boolean' ? raw.autoProgress : base.autoProgress,
    manualProgress: clampNum(raw.manualProgress, 0, 1, base.manualProgress),
    shellLevel: clampNum(raw.shellLevel, 1, 5, base.shellLevel, true),
    orbitLayers: clampNum(raw.orbitLayers, 1, 12, base.orbitLayers, true),
    autoParticles: typeof raw.autoParticles === 'boolean' ? raw.autoParticles : base.autoParticles,
    particleCount: clampNum(raw.particleCount, 0, 30000, base.particleCount, true),
    spinSpeed: clampNum(raw.spinSpeed, 0, 3, base.spinSpeed),
    starColor,
    starPulse: clampNum(raw.starPulse, 0, 1, base.starPulse),
    bloomStrength: clampNum(raw.bloomStrength, 0, 2, base.bloomStrength),
    bloomThreshold: clampNum(raw.bloomThreshold, 0, 1, base.bloomThreshold),
    starCount: clampNum(raw.starCount, 0, 6000, base.starCount, true),
    nebulaIntensity: clampNum(raw.nebulaIntensity, 0, 2, base.nebulaIntensity),
    attractStrength: clampNum(raw.attractStrength, 0, 1.5, base.attractStrength),
    attractRadius: clampNum(raw.attractRadius, 0.5, 3.5, base.attractRadius),
    returnSpeed: clampNum(raw.returnSpeed, 0.5, 6, base.returnSpeed),
    wheelZoom: typeof raw.wheelZoom === 'boolean' ? raw.wheelZoom : base.wheelZoom,
    orbitDrag: typeof raw.orbitDrag === 'boolean' ? raw.orbitDrag : base.orbitDrag,
    pointerAttract: typeof raw.pointerAttract === 'boolean' ? raw.pointerAttract : base.pointerAttract,
  }
}

/** 判断当前配置是否与默认值完全一致。 */
function isConfigEqual(a: HomeSphereConfig, b: HomeSphereConfig): boolean {
  const keys = Object.keys(DEFAULT_HOME_SPHERE_CONFIG) as (keyof HomeSphereConfig)[]
  return keys.every(key => a[key] === b[key])
}

/** 将用户配置与日循环进度合成为传给 @dyson/sphere 的完整渲染参数。 */
export function resolveHomeSphereParams(config: HomeSphereConfig, cycleProgress: number): DysonSphereParams {
  const progress = config.autoProgress ? cycleProgress : config.manualProgress
  const particleCount = config.autoParticles
    ? resolveAutoParticleCount(progress, config.quality)
    : config.particleCount

  return {
    quality: config.quality,
    progress,
    shellLevel: config.shellLevel,
    particleCount,
    orbitLayers: config.orbitLayers,
    spinSpeed: config.spinSpeed,
    attractStrength: config.attractStrength,
    attractRadius: config.attractRadius,
    returnSpeed: config.returnSpeed,
    bloomStrength: config.bloomStrength,
    bloomThreshold: config.bloomThreshold,
    starColor: config.starColor,
    starPulse: config.starPulse,
    starCount: config.starCount,
    nebulaIntensity: config.nebulaIntensity,
  }
}

/** 提取场景交互开关配置。 */
export function resolveHomeSphereInteraction(config: HomeSphereConfig): DysonInteraction {
  return {
    wheelZoom: config.wheelZoom,
    orbitDrag: config.orbitDrag,
    pointerAttract: config.pointerAttract,
  }
}

// =============== 持久化读写 ===============
async function persistNow(): Promise<void> {
  const snapshot = configState.value
  const serialized = isConfigEqual(snapshot, DEFAULT_HOME_SPHERE_CONFIG) ? '' : JSON.stringify(snapshot)
  configError.value = ''
  const write = SetConfig(CONFIG_GROUP, CONFIG_KEY, serialized)
  pendingSave = write.catch(() => {})
  try {
    await write
  } catch (error) {
    configError.value = '保存场景参数失败：' + formatErrorMessage(error)
  }
}

function schedulePersist(immediate = false): void {
  if (saveTimer !== null) {
    window.clearTimeout(saveTimer)
    saveTimer = null
  }
  if (immediate) {
    void persistNow()
    return
  }
  saveTimer = window.setTimeout(() => {
    saveTimer = null
    void persistNow()
  }, SAVE_DEBOUNCE_MS)
}

/** 从本地配置读取首页戴森球参数（幂等，多处调用共享同一请求）。 */
export async function loadHomeSphereConfig(): Promise<void> {
  if (configLoaded.value) return
  if (loadPromise) return loadPromise

  loadPromise = (async () => {
    try {
      await pendingSave
      const raw = await GetConfig(CONFIG_GROUP, CONFIG_KEY)
      if (raw && raw.trim()) {
        const parsed = JSON.parse(raw) as Partial<Record<keyof HomeSphereConfig, unknown>>
        if (parsed && typeof parsed === 'object') {
          configState.value = normalizeHomeSphereConfig(parsed, DEFAULT_HOME_SPHERE_CONFIG)
        }
      }
      configLoaded.value = true
    } catch {
      // 读取或解析失败时保留默认参数，不阻断首页渲染。
      configLoaded.value = true
    } finally {
      loadPromise = null
    }
  })()

  return loadPromise
}

export function useHomeSphereConfig() {
  const isDefaultConfig = computed(() => isConfigEqual(configState.value, DEFAULT_HOME_SPHERE_CONFIG))

  /** 局部更新场景参数并自动防抖持久化。 */
  function patchConfig(patch: Partial<HomeSphereConfig>, immediate = false): void {
    configState.value = normalizeHomeSphereConfig(patch, configState.value)
    schedulePersist(immediate)
  }

  /** 恢复全部首页场景参数为默认值并立即持久化。 */
  function resetConfig(): void {
    configState.value = {...DEFAULT_HOME_SPHERE_CONFIG}
    schedulePersist(true)
  }

  /** 页面卸载或关闭抽屉时立刻刷盘未落盘的参数变更。 */
  function flushConfigSave(): void {
    if (saveTimer !== null) {
      window.clearTimeout(saveTimer)
      saveTimer = null
      void persistNow()
    }
  }

  return {
    config: configState,
    configLoaded,
    configError,
    isDefaultConfig,
    loadHomeSphereConfig,
    patchConfig,
    resetConfig,
    flushConfigSave,
  }
}
