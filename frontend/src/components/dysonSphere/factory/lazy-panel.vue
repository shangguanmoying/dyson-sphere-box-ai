<script setup lang="ts">
import {onBeforeUnmount, onMounted, ref, shallowRef, type Component} from 'vue'
import {formatModuleImportError, retryDynamicImport} from '../../../utils/async-component'
import OrbitalLoader from '../../common/orbital-loader.vue'

// =============== 异步面板懒加载容器 ===============
// 说明：按需挂载重型分析 / 预览面板，加载期间展示统一的戴森球轨道建造环动画；
//       遇到开发态依赖重优化或代理瞬断时自动退避重试，避免偶发闪现加载失败。
// 使用：由 blueprint-generator.vue 与 analysis-stage.vue 传入面板标题和动态 import 函数。
// 边界：重试仍失败时停留在原位展示可读错误摘要并提供重试入口，不切换当前标签；组件卸载后中止在途写入。
defineOptions({inheritAttrs: false})
const props = defineProps<{label: string; load: () => Promise<{default: Component}>}>()
const panel = shallowRef<Component>()
const failed = ref(false)
const errorDetail = ref('')
let unmounted = false
let loadSeq = 0

// 首次挂载才请求模块；瞬态模块拉取失败时自动退避重试，最终失败则保留当前标签并输出原因。
const loadPanel = async (): Promise<void> => {
  const seq = ++loadSeq
  failed.value = false
  errorDetail.value = ''
  try {
    const mod = await retryDynamicImport(props.load, {
      retries: 2,
      baseDelayMs: 350,
      shouldContinue: () => !unmounted && seq === loadSeq,
    })
    if (unmounted || seq !== loadSeq) return
    panel.value = mod.default
  } catch (error) {
    if (unmounted || seq !== loadSeq) return
    console.error(`[${props.label}] 面板加载失败`, error)
    errorDetail.value = formatModuleImportError(error)
    failed.value = true
  }
}

onMounted(() => {
  void loadPanel()
})

onBeforeUnmount(() => {
  unmounted = true
  loadSeq++
})
</script>

<template>
  <component :is="panel" v-if="panel" v-bind="$attrs" />
  <!-- ~ 异步面板加载与失败状态 -->
  <!-- * 说明：面板资源未就绪时在同区域展示轨道建造环，失败时附带精简诊断说明与重试按钮，避免盲猜原因 -->
  <!-- * 交互：失败时点击「重新加载」原地重新请求模块 -->
  <!-- * 依赖：OrbitalLoader 轨道建造环与 props.load -->
  <!-- * 边界：仅在 panel 尚未解析时挂载，成功加载后完全让出区域 -->
  <div v-else class="panel-status" :role="failed ? 'alert' : undefined">
    <template v-if="failed">
      <span class="panel-status-title">{{ label }}加载失败</span>
      <span v-if="errorDetail" class="panel-status-detail type-mono">{{ errorDetail }}</span>
      <n-button size="tiny" @click="loadPanel">重新加载</n-button>
    </template>
    <OrbitalLoader v-else size="lg" :label="`正在加载${label}…`" />
  </div>
</template>

<style scoped>
.panel-status {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 16px;
  color: var(--ds-text-secondary);
  background: var(--ds-bg-panel);
  font-size: 13px;
  text-align: center;
}

.panel-status-title {
  color: var(--ds-text-primary);
  font-weight: 500;
}

.panel-status-detail {
  max-width: min(460px, 90%);
  color: var(--ds-text-muted);
  font-size: 11.5px;
  line-height: 1.45;
  overflow-wrap: anywhere;
}
</style>
