<script setup lang="ts">
import {Compass, Play, RotateCcw, X} from '@lucide/vue'
import {computed, nextTick, onBeforeUnmount, ref, watch} from 'vue'
import {
  SHELL_LEVEL_COUNTS,
  STAR_COLOR_PRESETS,
  type HomeSphereConfig,
} from '../../../composables/dysonSphere/useHomeSphereConfig'
import type {BlueprintAppearance, SphereBlueprint} from '../../../packages/dyson-sphere/src/blueprint'
import type {DysonQuality, DysonSphereParams} from '../../../packages/dyson-sphere/src'
import BlueprintPanel from './blueprint-panel.vue'

// =============== 首页戴森球悬浮参数抽屉 ===============
// 说明：悬浮于首页场景右侧的独立半透明玻璃抽屉，脱离主场景文档流，展开或收起均不改变画布尺寸，不会挤压或变形戴森球主体。
// 交互：提供「场景参数」与「球壳蓝图」双标签页；参数改动即时生效并自动防抖保存；支持视角复位、重播建造与一键恢复默认。
// 边界：不遮挡顶部标题栏与左侧主视觉；Escape 在未打开色板且未保存蓝图时关闭抽屉；窄容器下自动收紧外边距并限制最大宽度。

type DrawerTab = 'params' | 'blueprint'

const props = defineProps<{
  readonly show: boolean
  readonly config: HomeSphereConfig
  readonly resolvedParams: DysonSphereParams
  readonly isDefaultConfig: boolean
  readonly configError: string
  readonly applied: SphereBlueprint | null
  readonly appearance: BlueprintAppearance
  readonly savingAppearance: boolean
  readonly appearanceError: string
  readonly preview: SphereBlueprint | null
  readonly parsing: boolean
  readonly saving: boolean
  readonly supported: boolean
  readonly hasSaved: boolean
  readonly showHidden: boolean
  readonly error: string
}>()

const emit = defineEmits<{
  (event: 'patchConfig', patch: Partial<HomeSphereConfig>, immediate?: boolean): void
  (event: 'resetConfig'): void
  (event: 'replayBuild'): void
  (event: 'resetView'): void
  (event: 'part', key: keyof BlueprintAppearance, visible: boolean): void
  (event: 'inspect', source: string | File): void
  (event: 'discard' | 'close' | 'apply' | 'reset'): void
  (event: 'hidden', visible: boolean): void
}>()

const activeTab = ref<DrawerTab>('params')
const headingRef = ref<HTMLElement | null>(null)

const qualityOptions: ReadonlyArray<{key: DysonQuality; label: string}> = [
  {key: 'low', label: '低'},
  {key: 'mid', label: '中'},
  {key: 'high', label: '高'},
]
const starPresetHexes = STAR_COLOR_PRESETS.map(item => item.color)

const displayedBlueprint = computed(() => props.preview ?? props.applied)
const isBlueprintActive = computed(() => Boolean(displayedBlueprint.value))
const isLowQuality = computed(() => props.config.quality === 'low')
const progressPercent = computed(() => Math.round(props.resolvedParams.progress * 100))
const activeShellCount = computed(() => SHELL_LEVEL_COUNTS[props.config.shellLevel - 1] ?? SHELL_LEVEL_COUNTS[2])

function asNumber(value: number | number[]): number {
  return Array.isArray(value) ? (value[0] ?? 0) : value
}

function handleProgressSlider(value: number | number[]): void {
  const next = Math.min(100, Math.max(0, Math.round(asNumber(value)))) / 100
  emit('patchConfig', {autoProgress: false, manualProgress: next})
}

function handleAutoProgressToggle(enabled: boolean): void {
  if (enabled) {
    emit('patchConfig', {autoProgress: true}, true)
  } else {
    emit('patchConfig', {autoProgress: false, manualProgress: props.resolvedParams.progress}, true)
  }
}

function handleParticleSlider(value: number | number[]): void {
  emit('patchConfig', {autoParticles: false, particleCount: Math.round(asNumber(value))})
}

