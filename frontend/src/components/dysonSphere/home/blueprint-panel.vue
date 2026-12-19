<script setup lang="ts">
import {computed, ref} from 'vue'
import type {BlueprintAppearance, SphereBlueprint} from '../../../packages/dyson-sphere/src/blueprint'

// =============== 球壳蓝图表单面板 ===============
// 说明：嵌入首页右侧抽屉的「球壳蓝图」标签页，承载 DYBP 原文输入、文件选择、结构统计、显示项与提交操作。
// 交互：预览结果实时渲染于左侧主场景；支持应用到主页、更换蓝图与恢复默认球。
// 边界：不持有定位与键盘关闭逻辑，由外层 SphereDrawer 统一管理抽屉生命周期。

const props = defineProps<{
  applied: SphereBlueprint | null
  appearance: BlueprintAppearance
  savingAppearance: boolean
  appearanceError: string
  preview: SphereBlueprint | null
  parsing: boolean
  saving: boolean
  supported: boolean
  hasSaved: boolean
  showHidden: boolean
  error: string
}>()
const emit = defineEmits<{
  (event: 'part', key: keyof BlueprintAppearance, visible: boolean): void
  (event: 'inspect', source: string | File): void
  (event: 'discard' | 'apply' | 'reset'): void
  (event: 'hidden', visible: boolean): void
}>()

const displayed = computed(() => props.preview ?? props.applied)
const text = ref('')
const fileInput = ref<HTMLInputElement | null>(null)
const filename = ref('')

const stats = computed(() => {
  const layers = props.preview?.layers ?? []
  return [
    ['球层', layers.length],
    ['节点', layers.reduce((sum, layer) => sum + layer.nodes.length, 0)],
    ['框架', layers.reduce((sum, layer) => sum + layer.frames.length, 0)],
    ['壳面', layers.reduce((sum, layer) => sum + layer.shells.length, 0)],
  ]
})
const typeLabel = computed(() => ({1: '单层球壳', 2: '多层球壳', 4: '整球蓝图'}[props.preview?.type ?? 0]))

function selectFile(event: Event): void {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  text.value = ''
  filename.value = file.name
  emit('inspect', file)
}

function editText(value: string): void {
  text.value = value
  filename.value = ''
  emit('discard')
}
</script>

