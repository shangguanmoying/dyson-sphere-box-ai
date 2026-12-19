<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {useThemeMode} from '../../../composables/useThemeMode'
import {
  DEFAULT_BLUEPRINT_APPEARANCE,
  type SphereBlueprint,
} from '../../../packages/dyson-sphere/src/blueprint'
import {
  createDysonSphere,
  type DysonSphereController,
} from '../../../packages/dyson-sphere/src'
import {formatErrorMessage} from '../../../utils/format'

interface SpherePreviewPanelProps {
  /** 后端解析后的戴森球蓝图模型（DYBP） */
  readonly blueprint: SphereBlueprint
}

const props = defineProps<SpherePreviewPanelProps>()

// =============== 场景状态与控制 ===============
const containerRef = ref<HTMLDivElement | null>(null)
const showHiddenLayers = ref(false)
const renderError = ref('')
const {themeMode, loadThemeMode} = useThemeMode()

let controller: DysonSphereController | null = null
let unmounted = false

const hiddenLayerCount = computed(() =>
  (props.blueprint.layers ?? []).filter((layer) => !layer.visible).length,
)

function normalizeSphereBlueprint(raw: SphereBlueprint, forceShowHidden: boolean): SphereBlueprint {
  const layers = (raw.layers ?? []).map((layer) => ({
    ...layer,
    visible: forceShowHidden ? true : Boolean(layer.visible),
    nodes: layer.nodes ?? [],
    frames: layer.frames ?? [],
    shells: layer.shells ?? [],
  }))
  const orbits = raw.orbits ?? []
  return {
    ...raw,
    layers,
    orbits,
  }
}

function applyBlueprint(): void {
  if (!controller) return
  if (!controller.supported) {
    renderError.value = '当前环境不支持 WebGL，无法渲染戴森球蓝图预览。'
    return
  }
  renderError.value = ''
  try {
    controller.setBlueprint(normalizeSphereBlueprint(props.blueprint, showHiddenLayers.value))
  } catch (err) {
    renderError.value = formatErrorMessage(err) || '戴森球蓝图预览渲染失败'
  }
}

function resetView(): void {
  controller?.resetView()
}

onMounted(async () => {
  await loadThemeMode()
  await nextTick()
  if (unmounted || !containerRef.value) return
  controller = createDysonSphere(containerRef.value, {
    theme: themeMode.value,
    interaction: {
      wheelZoom: true,
      orbitDrag: true,
      pointerAttract: false,
    },
  })
  controller.setBlueprintAppearance({...DEFAULT_BLUEPRINT_APPEARANCE})
  applyBlueprint()
})

onBeforeUnmount(() => {
  unmounted = true
  controller?.dispose()
  controller = null
})

watch(
  () => props.blueprint,
  () => {
    showHiddenLayers.value = false
    applyBlueprint()
  },
)

watch(showHiddenLayers, () => {
  applyBlueprint()
})

watch(themeMode, (mode) => {
  controller?.setTheme(mode, true)
})
</script>

<template>
  <!-- ~ 戴森球蓝图 3D 预览 -->
  <!-- * 说明：在资源详情抽屉内为 DYBP 戴森球/太阳帆轨道蓝图提供只读三维预览 -->
  <!-- * 交互：支持中键拖动旋转、滚轮缩放、视角重置与隐藏球层显隐切换 -->
  <!-- * 依赖：复用 packages/dyson-sphere 场景控制器与 useThemeMode 主题同步 -->
  <!-- * 边界：仅预览，不修改本地蓝图文件，也不影响首页已保存的戴森球配置 -->
  <section class="sphere-preview-panel">
    <div ref="containerRef" class="sphere-preview-mount" />

    <div v-if="!renderError" class="sphere-preview-actions">
      <n-button
        v-if="hiddenLayerCount > 0"
        size="tiny"
        secondary
        @click="showHiddenLayers = !showHiddenLayers"
      >
        {{ showHiddenLayers ? '仅显示可见层' : `显示隐藏层 (${hiddenLayerCount})` }}
      </n-button>
      <n-button size="tiny" secondary @click="resetView">重置视角</n-button>
    </div>

    <span v-if="!renderError" class="sphere-preview-hint">中键拖动旋转 · 滚轮缩放</span>

    <div v-if="renderError" class="sphere-preview-error" role="alert">
      <strong>戴森球蓝图预览暂不可用</strong>
      <span>{{ renderError }}</span>
    </div>
  </section>
</template>

<style scoped lang="scss">
.sphere-preview-panel {
  position: relative;
  width: 100%;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  background: var(--ds-bg-panel);
}

.sphere-preview-mount {
  width: 100%;
  height: 100%;
}

.sphere-preview-actions {
  position: absolute;
  top: 12px;
  right: 12px;
  z-index: 3;
  display: flex;
  align-items: center;
  gap: 6px;
}

.sphere-preview-hint {
  position: absolute;
  bottom: 12px;
  left: 12px;
  z-index: 3;
  padding: 3px 8px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-overlay-bg);
  color: var(--ds-text-muted);
  font-size: 11px;
  pointer-events: none;
}

.sphere-preview-error {
  position: absolute;
  inset: 0;
  z-index: 4;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 20px;
  background: var(--ds-overlay-bg);
  color: var(--ds-text-secondary);
  font-size: 12px;
  text-align: center;

  strong {
    color: var(--ds-error);
    font-size: 13px;
  }
}
</style>