function handleAutoParticlesToggle(enabled: boolean): void {
  if (enabled) {
    emit('patchConfig', {autoParticles: true}, true)
  } else {
    emit('patchConfig', {autoParticles: false, particleCount: props.resolvedParams.particleCount}, true)
  }
}

function handleQualityChange(quality: DysonQuality): void {
  emit('patchConfig', {quality}, true)
}

function handleStarColorUpdate(color: string): void {
  if (!color) return
  emit('patchConfig', {starColor: color})
}

function handleEscape(event: KeyboardEvent): void {
  if (!props.show || event.key !== 'Escape' || event.isComposing || props.saving) return
  // 若颜色选择器浮层处于展开态，先交由色板响应 Escape，避免一步误关整个抽屉。
  if (document.querySelector('.n-color-picker-panel')) return
  if (headingRef.value?.isConnected && !headingRef.value.closest('[inert]')) {
    emit('close')
  }
}

watch(() => props.show, async (open) => {
  if (open) {
    window.addEventListener('keydown', handleEscape)
    await nextTick()
    headingRef.value?.focus({preventScroll: true})
  } else {
    window.removeEventListener('keydown', handleEscape)
  }
})

watch(() => props.preview, (next) => {
  if (next) activeTab.value = 'blueprint'
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleEscape)
})
</script>