<template>
  <!-- ~ 球壳蓝图配置区 -->
  <!-- * 说明：提供游戏内 DYBP 蓝图粘贴与本地文件导入，并展示解析统计与外观可见性开关 -->
  <!-- * 交互：点击预览在首页主场景即时渲染；确认后写入本地配置并保持生效 -->
  <!-- * 依赖：由 SphereDrawer 透传 useHomeSphereBlueprint 的预览与提交状态 -->
  <!-- * 边界：WebGL 不可用时隐藏输入预览并给出静态降级提示 -->
  <div class="blueprint-body" :aria-busy="parsing || saving">
    <template v-if="supported && !preview">
      <div class="field-group">
        <label class="field-label" for="sphere-blueprint-code">粘贴游戏内复制的球壳蓝图</label>
        <n-input
          class="type-mono"
          type="textarea"
          :rows="4"
          :value="text"
          :input-props="{id: 'sphere-blueprint-code'}"
          placeholder="DYBP:…"
          :disabled="saving"
          @update:value="editText"
        />
        <div class="button-row">
          <n-button
            size="small"
            type="primary"
            :disabled="!text.trim() || saving"
            :loading="parsing && !filename"
            @click="emit('inspect', text)"
          >
            预览蓝图
          </n-button>
          <n-button
            size="small"
            :disabled="saving"
            :loading="parsing && !!filename"
            @click="fileInput?.click()"
          >
            打开本地文件
          </n-button>
          <input ref="fileInput" type="file" accept=".txt,text/plain" hidden @change="selectFile" />
        </div>
      </div>
    </template>

    <template v-if="preview">
      <div class="preview-summary">
        <p class="preview-meta">
          <strong>{{ typeLabel }}</strong>
          <span class="meta-dot">·</span>
          <span>游戏版本 <span class="type-mono">{{ preview.gameVersion }}</span></span>
        </p>
        <dl class="stats">
          <div v-for="[label, value] in stats" :key="label">
            <dt>{{ label }}</dt>
            <dd class="type-display">{{ value }}</dd>
          </div>
        </dl>
        <p v-if="preview.type === 4" class="hint">蓝图含 {{ preview.orbits.length }} 条太阳帆轨道。</p>
        <n-checkbox
          v-if="preview.layers.some(layer => !layer.visible)"
          :checked="showHidden"
          :disabled="saving || !supported"
          @update:checked="emit('hidden', $event)"
        >
          预览隐藏球层
        </n-checkbox>
        <p v-if="supported" class="hint">滚轮缩放，按住鼠标中键拖动查看。</p>
      </div>
    </template>

    <fieldset v-if="supported && displayed" class="appearance">
      <legend>蓝图图层显示（自动保存）</legend>
      <div class="appearance-list">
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
          v-if="displayed.orbits.length"
          :checked="appearance.orbits"
          :disabled="savingAppearance"
          @update:checked="emit('part', 'orbits', $event)"
        >
          太阳帆轨道线
        </n-checkbox>
      </div>
      <p
        v-if="!appearance.structure && displayed.layers.every(layer => !layer.shells.length)"
        class="hint"
      >
        这是纯框架蓝图，勾选「框架与节点」即可显示骨架。
      </p>
      <p v-if="appearanceError" role="alert" class="error">{{ appearanceError }}</p>
    </fieldset>

    <p v-if="filename" class="filename type-mono" :title="filename">{{ filename }}</p>
    <p v-if="!supported" class="hint" role="status">当前使用静态画面，实时预览需要 WebGL。</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>

    <div v-if="preview || hasSaved" class="actions">
      <n-button
        v-if="preview"
        size="small"
        type="primary"
        :disabled="!supported"
        :loading="saving"
        @click="emit('apply')"
      >
        应用到主页
      </n-button>
      <n-button
        v-if="preview && supported"
        size="small"
        :disabled="saving"
        @click="emit('discard')"
      >
        更换蓝图
      </n-button>
      <n-button
        v-if="hasSaved"
        size="small"
        secondary
        :disabled="saving"
        @click="emit('reset')"
      >
        恢复默认球
      </n-button>
    </div>
  </div>
</template>

<style scoped lang="scss">
.blueprint-body {
  display: flex;
  flex-direction: column;
  gap: 14px;
  font-size: 12.5px;
  color: var(--ds-text-primary);
}

.field-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.field-label {
  color: var(--ds-text-secondary);
  font-size: 12px;
}

.button-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.preview-summary {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.preview-meta {
  margin: 0;
  color: var(--ds-text-secondary);

  strong {
    color: var(--ds-text-primary);
  }
}

.meta-dot {
  margin: 0 5px;
  color: var(--ds-text-muted);
}

.stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
  margin: 0;
  padding: 10px 12px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-muted);
  font-size: 11px;
}

.stats dd {
  margin: 2px 0 0;
  color: var(--ds-text-primary);
  font-size: 16px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.appearance {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 12px 0 0;
  border: 0;
  border-top: 1px solid var(--ds-border-subtle);
}

.appearance legend {
  margin-bottom: 4px;
  color: var(--ds-text-secondary);
  font-size: 12px;
  font-weight: 600;
}

.appearance-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 14px;
}

.error,
.hint,
.filename {
  margin: 0;
  font-size: 12px;
  line-height: 1.55;
  overflow-wrap: anywhere;
  color: var(--ds-text-muted);
}

.error {
  color: var(--ds-error);
}

.actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding-top: 12px;
  border-top: 1px solid var(--ds-border-subtle);
}
</style>
