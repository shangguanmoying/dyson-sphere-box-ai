<script setup lang="ts">
import {
  ArrowLeft,
  AtSign,
  Bold,
  Check,
  ChevronRight,
  CircleOff,
  Code,
  Code2,
  Columns2,
  Eraser,
  FileArchive,
  FileCode2,
  Film,
  Heading1,
  Heading2,
  Heading3,
  Heading4,
  Image as ImageIcon,
  Italic,
  Link2,
  List,
  ListOrdered,
  Minus,
  Package,
  Palette,
  Quote,
  Smile,
  Strikethrough,
  Table2,
  Type,
} from '@lucide/vue'
import {computed, nextTick, ref, watch, type Component, type CSSProperties} from 'vue'
import {
  FORUM_EMOJI_PACKS,
  filterForumEmojis,
  loadRecentForumEmojis,
  recordRecentForumEmoji,
  type ForumEmojiGroupKey,
  type ForumEmojiItem,
  type ForumEmojiPackKey,
} from '../../utils/forum-emojis'
import {
  FORUM_TEXT_BACKGROUND_LABELS,
  FORUM_TEXT_COLOR_LABELS,
  FORUM_TEXT_FONT_LABELS,
  FORUM_TEXT_GRADIENT_LABELS,
  type ForumTextStyle,
  type ForumTextStyleChange,
} from '../../utils/forum-text-style'
import {
  FORUM_SLASH_FONT_GROUPS,
  FORUM_SLASH_GROUPS,
  searchForumSlashEntries,
  splitSlashHighlight,
  type ForumSlashActionId,
  type ForumSlashCommandDef,
  type ForumSlashDisplayEntry,
  type ForumSlashSubView,
} from './forum-slash-commands'

// =============== 发帖工作台内联 `/` 快捷指令与二级子面板浮层 ===============
// 职责：紧贴编辑器光标呈现分组快捷指令、全量关键词直达检索（命令 + 颜色/渐变/底色 + 字体 + 表情），并在同一浮层内无缝切换「表情」「文字颜色与背景」「切换字体」二级面板。
// 使用：由 forum-post-editor-view.vue 绑定 ForumSlashExtension 的触发状态与键盘事件钩子。
// 边界：全部交互按钮阻止 mousedown 默认行为以保持 ProseMirror 焦点不断裂；IME 组词期间不抢占键盘；无命中项时不拦回车避免打断正常写作。

const props = withDefaults(defineProps<{
  readonly open: boolean
  readonly query: string
  readonly coords: {left: number; top: number; bottom: number}
  readonly textStyle: ForumTextStyle
  readonly imageCount: number
  readonly maxImages: number
  readonly emojiCount: number
  readonly maxEmojis: number
  readonly hasVideo: boolean
  readonly hasBlueprint: boolean
  readonly hasMod: boolean
  readonly hasSave: boolean
}>(), {
  imageCount: 0,
  maxImages: 32,
  emojiCount: 0,
  maxEmojis: 50,
  hasVideo: false,
  hasBlueprint: false,
  hasMod: false,
  hasSave: false,
})

const emit = defineEmits<{
  (event: 'command', id: ForumSlashActionId): void
  (event: 'select-emoji', emoji: ForumEmojiItem): void
  (event: 'select-style', change: ForumTextStyleChange): void
  (event: 'close'): void
}>()

const PANEL_WIDTH = 292
const EMOJI_GRID_COLS = 6

const COMMAND_ICONS: Record<ForumSlashActionId, Component> = {
  'open-emoji': Smile,
  'open-style': Palette,
  'open-font': Type,
  'clear-style': Eraser,
  'insert-image': ImageIcon,
  'insert-table': Table2,
  'insert-columns': Columns2,
  'insert-blueprint': FileCode2,
  'insert-mod': Package,
  'insert-save': FileArchive,
  'insert-video': Film,
  'insert-mention': AtSign,
  'insert-link': Link2,
  h1: Heading1,
  h2: Heading2,
  h3: Heading3,
  h4: Heading4,
  'bullet-list': List,
  'ordered-list': ListOrdered,
  blockquote: Quote,
  'code-block': Code2,
  hr: Minus,
  bold: Bold,
  italic: Italic,
  strike: Strikethrough,
  'inline-code': Code,
}

// =============== 面板视图状态与滚动容器 ===============
const listRef = ref<HTMLElement | null>(null)
const emojiGridRef = ref<HTMLElement | null>(null)
const fontListRef = ref<HTMLElement | null>(null)

const subView = ref<ForumSlashSubView | null>(null)
const subViewBaseQuery = ref('')
const activeIndex = ref(0)

// 表情二级面板状态
const emojiPack = ref<ForumEmojiPackKey>('icarus')
const emojiGroup = ref<'all' | ForumEmojiGroupKey>('all')
const recentEmojis = ref<ForumEmojiItem[]>([])
const emojiActiveIdx = ref(0)
const hoveredEmoji = ref<ForumEmojiItem | null>(null)

// 文字样式二级面板状态
const styleActiveIdx = ref(0)
const hoveredStyleLabel = ref('')

// 字族二级面板状态
const fontActiveIdx = ref(0)

const trimmedQuery = computed(() => props.query.trim())
const isSearching = computed(() => trimmedQuery.value.length > 0)
const imageLimitReached = computed(() => props.maxImages > 0 && props.imageCount >= props.maxImages)
const emojiLimitReached = computed(() => props.maxEmojis > 0 && props.emojiCount >= props.maxEmojis)

const hasActiveTextStyle = computed(() => Boolean(
  props.textStyle.color
  || props.textStyle.gradient
  || props.textStyle.background
  || props.textStyle.fontFamily,
))

// =============== 根列表：默认分组展示与直达检索 ===============
const entries = computed<ForumSlashDisplayEntry[]>(() => searchForumSlashEntries(trimmedQuery.value))

interface GroupedCommandSection {
  readonly key: string
  readonly label: string
  readonly items: ReadonlyArray<{readonly entry: ForumSlashDisplayEntry; readonly index: number}>
}

const groupedRootSections = computed<GroupedCommandSection[]>(() => {
  if (isSearching.value) return []
  const byGroup = new Map<string, Array<{entry: ForumSlashDisplayEntry; index: number}>>()
  entries.value.forEach((entry, index) => {
    if (entry.kind !== 'command') return
    const list = byGroup.get(entry.command.group) ?? []
    list.push({entry, index})
    byGroup.set(entry.command.group, list)
  })
  return FORUM_SLASH_GROUPS
    .map((group) => ({
      key: group.key,
      label: group.label,
      items: byGroup.get(group.key) ?? [],
    }))
    .filter((section) => section.items.length > 0)
})

