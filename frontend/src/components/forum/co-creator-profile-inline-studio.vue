<script setup lang="ts">
import {
  AlertCircle,
  ArrowDown,
  ArrowUp,
  Check,
  ChevronDown,
  Pin,
  Plus,
  RotateCcw,
  Save,
  Search,
  Trash2,
  X,
} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, ref, watch, type CSSProperties} from 'vue'
import type {useCoCreatorProfileEditor} from '../../composables/forum/useCoCreatorProfileEditor'
import {useThemeMode} from '../../composables/useThemeMode'
import {
  COCREATOR_PROFILE_LIMITS,
  COCREATOR_PROJECT_KINDS,
  COCREATOR_SOCIAL_PLATFORMS,
  isSafeCoCreatorHttpsUrl,
  type CoCreatorAccentTheme,
} from '../../types/cocreator'
import type {ForumPostSummary} from '../../types/forum'
import CoCreatorSocialIcon from './co-creator-social-icon.vue'
import {
  COCREATOR_ACCENT_DESCRIPTORS,
  extractCoCreatorUrlHost,
  getProjectKindDotColor,
  getProjectKindLabel,
  getSocialPlatformLabel,
} from './forum-author-profile-meta'

// =============== 开发者主页原位定制面板 ===============
// 说明：嵌入个人主页左栏（替代帖子列表卡位，保留右侧「成长与头衔 / 创作成就」），沿用与「我的帖子 | 草稿箱」一致的顶栏底线标签。
// 交互：切换 4 个标签页编辑标语、简介、标签、强调色、精选项目、社交链接与置顶代表帖，编辑内容实时映射至顶部真实 Hero 名片与简介区。
// 边界：编辑控件自身严格保持系统主题色（--ds-brand），不随用户选中的主页强调色变色；所有外链均执行实时 HTTPS 校验。

export type CoCreatorStudioTab = 'profile' | 'projects' | 'social' | 'pinned'
type ProfileEditorInstance = ReturnType<typeof useCoCreatorProfileEditor>
type AccentDescriptor = (typeof COCREATOR_ACCENT_DESCRIPTORS)[number]

const props = withDefaults(defineProps<{
  readonly editor: ProfileEditorInstance
  readonly currentPinnedPosts?: readonly ForumPostSummary[]
}>(), {
  currentPinnedPosts: () => [],
})

const emit = defineEmits<{
  (event: 'saved'): void
  (event: 'request-exit'): void
}>()

const message = useMessage()
const {isDarkMode} = useThemeMode()

const {
  profile,
  draft,
  dirty,
  loading,
  error,
  saving,
  saveError,
  pinnedKeyword,
  pinnedPage,
  pinnedPosts,
  pinnedPostsLoading,
  pinnedPostsError,
} = props.editor

const activeTab = ref<CoCreatorStudioTab>('profile')
const expandedProjectIdx = ref<number>(0)
const expandedSocialIdx = ref<number>(0)
const newTagInput = ref('')

const projectUrlPlaceholder = 'https://github.com/...（必填 HTTPS）'
const socialUrlPlaceholder = 'https://...（必填 HTTPS）'

// =============== 字符计数与局部校验 ===============
const runeLen = (raw: string): number => Array.from(raw.trim()).length
const taglineLen = computed(() => runeLen(draft.value.tagline))
const bioLen = computed(() => runeLen(draft.value.bio))

function urlState(raw: string): 'empty' | 'valid' | 'invalid' {
  if (!raw.trim()) return 'empty'
  return isSafeCoCreatorHttpsUrl(raw) ? 'valid' : 'invalid'
}

function projectHasError(idx: number): boolean {
  const project = draft.value.projects[idx]
  if (!project) return false
  return runeLen(project.name) < 1 || runeLen(project.name) > 60 || !isSafeCoCreatorHttpsUrl(project.url)
}

function socialHasError(idx: number): boolean {
  const link = draft.value.socialLinks[idx]
  if (!link) return false
  return runeLen(link.label) < 1 || runeLen(link.label) > 40 || !isSafeCoCreatorHttpsUrl(link.url)
}

const validationIssue = computed<{tab: CoCreatorStudioTab; message: string} | null>(() => {
  if (taglineLen.value > 80) return {tab: 'profile', message: '定位标语不能超过 80 个字符。'}
  if (bioLen.value > 300) return {tab: 'profile', message: '个人简介不能超过 300 个字符。'}
  for (let i = 0; i < draft.value.projects.length; i += 1) {
    const project = draft.value.projects[i]
    if (runeLen(project.name) < 1 || runeLen(project.name) > 60) {
      return {tab: 'projects', message: `第 ${i + 1} 个精选项目需填写 1 至 60 字名称。`}
    }
    if (!isSafeCoCreatorHttpsUrl(project.url)) {
      return {tab: 'projects', message: `第 ${i + 1} 个精选项目需填写有效的 https:// 链接。`}
    }
  }
  for (let i = 0; i < draft.value.socialLinks.length; i += 1) {
    const link = draft.value.socialLinks[i]
    if (runeLen(link.label) < 1 || runeLen(link.label) > 40) {
      return {tab: 'social', message: `第 ${i + 1} 条社交链接需填写 1 至 40 字名称。`}
    }
    if (!isSafeCoCreatorHttpsUrl(link.url)) {
      return {tab: 'social', message: `第 ${i + 1} 条社交链接需填写有效的 https:// 链接。`}
    }
  }
  return null
})

