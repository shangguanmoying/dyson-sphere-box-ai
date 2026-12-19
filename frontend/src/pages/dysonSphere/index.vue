<script setup lang="ts">
import {Settings2} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import SphereDrawer from '../../components/dysonSphere/home/sphere-drawer.vue'
import SphereScene from '../../components/dysonSphere/home/sphere-scene.vue'
import {useBuildCycle} from '../../composables/dysonSphere/useBuildCycle'
import {useHomeSphereBlueprint} from '../../composables/dysonSphere/useHomeSphereBlueprint'
import {
  resolveHomeSphereInteraction,
  resolveHomeSphereParams,
  useHomeSphereConfig,
} from '../../composables/dysonSphere/useHomeSphereConfig'
import {useSponsorAccess} from '../../composables/system/useSponsorAccess'

definePage({ meta: { layout: 'main', title: '首页', fullBleed: true } })

const message = useMessage()
const {sessionKey, isLoggedIn, isActiveSponsor, sponsorVerification, accessExpiresAt, hasFreshAccess, checkSponsorAccess} = useSponsorAccess()
const openingEditor = ref(false)
let editorSession = ''
let editorRevision = 0
let sponsorTimer: ReturnType<typeof setTimeout> | undefined

// =============== 建造进度与场景参数 ===============
// 说明：默认进度跟随本地时间日循环（08:00 为 0%，22:00 为 100%），亦可在右侧抽屉手动调节全部场景参数。
const {progress: buildProgress} = useBuildCycle()
const {
  config: sphereConfig,
  configError,
  isDefaultConfig,
  patchConfig,
  resetConfig,
  flushConfigSave,
} = useHomeSphereConfig()

const resolvedParams = computed(() => resolveHomeSphereParams(sphereConfig.value, buildProgress.value))
const resolvedInteraction = computed(() => resolveHomeSphereInteraction(sphereConfig.value))
const effectiveProgressText = computed(() => `${Math.round(resolvedParams.value.progress * 100)}%`)

const scene = ref<InstanceType<typeof SphereScene> | null>(null)
const editorButton = ref<HTMLDivElement | null>(null)
const {appearance, savingAppearance, appearanceError, setPart, editing, restoring, parsing, saving, supported, hasSaved, error, applied, preview, showHidden,
  restore, inspect, discardPreview, toggleHidden, commit, close, setAvailable} = useHomeSphereBlueprint(model => {
  if (!scene.value) throw new Error('戴森球场景尚未就绪')
  scene.value.setBlueprint(model)
})

function handleCloseDrawer(): void {
  editorRevision += 1
  editorSession = ''
  flushConfigSave()
  close()
}

// =============== 戴森球定制赞助鉴权 ===============
// 说明：未登录时隐藏右上角自定义球壳入口；已登录用户点击时实时核验赞助身份，仅赞助用户可展开定制抽屉。
const showEditorEntry = computed(() => !editing.value && isLoggedIn.value)

async function handleOpenEditor(): Promise<void> {
  if (restoring.value || saving.value || openingEditor.value || !isLoggedIn.value) return
  const session = sessionKey.value
  const revision = editorRevision
  openingEditor.value = true
  try {
    const result = await checkSponsorAccess()
    if (revision !== editorRevision || session !== sessionKey.value) return
    if (result.status === 'allowed') {
      editorSession = session
      editing.value = true
      return
    }
    if (result.status === 'not_sponsor') {
      message.warning('戴森球定制功能仅限赞助用户开放')
      return
    }
    if (result.status === 'error' && result.reason !== 'stale' && result.reason !== 'canceled') {
      message.warning(result.message || '无法验证赞助状态，请稍后重试')
    }
  } finally {
    openingEditor.value = false
  }
}

// 当前抽屉只属于打开它的会话。等待核验期间关闭抽屉或切号时，迟到的结果不得重新放行。
async function recheckEditor(): Promise<boolean> {
  if (!editing.value || editorSession !== sessionKey.value) return false
  const revision = editorRevision
  const result = await checkSponsorAccess({force: true})
  if (revision !== editorRevision || !editing.value || editorSession !== sessionKey.value) return false
  if (result.status === 'allowed') return true
  if (result.status !== 'error' || !hasFreshAccess()) handleCloseDrawer()
  if (result.status === 'error' && result.reason !== 'stale') message.warning(result.message)
  return false
}