function isEntryDisabled(entry: ForumSlashDisplayEntry): boolean {
  if (entry.kind === 'command' && entry.command.id === 'insert-image') {
    return imageLimitReached.value
  }
  return false
}

function resolveCommandTrailingHint(cmd: ForumSlashCommandDef): string {
  if (cmd.id === 'insert-image') return `${props.imageCount}/${props.maxImages}`
  if (cmd.id === 'insert-blueprint' && props.hasBlueprint) return '已附带'
  if (cmd.id === 'insert-mod' && props.hasMod) return '已附带'
  if (cmd.id === 'insert-save' && props.hasSave) return '已附带'
  if (cmd.id === 'insert-video' && props.hasVideo) return '已附带'
  if (cmd.id === 'open-font') {
    return props.textStyle.fontFamily ? FORUM_TEXT_FONT_LABELS[props.textStyle.fontFamily] : '默认黑体'
  }
  if (cmd.id === 'open-emoji' && props.maxEmojis > 0 && props.emojiCount > 0) {
    return `${props.emojiCount}/${props.maxEmojis}`
  }
  return cmd.hint ?? ''
}

// =============== 二级面板：表情子视图 ===============
const emojiSubQuery = computed(() => {
  if (subView.value !== 'emoji') return ''
  const base = subViewBaseQuery.value
  if (!base) return props.query.trim()
  if (props.query.startsWith(base)) {
    return props.query.slice(base.length).trim()
  }
  return ''
})

const activeEmojiPackMeta = computed(() => (
  FORUM_EMOJI_PACKS.find((pack) => pack.key === emojiPack.value) ?? FORUM_EMOJI_PACKS[0]
))

const displayedEmojis = computed<ForumEmojiItem[]>(() => (
  filterForumEmojis(emojiSubQuery.value, emojiPack.value, emojiGroup.value)
))

const visibleRecentEmojis = computed<ForumEmojiItem[]>(() => recentEmojis.value.slice(0, 6))
const showRecentStrip = computed(() => (
  !emojiSubQuery.value
  && emojiGroup.value === 'all'
  && visibleRecentEmojis.value.length > 0
))

const activeEmojiLabel = computed(() => (
  hoveredEmoji.value?.label
  ?? displayedEmojis.value[emojiActiveIdx.value]?.label
  ?? ''
))

// =============== 二级面板：文字颜色 / 渐变 / 背景子视图 ===============
interface SlashStyleOption {
  readonly key: string
  readonly section: 'color' | 'gradient' | 'background' | 'clear'
  readonly label: string
  readonly token?: string
  readonly change: ForumTextStyleChange
}

const colorStyleOptions: readonly SlashStyleOption[] = [
  {key: 'color:none', section: 'color', label: '默认文字颜色', change: {color: undefined, gradient: undefined}},
  ...(Object.entries(FORUM_TEXT_COLOR_LABELS) as Array<[keyof typeof FORUM_TEXT_COLOR_LABELS, string]>).map(
    ([token, label]) => ({
      key: `color:${token}`,
      section: 'color' as const,
      label,
      token,
      change: {color: token, gradient: undefined},
    }),
  ),
]

const gradientStyleOptions: readonly SlashStyleOption[] = (
  Object.entries(FORUM_TEXT_GRADIENT_LABELS) as Array<[keyof typeof FORUM_TEXT_GRADIENT_LABELS, string]>
).map(([token, label]) => ({
  key: `gradient:${token}`,
  section: 'gradient' as const,
  label,
  token,
  change: {gradient: token, color: undefined},
}))

const backgroundStyleOptions: readonly SlashStyleOption[] = [
  {key: 'bg:none', section: 'background', label: '无背景', change: {background: undefined}},
  ...(Object.entries(FORUM_TEXT_BACKGROUND_LABELS) as Array<[keyof typeof FORUM_TEXT_BACKGROUND_LABELS, string]>).map(
    ([token, label]) => ({
      key: `bg:${token}`,
      section: 'background' as const,
      label,
      token,
      change: {background: token},
    }),
  ),
]

const clearStyleOption: SlashStyleOption = {
  key: 'clear:all',
  section: 'clear',
  label: '清除文字样式',
  change: null,
}

const allStyleOptions: readonly SlashStyleOption[] = [
  ...colorStyleOptions,
  ...gradientStyleOptions,
  ...backgroundStyleOptions,
  clearStyleOption,
]

const COLOR_OFFSET = 0
const GRADIENT_OFFSET = colorStyleOptions.length
const BG_OFFSET = GRADIENT_OFFSET + gradientStyleOptions.length
const CLEAR_OFFSET = BG_OFFSET + backgroundStyleOptions.length

function isStyleOptionActive(opt: SlashStyleOption): boolean {
  if (opt.section === 'color') {
    return opt.token ? props.textStyle.color === opt.token : (!props.textStyle.color && !props.textStyle.gradient)
  }
  if (opt.section === 'gradient') {
    return props.textStyle.gradient === opt.token
  }
  if (opt.section === 'background') {
    return opt.token ? props.textStyle.background === opt.token : !props.textStyle.background
  }
  return false
}

const activeStyleFooterLabel = computed(() => (
  hoveredStyleLabel.value
  || allStyleOptions[styleActiveIdx.value]?.label
  || ''
))

// =============== 二级面板：字族子视图 ===============
const flatFontOptions: readonly ForumTextStyle['fontFamily'][] = FORUM_SLASH_FONT_GROUPS.flatMap((g) => [...g.options])

function fontGlobalIndex(font: ForumTextStyle['fontFamily']): number {
  return flatFontOptions.findIndex((item) => item === font)
}

// =============== 浮层定位（紧贴光标、边缘防溢出与自动向上翻转） ===============
const panelStyle = computed<CSSProperties>(() => {
  const vw = typeof window !== 'undefined' ? window.innerWidth : 1280
  const vh = typeof window !== 'undefined' ? window.innerHeight : 800
  const margin = 10
  const left = Math.max(margin, Math.min(props.coords.left, vw - PANEL_WIDTH - margin))
  const spaceBelow = vh - props.coords.bottom - margin
  const flipAbove = spaceBelow < 360 && props.coords.top > spaceBelow + 40
  if (flipAbove) {
    return {
      left: `${Math.round(left)}px`,
      bottom: `${Math.round(Math.max(margin, vh - props.coords.top + 6))}px`,
      width: `${PANEL_WIDTH}px`,
    }
  }
  return {
    left: `${Math.round(left)}px`,
    top: `${Math.round(Math.min(vh - 140, props.coords.bottom + 6))}px`,
    width: `${PANEL_WIDTH}px`,
  }
})