const tabErrorFlags = computed<Record<CoCreatorStudioTab, boolean>>(() => ({
  profile: taglineLen.value > 80 || bioLen.value > 300,
  projects: draft.value.projects.some((_, idx) => projectHasError(idx)),
  social: draft.value.socialLinks.some((_, idx) => socialHasError(idx)),
  pinned: false,
}))

// =============== 强调色选项与表单交互 ===============
function buildSwatchStyle(item: AccentDescriptor): CSSProperties {
  const palette = isDarkMode.value ? item.dark : item.light
  return {
    '--swatch-accent': palette.accent,
    '--swatch-border': palette.border,
    '--swatch-soft': palette.soft,
    '--swatch-text': palette.text,
  } as CSSProperties
}

function selectAccentTheme(value: CoCreatorAccentTheme): void {
  draft.value.accentTheme = value
}

function addSpecialtyTag(): void {
  const clean = newTagInput.value.trim()
  if (!clean) return
  if (draft.value.specialtyTags.length >= COCREATOR_PROFILE_LIMITS.specialtyTags) {
    message.warning(`最多添加 ${COCREATOR_PROFILE_LIMITS.specialtyTags} 个擅长标签`)
    return
  }
  if (Array.from(clean).length > 16) {
    message.warning('单个擅长标签不能超过 16 个字符')
    return
  }
  if (draft.value.specialtyTags.includes(clean)) {
    message.info('该标签已存在')
    newTagInput.value = ''
    return
  }
  draft.value.specialtyTags.push(clean)
  newTagInput.value = ''
}

function removeSpecialtyTag(index: number): void {
  if (index >= 0 && index < draft.value.specialtyTags.length) {
    draft.value.specialtyTags.splice(index, 1)
  }
}

function handleAddProject(): void {
  if (props.editor.addProject()) {
    expandedProjectIdx.value = draft.value.projects.length - 1
  }
}

function handleMoveProject(from: number, to: number): void {
  if (!props.editor.moveProject(from, to)) return
  if (expandedProjectIdx.value === from) expandedProjectIdx.value = to
  else if (expandedProjectIdx.value === to) expandedProjectIdx.value = from
}

function handleRemoveProject(idx: number): void {
  props.editor.removeProject(idx)
  if (expandedProjectIdx.value === idx) {
    expandedProjectIdx.value = Math.min(idx, draft.value.projects.length - 1)
  } else if (expandedProjectIdx.value > idx) {
    expandedProjectIdx.value -= 1
  }
}

function handleAddSocialLink(): void {
  if (props.editor.addSocialLink()) {
    expandedSocialIdx.value = draft.value.socialLinks.length - 1
  }
}

function handleMoveSocialLink(from: number, to: number): void {
  if (!props.editor.moveSocialLink(from, to)) return
  if (expandedSocialIdx.value === from) expandedSocialIdx.value = to
  else if (expandedSocialIdx.value === to) expandedSocialIdx.value = from
}

function handleRemoveSocialLink(idx: number): void {
  props.editor.removeSocialLink(idx)
  if (expandedSocialIdx.value === idx) {
    expandedSocialIdx.value = Math.min(idx, draft.value.socialLinks.length - 1)
  } else if (expandedSocialIdx.value > idx) {
    expandedSocialIdx.value -= 1
  }
}

watch(() => draft.value.projects.length, (len) => {
  if (expandedProjectIdx.value >= len) expandedProjectIdx.value = len > 0 ? len - 1 : -1
})

watch(() => draft.value.socialLinks.length, (len) => {
  if (expandedSocialIdx.value >= len) expandedSocialIdx.value = len > 0 ? len - 1 : -1
})

// =============== 作者置顶帖选择 ===============
function formatPinnedPostDate(raw?: string): string {
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime()) || date.getFullYear() <= 1) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

const knownPinnedTitles = computed(() => {
  const map = new Map<number, string>()
  for (const post of props.currentPinnedPosts) map.set(post.id, post.title)
  for (const post of pinnedPosts.value?.list ?? []) map.set(post.id, post.title)
  return map
})

function isPostPinned(postId: number): boolean {
  return draft.value.pinnedPostIds.includes(postId)
}

function togglePinnedPost(postId: number): void {
  const index = draft.value.pinnedPostIds.indexOf(postId)
  if (index >= 0) {
    draft.value.pinnedPostIds.splice(index, 1)
    return
  }
  if (draft.value.pinnedPostIds.length >= COCREATOR_PROFILE_LIMITS.pinnedPosts) {
    message.warning(`最多可置顶 ${COCREATOR_PROFILE_LIMITS.pinnedPosts} 篇本人已公开帖子`)
    return
  }
  draft.value.pinnedPostIds.push(postId)
}

function removePinnedPost(postId: number): void {
  const index = draft.value.pinnedPostIds.indexOf(postId)
  if (index >= 0) draft.value.pinnedPostIds.splice(index, 1)
}

function movePinnedPost(index: number, delta: -1 | 1): void {
  const next = index + delta
  if (next < 0 || next >= draft.value.pinnedPostIds.length) return
  const [item] = draft.value.pinnedPostIds.splice(index, 1)
  draft.value.pinnedPostIds.splice(next, 0, item)
}

function jumpToValidationTab(): void {
  if (validationIssue.value) activeTab.value = validationIssue.value.tab
}

