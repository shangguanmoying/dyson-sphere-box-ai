<script setup lang="ts">
import {
  AlertCircle,
  ChevronDown,
  ChevronUp,
  Loader2,
  RefreshCw,
  X,
} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import {accountUser, defaultAvatarUrl, resolveAvatarUrl} from '../../pages/services/account'
import {serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import type {
  ForumMyTitleCenter,
  ForumMyTitleItem,
  ForumTitleBadge as ForumTitleBadgeData,
} from '../../types/forum'
import {resolveBannerImageUrl} from '../../utils/community'
import UserTitleBadge from '../common/user-title-badge.vue'
import {useForumAuthor} from '../../services/forum-repository'
import {useForumAuthorCover} from '../../composables/forum/useForumAuthorCover'

// =============== 静谧分栏头衔陈列室（方案 A） ===============
// 说明：采用「左固定名片预览舞台 + 右极简无框索引列表」的分栏架构，左侧专注呈现封面、叙事与铭刻日期，右侧仅展示已解锁头衔并直接支持一键切换佩戴，等级星轨与经验规则通过顶栏悬浮弹窗按需展开，不挤压列表空间。
// 交互：单击右侧已解锁条目或使用方向键在左侧实时试戴；点击行右侧「切换」按钮、双击条目或按回车即时佩戴；点击顶栏等级条以悬浮弹窗查看 6 级星轨与经验规则。
// 边界：预览优先显示本人横幅，横幅和头衔底图都不可用时显示星轨背景；旧版服务端返回 unsupported 时展示温和兼容提示；窄屏下平滑折叠为单栏。

type TitleTabKey = 'all' | 'level' | 'achievement' | 'honor'

const props = withDefaults(defineProps<{
  readonly show: boolean
  readonly center: ForumMyTitleCenter | null
  readonly loading: boolean
  readonly error: string
  readonly unsupported?: boolean
  readonly equippingCode: string | null
  readonly displayName: string
  readonly avatarSource?: string
}>(), {
  unsupported: false,
  avatarSource: '',
})

const emit = defineEmits<{
  (event: 'update:show', value: boolean): void
  (event: 'refresh'): void
  (event: 'equip', titleCode: string): void
}>()

const activeTab = ref<TitleTabKey>('all')
const inspectedCode = ref<string>('')
const growthExpanded = ref(false)
const avatarFailed = ref(false)
const failedCovers = ref<Record<string, boolean>>({})

watch(() => props.avatarSource, () => {
  avatarFailed.value = false
})

const allItems = computed<ForumMyTitleItem[]>(() => props.center?.items ?? [])
// 陈列列表仅展示已解锁头衔；allItems 仍保留给顶栏收集总数与 6 级成长轨检视。
const unlockedItems = computed<ForumMyTitleItem[]>(() => allItems.value.filter((item) => item.unlocked))

watch(
  () => [props.show, props.center?.equippedTitleCode, unlockedItems.value.length] as const,
  ([open, equippedCode]) => {
    if (!open) return
    if (!inspectedCode.value || !allItems.value.some((item) => item.code === inspectedCode.value)) {
      inspectedCode.value = equippedCode || unlockedItems.value[0]?.code || allItems.value[0]?.code || ''
    }
  },
  {immediate: true},
)

watch(() => props.show, (open) => {
  if (open) {
    activeTab.value = 'all'
    growthExpanded.value = false
    failedCovers.value = {}
    inspectedCode.value = props.center?.equippedTitleCode || unlockedItems.value[0]?.code || allItems.value[0]?.code || ''
  }
})

watch(() => props.center?.equippedTitleCode, (nextCode, prevCode) => {
  if (props.show && nextCode && nextCode !== prevCode && prevCode) {
    inspectedCode.value = nextCode
  }
})

const resolvedAvatar = computed(() => {
  if (avatarFailed.value || !props.avatarSource) return defaultAvatarUrl
  return resolveAvatarUrl(props.avatarSource, serverEffectiveAddress.value, serverAddressReady.value) || defaultAvatarUrl
})

const unlockedHonorItems = computed(() => (
  unlockedItems.value.filter((item) => item.category === 'sponsor' || item.category === 'official' || item.category === 'custom')
))

const levelItems = computed(() => (
  allItems.value
    .filter((item) => item.category === 'level')
    .sort((a, b) => a.sort - b.sort)
))

const tabs = computed<Array<{key: TitleTabKey; label: string; count: number}>>(() => {
  const list: Array<{key: TitleTabKey; label: string; count: number}> = [
    {key: 'all', label: '全部', count: unlockedItems.value.length},
  ]
  if (unlockedHonorItems.value.length > 0) {
    list.push({key: 'honor', label: '荣耀', count: unlockedHonorItems.value.length})
  }
  list.push(
    {key: 'achievement', label: '成就', count: unlockedItems.value.filter((item) => item.category === 'achievement').length},
    {key: 'level', label: '等级', count: unlockedItems.value.filter((item) => item.category === 'level').length},
  )
  return list
})

watch(tabs, (list) => {
  if (!list.some((tab) => tab.key === activeTab.value)) {
    activeTab.value = 'all'
  }
})

const filteredItems = computed<ForumMyTitleItem[]>(() => {
  const source = unlockedItems.value.filter((item) => {
    if (activeTab.value === 'all') return true
    if (activeTab.value === 'honor') {
      return item.category === 'sponsor' || item.category === 'official' || item.category === 'custom'
    }
    return item.category === activeTab.value
  })
  return [...source].sort((a, b) => {
    if (a.equipped !== b.equipped) return a.equipped ? -1 : 1
    return a.sort - b.sort
  })
})

const unlockedCount = computed(() => unlockedItems.value.length)

// =============== 左侧舞台检视对象与封面解析 ===============
const inspectedItem = computed<ForumMyTitleItem | null>(() => (
  allItems.value.find((item) => item.code === inspectedCode.value)
  ?? unlockedItems.value.find((item) => item.equipped)
  ?? unlockedItems.value[0]
  ?? allItems.value[0]
  ?? null
))

function resolveTitleCover(code: string, rawCover?: string): string {
  if (!rawCover || failedCovers.value[code]) return ''
  return resolveBannerImageUrl(rawCover, serverEffectiveAddress.value, serverAddressReady.value)
}

function handleCoverError(code: string): void {
  failedCovers.value = {...failedCovers.value, [code]: true}
}

const {profile: ownProfile} = useForumAuthor(() => props.show ? accountUser.value?.ID : undefined)
const {coverUrl: stageCoverUrl, onError: onStageCoverError} = useForumAuthorCover(
  () => accountUser.value?.ID,
  () => ownProfile.value?.banner,
  () => inspectedItem.value?.coverImage,
)

const stageBadge = computed<ForumTitleBadgeData | null>(() => {
  const item = inspectedItem.value
  if (item) {
    return {
      code: item.code,
      name: item.name,
      category: item.category,
      style: item.style,
      icon: item.icon,
      description: item.description,
      grantedAt: item.grantedAt,
      coverImage: item.coverImage,
      ornamentImage: item.ornamentImage,
      ornamentPosition: item.ornamentPosition,
    }
  }
  return props.center?.equippedTitle ?? null
})

const stageToneClass = computed(() => {
  const style = stageBadge.value?.style || 'basic'
  if (style === 'advanced' || style === 'rare' || style === 'sponsor' || style === 'official') {
    return `tone-${style}`
  }
  return 'tone-basic'
})

// =============== 等级进度与渐进披露计算 ===============
const levelProgressPercent = computed(() => {
  const lv = props.center?.level
  if (!lv) return 0
  if (lv.isMax) return 100
  const span = Math.max(1, lv.nextLevelExp - lv.currentLevelExp)
  const gained = Math.max(0, lv.exp - lv.currentLevelExp)
  return Math.min(100, Math.round((gained / span) * 100))
})

const orbitProgressPercent = computed(() => {
  const nodes = levelItems.value
  const lv = props.center?.level
  if (!lv || nodes.length <= 1) return 0
  if (lv.isMax) return 100
  const currentIdx = Math.max(0, Math.min(nodes.length - 1, lv.level - 1))
  const span = Math.max(1, lv.nextLevelExp - lv.currentLevelExp)
  const localRatio = Math.min(1, Math.max(0, (lv.exp - lv.currentLevelExp) / span))
  const segmentWidth = 100 / (nodes.length - 1)
  return Math.min(100, Math.round((currentIdx + localRatio) * segmentWidth * 10) / 10)
})

const levelRemainingExp = computed(() => {
  const lv = props.center?.level
  if (!lv || lv.isMax) return 0
  return Math.max(0, lv.nextLevelExp - lv.exp)
})

function itemProgressPercent(item: ForumMyTitleItem): number {
  if (item.unlocked) return 100
  if (!item.progressTarget || item.progressTarget <= 0) return 0
  return Math.min(100, Math.round((Math.max(0, item.progressCurrent) / item.progressTarget) * 100))
}

function categoryLabel(category: string): string {
  switch (category) {
    case 'level':
      return '等级'
    case 'achievement':
      return '成就'
    case 'sponsor':
      return '永久赞助'
    case 'official':
      return '官方身份'
    case 'custom':
      return '限定'
    default:
      return '头衔'
  }
}

function formatGrantDate(raw?: string): string {
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}.${pad(date.getMonth() + 1)}.${pad(date.getDate())}`
}

function selectItem(item: ForumMyTitleItem): void {
  inspectedCode.value = item.code
}

function equipItem(item: ForumMyTitleItem): void {
  inspectedCode.value = item.code
  if (item.unlocked && !item.equipped && props.equippingCode === null) {
    emit('equip', item.code)
  }
}

function handleDoubleClickItem(item: ForumMyTitleItem): void {
  equipItem(item)
}

function handleRowKeydown(event: KeyboardEvent, index: number, item: ForumMyTitleItem): void {
  const list = filteredItems.value
  if (list.length === 0) return
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    const next = list[(index + 1) % list.length]
    if (next) inspectedCode.value = next.code
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    const prev = list[(index - 1 + list.length) % list.length]
    if (prev) inspectedCode.value = prev.code
  } else if (event.key === 'Enter' && event.target === event.currentTarget) {
    event.preventDefault()
    equipItem(item)
  }
}

function closeModal(): void {
  emit('update:show', false)
}
</script>

<template>
  <!-- ~ 静谧分栏头衔陈列室 -->
  <!-- * 说明：宽屏左右分栏模态窗口，左侧唯一名片预览舞台承接封面、描述与铭刻日期，右侧已解锁头衔列表直接支持一键切换，顶栏等级条以悬浮弹窗查看成长轨 -->
  <!-- * 交互：单击试戴、点击右侧切换或双击佩戴、方向键切换行、顶栏点击等级进度以悬浮弹窗查看星轨与经验规则 -->
  <!-- * 依赖：ForumMyTitleCenter、UserTitleBadge、resolveBannerImageUrl 与全局 --ds-* 主题 Token -->
  <!-- * 边界：无封面头衔以柔和星轨底纹呈现；窄屏自动堆叠为单栏；加载与异常态保持容器稳定不跳动 -->
  <n-modal
    :show="show"
    :auto-focus="false"
    :block-scroll="true"
    @update:show="emit('update:show', $event)"
  >
    <div
      class="gallery-modal"
      role="dialog"
      aria-modal="true"
      aria-label="头衔与成长"
    >
      <!-- 异常或旧版服务端兼容态 -->
      <div v-if="unsupported || (error && !center)" class="gallery-fallback">
        <div class="fallback-head">
          <span class="fallback-title">头衔与成长</span>
          <button type="button" class="icon-btn" aria-label="关闭" @click="closeModal">
            <X :size="15" aria-hidden="true" />
          </button>
        </div>

        <div class="fallback-body">
          <AlertCircle :size="20" class="fallback-icon" :class="{'is-error': !unsupported}" aria-hidden="true" />
          <p class="fallback-heading">
            {{ unsupported ? '当前服务器暂未开启头衔与成长功能' : '无法读取头衔与成长数据' }}
          </p>
          <p class="fallback-desc">
            {{ unsupported ? '升级社区服务端后即可查看等级成长、试戴并佩戴永久头衔。' : error }}
          </p>
          <n-button v-if="!unsupported" size="small" secondary @click="emit('refresh')">重新加载</n-button>
        </div>
      </div>

      <!-- 首次加载骨架（保持 2 栏稳定结构） -->
      <div v-else-if="loading && !center" class="gallery-split is-skeleton" role="status" aria-label="正在加载头衔陈列">
        <aside class="stage-pane">
          <div class="stage-cover-skel ds-skel ds-skel-soft" />
          <div class="stage-body">
            <div class="stage-identity">
              <span class="ds-skel ds-skel-soft" style="width: 48px; height: 48px; border-radius: 8px;" />
              <div class="stage-name-col">
                <span class="ds-skel ds-skel-strong" style="width: 96px; height: 18px;" />
                <span class="ds-skel ds-skel-soft" style="width: 84px; height: 24px;" />
              </div>
            </div>
            <span class="ds-skel ds-skel-soft" style="width: 88%; height: 14px;" />
            <span class="ds-skel ds-skel-soft" style="width: 62%; height: 14px;" />
          </div>
        </aside>

        <section class="index-pane">
          <div class="index-topbar">
            <span class="ds-skel ds-skel-strong" style="width: 72px; height: 16px;" />
            <button type="button" class="icon-btn" aria-label="关闭" @click="closeModal">
              <X :size="15" aria-hidden="true" />
            </button>
          </div>
          <div class="index-list">
            <div v-for="idx in 6" :key="idx" class="index-row-skel">
              <span class="ds-skel ds-skel-soft" style="width: 48px; height: 26px; border-radius: 3px;" />
              <span class="ds-skel ds-skel-strong" style="width: 92px; height: 22px; border-radius: 4px;" />
              <span class="ds-skel ds-skel-soft" style="width: 44px; height: 12px; margin-left: auto;" />
            </div>
          </div>
        </section>
      </div>

      <!-- 主双栏内容 -->
      <div v-else-if="center" class="gallery-split">
        <!-- ~ 左栏：唯一焦点名片试戴舞台 -->
        <aside class="stage-pane" :class="stageToneClass" aria-label="头衔名片预览">
          <div class="stage-upper">
            <!-- 纯净封面画幅（不叠任何干扰胶囊文字） -->
            <div class="stage-hero" :class="{'has-cover': Boolean(stageCoverUrl)}">
              <Transition name="cover-fade">
                <img
                  v-if="stageCoverUrl"
                  :key="stageCoverUrl"
                  class="stage-hero-img"
                  :src="stageCoverUrl"
                  alt=""
                  @error="onStageCoverError"
                />
              </Transition>

              <!-- 无封面时回退安静精密的戴森轨道线框 -->
              <svg v-if="!stageCoverUrl" class="stage-orbit-lines" viewBox="0 0 360 204" fill="none" aria-hidden="true">
                <circle cx="298" cy="76" r="102" stroke="currentColor" stroke-opacity="0.09" stroke-width="1" />
                <circle cx="298" cy="76" r="68" stroke="currentColor" stroke-opacity="0.14" stroke-dasharray="3 6" stroke-width="1" />
                <ellipse cx="298" cy="76" rx="136" ry="38" transform="rotate(-16 298 76)" stroke="currentColor" stroke-opacity="0.11" stroke-width="1" />
                <circle cx="298" cy="76" r="2.5" fill="currentColor" fill-opacity="0.28" />
              </svg>

              <div class="stage-hero-fade" aria-hidden="true" />
            </div>

            <!-- 身份署名与头衔叙事 -->
            <Transition name="stage-fade" mode="out-in">
              <div v-if="inspectedItem" :key="inspectedItem.code" class="stage-body">
                <div class="stage-identity">
                  <div class="stage-avatar">
                    <img
                      :src="resolvedAvatar"
                      :alt="displayName"
                      @error="avatarFailed = true"
                    />
                  </div>
                  <div class="stage-name-col">
                    <div class="stage-username">{{ displayName }}</div>
                    <div class="stage-badge-slot">
                      <UserTitleBadge
                        v-if="stageBadge"
                        :title="stageBadge"
                        size="md"
                        :rich-tooltip="false"
                      />
                    </div>
                  </div>
                </div>

                <p class="stage-desc">{{ inspectedItem.description || '社区永久铭刻头衔' }}</p>

                <dl class="stage-meta">
                  <div class="meta-cell">
                    <dt>归属</dt>
                    <dd>{{ categoryLabel(inspectedItem.category) }}</dd>
                  </div>
                  <div class="meta-cell">
                    <dt>{{ inspectedItem.unlocked ? '铭刻日期' : '达成进度' }}</dt>
                    <dd v-if="inspectedItem.unlocked" class="type-mono">
                      {{ formatGrantDate(inspectedItem.grantedAt) || '已永久拥有' }}
                    </dd>
                    <dd v-else-if="inspectedItem.progressTarget > 0" class="meta-progress-dd">
                      <span class="type-display">
                        {{ inspectedItem.progressCurrent }} / {{ inspectedItem.progressTarget }}
                        <template v-if="inspectedItem.progressUnit"> {{ inspectedItem.progressUnit }}</template>
                      </span>
                      <span class="meta-progress-track" aria-hidden="true">
                        <i :style="{width: `${itemProgressPercent(inspectedItem)}%`}" />
                      </span>
                    </dd>
                    <dd v-else>暂未达成</dd>
                  </div>
                </dl>
              </div>
            </Transition>
          </div>
        </aside>

        <!-- ~ 右栏：极简无框已解锁头衔列表与顶栏成长悬浮弹窗 -->
        <section class="index-pane" aria-label="头衔索引列表">
          <header class="index-topbar">
            <div class="topbar-title-group">
              <h2 class="topbar-heading">头衔陈列</h2>
              <span class="topbar-count type-display">{{ unlockedCount }} / {{ allItems.length }}</span>
            </div>

            <div class="topbar-tools">
              <!-- 成长星轨与经验规则悬浮弹窗（不挤压下方列表高度） -->
              <n-popover
                v-model:show="growthExpanded"
                trigger="click"
                placement="bottom-end"
                :show-arrow="false"
                raw
              >
                <template #trigger>
                  <button
                    type="button"
                    class="level-chip"
                    :class="{'is-open': growthExpanded}"
                    :aria-expanded="growthExpanded"
                    aria-controls="title-growth-popover"
                    title="点击查看 6 级成长轨与经验获取规则"
                  >
                    <span class="level-chip-rank type-display">Lv.{{ center.level.level }}</span>
                    <span class="level-chip-bar" aria-hidden="true">
                      <i :style="{width: `${levelProgressPercent}%`}" />
                    </span>
                    <span class="level-chip-exp type-display">
                      <template v-if="center.level.isMax">{{ center.level.exp }} EXP</template>
                      <template v-else>{{ center.level.exp }}/{{ center.level.nextLevelExp }}</template>
                    </span>
                    <ChevronUp v-if="growthExpanded" :size="12" class="level-chip-chevron" aria-hidden="true" />
                    <ChevronDown v-else :size="12" class="level-chip-chevron" aria-hidden="true" />
                  </button>
                </template>

                <section
                  id="title-growth-popover"
                  class="growth-popover"
                  aria-label="等级成长与经验规则"
                  @keydown.esc.stop="growthExpanded = false"
                >
                  <div class="growth-summary">
                    <span class="growth-rank-text">
                      <strong class="type-display">Lv.{{ center.level.level }}</strong>
                      <span>{{ center.level.titleName }}</span>
                    </span>
                    <span class="growth-exp-note">
                      <template v-if="center.level.isMax">已达到当前最高社区等级</template>
                      <template v-else>距下一级还差 <strong class="type-display">{{ levelRemainingExp }}</strong> EXP</template>
                    </span>
                  </div>

                  <div v-if="levelItems.length > 1" class="growth-orbit">
                    <div class="growth-rail" aria-hidden="true">
                      <i :style="{width: `${orbitProgressPercent}%`}" />
                    </div>
                    <div class="growth-nodes">
                      <button
                        v-for="(lvItem, idx) in levelItems"
                        :key="lvItem.code"
                        type="button"
                        class="growth-node"
                        :class="{
                          'is-reached': lvItem.unlocked,
                          'is-current': center.level.titleCode === lvItem.code,
                          'is-inspected': inspectedCode === lvItem.code,
                        }"
                        :title="`Lv.${idx + 1} ${lvItem.name}（${lvItem.progressTarget} EXP）`"
                        @click="selectItem(lvItem)"
                      >
                        <span class="g-dot" />
                        <span class="g-rank type-display">Lv.{{ idx + 1 }}</span>
                      </button>
                    </div>
                  </div>

                  <ul v-if="center.expRules.length > 0" class="growth-rules">
                    <li v-for="rule in center.expRules" :key="rule.key" class="growth-rule-item">
                      <span class="g-rule-label">{{ rule.label }}</span>
                      <span v-if="rule.note" class="g-rule-note">{{ rule.note }}</span>
                      <span class="g-rule-val type-display">+{{ rule.exp }}</span>
                    </li>
                  </ul>
                </section>
              </n-popover>

              <button
                type="button"
                class="icon-btn"
                :disabled="loading"
                title="刷新头衔、经验与样式"
                aria-label="刷新头衔、经验与样式"
                @click="emit('refresh')"
              >
                <RefreshCw :size="13.5" :class="{'is-spin': loading}" aria-hidden="true" />
              </button>

              <button
                type="button"
                class="icon-btn"
                title="关闭"
                aria-label="关闭"
                @click="closeModal"
              >
                <X :size="15" aria-hidden="true" />
              </button>
            </div>
          </header>

          <!-- 下划线分类导航 -->
          <nav class="index-tabs" role="tablist" aria-label="头衔分类筛选">
            <button
              v-for="tab in tabs"
              :key="tab.key"
              type="button"
              role="tab"
              class="index-tab"
              :class="{'is-active': activeTab === tab.key}"
              :aria-selected="activeTab === tab.key"
              @click="activeTab = tab.key"
            >
              <span>{{ tab.label }}</span>
              <span class="index-tab-count type-display">{{ tab.count }}</span>
            </button>
          </nav>

          <!-- 极简无框行列表（仅已解锁头衔）：左封面微缩色条 + 中真实头衔标本 + 右归属与一键切换 -->
          <div v-if="filteredItems.length === 0" class="index-empty">
            {{ activeTab === 'all' ? '暂未解锁头衔' : '暂未解锁该分类下的头衔' }}
          </div>

          <div v-else class="index-list" role="listbox" aria-label="已解锁头衔">
            <div
              v-for="(item, idx) in filteredItems"
              :key="item.code"
              role="option"
              tabindex="0"
              class="index-row"
              :class="{
                'is-selected': inspectedCode === item.code,
                'is-equipped': item.equipped,
              }"
              :aria-selected="inspectedCode === item.code"
              @click="selectItem(item)"
              @dblclick="handleDoubleClickItem(item)"
              @keydown="handleRowKeydown($event, idx, item)"
            >
              <span class="row-swatch" :class="{'has-cover': Boolean(resolveTitleCover(item.code, item.coverImage))}">
                <img
                  v-if="resolveTitleCover(item.code, item.coverImage)"
                  :src="resolveTitleCover(item.code, item.coverImage)"
                  alt=""
                  loading="lazy"
                  @error="handleCoverError(item.code)"
                />
                <i v-else class="swatch-line" aria-hidden="true" />
              </span>

              <span class="row-specimen">
                <UserTitleBadge
                  :title="{
                    code: item.code,
                    name: item.name,
                    category: item.category,
                    style: item.style,
                    icon: item.icon,
                    ornamentImage: item.ornamentImage,
                    ornamentPosition: item.ornamentPosition,
                  }"
                  size="sm"
                  :rich-tooltip="false"
                />
              </span>

              <span class="row-trailing">
                <span class="trailing-cat">{{ categoryLabel(item.category) }}</span>
                <span v-if="item.equipped" class="trailing-equipped">
                  <i class="live-dot" aria-hidden="true" />
                  <span>佩戴中</span>
                </span>
                <button
                  v-else
                  type="button"
                  class="row-switch-btn"
                  :disabled="equippingCode !== null"
                  :aria-label="`切换佩戴头衔：${item.name}`"
                  @click.stop="equipItem(item)"
                >
                  <Loader2 v-if="equippingCode === item.code" :size="11.5" class="is-spin" aria-hidden="true" />
                  <span>{{ equippingCode === item.code ? '切换中' : '切换' }}</span>
                </button>
              </span>
            </div>
          </div>
        </section>
      </div>
    </div>
  </n-modal>
</template>

<style scoped lang="scss">
// =============== 模态外框（声明单一层级边界，不嵌套卡片） ===============
.gallery-modal {
  width: min(860px, 94vw);
  height: min(600px, 84vh);
  border-radius: 8px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel);
  color: var(--ds-text-primary);
  box-shadow: 0 24px 64px rgb(0 0 0 / 0.28);
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

:root[data-theme='dark'] .gallery-modal {
  box-shadow: 0 28px 72px rgb(0 0 0 / 0.62);
}

// =============== 异常 / 不支持兼容态 ===============
.gallery-fallback {
  display: flex;
  flex-direction: column;
  height: 100%;
}

.fallback-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 15px 20px;
  border-bottom: 1px solid var(--ds-border-subtle);
}

.fallback-title {
  font-size: 14.5px;
  font-weight: 700;
  color: var(--ds-text-primary);
}

.fallback-body {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  gap: 8px;
  padding: 36px 24px;
}

.fallback-icon {
  color: var(--ds-text-muted);

  &.is-error {
    color: var(--ds-error);
  }
}

.fallback-heading {
  margin: 0;
  font-size: 14.5px;
  font-weight: 600;
  color: var(--ds-text-primary);
}

.fallback-desc {
  margin: 0 0 6px;
  max-width: 380px;
  font-size: 12.5px;
  line-height: 1.65;
  color: var(--ds-text-muted);
}

// =============== 主双栏骨架与结构 ===============
.gallery-split {
  display: grid;
  grid-template-columns: 348px minmax(0, 1fr);
  flex: 1;
  min-height: 0;
}

// =============== 左栏：唯一焦点名片舞台 ===============
.stage-pane {
  --stage-glow: rgb(0 0 0 / 0.04);
  display: flex;
  flex-direction: column;
  min-height: 0;
  border-right: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);

  &.tone-advanced {
    --stage-glow: rgb(14 159 142 / 0.12);
  }

  &.tone-rare {
    --stage-glow: rgb(104 76 146 / 0.13);
  }

  &.tone-sponsor {
    --stage-glow: rgb(214 152 44 / 0.16);
  }

  &.tone-official {
    --stage-glow: rgb(76 194 255 / 0.14);
  }
}

:root[data-theme='dark'] .stage-pane {
  --stage-glow: rgb(148 174 214 / 0.09);

  &.tone-advanced {
    --stage-glow: rgb(76 194 255 / 0.14);
  }

  &.tone-rare {
    --stage-glow: rgb(156 124 255 / 0.16);
  }

  &.tone-sponsor {
    --stage-glow: rgb(255 193 90 / 0.18);
  }

  &.tone-official {
    --stage-glow: rgb(96 144 255 / 0.18);
  }
}

.stage-upper {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

.stage-hero {
  position: relative;
  height: 204px;
  flex-shrink: 0;
  overflow: hidden;
  background:
    radial-gradient(ellipse 92% 88% at 82% 24%, var(--stage-glow), transparent 70%),
    var(--ds-bg-panel);
  color: var(--ds-text-muted);
}

.stage-cover-skel {
  width: 100%;
  height: 204px;
  border-radius: 0;
}

.stage-hero-img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center;
  display: block;
}

.stage-orbit-lines {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
}

.stage-hero-fade {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background: linear-gradient(
    180deg,
    transparent 32%,
    color-mix(in srgb, var(--ds-bg-panel-elevated) 72%, transparent) 78%,
    var(--ds-bg-panel-elevated) 100%
  );
}

.stage-hero.has-cover .stage-hero-fade {
  background: linear-gradient(
    180deg,
    transparent 24%,
    color-mix(in srgb, var(--ds-bg-panel-elevated) 76%, transparent) 72%,
    var(--ds-bg-panel-elevated) 96%
  );
}

:root[data-theme='dark'] .stage-hero.has-cover .stage-hero-fade {
  background: linear-gradient(
    180deg,
    rgb(6 10 18 / 0.06) 0%,
    rgb(6 10 18 / 0.34) 56%,
    var(--ds-bg-panel-elevated) 100%
  );
}

.stage-body {
  position: relative;
  z-index: 2;
  margin-top: -34px;
  padding: 0 26px 24px;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.stage-identity {
  display: flex;
  align-items: center;
  gap: 14px;
}

.stage-avatar {
  width: 48px;
  height: 48px;
  border-radius: 8px;
  overflow: hidden;
  flex-shrink: 0;
  border: 2px solid var(--ds-bg-panel-elevated);
  background: var(--ds-bg-panel);
  box-shadow: 0 4px 14px rgb(0 0 0 / 0.16);

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
}

.stage-name-col {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.stage-username {
  font-size: 16px;
  font-weight: 700;
  letter-spacing: -0.01em;
  line-height: 1.2;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.stage-badge-slot {
  display: flex;
  align-items: center;
  min-height: 28px;
  padding-top: 2px;
}

.stage-desc {
  margin: 0;
  min-height: 44px;
  font-size: 13px;
  line-height: 1.7;
  color: var(--ds-text-secondary);
}

.stage-meta {
  margin: 0;
  padding-top: 16px;
  border-top: 1px solid var(--ds-border-subtle);
  display: grid;
  grid-template-columns: 96px minmax(0, 1fr);
  gap: 16px;
}

.meta-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;

  dt {
    font-size: 11px;
    color: var(--ds-text-muted);
  }

  dd {
    margin: 0;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--ds-text-primary);
  }
}

.meta-progress-dd {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.meta-progress-track {
  display: block;
  width: 100%;
  max-width: 150px;
  height: 2px;
  border-radius: 999px;
  background: var(--ds-border-default);
  overflow: hidden;

  i {
    display: block;
    height: 100%;
    background: var(--ds-brand);
    transition: width 220ms ease;
  }
}

// =============== 右栏：极简无框索引列表 ===============
.index-pane {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: var(--ds-bg-panel);
}

.index-topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 13px 18px 13px 22px;
  border-bottom: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}

.topbar-title-group {
  display: flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
}

.topbar-heading {
  margin: 0;
  font-size: 14.5px;
  font-weight: 700;
  letter-spacing: -0.01em;
  color: var(--ds-text-primary);
}

.topbar-count {
  font-size: 11.5px;
  line-height: 1;
  color: var(--ds-text-muted);
}

.topbar-tools {
  display: flex;
  align-items: center;
  gap: 6px;
}

.level-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 28px;
  padding: 0 9px;
  border-radius: 5px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
  transition: background-color 140ms ease, border-color 140ms ease, color 140ms ease;

  &:hover,
  &.is-open {
    background: var(--ds-hover-bg);
    border-color: var(--ds-border-subtle);
    color: var(--ds-text-primary);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-focus-ring);
    outline-offset: 1px;
  }
}

.level-chip-rank {
  font-weight: 700;
  color: var(--ds-brand);
}

.level-chip-bar {
  width: 54px;
  height: 3px;
  border-radius: 999px;
  background: var(--ds-border-default);
  overflow: hidden;

  i {
    display: block;
    height: 100%;
    background: var(--ds-brand);
    transition: width 220ms ease;
  }
}

.level-chip-exp {
  font-size: 11.5px;
  color: var(--ds-text-muted);
}

.level-chip-chevron {
  color: var(--ds-text-muted);
}

.icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--ds-text-muted);
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled) {
    background: var(--ds-hover-bg);
    color: var(--ds-text-primary);
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }

  &:focus-visible {
    outline: 2px solid var(--ds-focus-ring);
    outline-offset: 1px;
  }
}

// =============== 悬浮成长轨与经验规则弹窗 ===============
.growth-popover {
  width: min(392px, calc(94vw - 24px));
  padding: 14px 16px 15px;
  border-radius: 6px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  box-shadow: 0 14px 36px rgb(0 0 0 / 0.24);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

:root[data-theme='dark'] .growth-popover {
  box-shadow: 0 18px 44px rgb(0 0 0 / 0.56);
}

.growth-summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.growth-rank-text {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  color: var(--ds-text-primary);

  strong {
    color: var(--ds-brand);
    font-weight: 700;
  }
}

.growth-exp-note {
  font-size: 11.5px;
  color: var(--ds-text-muted);

  strong {
    color: var(--ds-text-primary);
    font-weight: 600;
  }
}

.growth-orbit {
  position: relative;
  padding-top: 2px;
}

.growth-rail {
  position: absolute;
  left: calc(100% / 12);
  right: calc(100% / 12);
  top: 7px;
  height: 2px;
  background: var(--ds-border-default);
  border-radius: 999px;
  overflow: hidden;

  i {
    display: block;
    height: 100%;
    background: var(--ds-brand);
    transition: width 260ms cubic-bezier(0.22, 1, 0.36, 1);
  }
}

.growth-nodes {
  position: relative;
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
}

.growth-node {
  appearance: none;
  border: none;
  background: transparent;
  padding: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  cursor: pointer;
  color: var(--ds-text-muted);
  transition: color 140ms ease;

  .g-dot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    border: 1.5px solid var(--ds-border-strong);
    background: var(--ds-bg-panel-elevated);
    transition: border-color 140ms ease, background-color 140ms ease, transform 140ms ease;
  }

  .g-rank {
    font-size: 10.5px;
  }

  &.is-reached {
    color: var(--ds-text-secondary);

    .g-dot {
      border-color: var(--ds-brand);
      background: var(--ds-brand);
    }
  }

  &.is-current,
  &.is-inspected {
    color: var(--ds-text-primary);

    .g-dot {
      transform: scale(1.22);
      border-color: var(--ds-brand);
    }
  }

  &:hover {
    color: var(--ds-text-primary);
  }
}

.growth-rules {
  list-style: none;
  margin: 0;
  padding: 10px 0 0;
  border-top: 1px solid var(--ds-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.growth-rule-item {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11.5px;
}

.g-rule-label {
  color: var(--ds-text-secondary);
  font-weight: 500;
}

.g-rule-note {
  color: var(--ds-text-muted);
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.g-rule-val {
  margin-left: auto;
  color: var(--ds-brand);
  font-weight: 600;
}

// =============== 下划线分类导航 ===============
.index-tabs {
  display: flex;
  align-items: center;
  gap: 22px;
  padding: 0 22px;
  border-bottom: 1px solid var(--ds-border-subtle);
  flex-shrink: 0;
}

.index-tab {
  position: relative;
  appearance: none;
  border: none;
  background: transparent;
  padding: 11px 0;
  font: inherit;
  font-size: 12.5px;
  color: var(--ds-text-muted);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 5px;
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

  &:focus-visible {
    outline: 2px solid var(--ds-focus-ring);
    outline-offset: -2px;
  }
}

.index-tab-count {
  display: inline-flex;
  align-items: center;
  font-size: 11px;
  line-height: 1;
  opacity: 0.58;
}

// =============== 极简无框行列表 ===============
.index-empty {
  flex: 1;
  display: grid;
  place-items: center;
  padding: 36px 20px;
  font-size: 12.5px;
  color: var(--ds-text-muted);
}

.index-list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 10px 12px 16px;
  display: flex;
  flex-direction: column;
  gap: 3px;
  scrollbar-width: thin;
  scrollbar-color: var(--ds-border-default) transparent;

  &::-webkit-scrollbar {
    width: 5px;
  }

  &::-webkit-scrollbar-track {
    background: transparent;
  }

  &::-webkit-scrollbar-thumb {
    background: var(--ds-border-default);
    border-radius: 999px;
  }
}

.index-row-skel {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 12px;
}

.index-row {
  width: 100%;
  display: grid;
  grid-template-columns: 48px minmax(0, 1fr) auto;
  align-items: center;
  gap: 14px;
  padding: 11px 12px;
  border-radius: 6px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--ds-text-primary);
  cursor: pointer;
  user-select: none;
  transition: background-color 120ms ease, border-color 120ms ease;

  &:hover {
    background: var(--ds-hover-bg);

    .row-switch-btn:not(:disabled) {
      border-color: var(--ds-border-strong);
      color: var(--ds-text-primary);
    }
  }

  &.is-selected {
    background: var(--ds-active-bg);
    border-color: var(--ds-border-default);
  }

  &:focus-visible {
    outline: 2px solid var(--ds-focus-ring);
    outline-offset: -1px;
  }
}

.row-swatch {
  width: 48px;
  height: 26px;
  border-radius: 3px;
  overflow: hidden;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  display: grid;
  place-items: center;
  flex-shrink: 0;

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }

  .swatch-line {
    width: 14px;
    height: 1px;
    background: var(--ds-border-strong);
  }
}

.row-specimen {
  display: flex;
  align-items: center;
  min-width: 0;
  padding: 3px 0;
}

.row-trailing {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
  font-size: 11.5px;
  color: var(--ds-text-muted);
  white-space: nowrap;
}

.trailing-equipped {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  min-width: 58px;
  height: 24px;
  color: var(--ds-brand);
  font-weight: 500;

  .live-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--ds-brand);
  }
}

.row-switch-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  min-width: 58px;
  height: 24px;
  padding: 0 10px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: transparent;
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 11.5px;
  font-weight: 500;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease, color 140ms ease;

  &:hover:not(:disabled) {
    border-color: var(--ds-brand);
    background: color-mix(in srgb, var(--ds-brand) 12%, transparent);
    color: var(--ds-brand);
  }

  &:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  &:focus-visible {
    outline: 2px solid var(--ds-focus-ring);
    outline-offset: 1px;
  }
}

.trailing-cat {
  color: var(--ds-text-muted);
}

// =============== 克制动效 ===============
.cover-fade-enter-active,
.cover-fade-leave-active {
  transition: opacity 220ms cubic-bezier(0.16, 1, 0.3, 1);
}

.cover-fade-enter-from,
.cover-fade-leave-to {
  opacity: 0;
}

.stage-fade-enter-active,
.stage-fade-leave-active {
  transition: opacity 150ms cubic-bezier(0.16, 1, 0.3, 1), transform 150ms cubic-bezier(0.16, 1, 0.3, 1);
}

.stage-fade-enter-from {
  opacity: 0;
  transform: translateY(4px);
}

.stage-fade-leave-to {
  opacity: 0;
  transform: translateY(-3px);
}

.is-spin {
  animation: ds-title-spin 900ms linear infinite;
}

@keyframes ds-title-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .cover-fade-enter-active,
  .cover-fade-leave-active,
  .stage-fade-enter-active,
  .stage-fade-leave-active,
  .meta-progress-track i,
  .level-chip-bar i,
  .growth-rail i {
    transition: none;
  }
}

// =============== 窄屏自适应降级为单栏 ===============
@media (max-width: 760px) {
  .gallery-modal {
    width: 94vw;
    height: min(86vh, 720px);
  }

  .gallery-split {
    grid-template-columns: 1fr;
    grid-template-rows: auto minmax(0, 1fr);
  }

  .stage-pane {
    border-right: none;
    border-bottom: 1px solid var(--ds-border-subtle);
  }

  .stage-hero {
    height: 132px;
  }

  .stage-body {
    margin-top: -28px;
    padding: 0 20px 16px;
    gap: 12px;
  }

  .stage-desc {
    min-height: 0;
  }

  .level-chip-bar {
    display: none;
  }
}
</style>