// =============== 状态同步与滚动跟随 ===============
watch(() => props.open, (open) => {
  if (!open) {
    subView.value = null
    subViewBaseQuery.value = ''
    activeIndex.value = 0
    hoveredEmoji.value = null
    hoveredStyleLabel.value = ''
    return
  }
  subView.value = null
  subViewBaseQuery.value = ''
  activeIndex.value = 0
})

watch(() => props.query, (nextQuery) => {
  if (!props.open) return
  if (subView.value) {
    // 若用户删除了进入子面板前的基础词，或正在样式/字体子面板中继续打字，则平滑回到主列表过滤。
    if (subView.value !== 'emoji' && nextQuery !== subViewBaseQuery.value) {
      subView.value = null
      subViewBaseQuery.value = ''
    } else if (subView.value === 'emoji' && subViewBaseQuery.value && !nextQuery.startsWith(subViewBaseQuery.value)) {
      subView.value = null
      subViewBaseQuery.value = ''
    }
  }
  activeIndex.value = 0
  emojiActiveIdx.value = 0
})

watch(entries, (list) => {
  if (!list.length) {
    activeIndex.value = 0
  } else if (activeIndex.value >= list.length) {
    activeIndex.value = list.length - 1
  }
})

watch(displayedEmojis, (list) => {
  if (!list.length) {
    emojiActiveIdx.value = 0
  } else if (emojiActiveIdx.value >= list.length) {
    emojiActiveIdx.value = list.length - 1
  }
})

function scrollRootItemIntoView(): void {
  void nextTick(() => {
    const container = listRef.value
    if (!container) return
    const target = container.querySelector<HTMLElement>(`[data-slash-index="${activeIndex.value}"]`)
    target?.scrollIntoView({block: 'nearest'})
  })
}

function scrollEmojiTileIntoView(): void {
  void nextTick(() => {
    const container = emojiGridRef.value
    if (!container) return
    const target = container.querySelector<HTMLElement>(`[data-emoji-idx="${emojiActiveIdx.value}"]`)
    target?.scrollIntoView({block: 'nearest'})
  })
}

function scrollFontOptionIntoView(): void {
  void nextTick(() => {
    const container = fontListRef.value
    if (!container) return
    const target = container.querySelector<HTMLElement>(`[data-font-idx="${fontActiveIdx.value}"]`)
    target?.scrollIntoView({block: 'nearest'})
  })
}

// =============== 子面板进入、返回与指令执行 ===============
function enterSubView(view: ForumSlashSubView): void {
  subView.value = view
  subViewBaseQuery.value = props.query
  if (view === 'emoji') {
    recentEmojis.value = loadRecentForumEmojis()
    emojiActiveIdx.value = 0
    hoveredEmoji.value = null
  } else if (view === 'style') {
    styleActiveIdx.value = 0
    hoveredStyleLabel.value = ''
  } else if (view === 'font') {
    const idx = fontGlobalIndex(props.textStyle.fontFamily)
    fontActiveIdx.value = idx >= 0 ? idx : 0
    scrollFontOptionIntoView()
  }
}

function leaveSubView(): void {
  subView.value = null
  subViewBaseQuery.value = ''
  hoveredEmoji.value = null
  hoveredStyleLabel.value = ''
  scrollRootItemIntoView()
}

function executeEntry(entry: ForumSlashDisplayEntry): void {
  if (isEntryDisabled(entry)) return
  if (entry.kind === 'command') {
    if (entry.command.subView) {
      enterSubView(entry.command.subView)
      return
    }
    emit('command', entry.command.id)
    return
  }
  if (entry.kind === 'emoji') {
    recentEmojis.value = recordRecentForumEmoji(entry.emoji.key)
    emit('select-emoji', entry.emoji)
    return
  }
  if (entry.kind === 'style') {
    emit('select-style', entry.change)
    return
  }
  if (entry.kind === 'font') {
    emit('select-style', {fontFamily: entry.font})
  }
}

function handleHoverRoot(entry: ForumSlashDisplayEntry, index: number): void {
  if (!isEntryDisabled(entry)) {
    activeIndex.value = index
  }
}

function handleLeaveEmoji(item: ForumEmojiItem): void {
  if (hoveredEmoji.value?.key === item.key) {
    hoveredEmoji.value = null
  }
}

function handlePickEmoji(emoji: ForumEmojiItem): void {
  recentEmojis.value = recordRecentForumEmoji(emoji.key)
  emit('select-emoji', emoji)
}

function handlePickStyle(change: ForumTextStyleChange): void {
  emit('select-style', change)
}

function handlePickFont(font: ForumTextStyle['fontFamily']): void {
  emit('select-style', {fontFamily: font})
}

function handleSelectEmojiPack(packKey: ForumEmojiPackKey): void {
  if (emojiPack.value === packKey) return
  emojiPack.value = packKey
  emojiGroup.value = 'all'
  emojiActiveIdx.value = 0
  hoveredEmoji.value = null
}

// =============== 全键盘导航分发（由 ProseMirror handleKeyDown 调用） ===============
function moveRootIndex(delta: 1 | -1): void {
  const list = entries.value
  if (!list.length) return
  let next = activeIndex.value
  for (let step = 0; step < list.length; step++) {
    next = (next + delta + list.length) % list.length
    if (!isEntryDisabled(list[next])) {
      activeIndex.value = next
      scrollRootItemIntoView()
      return
    }
  }
}

function handleEmojiSubKeyDown(event: KeyboardEvent): boolean {
  const list = displayedEmojis.value
  if (event.key === 'Escape') {
    event.preventDefault()
    leaveSubView()
    return true
  }
  if (event.key === 'Backspace' && !emojiSubQuery.value) {
    event.preventDefault()
    leaveSubView()
    return true
  }
  if (!list.length) return false
  if (event.key === 'ArrowRight') {
    event.preventDefault()
    emojiActiveIdx.value = (emojiActiveIdx.value + 1) % list.length
    hoveredEmoji.value = null
    scrollEmojiTileIntoView()
    return true
  }
  if (event.key === 'ArrowLeft') {
    event.preventDefault()
    emojiActiveIdx.value = (emojiActiveIdx.value - 1 + list.length) % list.length
    hoveredEmoji.value = null
    scrollEmojiTileIntoView()
    return true
  }
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    emojiActiveIdx.value = Math.min(list.length - 1, emojiActiveIdx.value + EMOJI_GRID_COLS)
    hoveredEmoji.value = null
    scrollEmojiTileIntoView()
    return true
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    emojiActiveIdx.value = Math.max(0, emojiActiveIdx.value - EMOJI_GRID_COLS)
    hoveredEmoji.value = null
    scrollEmojiTileIntoView()
    return true
  }
  if (event.key === 'Enter' || event.key === 'Tab') {
    const chosen = list[emojiActiveIdx.value]
    if (!chosen) return false
    event.preventDefault()
    handlePickEmoji(chosen)
    return true
  }
  return false
}