<template>
  <!-- ~ 首页戴森球右侧悬浮抽屉 -->
  <!-- * 说明：脱离画布布局流、四周保留呼吸边距的半透明悬浮控制抽屉，集成场景参数实时调节与球壳蓝图管理 -->
  <!-- * 交互：所有滑块与开关即时驱动 3D 场景并自动防抖持久化；悬浮覆盖而不挤压或缩放画布，抽屉外区域继续响应场景交互 -->
  <!-- * 依赖：useHomeSphereConfig、useHomeSphereBlueprint 与 BlueprintPanel -->
  <!-- * 边界：蓝图生效时对默认球专属参数给出温和提示并呈现蓝图图层开关；低画质时禁用泛光滑块 -->
  <Transition name="sphere-drawer-slide">
    <aside
      v-if="show"
      class="sphere-drawer"
      role="region"
      aria-labelledby="sphere-drawer-title"
      :aria-busy="parsing || saving"
    >
      <!-- 顶栏标题与快捷工具 -->
      <header class="drawer-head">
        <div class="drawer-title-group">
          <h2 id="sphere-drawer-title" ref="headingRef" class="drawer-title" tabindex="-1">自定义戴森球</h2>
          <span v-if="isBlueprintActive" class="drawer-mode-tag">蓝图模式</span>
        </div>

        <div class="drawer-head-actions">
          <n-tooltip placement="bottom">
            <template #trigger>
              <button
                type="button"
                class="drawer-icon-btn"
                aria-label="复位视角"
                :disabled="!supported"
                @click="emit('resetView')"
              >
                <Compass :size="14" aria-hidden="true" />
              </button>
            </template>
            复位视角
          </n-tooltip>

          <n-tooltip v-if="activeTab === 'params'" placement="bottom">
            <template #trigger>
              <button
                type="button"
                class="drawer-icon-btn"
                aria-label="恢复默认参数"
                :disabled="isDefaultConfig"
                @click="emit('resetConfig')"
              >
                <RotateCcw :size="14" aria-hidden="true" />
              </button>
            </template>
            恢复默认参数
          </n-tooltip>

          <button
            type="button"
            class="drawer-icon-btn"
            aria-label="关闭抽屉"
            :disabled="saving"
            @click="emit('close')"
          >
            <X :size="15" aria-hidden="true" />
          </button>
        </div>
      </header>

      <!-- 下划线模式切换 -->
      <nav class="drawer-tabs" role="tablist" aria-label="戴森球自定义分页">
        <button
          type="button"
          role="tab"
          class="drawer-tab"
          :class="{'is-active': activeTab === 'params'}"
          :aria-selected="activeTab === 'params'"
          @click="activeTab = 'params'"
        >
          场景参数
        </button>
        <button
          type="button"
          role="tab"
          class="drawer-tab"
          :class="{'is-active': activeTab === 'blueprint'}"
          :aria-selected="activeTab === 'blueprint'"
          @click="activeTab = 'blueprint'"
        >
          <span>球壳蓝图</span>
          <i v-if="applied || preview" class="tab-dot" aria-hidden="true" />
        </button>
      </nav>

      <!-- 主内容滚动区 -->
      <div class="drawer-body">
        <template v-if="activeTab === 'params'">
          <p v-if="!supported" class="drawer-notice" role="status">
            当前环境未启用 WebGL，参数仍可保存，但不会实时渲染。
          </p>

          <!-- ~ 球壳与太阳帆（默认球） / 蓝图显示（蓝图模式） -->
          <section class="param-section">
            <header class="section-head">
              <h3 class="section-title">{{ isBlueprintActive ? '蓝图外观' : '球壳与太阳帆' }}</h3>
              <button
                v-if="!isBlueprintActive && supported"
                type="button"
                class="section-link-btn"
                @click="emit('replayBuild')"
              >
                <Play :size="11.5" aria-hidden="true" />
                <span>重播建造</span>
              </button>
              <button
                v-else-if="isBlueprintActive"
                type="button"
                class="section-link-btn"
                @click="activeTab = 'blueprint'"
              >
                管理蓝图
              </button>
            </header>

            <template v-if="isBlueprintActive && displayedBlueprint">
              <p class="section-note">
                当前展示自定义球壳蓝图，建造进度、细分与太阳帆轨道参数仅在默认球下生效。
              </p>
              <div class="blueprint-quick-checks">
                <n-checkbox
                  :checked="appearance.structure"
                  :disabled="savingAppearance"
                  @update:checked="emit('part', 'structure', $event)"
                >
                  框架与节点
                </n-checkbox>
                <n-checkbox
                  :checked="appearance.surfaceDetail"
                  :disabled="savingAppearance"
                  @update:checked="emit('part', 'surfaceDetail', $event)"
                >
                  壳面纹理
                </n-checkbox>
                <n-checkbox
                  v-if="displayedBlueprint.orbits.length"
                  :checked="appearance.orbits"
                  :disabled="savingAppearance"
                  @update:checked="emit('part', 'orbits', $event)"
                >
                  太阳帆轨道线
                </n-checkbox>
              </div>
              <p v-if="appearanceError" role="alert" class="drawer-error">{{ appearanceError }}</p>
            </template>

            <template v-else>
              <!-- 建造进度 -->
              <div class="control-block">
                <div class="control-head">
                  <span class="control-label">建造进度</span>
                  <div class="control-meta">
                    <button
                      type="button"
                      class="mini-mode-chip"
                      :class="{'is-active': config.autoProgress}"
                      @click="handleAutoProgressToggle(!config.autoProgress)"
                    >
                      {{ config.autoProgress ? '跟随时间' : '手动' }}
                    </button>
                    <span class="control-value type-display">{{ progressPercent }}%</span>
                  </div>
                </div>
                <n-slider
                  :value="progressPercent"
                  :min="0"
                  :max="100"
                  :step="1"
                  :tooltip="false"
                  @update:value="handleProgressSlider"
                />
              </div>

              <!-- 壳层细分 -->
              <div class="control-block">
                <div class="control-head">
                  <span class="control-label">壳层细分</span>
                  <span class="control-value type-display">{{ activeShellCount }} 壳板</span>
                </div>
                <div class="segment-group is-5" role="radiogroup" aria-label="壳层细分等级">
                  <button
                    v-for="lv in 5"
                    :key="lv"
                    type="button"
                    role="radio"
                    class="segment-btn type-display"
                    :class="{'is-active': config.shellLevel === lv}"
                    :aria-checked="config.shellLevel === lv"
                    @click="emit('patchConfig', {shellLevel: lv}, true)"
                  >
                    L{{ lv }}
                  </button>
                </div>
              </div>

              <!-- 轨道层数 -->
              <div class="control-block">
                <div class="control-head">
                  <span class="control-label">太阳帆轨道</span>
                  <span class="control-value type-display">{{ config.orbitLayers }} 层</span>
                </div>
                <n-slider
                  :value="config.orbitLayers"
                  :min="1"
                  :max="12"
                  :step="1"
                  :tooltip="false"
                  @update:value="v => emit('patchConfig', {orbitLayers: Math.round(asNumber(v))})"
                />
              </div>

              <!-- 太阳帆粒子 -->
              <div class="control-block">
                <div class="control-head">
                  <span class="control-label">太阳帆粒子</span>
                  <div class="control-meta">
                    <button
                      type="button"
                      class="mini-mode-chip"
                      :class="{'is-active': config.autoParticles}"
                      @click="handleAutoParticlesToggle(!config.autoParticles)"
                    >
                      {{ config.autoParticles ? '随进度' : '手动' }}
                    </button>
                    <span class="control-value type-display">{{ resolvedParams.particleCount.toLocaleString('en-US') }}</span>
                  </div>
                </div>
                <n-slider
                  :value="resolvedParams.particleCount"
                  :min="0"
                  :max="30000"
                  :step="500"
                  :tooltip="false"
                  @update:value="handleParticleSlider"
                />
              </div>
            </template>
          </section>

          <!-- ~ 恒星与星云 -->
          <section class="param-section">
            <header class="section-head">
              <h3 class="section-title">恒星与星云</h3>
            </header>

            <div class="control-block">
              <div class="control-head">
                <span class="control-label">恒星光谱</span>
                <span class="control-value type-mono">{{ config.starColor.toUpperCase() }}</span>
              </div>
              <div class="star-color-row">
                <div class="color-swatches" role="radiogroup" aria-label="恒星颜色预设">
                  <button
                    v-for="preset in STAR_COLOR_PRESETS"
                    :key="preset.color"
                    type="button"
                    role="radio"
                    class="color-swatch"
                    :class="{'is-active': config.starColor.toLowerCase() === preset.color.toLowerCase()}"
                    :aria-checked="config.starColor.toLowerCase() === preset.color.toLowerCase()"
                    :title="preset.label"
                    :aria-label="preset.label"
                    :style="{'--swatch-color': preset.color}"
                    @click="emit('patchConfig', {starColor: preset.color}, true)"
                  />
                </div>
                <n-color-picker
                  class="star-color-picker"
                  size="small"
                  :value="config.starColor"
                  :modes="['hex']"
                  :show-alpha="false"
                  :swatches="starPresetHexes"
                  @update:value="handleStarColorUpdate"
                />
              </div>
            </div>

            <div class="control-block">
              <div class="control-head">
                <span class="control-label">恒星脉动</span>
                <span class="control-value type-display">{{ Math.round(config.starPulse * 100) }}%</span>
              </div>
              <n-slider
                :value="config.starPulse"
                :min="0"
                :max="1"
                :step="0.05"
                :tooltip="false"
                @update:value="v => emit('patchConfig', {starPulse: asNumber(v)})"
              />
            </div>

            <div class="control-block">
              <div class="control-head">
                <span class="control-label">背景星点</span>
                <span class="control-value type-display">{{ config.starCount.toLocaleString('en-US') }}</span>
              </div>
              <n-slider
                :value="config.starCount"
                :min="0"
                :max="6000"
                :step="200"
                :tooltip="false"
                @update:value="v => emit('patchConfig', {starCount: Math.round(asNumber(v))})"
              />
            </div>

            <div class="control-block">
              <div class="control-head">
                <span class="control-label">星云强度</span>
                <span class="control-value type-display">{{ config.nebulaIntensity.toFixed(2) }}</span>
              </div>
              <n-slider
                :value="config.nebulaIntensity"
                :min="0"
                :max="2"
                :step="0.05"
                :tooltip="false"
                @update:value="v => emit('patchConfig', {nebulaIntensity: asNumber(v)})"
              />
            </div>
          </section>

          <!-- ~ 运动与画质 -->
          <section class="param-section">
            <header class="section-head">
              <h3 class="section-title">运动与画质</h3>
            </header>

            <div class="control-block">
              <div class="control-head">
                <span class="control-label">画质档位</span>
                <span v-if="isLowQuality" class="control-hint">低画质关闭泛光</span>
              </div>
              <div class="segment-group is-3" role="radiogroup" aria-label="画质档位">
                <button
                  v-for="opt in qualityOptions"
                  :key="opt.key"
                  type="button"
                  role="radio"
                  class="segment-btn"
                  :class="{'is-active': config.quality === opt.key}"
                  :aria-checked="config.quality === opt.key"
                  @click="handleQualityChange(opt.key)"
                >
                  {{ opt.label }}
                </button>
              </div>
            </div>

            <div class="control-block">
              <div class="control-head">
                <span class="control-label">旋转速度</span>
                <span class="control-value type-display">{{ config.spinSpeed.toFixed(1) }}×</span>
              </div>
              <n-slider
                :value="config.spinSpeed"
                :min="0"
                :max="3"
                :step="0.1"
                :tooltip="false"
                @update:value="v => emit('patchConfig', {spinSpeed: asNumber(v)})"
              />
            </div>

            <div class="control-block" :class="{'is-dimmed': isLowQuality}">
              <div class="control-head">
                <span class="control-label">泛光强度</span>
                <span class="control-value type-display">{{ config.bloomStrength.toFixed(2) }}</span>
              </div>
              <n-slider
                :value="config.bloomStrength"
                :min="0"
                :max="2"
                :step="0.05"
                :disabled="isLowQuality"
                :tooltip="false"
                @update:value="v => emit('patchConfig', {bloomStrength: asNumber(v)})"
              />
            </div>

            <div class="control-block" :class="{'is-dimmed': isLowQuality}">
              <div class="control-head">
                <span class="control-label">泛光阈值</span>
                <span class="control-value type-display">{{ config.bloomThreshold.toFixed(2) }}</span>
              </div>
              <n-slider
                :value="config.bloomThreshold"
                :min="0"
                :max="1"
                :step="0.05"
                :disabled="isLowQuality"
                :tooltip="false"
                @update:value="v => emit('patchConfig', {bloomThreshold: asNumber(v)})"
              />
            </div>
          </section>

          <!-- ~ 场景交互 -->
          <section class="param-section">
            <header class="section-head">
              <h3 class="section-title">场景交互</h3>
            </header>

            <div class="switch-row">
              <span class="control-label">滚轮缩放视角</span>
              <n-switch
                size="small"
                :value="config.wheelZoom"
                @update:value="v => emit('patchConfig', {wheelZoom: v}, true)"
              />
            </div>

            <div class="switch-row">
              <span class="control-label">中键拖动旋转</span>
              <n-switch
                size="small"
                :value="config.orbitDrag"
                @update:value="v => emit('patchConfig', {orbitDrag: v}, true)"
              />
            </div>

            <div v-if="!isBlueprintActive" class="switch-row">
              <span class="control-label">鼠标吸引太阳帆</span>
              <n-switch
                size="small"
                :value="config.pointerAttract"
                @update:value="v => emit('patchConfig', {pointerAttract: v}, true)"
              />
            </div>

            <template v-if="!isBlueprintActive && config.pointerAttract">
              <div class="control-block">
                <div class="control-head">
                  <span class="control-label">吸引强度</span>
                  <span class="control-value type-display">{{ config.attractStrength.toFixed(2) }}</span>
                </div>
                <n-slider
                  :value="config.attractStrength"
                  :min="0"
                  :max="1.5"
                  :step="0.05"
                  :tooltip="false"
                  @update:value="v => emit('patchConfig', {attractStrength: asNumber(v)})"
                />
              </div>

              <div class="control-block">
                <div class="control-head">
                  <span class="control-label">吸引半径</span>
                  <span class="control-value type-display">{{ config.attractRadius.toFixed(1) }}</span>
                </div>
                <n-slider
                  :value="config.attractRadius"
                  :min="0.5"
                  :max="3.5"
                  :step="0.1"
                  :tooltip="false"
                  @update:value="v => emit('patchConfig', {attractRadius: asNumber(v)})"
                />
              </div>
            </template>
          </section>

          <p v-if="configError" class="drawer-error" role="alert">{{ configError }}</p>
        </template>

        <BlueprintPanel
          v-else
          :applied="applied"
          :appearance="appearance"
          :saving-appearance="savingAppearance"
          :appearance-error="appearanceError"
          :preview="preview"
          :parsing="parsing"
          :saving="saving"
          :supported="supported"
          :has-saved="hasSaved"
          :show-hidden="showHidden"
          :error="error"
          @part="(key, visible) => emit('part', key, visible)"
          @inspect="source => emit('inspect', source)"
          @discard="emit('discard')"
          @hidden="visible => emit('hidden', visible)"
          @apply="emit('apply')"
          @reset="emit('reset')"
        />
      </div>
    </aside>
  </Transition>