async function handleSave(): Promise<void> {
  if (saving.value) return
  if (validationIssue.value) {
    activeTab.value = validationIssue.value.tab
    message.warning(validationIssue.value.message)
    return
  }
  const saved = await props.editor.save()
  if (!saved) return
  message.success('定制开发者主页已保存')
  emit('saved')
}
</script>

<template>
  <!-- ~ 个人主页原位定制面板（左栏原生卡片） -->
  <!-- * 说明：复刻论坛个人主页左栏 52px 底线标签头，承接基本资料、精选项目、社交链接与置顶帖定制 -->
  <!-- * 交互：任意字段变更立即同步至顶部真实 Hero 名片与简介区；底部工具条提供返回、还原与保存 -->
  <!-- * 依赖：useCoCreatorProfileEditor、COCREATOR_ACCENT_DESCRIPTORS 与 CoCreatorSocialIcon -->
  <!-- * 边界：使用容器查询按左栏实际宽度自适应；加载与报错态不破坏外层 7:3 布局骨架 -->
  <section class="profile-studio" aria-label="定制开发者个人主页">
    <!-- 顶栏：与「我的帖子 | 草稿箱」统一的底线标签栏 -->
    <header class="studio-head">
      <div class="section-tabs" role="tablist" aria-label="定制分区">
        <button
          type="button"
          role="tab"
          class="section-tab"
          :class="{'is-active': activeTab === 'profile'}"
          :aria-selected="activeTab === 'profile'"
          @click="activeTab = 'profile'"
        >
          <span>基本资料</span>
          <span v-if="tabErrorFlags.profile" class="tab-err-dot" aria-hidden="true" />
        </button>

        <button
          type="button"
          role="tab"
          class="section-tab"
          :class="{'is-active': activeTab === 'projects'}"
          :aria-selected="activeTab === 'projects'"
          @click="activeTab = 'projects'"
        >
          <span>精选项目</span>
          <span class="tab-count">{{ draft.projects.length }}</span>
          <span v-if="tabErrorFlags.projects" class="tab-err-dot" aria-hidden="true" />
        </button>

        <button
          type="button"
          role="tab"
          class="section-tab"
          :class="{'is-active': activeTab === 'social'}"
          :aria-selected="activeTab === 'social'"
          @click="activeTab = 'social'"
        >
          <span>社交链接</span>
          <span class="tab-count">{{ draft.socialLinks.length }}</span>
          <span v-if="tabErrorFlags.social" class="tab-err-dot" aria-hidden="true" />
        </button>

        <button
          type="button"
          role="tab"
          class="section-tab"
          :class="{'is-active': activeTab === 'pinned'}"
          :aria-selected="activeTab === 'pinned'"
          @click="activeTab = 'pinned'"
        >
          <span>置顶帖</span>
          <span class="tab-count">{{ draft.pinnedPostIds.length }}</span>
        </button>
      </div>
    </header>

    <!-- 首次加载骨架 -->
    <div v-if="loading && !profile" class="studio-body is-skeleton" role="status" aria-label="正在加载定制资料">
      <div v-for="row in 4" :key="row" class="field-group">
        <span class="ds-skel ds-skel-strong" style="width: 72px; height: 14px;" />
        <span class="ds-skel ds-skel-soft ds-skel-round" :style="{width: '100%', height: row === 2 ? '84px' : '34px'}" />
      </div>
    </div>

    <!-- 读取失败 -->
    <div v-else-if="error && !profile" class="studio-empty" role="alert">
      <AlertCircle :size="20" class="is-err-icon" aria-hidden="true" />
      <p>{{ error.message }}</p>
      <n-button size="small" secondary @click="editor.refresh()">重新读取资料</n-button>
    </div>

    <!-- 分区主体 -->
    <div v-else class="studio-body">
      <!-- 1. 基本资料 -->
      <div v-show="activeTab === 'profile'" class="profile-fields">
        <div class="field-group">
          <div class="field-head">
            <label class="field-label" for="cc-inline-tagline">定位标语</label>
            <span class="field-meta type-mono" :class="{'is-over': taglineLen > 80}">{{ taglineLen }} / 80</span>
          </div>
          <n-input
            id="cc-inline-tagline"
            v-model:value="draft.tagline"
            maxlength="80"
            :disabled="saving"
            placeholder="一句话介绍你的创作方向，展示在名片下方"
          />
        </div>

        <div class="field-group">
          <div class="field-head">
            <label class="field-label" for="cc-inline-bio">个人简介</label>
            <span class="field-meta type-mono" :class="{'is-over': bioLen > 300}">{{ bioLen }} / 300</span>
          </div>
          <n-input
            id="cc-inline-bio"
            v-model:value="draft.bio"
            type="textarea"
            :autosize="{minRows: 3, maxRows: 6}"
            maxlength="300"
            :disabled="saving"
            placeholder="介绍代表作品、维护项目或创作经历（纯文本展示）"
          />
        </div>

        <div class="field-group">
          <div class="field-head">
            <span class="field-label">擅长标签</span>
            <span class="field-meta type-mono">{{ draft.specialtyTags.length }} / {{ COCREATOR_PROFILE_LIMITS.specialtyTags }}</span>
          </div>
          <div v-if="draft.specialtyTags.length > 0" class="tag-chips-row">
            <span v-for="(tag, idx) in draft.specialtyTags" :key="`${tag}-${idx}`" class="editable-tag">
              <span># {{ tag }}</span>
              <button
                type="button"
                class="tag-remove"
                :disabled="saving"
                :aria-label="`移除标签 ${tag}`"
                @click="removeSpecialtyTag(idx)"
              >
                <X :size="11.5" />
              </button>
            </span>
          </div>
          <div class="tag-add-row">
            <n-input
              v-model:value="newTagInput"
              size="small"
              maxlength="16"
              :disabled="saving || draft.specialtyTags.length >= COCREATOR_PROFILE_LIMITS.specialtyTags"
              placeholder="输入擅长领域（如 C# / BepInEx / 黑盒蓝图，回车添加）"
              @keydown.enter.prevent="addSpecialtyTag"
            />
            <n-button
              size="small"
              secondary
              :disabled="saving || !newTagInput.trim() || draft.specialtyTags.length >= COCREATOR_PROFILE_LIMITS.specialtyTags"
              @click="addSpecialtyTag"
            >
              添加
            </n-button>
          </div>
        </div>

        <div class="field-group">
          <div class="field-head">
            <span class="field-label">主页强调色</span>
            <span class="field-hint">应用于名片流光边框、认证标签与展示区</span>
          </div>
          <div class="accent-option-group" role="radiogroup" aria-label="选择主页强调色">
            <button
              v-for="item in COCREATOR_ACCENT_DESCRIPTORS"
              :key="item.value"
              type="button"
              role="radio"
              class="accent-option"
              :class="{'is-selected': draft.accentTheme === item.value}"
              :style="buildSwatchStyle(item)"
              :aria-checked="draft.accentTheme === item.value"
              :disabled="saving || !profile"
              @click="selectAccentTheme(item.value)"
            >
              <span
                class="accent-swatch"
                :class="{'is-system': item.value === 'default'}"
                aria-hidden="true"
              />
              <span class="accent-label">{{ item.label }}</span>
              <Check v-if="draft.accentTheme === item.value" :size="12" class="accent-check" aria-hidden="true" />
            </button>
          </div>
        </div>
      </div>

      <!-- 2. 精选项目 -->
      <div v-show="activeTab === 'projects'" class="list-tab-pane">
        <div v-if="draft.projects.length === 0" class="studio-empty">
          <p>暂未添加精选项目，未填写时主页会自动隐藏项目展示区。</p>
          <n-button size="small" secondary :disabled="saving" @click="handleAddProject">
            <template #icon><Plus :size="13.5" /></template>
            添加精选项目
          </n-button>
        </div>

        <template v-else>
          <div class="tab-toolbar">
            <span class="tab-toolbar-hint">
              已添加 {{ draft.projects.length }} / {{ COCREATOR_PROFILE_LIMITS.projects }} 项，点击条目展开编辑
            </span>
            <n-button
              size="small"
              secondary
              :disabled="saving || !profile || draft.projects.length >= COCREATOR_PROFILE_LIMITS.projects"
              @click="handleAddProject"
            >
              <template #icon><Plus :size="13.5" /></template>
              新增项目
            </n-button>
          </div>

          <div class="acc-list">
            <div
              v-for="(project, idx) in draft.projects"
              :key="idx"
              class="acc-item"
              :class="{'is-open': expandedProjectIdx === idx, 'is-invalid': projectHasError(idx)}"
            >
              <div class="acc-head">
                <button
                  type="button"
                  class="acc-trigger"
                  :aria-expanded="expandedProjectIdx === idx"
                  @click="expandedProjectIdx = expandedProjectIdx === idx ? -1 : idx"
                >
                  <span
                    class="acc-kind-dot"
                    :style="{background: getProjectKindDotColor(project.kind, isDarkMode)}"
                    aria-hidden="true"
                  />
                  <span class="acc-title" :class="{'is-placeholder': !project.name.trim()}">
                    {{ project.name.trim() || `未命名项目 #${idx + 1}` }}
                  </span>
                  <span v-if="project.badge?.trim()" class="acc-badge">{{ project.badge.trim() }}</span>
                  <span class="acc-meta type-mono">
                    {{ project.repoSlug?.trim() || extractCoCreatorUrlHost(project.url) || getProjectKindLabel(project.kind) }}
                  </span>
                  <span v-if="projectHasError(idx)" class="acc-err-dot" title="此项存在未填写或无效链接" aria-hidden="true" />
                  <ChevronDown class="acc-chevron" :size="14" aria-hidden="true" />
                </button>

                <div class="acc-ops">
                  <button
                    type="button"
                    class="op-icon-btn"
                    title="上移"
                    aria-label="上移该项目"
                    :disabled="saving || idx === 0"
                    @click="handleMoveProject(idx, idx - 1)"
                  >
                    <ArrowUp :size="13" />
                  </button>
                  <button
                    type="button"
                    class="op-icon-btn"
                    title="下移"
                    aria-label="下移该项目"
                    :disabled="saving || idx === draft.projects.length - 1"
                    @click="handleMoveProject(idx, idx + 1)"
                  >
                    <ArrowDown :size="13" />
                  </button>
                  <button
                    type="button"
                    class="op-icon-btn is-danger"
                    title="删除"
                    aria-label="删除该项目"
                    :disabled="saving"
                    @click="handleRemoveProject(idx)"
                  >
                    <Trash2 :size="13" />
                  </button>
                </div>
              </div>

              <div v-if="expandedProjectIdx === idx" class="acc-panel">
                <div class="project-form-grid">
                  <n-select
                    v-model:value="project.kind"
                    size="small"
                    :options="[...COCREATOR_PROJECT_KINDS]"
                    :disabled="saving"
                  />
                  <n-input
                    v-model:value="project.name"
                    size="small"
                    maxlength="60"
                    :disabled="saving"
                    placeholder="项目名称（必填，1–60 字）"
                  />
                  <n-input
                    v-model:value="project.badge"
                    size="small"
                    maxlength="24"
                    :disabled="saving"
                    placeholder="短徽标（选填）"
                  />
                </div>

                <div class="project-link-grid">
                  <n-input
                    v-model:value="project.repoSlug"
                    size="small"
                    class="type-mono"
                    maxlength="120"
                    :disabled="saving"
                    placeholder="仓库标识（选填，如 owner/dsp-mod）"
                  />
                  <n-input
                    v-model:value="project.url"
                    size="small"
                    class="type-mono"
                    maxlength="512"
                    :disabled="saving"
                    :status="urlState(project.url) === 'invalid' ? 'error' : undefined"
                    :placeholder="projectUrlPlaceholder"
                  />
                </div>

                <n-input
                  v-model:value="project.summary"
                  size="small"
                  maxlength="140"
                  :disabled="saving"
                  placeholder="一句话介绍项目功能或亮点（选填，最多 140 字）"
                />
                <p v-if="urlState(project.url) === 'invalid'" class="inline-field-err">
                  请输入有效的 https:// 项目主页地址。
                </p>
              </div>
            </div>
          </div>
        </template>
      </div>

      <!-- 3. 社交链接 -->
      <div v-show="activeTab === 'social'" class="list-tab-pane">
        <div v-if="draft.socialLinks.length === 0" class="studio-empty">
          <p>支持 B站、YouTube、抖音、GitHub、Gitee、Thunderstore 与个人站等外链。</p>
          <n-button size="small" secondary :disabled="saving" @click="handleAddSocialLink">
            <template #icon><Plus :size="13.5" /></template>
            添加社交或视频链接
          </n-button>
        </div>

        <template v-else>
          <div class="tab-toolbar">
            <span class="tab-toolbar-hint">
              已添加 {{ draft.socialLinks.length }} / {{ COCREATOR_PROFILE_LIMITS.socialLinks }} 项，仅放行有效 HTTPS 地址
            </span>
            <n-button
              size="small"
              secondary
              :disabled="saving || !profile || draft.socialLinks.length >= COCREATOR_PROFILE_LIMITS.socialLinks"
              @click="handleAddSocialLink"
            >
              <template #icon><Plus :size="13.5" /></template>
              新增链接
            </n-button>
          </div>

          <div class="acc-list">
            <div
              v-for="(link, idx) in draft.socialLinks"
              :key="idx"
              class="acc-item"
              :class="{'is-open': expandedSocialIdx === idx, 'is-invalid': socialHasError(idx)}"
            >
              <div class="acc-head">
                <button
                  type="button"
                  class="acc-trigger"
                  :aria-expanded="expandedSocialIdx === idx"
                  @click="expandedSocialIdx = expandedSocialIdx === idx ? -1 : idx"
                >
                  <CoCreatorSocialIcon :platform="link.platform" :size="14" class="acc-social-icon" />
                  <span class="acc-title" :class="{'is-placeholder': !link.label.trim()}">
                    {{ link.label.trim() || getSocialPlatformLabel(link.platform) }}
                  </span>
                  <span class="acc-meta type-mono">
                    {{ extractCoCreatorUrlHost(link.url) || '待填写 HTTPS 链接' }}
                  </span>
                  <span v-if="socialHasError(idx)" class="acc-err-dot" title="此项存在未填写或无效链接" aria-hidden="true" />
                  <ChevronDown class="acc-chevron" :size="14" aria-hidden="true" />
                </button>

                <div class="acc-ops">
                  <button
                    type="button"
                    class="op-icon-btn"
                    title="上移"
                    aria-label="上移该链接"
                    :disabled="saving || idx === 0"
                    @click="handleMoveSocialLink(idx, idx - 1)"
                  >
                    <ArrowUp :size="13" />
                  </button>
                  <button
                    type="button"
                    class="op-icon-btn"
                    title="下移"
                    aria-label="下移该链接"
                    :disabled="saving || idx === draft.socialLinks.length - 1"
                    @click="handleMoveSocialLink(idx, idx + 1)"
                  >
                    <ArrowDown :size="13" />
                  </button>
                  <button
                    type="button"
                    class="op-icon-btn is-danger"
                    title="删除"
                    aria-label="删除该链接"
                    :disabled="saving"
                    @click="handleRemoveSocialLink(idx)"
                  >
                    <Trash2 :size="13" />
                  </button>
                </div>
              </div>

              <div v-if="expandedSocialIdx === idx" class="acc-panel">
                <div class="social-form-grid">
                  <n-select
                    v-model:value="link.platform"
                    size="small"
                    :options="[...COCREATOR_SOCIAL_PLATFORMS]"
                    :disabled="saving"
                  />
                  <n-input
                    v-model:value="link.label"
                    size="small"
                    maxlength="40"
                    :disabled="saving"
                    placeholder="展示名称（必填，如 B站频道）"
                  />
                  <n-input
                    v-model:value="link.url"
                    size="small"
                    class="type-mono"
                    maxlength="512"
                    :disabled="saving"
                    :status="urlState(link.url) === 'invalid' ? 'error' : undefined"
                    :placeholder="socialUrlPlaceholder"
                  />
                </div>
                <p v-if="urlState(link.url) === 'invalid'" class="inline-field-err">
                  请输入有效的 https:// 主页链接。
                </p>
              </div>
            </div>
          </div>
        </template>
      </div>

      <!-- 4. 置顶帖 -->
      <div v-show="activeTab === 'pinned'" class="pinned-pane">
        <p class="pinned-intro">
          从已公开帖子中选择最多 {{ COCREATOR_PROFILE_LIMITS.pinnedPosts }} 篇，置顶展示在访客视角帖子流顶部。
        </p>

        <div v-if="draft.pinnedPostIds.length > 0" class="pinned-selected-block">
          <div class="pinned-block-label">
            <span>已置顶</span>
            <span class="type-display">{{ draft.pinnedPostIds.length }} / {{ COCREATOR_PROFILE_LIMITS.pinnedPosts }}</span>
          </div>
          <div v-for="(postId, idx) in draft.pinnedPostIds" :key="postId" class="pinned-selected-row">
            <Pin :size="12.5" class="pin-icon" aria-hidden="true" />
            <span class="pinned-selected-title">{{ knownPinnedTitles.get(postId) || `帖子 #${postId}` }}</span>
            <div class="acc-ops">
              <button
                type="button"
                class="op-icon-btn"
                title="上移"
                aria-label="上移置顶帖"
                :disabled="saving || idx === 0"
                @click="movePinnedPost(idx, -1)"
              >
                <ArrowUp :size="12.5" />
              </button>
              <button
                type="button"
                class="op-icon-btn"
                title="下移"
                aria-label="下移置顶帖"
                :disabled="saving || idx === draft.pinnedPostIds.length - 1"
                @click="movePinnedPost(idx, 1)"
              >
                <ArrowDown :size="12.5" />
              </button>
              <button
                type="button"
                class="op-icon-btn is-danger"
                title="取消置顶"
                aria-label="取消置顶"
                :disabled="saving"
                @click="removePinnedPost(postId)"
              >
                <X :size="12.5" />
              </button>
            </div>
          </div>
        </div>

        <div class="pinned-search-box">
          <Search :size="13.5" class="search-icon" aria-hidden="true" />
          <input
            v-model="pinnedKeyword"
            type="text"
            maxlength="80"
            placeholder="搜索自己已公开的帖子标题…"
            aria-label="搜索可置顶的已公开帖子"
            :disabled="saving"
          />
          <button
            v-if="pinnedKeyword"
            type="button"
            class="search-clear"
            aria-label="清空搜索"
            @click="pinnedKeyword = ''"
          >
            <X :size="12.5" />
          </button>
        </div>

        <div v-if="pinnedPostsError" class="pinned-state-note is-error">
          {{ pinnedPostsError.message }}
        </div>
        <div v-else-if="pinnedPostsLoading && !pinnedPosts" class="pinned-state-note">
          正在读取已公开帖子列表…
        </div>
        <div v-else-if="!pinnedPosts?.list?.length" class="pinned-state-note">
          {{ pinnedKeyword.trim() ? '未搜索到匹配的已公开帖子' : '暂无已公开发布的帖子可供置顶' }}
        </div>
        <ul v-else class="pinned-picker-list">
          <li
            v-for="post in pinnedPosts.list"
            :key="post.id"
            class="pinned-picker-row"
            :class="{'is-checked': isPostPinned(post.id)}"
          >
            <button
              type="button"
              class="pinned-picker-btn"
              :disabled="saving || (!isPostPinned(post.id) && draft.pinnedPostIds.length >= COCREATOR_PROFILE_LIMITS.pinnedPosts)"
              @click="togglePinnedPost(post.id)"
            >
              <span class="picker-check" :class="{'is-checked': isPostPinned(post.id)}" aria-hidden="true">
                <Check v-if="isPostPinned(post.id)" :size="11" />
              </span>
              <span class="picker-copy">
                <span class="picker-title">{{ post.title }}</span>
                <span class="picker-meta">
                  {{ post.category?.name || '未分类' }} · {{ formatPinnedPostDate(post.createdAt) }} · {{ post.replyCount }} 回复
                </span>
              </span>
            </button>
          </li>
        </ul>

        <div v-if="pinnedPosts && pinnedPosts.total > pinnedPosts.pageSize" class="pinned-pager">
          <n-pagination
            size="small"
            :page="pinnedPage"
            :page-size="pinnedPosts.pageSize"
            :item-count="pinnedPosts.total"
            @update:page="pinnedPage = $event"
          />
        </div>
      </div>
    </div>

    <!-- 底部操作栏：紧凑收口，不侵占右侧边栏 -->
    <footer class="studio-footer">
      <div class="footer-status">
        <button
          v-if="validationIssue"
          type="button"
          class="footer-err-link"
          @click="jumpToValidationTab"
        >
          <AlertCircle :size="13.5" aria-hidden="true" />
          <span>{{ validationIssue.message }}</span>
        </button>
        <span v-else-if="saveError" class="footer-err-text" role="alert">
          <AlertCircle :size="13.5" aria-hidden="true" />
          <span>{{ saveError.message }}</span>
        </span>
        <span v-else class="footer-note" :class="{'is-dirty': dirty}">
          {{ dirty ? '有未保存的更改' : '更改会实时预览在上方名片' }}
        </span>
      </div>

      <div class="footer-actions">
        <n-button
          size="small"
          quaternary
          :disabled="saving"
          @click="emit('request-exit')"
        >
          返回
        </n-button>
        <n-button
          size="small"
          secondary
          :disabled="saving || !dirty"
          @click="editor.reset()"
        >
          <template #icon><RotateCcw :size="13" /></template>
          还原
        </n-button>
        <n-button
          size="small"
          type="primary"
          :loading="saving"
          :disabled="!profile || !dirty || Boolean(validationIssue)"
          @click="handleSave"
        >
          <template #icon><Save :size="13" /></template>
          保存
        </n-button>
      </div>
    </footer>
  </section>