function handleStyleSubKeyDown(event: KeyboardEvent): boolean {
  const total = allStyleOptions.length
  if (event.key === 'Escape' || event.key === 'Backspace') {
    event.preventDefault()
    leaveSubView()
    return true
  }
  if (event.key === 'ArrowRight') {
    event.preventDefault()
    styleActiveIdx.value = (styleActiveIdx.value + 1) % total
    hoveredStyleLabel.value = ''
    return true
  }
  if (event.key === 'ArrowLeft') {
    event.preventDefault()
    styleActiveIdx.value = (styleActiveIdx.value - 1 + total) % total
    hoveredStyleLabel.value = ''
    return true
  }
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    if (styleActiveIdx.value < GRADIENT_OFFSET) {
      styleActiveIdx.value = Math.min(BG_OFFSET - 1, GRADIENT_OFFSET + styleActiveIdx.value)
    } else if (styleActiveIdx.value < BG_OFFSET) {
      styleActiveIdx.value = Math.min(CLEAR_OFFSET - 1, BG_OFFSET + (styleActiveIdx.value - GRADIENT_OFFSET))
    } else if (styleActiveIdx.value < CLEAR_OFFSET) {
      styleActiveIdx.value = CLEAR_OFFSET
    } else {
      styleActiveIdx.value = 0
    }
    hoveredStyleLabel.value = ''
    return true
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    if (styleActiveIdx.value === CLEAR_OFFSET) {
      styleActiveIdx.value = BG_OFFSET
    } else if (styleActiveIdx.value >= BG_OFFSET) {
      styleActiveIdx.value = Math.min(BG_OFFSET - 1, GRADIENT_OFFSET + (styleActiveIdx.value - BG_OFFSET))
    } else if (styleActiveIdx.value >= GRADIENT_OFFSET) {
      styleActiveIdx.value = styleActiveIdx.value - GRADIENT_OFFSET
    } else {
      styleActiveIdx.value = CLEAR_OFFSET
    }
    hoveredStyleLabel.value = ''
    return true
  }
  if (event.key === 'Enter' || event.key === 'Tab') {
    const chosen = allStyleOptions[styleActiveIdx.value]
    if (!chosen) return false
    event.preventDefault()
    handlePickStyle(chosen.change)
    return true
  }
  return false
}

function handleFontSubKeyDown(event: KeyboardEvent): boolean {
  const total = flatFontOptions.length
  if (event.key === 'Escape' || event.key === 'Backspace' || event.key === 'ArrowLeft') {
    event.preventDefault()
    leaveSubView()
    return true
  }
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    fontActiveIdx.value = (fontActiveIdx.value + 1) % total
    scrollFontOptionIntoView()
    return true
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    fontActiveIdx.value = (fontActiveIdx.value - 1 + total) % total
    scrollFontOptionIntoView()
    return true
  }
  if (event.key === 'Enter' || event.key === 'Tab') {
    event.preventDefault()
    handlePickFont(flatFontOptions[fontActiveIdx.value])
    return true
  }
  return false
}

function handleKeyDown(event: KeyboardEvent): boolean {
  if (!props.open) return false

  if (subView.value === 'emoji') return handleEmojiSubKeyDown(event)
  if (subView.value === 'style') return handleStyleSubKeyDown(event)
  if (subView.value === 'font') return handleFontSubKeyDown(event)

  const list = entries.value
  if (event.key === 'ArrowDown') {
    if (!list.length) return false
    event.preventDefault()
    moveRootIndex(1)
    return true
  }
  if (event.key === 'ArrowUp') {
    if (!list.length) return false
    event.preventDefault()
    moveRootIndex(-1)
    return true
  }
  if (event.key === 'ArrowRight') {
    const chosen = list[activeIndex.value]
    if (chosen?.kind === 'command' && chosen.command.subView) {
      event.preventDefault()
      enterSubView(chosen.command.subView)
      return true
    }
    return false
  }
  if (event.key === 'Enter' || event.key === 'Tab') {
    const chosen = list[activeIndex.value]
    if (!chosen || isEntryDisabled(chosen)) return false
    event.preventDefault()
    executeEntry(chosen)
    return true
  }
  // 根视图下按 Escape 交回 ForumSlashExtension 记录 dismissedFrom，保证保留原 `/` 且不再反复弹出。
  return false
}

defineExpose({handleKeyDown})
</script>

