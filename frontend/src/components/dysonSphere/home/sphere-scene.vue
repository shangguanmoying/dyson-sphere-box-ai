<script setup lang="ts">
import {nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {loadHomeSphereConfig} from '../../../composables/dysonSphere/useHomeSphereConfig'
import {useThemeMode} from '../../../composables/useThemeMode'
import type {BlueprintAppearance, SphereBlueprint} from '../../../packages/dyson-sphere/src/blueprint'
import {
  createDysonSphere,
  type DysonInteraction,
  type DysonSphereController,
  type DysonSphereParams,
} from '../../../packages/dyson-sphere/src'

interface SphereSceneProps {
  /** 已合成的完整戴森球场景参数 */
  readonly params: DysonSphereParams
  /** 场景交互开关 */
  readonly interaction: DysonInteraction
  /** 蓝图外观显示开关 */
  readonly appearance: BlueprintAppearance
}

const props = defineProps<SphereSceneProps>()
const emit = defineEmits<{
  (event: 'ready', supported: boolean): void
  (event: 'available', supported: boolean): void
}>()
const containerRef = ref<HTMLDivElement | null>(null)
const contextLost = ref(false)
const {themeMode, loadThemeMode} = useThemeMode()
let controller: DysonSphereController | null = null
let blueprintMode = false
let restoredFrame = 0
let unmounted = false

// =============== 场景生命周期 ===============
// 说明：挂载时等待主题与首页场景参数就绪后再创建 three.js 场景，避免首屏闪现默认配色或默认参数。
onMounted(async () => {
  await Promise.all([loadThemeMode(), loadHomeSphereConfig()])
  await nextTick()
  if (unmounted || !containerRef.value) {
    return
  }
  controller = createDysonSphere(containerRef.value, {
    theme: themeMode.value,
    params: props.params,
    interaction: props.interaction,
  })
  controller.setBlueprintAppearance(props.appearance)
  emit('ready', controller.supported)
})

onBeforeUnmount(() => {
  unmounted = true
  cancelAnimationFrame(restoredFrame)
  controller?.dispose()
  controller = null
})

// =============== 外部状态同步 ===============
// 说明：只读应用主题与外部参数驱动场景；主题切换立即生效避免与圆形揭示动画冲突。
watch(() => props.appearance, value => controller?.setBlueprintAppearance(value))

watch(themeMode, (mode) => {
  controller?.setTheme(mode, true)
})

watch(() => props.params, (next) => {
  if (!controller) return
  if (blueprintMode) {
    // 蓝图模式下壳层与太阳帆不可见，只同步恒星、星云、泛光、转速与画质，避免无意义重建隐藏几何体。
    controller.setParams({
      quality: next.quality,
      spinSpeed: next.spinSpeed,
      bloomStrength: next.bloomStrength,
      bloomThreshold: next.bloomThreshold,
      starColor: next.starColor,
      starPulse: next.starPulse,
      starCount: next.starCount,
      nebulaIntensity: next.nebulaIntensity,
    })
    return
  }
  controller.setParams(next)
})

watch(() => props.interaction, (next) => {
  controller?.setInteraction(next)
})

// 同步返回建模结果，调用方据此决定是否允许保存；恢复默认球时立即同步最新场景参数。
function setBlueprint(model: SphereBlueprint | null): void {
  if (!controller) throw new Error('戴森球场景尚未就绪')
  if (model === null) {
    controller.setParams(props.params)
  }
  controller.setBlueprint(model)
  blueprintMode = model !== null
}

function replayBuild(): void {
  if (!blueprintMode) controller?.replayBuild()
}

function resetView(): void {
  controller?.resetView()
}

function updateContext(lost: boolean): void {
  contextLost.value = lost
  cancelAnimationFrame(restoredFrame)
  if (lost) {
    emit('available', false)
  } else {
    // capture 先于 Three.js 的 canvas 恢复监听执行，下一帧再提交模型以使用新上下文。
    restoredFrame = requestAnimationFrame(() => emit('available', Boolean(controller?.supported)))
  }
}

defineExpose({setBlueprint, replayBuild, resetView})
</script>

<template>
  <!-- ~ 戴森球场景 -->
  <!-- * 说明：承载 @dyson/sphere 渲染的恒星、戴森壳与太阳帆粒子 -->
  <!-- * 交互：鼠标吸引粒子、点击散开、滚轮缩放、中键拖动旋转，均由场景包内部处理 -->
  <!-- * 依赖：依赖 packages/dyson-sphere、useThemeMode 与 useHomeSphereConfig -->
  <!-- * 边界：场景会向容器写入 class 与 DOM，因此使用独立内层元素，避免与 Vue 管理的根节点属性冲突 -->
  <div class="sphere-scene">
    <div ref="containerRef" class="sphere-scene-canvas"
      @webglcontextlost.capture="updateContext(true)" @webglcontextrestored.capture="updateContext(false)">
      <div v-if="contextLost" class="dyson-fallback" role="status">图形设备连接中断，已显示静态画面</div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.sphere-scene,
.sphere-scene-canvas {
  width: 100%;
  height: 100%;
}
</style>