</template>

<style scoped lang="scss">
// =============== 容器声明与原生底线标签头 ===============
// 说明：与 forum-self-studio-feed.vue 保持一致的 52px 顶栏高度、字号与底线指示器，确保切换时视觉连续。
.profile-studio {
  container-type: inline-size;
  container-name: profile-studio;
  min-width: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.studio-head {
  display: flex;
  align-items: stretch;
  padding: 0 20px;
  min-height: 52px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.section-tabs {
  display: inline-flex;
  align-items: stretch;
  gap: 4px;
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: none;

  &::-webkit-scrollbar {
    display: none;
  }
}

.section-tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 52px;
  padding: 0 10px;
  border: none;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 14px;
  font-weight: 500;
  white-space: nowrap;
  flex-shrink: 0;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover {
    color: var(--ds-text-primary);
  }

  &.is-active {
    color: var(--ds-text-primary);
    font-weight: 700;

    .tab-count {
      background: var(--ds-active-bg);
      color: var(--ds-brand);
    }

    &::after {
      content: '';
      position: absolute;
      left: 8px;
      right: 8px;
      bottom: -1px;
      height: 2px;
      background: var(--ds-brand);
      border-radius: 1px;
    }
  }
}

.tab-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 3px;
  background: var(--ds-hover-bg);
  font-size: 11.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  line-height: 1;
  color: var(--ds-text-muted);
  transition: background-color 140ms ease, color 140ms ease;
}