<template>
  <!-- ~ 正文 `/` 快捷指令浮层（主列表 + 表情 / 样式 / 字族三级内联子面板） -->
  <!-- * 说明：复刻日夜深空统一细线指令面板视觉语言，锚定光标并保持固定宽度，子面板切换无跳动 -->
  <!-- * 交互：支持 ↑/↓/←/→/Enter/Tab/Esc 全键盘操作与鼠标点选；全部控件 mousedown.prevent 防止编辑器失焦 -->
  <!-- * 依赖：ForumSlashExtension、forum-slash-commands、forum-emojis 与 forum-text-style 协议样式 -->
  <!-- * 边界：仅发帖工作台可视化模式启用；无匹配项时放行回车不阻断正常写作；超出底边自动向上翻转 -->
  <Teleport to="body">
    <div
      v-if="open"
      class="forum-slash-menu"
      :style="panelStyle"
      role="dialog"
      aria-label="快捷指令菜单"
      @mousedown.prevent
    >
      <!-- ~ 顶部上下文栏（根视图状态 / 子面板返回头） -->
      <div class="slash-head">
        <template v-if="subView">
          <button
            type="button"
            class="slash-back-btn"
            aria-label="返回快捷指令列表"
            @click="leaveSubView"
          >
            <ArrowLeft :size="12" :stroke-width="2.1" />
            <span>
              {{ subView === 'emoji' ? '社区表情' : subView === 'style' ? '文字颜色与背景' : '切换字体' }}
            </span>
          </button>
          <span
            v-if="subView === 'emoji' && maxEmojis > 0"
            class="slash-head-meta type-mono"
            :class="{'is-over': emojiLimitReached}"
          >
            {{ emojiCount }}/{{ maxEmojis }}
          </span>
          <span v-else class="slash-head-meta">Esc 返回</span>
        </template>

        <template v-else>
          <span class="slash-head-title">
            <span class="slash-mark type-mono">/</span>
            <span v-if="isSearching" class="slash-query-echo type-mono">{{ trimmedQuery }}</span>
            <span v-else>快捷指令</span>
          </span>
          <span v-if="isSearching && entries.length > 0" class="slash-head-meta type-mono">
            {{ entries.length }} 项
          </span>
          <span v-else class="slash-head-meta">输入筛选</span>
        </template>
      </div>

      <!-- ~ 主视图：命令分组列表 / 跨维度关键词直达结果 -->
      <div
        v-if="!subView"
        ref="listRef"
        class="slash-list-viewport"
        role="listbox"
        aria-label="快捷指令列表"
      >
        <div v-if="!entries.length" class="slash-empty">
          <span>未找到与「{{ trimmedQuery }}」匹配的指令</span>
          <span class="slash-empty-sub">按空格或 Esc 继续输入普通文本</span>
        </div>

        <!-- 默认态：按 4 组清晰排布 -->
        <template v-else-if="!isSearching">
          <section v-for="section in groupedRootSections" :key="section.key" class="slash-group">
            <div class="slash-group-label">{{ section.label }}</div>
            <button
              v-for="{entry, index} in section.items"
              :key="entry.key"
              type="button"
              role="option"
              :data-slash-index="index"
              :aria-selected="index === activeIndex"
              :disabled="isEntryDisabled(entry)"
              class="slash-row"
              :class="{
                'is-active': index === activeIndex,
                'is-disabled': isEntryDisabled(entry),
              }"
              @mouseenter="handleHoverRoot(entry, index)"
              @click="executeEntry(entry)"
            >
              <template v-if="entry.kind === 'command'">
                <span class="slash-row-icon" aria-hidden="true">
                  <component :is="COMMAND_ICONS[entry.command.id]" :size="14" :stroke-width="1.9" />
                </span>
                <span class="slash-row-label">{{ entry.command.label }}</span>
                <span class="slash-row-trail">
                  <span
                    v-if="entry.command.id === 'open-style' && (textStyle.color || textStyle.gradient)"
                    class="slash-live-dot"
                    :data-forum-color="textStyle.color"
                    :data-forum-gradient="textStyle.gradient"
                    aria-hidden="true"
                  />
                  <span
                    v-else-if="entry.command.id === 'clear-style' && hasActiveTextStyle"
                    class="slash-status-tag"
                  >
                    已启用
                  </span>
                  <span v-if="resolveCommandTrailingHint(entry.command)" class="slash-row-hint type-mono">
                    {{ resolveCommandTrailingHint(entry.command) }}
                  </span>
                  <ChevronRight v-if="entry.command.subView" :size="13" class="slash-row-chevron" aria-hidden="true" />
                </span>
              </template>
            </button>
          </section>
        </template>

        <!-- 检索态：合并排序直达（指令 + 色板 + 字体 + 表情） -->
        <template v-else>
          <button
            v-for="(entry, index) in entries"
            :key="entry.key"
            type="button"
            role="option"
            :data-slash-index="index"
            :aria-selected="index === activeIndex"
            :disabled="isEntryDisabled(entry)"
            class="slash-row"
            :class="{
              'is-active': index === activeIndex,
              'is-disabled': isEntryDisabled(entry),
            }"
            @mouseenter="handleHoverRoot(entry, index)"
            @click="executeEntry(entry)"
          >
            <!-- 1. 标准指令命中 -->
            <template v-if="entry.kind === 'command'">
              <span class="slash-row-icon" aria-hidden="true">
                <component :is="COMMAND_ICONS[entry.command.id]" :size="14" :stroke-width="1.9" />
              </span>
              <span class="slash-row-label">
                <template v-for="(seg, segIdx) in splitSlashHighlight(entry.command.label, trimmedQuery)" :key="segIdx">
                  <mark v-if="seg.matched" class="slash-mark-hit">{{ seg.text }}</mark>
                  <template v-else>{{ seg.text }}</template>
                </template>
              </span>
              <span class="slash-row-trail">
                <span v-if="resolveCommandTrailingHint(entry.command)" class="slash-row-hint type-mono">
                  {{ resolveCommandTrailingHint(entry.command) }}
                </span>
                <ChevronRight v-if="entry.command.subView" :size="13" class="slash-row-chevron" aria-hidden="true" />
              </span>
            </template>

            <!-- 2. 颜色 / 渐变 / 底色直达命中 -->
            <template v-else-if="entry.kind === 'style'">
              <span class="slash-row-icon" aria-hidden="true">
                <span
                  v-if="entry.styleKind === 'color'"
                  class="slash-sample-dot"
                  :data-forum-color="entry.tokenKey"
                />
                <span
                  v-else-if="entry.styleKind === 'gradient'"
                  class="forum-text-style-gradient slash-sample-grad"
                  :data-forum-gradient="entry.tokenKey"
                >
                  A
                </span>
                <span
                  v-else
                  class="slash-sample-bg"
                  :data-forum-bg="entry.tokenKey"
                />
              </span>
              <span class="slash-row-label">
                <template v-for="(seg, segIdx) in splitSlashHighlight(entry.label, trimmedQuery)" :key="segIdx">
                  <mark v-if="seg.matched" class="slash-mark-hit">{{ seg.text }}</mark>
                  <template v-else>{{ seg.text }}</template>
                </template>
              </span>
              <span class="slash-row-trail">
                <span class="slash-row-hint">{{ entry.categoryLabel }}</span>
              </span>
            </template>

            <!-- 3. 字族直达命中 -->
            <template v-else-if="entry.kind === 'font'">
              <span class="slash-row-icon slash-font-glyph" :data-forum-font="entry.font" aria-hidden="true">Aa</span>
              <span class="slash-row-label" :data-forum-font="entry.font">
                <template v-for="(seg, segIdx) in splitSlashHighlight(entry.label, trimmedQuery)" :key="segIdx">
                  <mark v-if="seg.matched" class="slash-mark-hit">{{ seg.text }}</mark>
                  <template v-else>{{ seg.text }}</template>
                </template>
              </span>
              <span class="slash-row-trail">
                <span class="slash-row-hint">字体</span>
              </span>
            </template>

            <!-- 4. 社区表情直达命中 -->
            <template v-else>
              <span class="slash-row-icon" aria-hidden="true">
                <img :src="entry.emoji.src" :alt="entry.emoji.label" class="slash-emoji-thumb" draggable="false" />
              </span>
              <span class="slash-row-label">
                <template v-for="(seg, segIdx) in splitSlashHighlight(entry.emoji.label, trimmedQuery)" :key="segIdx">
                  <mark v-if="seg.matched" class="slash-mark-hit">{{ seg.text }}</mark>
                  <template v-else>{{ seg.text }}</template>
                </template>
              </span>
              <span class="slash-row-trail">
                <span class="slash-row-hint">{{ entry.emoji.pack === 'icarus' ? '伊卡洛斯' : '黑雾' }}</span>
              </span>
            </template>
          </button>
        </template>
      </div>

      <!-- ~ 二级面板 1：社区表情选择网格 -->
      <template v-else-if="subView === 'emoji'">
        <div v-if="!emojiSubQuery" class="slash-emoji-tabs" role="tablist" aria-label="表情分组">
          <button
            v-for="tab in activeEmojiPackMeta.groups"
            :key="`${emojiPack}-${tab.key}`"
            type="button"
            role="tab"
            class="slash-emoji-tab"
            :class="{'is-active': emojiGroup === tab.key}"
            :aria-selected="emojiGroup === tab.key"
            @click="emojiGroup = tab.key; emojiActiveIdx = 0"
          >
            {{ tab.label }}
          </button>
        </div>
        <div v-else class="slash-sub-search-bar">
          <span>筛选「{{ emojiSubQuery }}」· 命中 {{ displayedEmojis.length }} 项</span>
        </div>

        <div v-if="showRecentStrip" class="slash-recent-bar">
          <span class="slash-recent-tag">最近</span>
          <div class="slash-recent-list">
            <button
              v-for="item in visibleRecentEmojis"
              :key="`recent-${item.key}`"
              type="button"
              class="slash-recent-btn"
              :aria-label="`插入表情 ${item.label}`"
              @mouseenter="hoveredEmoji = item"
              @mouseleave="handleLeaveEmoji(item)"
              @click="handlePickEmoji(item)"
            >
              <img :src="item.src" :alt="item.label" class="slash-recent-img" draggable="false" />
            </button>
          </div>
        </div>

        <div ref="emojiGridRef" class="slash-emoji-viewport">
          <div v-if="displayedEmojis.length > 0" class="slash-emoji-grid">
            <button
              v-for="(item, idx) in displayedEmojis"
              :key="item.key"
              type="button"
              :data-emoji-idx="idx"
              class="slash-emoji-tile"
              :class="{'is-active': idx === emojiActiveIdx}"
              :aria-label="`插入表情 ${item.label}`"
              @mouseenter="emojiActiveIdx = idx; hoveredEmoji = item"
              @mouseleave="handleLeaveEmoji(item)"
              @click="handlePickEmoji(item)"
            >
              <img :src="item.src" :alt="item.label" class="slash-emoji-img" loading="lazy" draggable="false" />
            </button>
          </div>
          <div v-else class="slash-empty">
            <span>未找到匹配的社区表情</span>
          </div>
        </div>

        <div class="slash-emoji-dock">
          <div class="slash-pack-tabs" role="tablist" aria-label="表情套系">
            <button
              v-for="pack in FORUM_EMOJI_PACKS"
              :key="pack.key"
              type="button"
              role="tab"
              class="slash-pack-btn"
              :class="{'is-active': !emojiSubQuery && emojiPack === pack.key}"
              :aria-selected="!emojiSubQuery && emojiPack === pack.key"
              @click="handleSelectEmojiPack(pack.key)"
            >
              <img :src="pack.iconSrc" :alt="pack.name" class="slash-pack-icon" draggable="false" />
              <span>{{ pack.name }}</span>
            </button>
          </div>
          <span class="slash-dock-label">{{ activeEmojiLabel || '继续打字可筛选' }}</span>
        </div>
      </template>

      <!-- ~ 二级面板 2：文字颜色 / 渐变 / 字体背景色板 -->
      <template v-else-if="subView === 'style'">
        <div class="slash-style-pane">
          <section class="slash-swatch-section" aria-label="文字颜色">
            <p class="slash-swatch-heading">文字颜色</p>
            <div class="slash-swatch-row">
              <button
                v-for="(opt, idx) in colorStyleOptions"
                :key="opt.key"
                type="button"
                class="slash-swatch"
                :class="{'is-focused': styleActiveIdx === COLOR_OFFSET + idx}"
                :aria-pressed="isStyleOptionActive(opt)"
                :title="opt.label"
                :aria-label="opt.label"
                @mouseenter="styleActiveIdx = COLOR_OFFSET + idx; hoveredStyleLabel = opt.label"
                @mouseleave="hoveredStyleLabel = ''"
                @click="handlePickStyle(opt.change)"
              >
                <CircleOff v-if="!opt.token" :size="13" />
                <span v-else class="slash-color-sample" :data-forum-color="opt.token" />
              </button>
            </div>
          </section>

          <section class="slash-swatch-section" aria-label="渐变文字">
            <p class="slash-swatch-heading">渐变文字</p>
            <div class="slash-swatch-row">
              <button
                v-for="(opt, idx) in gradientStyleOptions"
                :key="opt.key"
                type="button"
                class="slash-swatch"
                :class="{'is-focused': styleActiveIdx === GRADIENT_OFFSET + idx}"
                :aria-pressed="isStyleOptionActive(opt)"
                :title="opt.label"
                :aria-label="opt.label"
                @mouseenter="styleActiveIdx = GRADIENT_OFFSET + idx; hoveredStyleLabel = opt.label"
                @mouseleave="hoveredStyleLabel = ''"
                @click="handlePickStyle(opt.change)"
              >
                <span class="forum-text-style-gradient slash-grad-sample" :data-forum-gradient="opt.token">A</span>
              </button>
            </div>
          </section>

          <section class="slash-swatch-section" aria-label="字体背景">
            <p class="slash-swatch-heading">字体背景</p>
            <div class="slash-swatch-row">
              <button
                v-for="(opt, idx) in backgroundStyleOptions"
                :key="opt.key"
                type="button"
                class="slash-swatch"
                :class="{'is-focused': styleActiveIdx === BG_OFFSET + idx}"
                :aria-pressed="isStyleOptionActive(opt)"
                :title="opt.label"
                :aria-label="opt.label"
                @mouseenter="styleActiveIdx = BG_OFFSET + idx; hoveredStyleLabel = opt.label"
                @mouseleave="hoveredStyleLabel = ''"
                @click="handlePickStyle(opt.change)"
              >
                <CircleOff v-if="!opt.token" :size="13" />
                <span v-else class="slash-bg-sample" :data-forum-bg="opt.token" />
              </button>
            </div>
          </section>

          <button
            type="button"
            class="slash-style-clear"
            :class="{'is-focused': styleActiveIdx === CLEAR_OFFSET}"
            @mouseenter="styleActiveIdx = CLEAR_OFFSET; hoveredStyleLabel = clearStyleOption.label"
            @mouseleave="hoveredStyleLabel = ''"
            @click="handlePickStyle(null)"
          >
            <Eraser :size="13" />
            <span>清除文字样式</span>
          </button>
        </div>
      </template>

      <!-- ~ 二级面板 3：协议字族实时预览列表 -->
      <template v-else>
        <div ref="fontListRef" class="slash-list-viewport slash-font-viewport" role="listbox" aria-label="选择字体">
          <section v-for="group in FORUM_SLASH_FONT_GROUPS" :key="group.label" class="slash-group">
            <div class="slash-group-label">{{ group.label }}</div>
            <button
              v-for="font in group.options"
              :key="font ?? 'default'"
              type="button"
              role="option"
              :data-font-idx="fontGlobalIndex(font)"
              :aria-selected="textStyle.fontFamily === font"
              class="slash-row slash-font-row"
              :class="{'is-active': fontActiveIdx === fontGlobalIndex(font)}"
              @mouseenter="fontActiveIdx = fontGlobalIndex(font)"
              @click="handlePickFont(font)"
            >
              <span class="slash-font-preview" :data-forum-font="font">
                <span>{{ font ? FORUM_TEXT_FONT_LABELS[font] : '默认黑体' }}</span>
                <span class="slash-font-latin" aria-hidden="true">Aa</span>
              </span>
              <span class="slash-font-check-slot" aria-hidden="true">
                <Check v-if="textStyle.fontFamily === font" :size="13" class="slash-font-check" />
              </span>
            </button>
          </section>
        </div>
      </template>

      <!-- ~ 底部轻量快捷键提示栏（表情子视图已有独立底栏故跳过） -->
      <div v-if="subView !== 'emoji'" class="slash-foot">
        <template v-if="subView === 'style'">
          <span class="slash-foot-label">{{ activeStyleFooterLabel || '选中后对后续输入生效' }}</span>
          <span class="slash-foot-keys">
            <kbd>Enter</kbd>应用
          </span>
        </template>
        <template v-else-if="subView === 'font'">
          <span class="slash-foot-label">对后续输入正文生效</span>
          <span class="slash-foot-keys">
            <kbd>↑</kbd><kbd>↓</kbd>选 <kbd>Enter</kbd>用
          </span>
        </template>
        <template v-else>
          <span class="slash-foot-keys">
            <span><kbd>↑</kbd><kbd>↓</kbd>选择</span>
            <span><kbd>Enter</kbd>执行</span>
            <span><kbd>Esc</kbd>关闭</span>
          </span>
        </template>
      </div>
    </div>
  </Teleport>