</template>

<style scoped lang="scss">
// =============== 右侧悬浮抽屉外壳 ===============
// 说明：以绝对定位悬浮于戴森球场景之上，四边留白、独立圆角与纯色半透明细边框，展开收起完全不触碰画布容器尺寸。
.sphere-drawer {
  --drawer-inset: 14px;
  position: absolute;
  top: var(--drawer-inset);
  right: var(--drawer-inset);
  bottom: var(--drawer-inset);
  z-index: 6;
  width: min(332px, calc(100cqw - var(--drawer-inset) * 2));
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  border-radius: 8px;
  background: color-mix(in srgb, var(--ds-bg-panel-elevated) 86%, transparent);
  -webkit-backdrop-filter: blur(16px) saturate(112%);
  backdrop-filter: blur(16px) saturate(112%);
  color: var(--ds-text-primary);
  box-shadow:
    0 14px 36px rgb(0 0 0 / 0.14),
    0 2px 10px rgb(0 0 0 / 0.06);
}

:root[data-theme='dark'] .sphere-drawer {
  background: color-mix(in srgb, var(--ds-bg-panel) 82%, transparent);
  box-shadow:
    0 18px 48px rgb(0 0 0 / 0.56),
    0 4px 16px rgb(0 0 0 / 0.34);
}