.tab-err-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--ds-error);
  flex-shrink: 0;
}

// =============== 主体容器与空态 ===============
.studio-body {
  padding: 20px;

  &.is-skeleton {
    display: flex;
    flex-direction: column;
    gap: 18px;
  }
}

.studio-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 36px 16px;
  text-align: center;
  color: var(--ds-text-muted);
  font-size: 12.5px;

  p {
    margin: 0;
    max-width: 340px;
    line-height: 1.6;
  }
}

.is-err-icon {
  color: var(--ds-error);
}

// =============== 1. 基本资料表单与紧凑强调色选择 ===============
.profile-fields {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.field-group {
  display: flex;
  flex-direction: column;
  gap: 7px;
  min-width: 0;
}

.field-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 4px 12px;
}

.field-label {
  font-size: 13px;
  font-weight: 600;
  color: var(--ds-text-primary);
  user-select: none;
}

.field-meta {
  font-size: 11.5px;
  color: var(--ds-text-muted);

  &.is-over {
    color: var(--ds-error);
  }
}

.field-hint {
  font-size: 11.5px;
  color: var(--ds-text-muted);
}

.tag-chips-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.editable-tag {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 5px 0 8px;
  border-radius: 3px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
  color: var(--ds-text-primary);
  font-size: 12px;
}