</template>

<style scoped lang="scss">
.forum-slash-menu {
  position: fixed;
  z-index: 2620;
  display: flex;
  flex-direction: column;
  border-radius: 6px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  box-shadow: 0 10px 28px rgb(0 0 0 / 0.14), 0 1px 3px rgb(0 0 0 / 0.06);
  overflow: hidden;
  user-select: none;
}

:root[data-theme='dark'] .forum-slash-menu {
  box-shadow: 0 14px 36px rgb(0 0 0 / 0.54), 0 1px 4px rgb(0 0 0 / 0.24);
}

// =============== 顶部上下文栏 ===============
.slash-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 30px;
  padding: 0 10px;
  border-bottom: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  flex-shrink: 0;
}

.slash-head-title {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ds-text-secondary);
}

.slash-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border-radius: 3px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-brand);
  font-size: 11px;
  font-weight: 700;
  line-height: 1;
}

.slash-query-echo {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--ds-text-primary);
  font-size: 11.5px;
}

.slash-back-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 6px 2px 2px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-primary);
  font: inherit;
  font-size: 11.5px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 110ms ease, color 110ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-brand);
  }
}

.slash-head-meta {
  flex-shrink: 0;
  font-size: 10.5px;
  color: var(--ds-text-muted);
  font-variant-numeric: tabular-nums;

  &.is-over {
    color: var(--ds-error);
    font-weight: 600;
  }
}