// =============== 顶栏与标签导航 ===============
.drawer-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 12px 11px 16px;
  border-bottom: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}

.drawer-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.drawer-title {
  margin: 0;
  font-size: 14px;
  font-weight: 700;
  color: var(--ds-text-primary);
  outline: none;
}

.drawer-mode-tag {
  padding: 1px 6px;
  border-radius: 3px;
  border: 1px solid var(--ds-border-strong);
  background: var(--ds-active-bg);
  color: var(--ds-brand);
  font-size: 10.5px;
  font-weight: 600;
  white-space: nowrap;
}

.drawer-head-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.drawer-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &:disabled {
    opacity: 0.36;
    cursor: not-allowed;
  }

  &:focus-visible {
    outline: 2px solid var(--ds-focus-ring);
    outline-offset: 1px;
  }
}

.drawer-tabs {
  display: flex;
  align-items: center;
  gap: 20px;
  padding: 0 16px;
  border-bottom: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}

.drawer-tab {
  position: relative;
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 10px 0;
  border: none;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover {
    color: var(--ds-text-secondary);
  }

  &.is-active {
    color: var(--ds-text-primary);
    font-weight: 600;

    &::after {
      content: '';
      position: absolute;
      left: 0;
      right: 0;
      bottom: -1px;
      height: 1.5px;
      background: var(--ds-brand);
    }
  }
}