.tag-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;

  &:hover:enabled {
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }
}

.tag-add-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.accent-option-group {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.accent-option {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 32px;
  padding: 0 11px 0 9px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12.5px;
  white-space: nowrap;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover:enabled {
    border-color: var(--ds-border-default);
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-selected {
    border-color: color-mix(in srgb, var(--swatch-accent) 55%, var(--ds-border-default));
    background: var(--swatch-soft);
    color: var(--ds-text-primary);
    font-weight: 600;
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
}

.accent-swatch {
  width: 10px;
  height: 10px;
  border-radius: 2px;
  background: var(--swatch-accent);
  flex-shrink: 0;

  &.is-system {
    background: linear-gradient(135deg, #2c2c30 50%, #4cc2ff 50%);
    box-shadow: inset 0 0 0 1px rgb(128 128 128 / 0.28);
  }
}

.accent-label {
  line-height: 1;
}

.accent-check {
  color: var(--swatch-text);
  flex-shrink: 0;
}

// =============== 2 & 3. 精选项目与社交链接折叠列表 ===============
.list-tab-pane {
  display: flex;
  flex-direction: column;
}

.tab-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.tab-toolbar-hint {
  font-size: 12px;
  color: var(--ds-text-muted);
}

.acc-list {
  display: flex;
  flex-direction: column;
}

.acc-item {
  border-bottom: 1px solid var(--ds-border-subtle);

  &:last-child {
    border-bottom: none;
  }
}

.acc-head {
  display: flex;
  align-items: center;
  gap: 6px;
}

.acc-trigger {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 2px;
  border: none;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;

  &:hover .acc-title {
    color: var(--ds-brand);
  }
}

.acc-kind-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
}

.acc-social-icon {
  color: var(--ds-text-secondary);
  flex-shrink: 0;
}

.acc-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: color 140ms ease;

  &.is-placeholder {
    color: var(--ds-text-muted);
    font-weight: 400;
  }
}

.acc-badge {
  display: inline-flex;
  align-items: center;
  height: 18px;
  padding: 0 6px;
  border-radius: 3px;
  background: var(--ds-hover-bg);
  color: var(--ds-text-secondary);
  font-size: 10.5px;
  line-height: 1;
  flex-shrink: 0;
}

.acc-meta {
  margin-left: auto;
  font-size: 11.5px;
  color: var(--ds-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 180px;
}

.acc-err-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--ds-error);
  flex-shrink: 0;
}

.acc-chevron {
  flex-shrink: 0;
  color: var(--ds-text-muted);
  transition: transform 160ms ease, color 140ms ease;
}

.acc-item.is-open .acc-chevron {
  transform: rotate(180deg);
  color: var(--ds-text-primary);
}

.acc-ops {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}

.op-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;

  &:hover:enabled {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-danger:hover:enabled {
    background: var(--ds-error-bg);
    color: var(--ds-error);
  }

  &:disabled {
    opacity: 0.34;
    cursor: not-allowed;
  }
}

.acc-panel {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 2px 0 14px 15px;
}

.project-form-grid {
  display: grid;
  grid-template-columns: 106px minmax(0, 1fr) 116px;
  gap: 8px;
}

.project-link-grid {
  display: grid;
  grid-template-columns: minmax(0, 0.85fr) minmax(0, 1.15fr);
  gap: 8px;
}

.social-form-grid {
  display: grid;
  grid-template-columns: 118px minmax(0, 0.85fr) minmax(0, 1.15fr);
  gap: 8px;
}

.inline-field-err {
  margin: 0;
  font-size: 11.5px;
  color: var(--ds-error);
}

// =============== 4. 置顶帖选择 ===============
.pinned-pane {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.pinned-intro {
  margin: 0;
  font-size: 12px;
  color: var(--ds-text-muted);
}

.pinned-selected-block {
  display: flex;
  flex-direction: column;
}

.pinned-block-label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 11.5px;
  color: var(--ds-text-muted);
  margin-bottom: 6px;
}

.pinned-selected-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);

  & + & {
    margin-top: 6px;
  }
}