// =============== 主列表与字族滚动视口 ===============
.slash-list-viewport {
  max-height: 344px;
  overflow-y: auto;
  overflow-x: hidden;
  overscroll-behavior: contain;
  padding: 4px;
  scrollbar-width: thin;
  scrollbar-color: var(--ds-border-default) transparent;

  &::-webkit-scrollbar {
    width: 4px;
  }

  &::-webkit-scrollbar-track {
    background: transparent;
  }

  &::-webkit-scrollbar-thumb {
    background: var(--ds-border-default);
    border-radius: 999px;
  }
}

.slash-font-viewport {
  max-height: 276px;
}

.slash-group + .slash-group {
  margin-top: 4px;
  padding-top: 4px;
  border-top: 1px solid var(--ds-border-subtle);
}

.slash-group-label {
  padding: 3px 8px 3px;
  font-size: 10.5px;
  font-weight: 600;
  color: var(--ds-text-muted);
  letter-spacing: 0.02em;
}

.slash-row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  height: 31px;
  padding: 0 8px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-primary);
  text-align: left;
  font: inherit;
  cursor: pointer;
  transition: background-color 85ms ease, color 85ms ease;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
  }

  &.is-active:not(:disabled) {
    background: var(--ds-active-bg);

    .slash-row-icon {
      color: var(--ds-brand);
    }

    .slash-row-chevron {
      color: var(--ds-text-primary);
    }
  }

  &.is-disabled,
  &:disabled {
    opacity: 0.44;
    cursor: not-allowed;
  }
}

.slash-row-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  flex-shrink: 0;
  color: var(--ds-text-secondary);
}

.slash-row-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12.5px;
  font-weight: 500;
  line-height: 1.35;
}

.slash-mark-hit {
  padding: 0;
  background: transparent;
  color: var(--ds-brand);
  font-weight: 700;
}

.slash-row-trail {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex-shrink: 0;
  margin-left: auto;
}

.slash-row-hint {
  font-size: 11px;
  color: var(--ds-text-muted);
  font-variant-numeric: tabular-nums;
}

.slash-status-tag {
  font-size: 10.5px;
  color: var(--ds-text-secondary);
}

.slash-row-chevron {
  color: var(--ds-text-muted);
}

.slash-live-dot {
  width: 10px;
  height: 10px;
  border-radius: 2px;
  background: var(--forum-text-gradient, var(--forum-text-color, currentColor));
  border: 1px solid var(--ds-border-default);
}

.slash-sample-dot,
.slash-sample-bg {
  width: 13px;
  height: 13px;
  border-radius: 2px;
}

.slash-sample-dot {
  background-color: var(--forum-text-color);
}

.slash-sample-bg {
  background-color: var(--forum-text-bg);
  border: 1px solid var(--ds-border-default);
}

.slash-sample-grad {
  font-size: 13.5px;
  font-weight: 700;
  line-height: 1;
}