.tab-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--ds-brand);
}

// =============== 可滚动主体与平面分区 ===============
.drawer-body {
  flex: 1;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 14px 16px 20px;
  display: flex;
  flex-direction: column;
  gap: 16px;
  scrollbar-width: thin;
  scrollbar-color: var(--ds-border-default) transparent;
}

.param-section {
  display: flex;
  flex-direction: column;
  gap: 12px;

  & + .param-section {
    padding-top: 14px;
    border-top: 1px solid var(--ds-border-subtle);
  }
}

.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.section-title {
  margin: 0;
  font-size: 12px;
  font-weight: 700;
  color: var(--ds-text-secondary);
}

.section-link-btn {
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 6px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-brand);
  font: inherit;
  font-size: 11.5px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 140ms ease;

  &:hover {
    background: var(--ds-hover-bg);
  }
}

.section-note,
.drawer-notice {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--ds-text-muted);
}

.drawer-error {
  margin: 0;
  font-size: 12px;
  line-height: 1.55;
  color: var(--ds-error);
  overflow-wrap: anywhere;
}

.blueprint-quick-checks {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 14px;
}

// =============== 参数控件单元 ===============
.control-block {
  display: flex;
  flex-direction: column;
  gap: 6px;

  &.is-dimmed {
    opacity: 0.48;
  }
}