.pin-icon {
  color: var(--ds-brand);
  flex-shrink: 0;
}

.pinned-selected-title {
  flex: 1;
  min-width: 0;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pinned-search-box {
  display: flex;
  align-items: center;
  height: 32px;
  padding: 0 10px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  transition: border-color 140ms ease;

  &:focus-within {
    border-color: var(--ds-brand);
  }

  input {
    flex: 1;
    min-width: 0;
    border: none;
    outline: none;
    background: transparent;
    color: var(--ds-text-primary);
    font: inherit;
    font-size: 12.5px;
    padding: 0 7px;

    &::placeholder {
      color: var(--ds-text-muted);
    }
  }
}

.search-icon {
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.search-clear {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
}

.pinned-state-note {
  padding: 18px 12px;
  text-align: center;
  font-size: 12px;
  color: var(--ds-text-muted);

  &.is-error {
    color: var(--ds-error);
  }
}

.pinned-picker-list {
  list-style: none;
  margin: 0;
  padding: 0;
  border-top: 1px solid var(--ds-border-subtle);
}

.pinned-picker-row {
  border-bottom: 1px solid var(--ds-border-subtle);

  &.is-checked {
    background: var(--ds-active-bg);
  }
}

.pinned-picker-btn {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 6px;
  border: none;
  background: transparent;
  color: inherit;
  text-align: left;
  font: inherit;
  cursor: pointer;

  &:hover:enabled {
    background: var(--ds-hover-bg);
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
}

.picker-check {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border-radius: 3px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
  color: var(--ds-brand-contrast-text);
  flex-shrink: 0;

  &.is-checked {
    border-color: var(--ds-brand);
    background: var(--ds-brand);
  }
}

.picker-copy {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.picker-title {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker-meta {
  font-size: 11px;
  color: var(--ds-text-muted);
}

.pinned-pager {
  display: flex;
  justify-content: center;
  padding-top: 4px;
}

// =============== 底部操作条 ===============
.studio-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px 16px;
  padding: 12px 20px;
  border-top: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
}

.footer-status {
  flex: 1;
  min-width: 160px;
}

.footer-note {
  font-size: 12px;
  color: var(--ds-text-muted);

  &.is-dirty {
    color: var(--ds-text-secondary);
  }
}

.footer-err-link,
.footer-err-text {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--ds-error);
  line-height: 1.45;

  svg {
    flex-shrink: 0;
  }
}

.footer-err-link {
  padding: 0;
  border: none;
  background: transparent;
  font: inherit;
  text-align: left;
  cursor: pointer;

  &:hover {
    text-decoration: underline;
  }
}

.footer-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
  flex-shrink: 0;
}

// =============== 容器窄宽适配（按左栏自身宽度响应） ===============
@container profile-studio (max-width: 520px) {
  .studio-head {
    padding: 0 14px;
  }

  .studio-body {
    padding: 16px 14px;
  }

  .studio-footer {
    padding: 12px 14px;
  }

  .project-form-grid,
  .project-link-grid,
  .social-form-grid {
    grid-template-columns: 1fr;
  }

  .acc-meta {
    display: none;
  }
}
</style>