.slash-font-glyph {
  font-size: 12px;
  font-weight: 600;
}

.slash-emoji-thumb {
  width: 18px;
  height: 18px;
  object-fit: contain;
  display: block;
}

.slash-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  padding: 20px 12px;
  font-size: 12px;
  color: var(--ds-text-secondary);
  text-align: center;
}

.slash-empty-sub {
  font-size: 11px;
  color: var(--ds-text-muted);
}

// =============== 二级面板 1：表情网格（与表情选择器统一节奏） ===============
.slash-emoji-tabs {
  display: flex;
  align-items: stretch;
  gap: 2px;
  height: 26px;
  padding: 0 8px;
  border-bottom: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
}

.slash-emoji-tab {
  position: relative;
  flex: 1;
  min-width: 0;
  padding: 0 2px;
  border: none;
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 11px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
  transition: color 120ms ease;

  &:hover {
    color: var(--ds-text-primary);
  }

  &.is-active {
    color: var(--ds-brand);
    font-weight: 600;

    &::after {
      content: '';
      position: absolute;
      left: 20%;
      right: 20%;
      bottom: 0;
      height: 1.5px;
      border-radius: 1px;
      background: var(--ds-brand);
    }
  }
}

.slash-sub-search-bar {
  display: flex;
  align-items: center;
  height: 24px;
  padding: 0 10px;
  border-bottom: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  font-size: 10.5px;
  color: var(--ds-text-muted);
}

.slash-recent-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 8px;
  border-bottom: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
}

.slash-recent-tag {
  flex-shrink: 0;
  font-size: 10px;
  color: var(--ds-text-muted);
  padding-left: 2px;
}

.slash-recent-list {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 2px;
}

.slash-recent-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 26px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  cursor: pointer;
  transition: background-color 100ms ease;

  &:hover {
    background: var(--ds-hover-bg);
  }
}

.slash-recent-img {
  width: 21px;
  height: 21px;
  object-fit: contain;
  display: block;
}

.slash-emoji-viewport {
  max-height: 184px;
  overflow-y: auto;
  overflow-x: hidden;
  padding: 6px 6px 6px 8px;
  scrollbar-width: thin;
  scrollbar-color: var(--ds-border-default) transparent;

  &::-webkit-scrollbar {
    width: 4px;
  }

  &::-webkit-scrollbar-track {
    background: transparent;
  }

  &::-webkit-scrollbar-thumb {
    background: var(--ds-border-default);
    border-radius: 999px;
  }
}

.slash-emoji-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 3px;
}

.slash-emoji-tile {
  display: flex;
  align-items: center;
  justify-content: center;
  aspect-ratio: 1;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  cursor: pointer;
  transition: background-color 100ms ease, border-color 100ms ease;

  &:hover,
  &.is-active {
    background: var(--ds-active-bg);
    border-color: var(--ds-border-default);

    .slash-emoji-img {
      transform: scale(1.12);
    }
  }
}

.slash-emoji-img {
  width: 30px;
  height: 30px;
  object-fit: contain;
  display: block;
  transition: transform 130ms cubic-bezier(0.23, 1, 0.32, 1);
}

.slash-emoji-dock {
  display: flex;
  align-items: stretch;
  justify-content: space-between;
  gap: 6px;
  height: 30px;
  padding: 0 8px 0 4px;
  border-top: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
}

.slash-pack-tabs {
  display: flex;
  align-items: stretch;
  gap: 2px;
}

.slash-pack-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0 7px;
  border: none;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 11px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color 110ms ease, color 110ms ease;

  &:hover {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &.is-active {
    background: var(--ds-bg-panel-elevated);
    color: var(--ds-brand);
    font-weight: 600;
  }
}

.slash-pack-icon {
  width: 14px;
  height: 14px;
  object-fit: contain;
  display: block;
}

.slash-dock-label {
  display: inline-flex;
  align-items: center;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11px;
  color: var(--ds-text-muted);
}

// =============== 二级面板 2：文字颜色 / 渐变 / 背景色板 ===============
.slash-style-pane {
  padding: 10px 10px 8px;
}

.slash-swatch-section + .slash-swatch-section {
  margin-top: 10px;
}

.slash-swatch-heading {
  margin: 0 0 5px 2px;
  font-size: 11px;
  font-weight: 600;
  color: var(--ds-text-muted);
}

.slash-swatch-row {
  display: flex;
  flex-wrap: wrap;
  gap: 3px;
}

.slash-swatch {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  cursor: pointer;
  transition: background-color 100ms ease, border-color 100ms ease;

  &:hover,
  &.is-focused {
    background: var(--ds-hover-bg);
    border-color: var(--ds-border-strong);
  }

  &[aria-pressed='true'] {
    border-color: var(--ds-brand);
    background: var(--ds-active-bg);
  }
}

.slash-color-sample,
.slash-bg-sample {
  width: 14px;
  height: 14px;
  border-radius: 2px;
}

.slash-color-sample {
  background-color: var(--forum-text-color);
}

.slash-bg-sample {
  background-color: var(--forum-text-bg);
  border: 1px solid var(--ds-border-default);
}

.slash-grad-sample {
  font-size: 14.5px;
  font-weight: 700;
  line-height: 1;
}

.slash-style-clear {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  margin-top: 10px;
  padding: 6px 6px 4px;
  border: none;
  border-top: 1px solid var(--ds-border-subtle);
  border-radius: 0 0 4px 4px;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12px;
  text-align: left;
  cursor: pointer;
  transition: background-color 100ms ease, color 100ms ease;

  &:hover,
  &.is-focused {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }
}

// =============== 二级面板 3：字族列表 ===============
.slash-font-row {
  justify-content: space-between;
}

.slash-font-preview {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  font-size: 13px;
}

.slash-font-latin {
  font-size: 12px;
  color: var(--ds-text-muted);
}

.slash-font-check-slot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  flex-shrink: 0;
}

.slash-font-check {
  color: var(--ds-brand);
}

// =============== 底部快捷键提示条 ===============
.slash-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 26px;
  padding: 0 10px;
  border-top: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  font-size: 10.5px;
  color: var(--ds-text-muted);
  flex-shrink: 0;
}

.slash-foot-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.slash-foot-keys {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;

  > span {
    display: inline-flex;
    align-items: center;
    gap: 3px;
  }

  kbd {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 16px;
    height: 15px;
    padding: 0 4px;
    border: 1px solid var(--ds-border-default);
    border-radius: 3px;
    background: var(--ds-bg-panel-elevated);
    color: var(--ds-text-secondary);
    font-family: var(--ds-font-mono);
    font-size: 9.5px;
    line-height: 1;
  }
}
</style>