// 拖动中的滑块依赖当前有效快照；显式应用、重置及外观保存获取一次最新核验。
function patchEditorConfig(patch: Parameters<typeof patchConfig>[0], immediate?: boolean): void {
  if (immediate) {
    void saveEditorChange(() => patchConfig(patch, true))
  } else if (editing.value && editorSession === sessionKey.value && hasFreshAccess()) {
    patchConfig(patch)
  }
}

async function saveEditorChange(action: () => void | Promise<void>): Promise<void> {
  const revision = editorRevision
  if (await recheckEditor() && revision === editorRevision && editing.value && editorSession === sessionKey.value) {
    await action()
  }
}

function refreshEditorOnForeground(): void {
  if (!document.hidden && editing.value) void recheckEditor()
}

watch(sessionKey, (key) => {
  if (editing.value) handleCloseDrawer()
  if (key) {
    // 静默预热当前会话的权益快照。
    void checkSponsorAccess()
  }
}, {immediate: true, flush: 'sync'})

watch([sponsorVerification, isActiveSponsor], ([snapshot, active]) => {
  if (editing.value && snapshot && !active) {
    handleCloseDrawer()
  }
})

watch([editing, accessExpiresAt], ([open, expiresAt]) => {
  clearTimeout(sponsorTimer)
  if (open && expiresAt) sponsorTimer = setTimeout(refreshEditorOnForeground, Math.max(0, expiresAt - Date.now()))
})

watch(editing, async open => {
  if (!open) {
    flushConfigSave()
    await nextTick()
    editorButton.value?.querySelector('button')?.focus({preventScroll: true})
  }
})

onMounted(() => {
  window.addEventListener('focus', refreshEditorOnForeground)
  document.addEventListener('visibilitychange', refreshEditorOnForeground)
})

onBeforeUnmount(() => {
  editorRevision += 1
  clearTimeout(sponsorTimer)
  window.removeEventListener('focus', refreshEditorOnForeground)
  document.removeEventListener('visibilitychange', refreshEditorOnForeground)
  flushConfigSave()
})
</script>

<template>
  <!-- ~ 首页主视觉 -->
  <!-- * 说明：戴森球场景始终铺满内容区，左侧叠加欢迎标题与建造进度，右侧以独立悬浮抽屉承载参数与蓝图设置 -->
  <!-- * 交互：文字层与遮罩让出场景操作，右侧悬浮抽屉覆盖在场景之上且不改变画布尺寸，支持边调参数边操作戴森球 -->
  <!-- * 依赖：依赖 SphereScene、SphereDrawer、useHomeSphereConfig 与 useHomeSphereBlueprint -->
  <!-- * 边界：页面使用 overflow: clip 锁定为内容区大小，防止聚焦或动画触发滚动位移，不与场景滚轮缩放冲突 -->
  <section class="home" aria-label="戴森球主页">
    <SphereScene
      ref="scene"
      class="home-scene"
      :params="resolvedParams"
      :interaction="resolvedInteraction"
      :appearance="appearance"
      @ready="restore"
      @available="setAvailable"
    />
    <div class="home-scrim" aria-hidden="true" />

    <div class="home-copy">
      <p class="home-eyebrow">DYSON SPHERE BOX</p>
      <h1 id="home-title" class="home-title">欢迎回来，工程师</h1>
      <p v-if="applied || (hasSaved && !supported)" class="home-progress">
        {{ applied ? '球壳蓝图 · 设计完成态' : '已保存球壳蓝图' }}
        <strong v-if="applied" class="home-progress-value">{{ applied.layers.length }} 层</strong>
      </p>
      <p v-else class="home-progress">
        戴森壳建造进度 <strong class="home-progress-value">{{ effectiveProgressText }}</strong>
      </p>
      <p v-if="error && hasSaved" class="home-error" role="alert">{{ error }}</p>
    </div>

    <!-- ~ 球壳设置入口 -->
    <!-- * 说明：在首页内容区右上角提供图标入口，未登录时隐藏，抽屉打开时自动隐藏让出顶栏关闭位 -->
    <!-- * 交互：悬停角落或键盘聚焦时显示图标，点击核验赞助身份后展开定制抽屉，非赞助用户弹出权限提示 -->
    <!-- * 依赖：蓝图恢复期间由 restoring 禁用入口，赞助鉴权由 useSponsorAccess 提供 -->
    <!-- * 边界：悬停区域局限在角落，其他位置继续响应场景操作；退出登录时自动收起已打开的抽屉 -->
    <div v-if="showEditorEntry" ref="editorButton" class="home-editor-corner">
      <n-tooltip placement="bottom-end">
        <template #trigger>
          <n-button
            class="home-editor-button"
            :class="{'is-checking': openingEditor}"
            quaternary
            circle
            size="small"
            aria-label="自定义球壳"
            :loading="openingEditor"
            :disabled="restoring || saving || openingEditor"
            @click="handleOpenEditor"
          >
            <template #icon><Settings2 :size="18" aria-hidden="true" /></template>
          </n-button>
        </template>
        自定义球壳
      </n-tooltip>
    </div>

    <SphereDrawer
      :show="editing"
      :config="sphereConfig"
      :resolved-params="resolvedParams"
      :is-default-config="isDefaultConfig"
      :config-error="configError"
      :preview="preview"
      :parsing="parsing"
      :saving="saving"
      :supported="supported"
      :applied="applied"
      :appearance="appearance"
      :saving-appearance="savingAppearance"
      :appearance-error="appearanceError"
      :has-saved="hasSaved"
      :show-hidden="showHidden"
      :error="error"
      @patch-config="patchEditorConfig"
      @reset-config="saveEditorChange(resetConfig)"
      @replay-build="scene?.replayBuild()"
      @reset-view="scene?.resetView()"
      @part="(part, visible) => saveEditorChange(() => setPart(part, visible))"
      @inspect="inspect"
      @discard="discardPreview"
      @hidden="toggleHidden"
      @close="handleCloseDrawer"
      @apply="saveEditorChange(commit)"
      @reset="saveEditorChange(() => commit(true))"
    />
  </section>