.control-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.control-label {
  font-size: 12.5px;
  color: var(--ds-text-primary);
}

.control-meta {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.control-value {
  font-size: 12px;
  font-weight: 600;
  color: var(--ds-text-secondary);
  font-variant-numeric: tabular-nums;
}

.control-hint {
  font-size: 11px;
  color: var(--ds-text-muted);
}

.mini-mode-chip {
  appearance: none;
  padding: 1px 6px;
  border-radius: 3px;
  border: 1px solid var(--ds-border-default);
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 10.5px;
  line-height: 1.5;
  cursor: pointer;
  transition: border-color 140ms ease, color 140ms ease, background-color 140ms ease;

  &:hover {
    border-color: var(--ds-border-strong);
    color: var(--ds-text-primary);
  }

  &.is-active {
    border-color: var(--ds-border-strong);
    background: var(--ds-active-bg);
    color: var(--ds-brand);
    font-weight: 600;
  }
}

// =============== 分段选择器与恒星色板 ===============
.segment-group {
  display: grid;
  gap: 4px;
  padding: 2px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-hover-bg);

  &.is-3 {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  &.is-5 {
    grid-template-columns: repeat(5, minmax(0, 1fr));
  }
}

.segment-btn {
  appearance: none;
  height: 26px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease, border-color 140ms ease;

  &:hover:not(.is-active) {
    color: var(--ds-text-primary);
  }

  &.is-active {
    border-color: var(--ds-border-default);
    background: var(--ds-bg-panel-elevated);
    color: var(--ds-brand);
  }
}

.star-color-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.color-swatches {
  display: flex;
  align-items: center;
  gap: 7px;
}

.color-swatch {
  appearance: none;
  width: 20px;
  height: 20px;
  padding: 0;
  border-radius: 50%;
  border: 1.5px solid rgb(255 255 255 / 0.22);
  background: var(--swatch-color);
  cursor: pointer;
  transition: transform 140ms ease, box-shadow 140ms ease, border-color 140ms ease;

  &:hover {
    transform: scale(1.1);
  }

  &.is-active {
    border-color: var(--ds-text-primary);
    box-shadow: 0 0 0 2px var(--ds-bg-panel), 0 0 0 3.5px var(--ds-brand);
  }
}

.star-color-picker {
  width: 78px;
  flex-shrink: 0;
}

.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 24px;
}

// =============== 悬浮抽屉滑出过渡 ===============
.sphere-drawer-slide-enter-active,
.sphere-drawer-slide-leave-active {
  will-change: transform, opacity;
  transition:
    transform 260ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 180ms ease;
}

.sphere-drawer-slide-enter-from,
.sphere-drawer-slide-leave-to {
  transform: translateX(calc(100% + var(--drawer-inset) + 8px));
  opacity: 0;
}

@container (max-width: 640px) {
  .sphere-drawer {
    --drawer-inset: 10px;
  }
}

@container (max-height: 520px) {
  .sphere-drawer {
    --drawer-inset: 10px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .sphere-drawer-slide-enter-active,
  .sphere-drawer-slide-leave-active {
    transition: opacity 120ms ease;
  }

  .sphere-drawer-slide-enter-from,
  .sphere-drawer-slide-leave-to {
    transform: none;
  }
}
</style>