</template>

<style scoped lang="scss">
.home {
  position: absolute;
  inset: 0;
  overflow: clip;
  container-type: size;
}

.home-scene {
  position: absolute;
  inset: 0;
}

// 左侧遮罩：淡化文字背后的星云与粒子，日夜主题分别使用各自底色。
.home-scrim {
  position: absolute;
  inset: 0;
  background: var(--ds-scene-scrim);
  pointer-events: none;
}

// 文字层：恒星位于画面约 64% 处，左侧留出标题区域。
.home-copy {
  position: absolute;
  top: 50%;
  left: clamp(24px, 5cqw, 72px);
  max-width: min(38cqw, 420px);
  pointer-events: none;
  transform: translateY(-50%);
}

.home-eyebrow {
  margin: 0 0 12px;
  color: var(--ds-text-muted);
  font-size: 11px;
  font-family: var(--ds-font-display);
  font-weight: 600;
  letter-spacing: 0.24em;
}

.home-title {
  margin: 0;
  color: var(--ds-text-primary);
  font-size: clamp(22px, 3.2cqw, 34px);
  font-weight: 700;
  letter-spacing: 0.02em;
  line-height: 1.25;
}

.home-progress {
  margin: 12px 0 0;
  color: var(--ds-text-secondary);
  font-size: 13px;
}

.home-progress-value {
  color: var(--ds-text-primary);
  font-family: var(--ds-font-display);
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.home-editor-corner {
  position: absolute;
  top: 0;
  right: 0;
  padding: 12px;

  .home-editor-button {
    opacity: 0;
  }

  &:hover .home-editor-button,
  .home-editor-button:focus-visible,
  .home-editor-button.is-checking {
    opacity: 1;
  }
}

.home-error {
  margin: 8px 0 0;
  color: var(--ds-error);
  font-size: 12px;
  overflow-wrap: anywhere;
}

// 窄内容区：戴森球占据更多横向空间，文字移到左上角并缩小，避免压住壳体。
@container (max-width: 720px) {
  .home-copy {
    top: 28px;
    max-width: 46cqw;
    transform: none;
  }

  .home-eyebrow {
    margin-bottom: 8px;
    font-size: 10px;
    letter-spacing: 0.18em;
  }

  .home-title {
    font-size: 20px;
  }

  .home-progress {
    margin-top: 8px;
    font-size: 12px;
  }
}

// 矮内容区：垂直居中会贴近上下边缘，改为靠上排布。
@container (max-height: 420px) {
  .home-copy {
    top: 20px;
    transform: none;
  }
}
</style>
