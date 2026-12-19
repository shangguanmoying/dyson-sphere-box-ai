<script setup lang="ts">
import {ExternalLink, Pause, Play, RefreshCw, UserRound} from '@lucide/vue'
import {computed, ref, watch} from 'vue'
import {ABOUT_CREDIT_GROUPS} from '../../../data/about-dossier'
import {defaultAvatarUrl, resolveAvatarUrl} from '../../../pages/services/account'
import {serverAddressReady, serverEffectiveAddress} from '../../../pages/services/server'
import type {SponsorAcknowledgmentTierGroup} from '../../../types/sponsor'

// =============== 致谢页 · 全幅多行横向滚动致谢墙 ===============
// 说明：以 5 条反向交错、速度与相位错开的纯 GPU translate3d 水平流动轨铺满致谢主舞台：
//       - 用户赞助卡片左侧展示解析后的真实用户头像（未设置或加载失败时回退盒子默认头像，
//         匿名赞助者展示克制的匿名图标占位而不暴露原账号头像）；
//       - 开源与社区鸣谢卡片保持纯文字排版，不附加虚假头像；
//       - 动效关闭或系统偏好减少动态时，自动合并去重为一份静态横排墙，不重复展示卡片。
// 使用：由 pages/system/credits.vue 作为全屏视觉核心铺展。
// 边界：所有用户署名与寄语严格纯文本渲染；悬停单轨自动暂停；副本轨标 aria-hidden="true"。

interface MarqueeWallProps {
  readonly groups: readonly SponsorAcknowledgmentTierGroup[]
  readonly totalSponsors: number
  readonly loadedSponsorsCount: number
  readonly hasMoreSponsors: boolean
  readonly loadingMore: boolean
  readonly asOf: string
  readonly animationsEnabled: boolean
}

const props = defineProps<MarqueeWallProps>()

const emit = defineEmits<{
  (e: 'open-url', url: string): void
  (e: 'load-more'): void
}>()

interface SponsorTile {
  readonly kind: 'sponsor'
  readonly key: string
  readonly baseKey: string
  readonly displayName: string
  readonly avatar: string
  readonly anonymous: boolean
  readonly message: string
  readonly tierName: string
  readonly isFlagship: boolean
}

interface CreditTile {
  readonly kind: 'credit'
  readonly key: string
  readonly groupKey: string
  readonly name: string
  readonly role: string
  readonly groupTitle: string
  readonly url?: string
}

type WallTile = SponsorTile | CreditTile
type NameToneClass =
  | 'tone-sponsor-top'
  | 'tone-sponsor'
  | 'tone-sponsor-anon'
  | 'tone-cocreate'
  | 'tone-ecosystem'
  | 'tone-modders'

interface WallLaneConfig {
  readonly id: string
  readonly reverse: boolean
  readonly duration: string
  readonly delay: string
  readonly items: readonly WallTile[]
}

const WALL_LANE_COUNT = 6
const LANE_SPEED_MULTIPLIERS = [5.8, 6.6, 5.3, 6.9, 6.0, 6.4] as const
const LANE_PHASE_RATIOS = [0, 0.31, 0.14, 0.67, 0.43, 0.82] as const

const isPausedByUser = ref(false)
const failedAvatarKeys = ref<ReadonlySet<string>>(new Set())

// 服务器地址变化或赞助列表刷新时重置头像加载失败记录，允许重新尝试加载
watch([serverEffectiveAddress, () => props.groups], () => {
  if (failedAvatarKeys.value.size > 0) {
    failedAvatarKeys.value = new Set()
  }
})

const markAvatarFailed = (baseKey: string): void => {
  if (failedAvatarKeys.value.has(baseKey)) return
  const next = new Set(failedAvatarKeys.value)
  next.add(baseKey)
  failedAvatarKeys.value = next
}

const resolveSponsorAvatarSrc = (tile: SponsorTile): string => {
  if (tile.anonymous || failedAvatarKeys.value.has(tile.baseKey)) {
    return defaultAvatarUrl
  }
  const resolved = resolveAvatarUrl(
    tile.avatar,
    serverEffectiveAddress.value,
    serverAddressReady.value,
  )
  return resolved || defaultAvatarUrl
}

/** 将源数组循环填充至最小视觉卡片数，确保超宽屏下无缝流动轨无尾部留白。 */
function repeatToMinLength<T extends {readonly key: string}>(
  items: readonly T[],
  minCount: number,
  lanePrefix: string,
): readonly T[] {
  if (items.length === 0) return []
  const result: T[] = []
  let round = 0
  while (result.length < minCount) {
    for (const item of items) {
      result.push({
        ...item,
        key: `${lanePrefix}-${item.key}-r${round}`,
      })
    }
    round += 1
    if (round > 10) break
  }
  return result
}

const allSponsorTiles = computed<readonly SponsorTile[]>(() => {
  const highestLevel = props.groups[0]?.level ?? -1
  const hasMultipleTiers = props.groups.length > 1
  const tiles: SponsorTile[] = []

  for (const group of props.groups) {
    const tierName = group.name || `档位 ${group.level}`
    const isFlagship = hasMultipleTiers && group.level === highestLevel
    group.sponsors.forEach((item, idx) => {
      const baseKey = `sp-${group.level}-${idx}`
      tiles.push({
        kind: 'sponsor',
        key: baseKey,
        baseKey,
        displayName: item.displayName,
        avatar: item.anonymous ? '' : item.avatar,
        anonymous: item.anonymous,
        message: item.message.trim(),
        tierName,
        isFlagship,
      })
    })
  }
  return tiles
})

const resolveNameTone = (tile: WallTile): NameToneClass => {
  if (tile.kind === 'sponsor') {
    if (tile.anonymous) return 'tone-sponsor-anon'
    return tile.isFlagship ? 'tone-sponsor-top' : 'tone-sponsor'
  }
  if (tile.groupKey === 'co-create') return 'tone-cocreate'
  if (tile.groupKey === 'ecosystem') return 'tone-ecosystem'
  return 'tone-modders'
}

/** 将开源与共创记录拆分为完整独立铭牌（社区模组按顿号拆分，避免长名称被截断）。 */
const allCreditTiles = computed<readonly CreditTile[]>(() => {
  const tiles: CreditTile[] = []
  for (const group of ABOUT_CREDIT_GROUPS) {
    for (const entry of group.entries) {
      if (group.key === 'modders' && entry.name.includes('、')) {
        entry.name.split('、').forEach((modName, idx) => {
          const clean = modName.trim()
          if (!clean) return
          tiles.push({
            kind: 'credit',
            key: `mod-${idx}-${clean}`,
            groupKey: group.key,
            name: clean,
            role: entry.role,
            groupTitle: group.title,
            url: entry.url,
          })
        })
      } else {
        tiles.push({
          kind: 'credit',
          key: `cr-${group.key}-${entry.channel}`,
          groupKey: group.key,
          name: entry.name,
          role: entry.role,
          groupTitle: group.title,
          url: entry.url,
        })
      }
    }
  }
  return tiles
})

/** 动效关闭或系统减少动态时展示的唯一去重静态清单。 */
const uniqueStaticTiles = computed<readonly WallTile[]>(() => [
  ...allSponsorTiles.value,
  ...allCreditTiles.value,
])

/** 按质数步长重排列表，保证相邻多条轨道卡序充分错开，不出现上下同行重复对齐。 */
function stridePermute<T>(items: readonly T[], step: number, start: number): readonly T[] {
  const n = items.length
  if (n <= 1) return items
  const used = new Set<number>()
  const result: T[] = []
  let idx = ((start % n) + n) % n
  for (let count = 0; count < n; count += 1) {
    while (used.has(idx)) {
      idx = (idx + 1) % n
    }
    used.add(idx)
    result.push(items[idx])
    idx = (idx + step) % n
  }
  return result
}

/** 将两组卡片交替穿插合并，便于混合过渡轨道保持丰富的视觉节奏。 */
function interleaveTiles(primary: readonly WallTile[], secondary: readonly WallTile[]): readonly WallTile[] {
  const result: WallTile[] = []
  const maxLen = Math.max(primary.length, secondary.length)
  for (let i = 0; i < maxLen; i += 1) {
    if (i < primary.length) result.push(primary[i])
    if (i < secondary.length) result.push(secondary[i])
  }
  return result
}

/** 构造 6 条方向交错、卡序与相位错落的流动轨。 */
const lanes = computed<readonly WallLaneConfig[]>(() => {
  const sponsors = allSponsorTiles.value
  const credits = allCreditTiles.value
  const buckets: WallTile[][] = Array.from({length: WALL_LANE_COUNT}, () => [])

  if (sponsors.length >= 20) {
    // 公开赞助人数充裕（每轨至少 5 人）：前 4 行独立分流赞助者，后 2 行呈现开源与社区鸣谢
    sponsors.forEach((item, idx) => {
      buckets[idx % 4].push(item)
    })
    buckets[4].push(...credits)
    buckets[5].push(...stridePermute(credits, 3, 2))
  } else if (sponsors.length >= 5) {
    // 中等数量赞助者（5~19 人）：前 2 行按不同错序铺展全部赞助者避免 A-B-A-B 短周期重复，
    // 第 3 行将赞助者与开源共创穿插过渡，后 3 行铺展开源与社区鸣谢
    buckets[0].push(...stridePermute(sponsors, 1, 0))
    buckets[1].push(...stridePermute(sponsors, Math.max(2, sponsors.length - 1), Math.floor(sponsors.length / 2)))
    buckets[2].push(...interleaveTiles(stridePermute(sponsors, 1, 2), stridePermute(credits, 3, 0)))
    buckets[3].push(...stridePermute(credits, 3, 1))
    buckets[4].push(...stridePermute(credits, 7, 4))
    buckets[5].push(...stridePermute(credits, 3, 6))
  } else if (sponsors.length > 0) {
    // 少量公开赞助者（1~4 人）：与开源共创穿插排列，保证前两轨突出赞助者且单屏不短周期重复
    buckets[0].push(...interleaveTiles(sponsors, stridePermute(credits, 3, 0)))
    buckets[1].push(...interleaveTiles(stridePermute(sponsors, 1, 1), stridePermute(credits, 7, 2)))
    buckets[2].push(...stridePermute(credits, 3, 1))
    buckets[3].push(...stridePermute(credits, 7, 4))
    buckets[4].push(...stridePermute(credits, 3, 6))
    buckets[5].push(...stridePermute(credits, 7, 1))
  } else {
    // 公开赞助尚在积累期：6 条轨道以不同质数步长交错排列真实开源与社区鸣谢，避免上下同行重复
    const core = credits.filter(item => item.groupTitle !== '模组作者')
    const mods = credits.filter(item => item.groupTitle === '模组作者')
    const presets: readonly (readonly CreditTile[])[] = [
      core.length > 0 ? core : credits,
      mods.length > 0 ? mods : stridePermute(credits, 3, 1),
      stridePermute(credits, 3, 2),
      stridePermute(credits, 7, 4),
      stridePermute(credits, 3, 6),
      stridePermute(credits, 7, 1),
    ]
    presets.forEach((items, laneIdx) => {
      buckets[laneIdx].push(...items)
    })
  }

  return buckets
    .map((bucket, idx): WallLaneConfig => {
      const padded = repeatToMinLength(bucket, 9, `l${idx}`)
      const durationSeconds = Math.max(40, padded.length * LANE_SPEED_MULTIPLIERS[idx])
      const phaseOffset = -(durationSeconds * LANE_PHASE_RATIOS[idx])
      return {
        id: `lane-${idx}`,
        reverse: idx % 2 === 1,
        duration: `${durationSeconds.toFixed(1)}s`,
        delay: `${phaseOffset.toFixed(1)}s`,
        items: padded,
      }
    })
    .filter(lane => lane.items.length > 0)
})

const formattedAsOf = computed(() => {
  const raw = props.asOf.trim()
  if (!raw) return ''
  const parsed = new Date(raw)
  if (Number.isNaN(parsed.getTime())) return ''
  const pad = (n: number): string => String(n).padStart(2, '0')
  return `${pad(parsed.getMonth() + 1)}-${pad(parsed.getDate())} ${pad(parsed.getHours())}:${pad(parsed.getMinutes())}`
})

const handleTileClick = (tile: WallTile): void => {
  if (tile.kind === 'credit' && tile.url) {
    emit('open-url', tile.url)
  }
}

const togglePause = (): void => {
  isPausedByUser.value = !isPausedByUser.value
}
</script>

<template>
  <!-- ~ 全幅多行横向滚动致谢墙 -->
  <!-- * 说明：5 条方向交错、速度与相位错开的横向流动轨铺展在主舞台中央，用户赞助卡片左侧附真实用户头像 -->
  <!-- * 交互：悬停任意单轨自动暂停；点击带外链的开源条目经系统浏览器访问；右侧支持分页加载与暂停/继续 -->
  <!-- * 依赖：groups、totalSponsors、asOf、animationsEnabled 与 resolveAvatarUrl/defaultAvatarUrl -->
  <!-- * 边界：全部署名与寄语纯文本渲染；匿名赞助者绝不暴露原头像；动效关闭时展示去重静态清单 -->
  <section
    class="marquee-section"
    :class="{
      'is-paused': isPausedByUser,
      'is-motion-off': !animationsEnabled,
    }"
    aria-label="致谢墙"
  >
    <div class="marquee-bar">
      <div class="marquee-bar-left">
        <span class="bar-label">
          {{ totalSponsors > 0 ? `公开赞助 ${totalSponsors} 位 · 开源与社区鸣谢` : '开源与社区鸣谢' }}
        </span>
        <span v-if="formattedAsOf" class="bar-sync type-mono">{{ formattedAsOf }}</span>
      </div>

      <div class="marquee-bar-right">
        <button
          v-if="hasMoreSponsors"
          type="button"
          class="bar-btn"
          :disabled="loadingMore"
          @click="emit('load-more')"
        >
          <RefreshCw v-if="loadingMore" :size="11" :stroke-width="2" class="spin-icon" />
          <span>{{ loadingMore ? '加载中…' : `加载更多 (${loadedSponsorsCount}/${totalSponsors})` }}</span>
        </button>

        <button
          v-if="animationsEnabled"
          type="button"
          class="bar-btn"
          :aria-pressed="isPausedByUser"
          @click="togglePause"
        >
          <Play v-if="isPausedByUser" :size="11" :stroke-width="2" />
          <Pause v-else :size="11" :stroke-width="2" />
          <span>{{ isPausedByUser ? '继续' : '暂停' }}</span>
        </button>
      </div>
    </div>

    <!-- 动效开启：5 轨反向错落流动墙 -->
    <div v-if="animationsEnabled" class="marquee-stage">
      <div v-for="lane in lanes" :key="lane.id" class="lane-viewport">
        <div
          class="lane-mover"
          :class="{ 'is-reverse': lane.reverse }"
          :style="{
            '--lane-duration': lane.duration,
            '--lane-delay': lane.delay,
          }"
        >
          <div class="lane-track">
            <component
              :is="tile.kind === 'credit' && tile.url ? 'button' : 'div'"
              v-for="tile in lane.items"
              :key="`${lane.id}-a-${tile.key}`"
              :type="tile.kind === 'credit' && tile.url ? 'button' : undefined"
              class="wall-tile"
              :class="{
                'is-sponsor': tile.kind === 'sponsor',
                'is-flagship': tile.kind === 'sponsor' && tile.isFlagship,
                'is-interactive': tile.kind === 'credit' && Boolean(tile.url),
                'is-anonymous': tile.kind === 'sponsor' && tile.anonymous,
              }"
              @click="handleTileClick(tile)"
            >
              <template v-if="tile.kind === 'sponsor'">
                <span
                  v-if="tile.anonymous"
                  class="sponsor-avatar is-anon"
                  aria-hidden="true"
                >
                  <UserRound :size="15" :stroke-width="1.8" />
                </span>
                <img
                  v-else
                  class="sponsor-avatar"
                  :class="{ 'is-flagship': tile.isFlagship }"
                  :src="resolveSponsorAvatarSrc(tile)"
                  :alt="`${tile.displayName} 的头像`"
                  loading="lazy"
                  decoding="async"
                  @error="markAvatarFailed(tile.baseKey)"
                />

                <div class="tile-content">
                  <div class="tile-top">
                    <strong class="tile-name" :class="resolveNameTone(tile)">{{ tile.displayName }}</strong>
                    <span class="tile-meta" :class="{ 'is-flagship': tile.isFlagship }">{{ tile.tierName }}</span>
                  </div>
                  <p v-if="tile.message" class="tile-quote">“{{ tile.message }}”</p>
                  <p v-else class="tile-sub">{{ tile.anonymous ? '匿名赞助支持' : '感谢赞助支持' }}</p>
                </div>
              </template>

              <template v-else>
                <div class="tile-content">
                  <div class="tile-top">
                    <strong class="tile-name" :class="resolveNameTone(tile)">{{ tile.name }}</strong>
                    <span class="tile-meta">{{ tile.groupTitle }}</span>
                    <ExternalLink v-if="tile.url" :size="11" :stroke-width="1.9" class="tile-ext" />
                  </div>
                  <p class="tile-sub">{{ tile.role }}</p>
                </div>
              </template>
            </component>
          </div>

          <div class="lane-track" aria-hidden="true">
            <component
              :is="tile.kind === 'credit' && tile.url ? 'button' : 'div'"
              v-for="tile in lane.items"
              :key="`${lane.id}-b-${tile.key}`"
              :type="tile.kind === 'credit' && tile.url ? 'button' : undefined"
              tabindex="-1"
              class="wall-tile"
              :class="{
                'is-sponsor': tile.kind === 'sponsor',
                'is-flagship': tile.kind === 'sponsor' && tile.isFlagship,
                'is-interactive': tile.kind === 'credit' && Boolean(tile.url),
                'is-anonymous': tile.kind === 'sponsor' && tile.anonymous,
              }"
              @click="handleTileClick(tile)"
            >
              <template v-if="tile.kind === 'sponsor'">
                <span
                  v-if="tile.anonymous"
                  class="sponsor-avatar is-anon"
                >
                  <UserRound :size="15" :stroke-width="1.8" />
                </span>
                <img
                  v-else
                  class="sponsor-avatar"
                  :class="{ 'is-flagship': tile.isFlagship }"
                  :src="resolveSponsorAvatarSrc(tile)"
                  alt=""
                  loading="lazy"
                  decoding="async"
                  @error="markAvatarFailed(tile.baseKey)"
                />

                <div class="tile-content">
                  <div class="tile-top">
                    <strong class="tile-name" :class="resolveNameTone(tile)">{{ tile.displayName }}</strong>
                    <span class="tile-meta" :class="{ 'is-flagship': tile.isFlagship }">{{ tile.tierName }}</span>
                  </div>
                  <p v-if="tile.message" class="tile-quote">“{{ tile.message }}”</p>
                  <p v-else class="tile-sub">{{ tile.anonymous ? '匿名赞助支持' : '感谢赞助支持' }}</p>
                </div>
              </template>

              <template v-else>
                <div class="tile-content">
                  <div class="tile-top">
                    <strong class="tile-name" :class="resolveNameTone(tile)">{{ tile.name }}</strong>
                    <span class="tile-meta">{{ tile.groupTitle }}</span>
                    <ExternalLink v-if="tile.url" :size="11" :stroke-width="1.9" class="tile-ext" />
                  </div>
                  <p class="tile-sub">{{ tile.role }}</p>
                </div>
              </template>
            </component>
          </div>
        </div>
      </div>
    </div>

    <!-- 动效关闭：去重静态横排墙 -->
    <div v-else class="static-wall">
      <component
        :is="tile.kind === 'credit' && tile.url ? 'button' : 'div'"
        v-for="tile in uniqueStaticTiles"
        :key="`static-${tile.key}`"
        :type="tile.kind === 'credit' && tile.url ? 'button' : undefined"
        class="wall-tile"
        :class="{
          'is-sponsor': tile.kind === 'sponsor',
          'is-flagship': tile.kind === 'sponsor' && tile.isFlagship,
          'is-interactive': tile.kind === 'credit' && Boolean(tile.url),
          'is-anonymous': tile.kind === 'sponsor' && tile.anonymous,
        }"
        @click="handleTileClick(tile)"
      >
        <template v-if="tile.kind === 'sponsor'">
          <span
            v-if="tile.anonymous"
            class="sponsor-avatar is-anon"
            aria-hidden="true"
          >
            <UserRound :size="15" :stroke-width="1.8" />
          </span>
          <img
            v-else
            class="sponsor-avatar"
            :class="{ 'is-flagship': tile.isFlagship }"
            :src="resolveSponsorAvatarSrc(tile)"
            :alt="`${tile.displayName} 的头像`"
            loading="lazy"
            decoding="async"
            @error="markAvatarFailed(tile.baseKey)"
          />

          <div class="tile-content">
            <div class="tile-top">
              <strong class="tile-name" :class="resolveNameTone(tile)">{{ tile.displayName }}</strong>
              <span class="tile-meta" :class="{ 'is-flagship': tile.isFlagship }">{{ tile.tierName }}</span>
            </div>
            <p v-if="tile.message" class="tile-quote">“{{ tile.message }}”</p>
            <p v-else class="tile-sub">{{ tile.anonymous ? '匿名赞助支持' : '感谢赞助支持' }}</p>
          </div>
        </template>

        <template v-else>
          <div class="tile-content">
            <div class="tile-top">
              <strong class="tile-name" :class="resolveNameTone(tile)">{{ tile.name }}</strong>
              <span class="tile-meta">{{ tile.groupTitle }}</span>
              <ExternalLink v-if="tile.url" :size="11" :stroke-width="1.9" class="tile-ext" />
            </div>
            <p class="tile-sub">{{ tile.role }}</p>
          </div>
        </template>
      </component>
    </div>
  </section>
</template>

<style scoped lang="scss">
.marquee-section {
  display: flex;
  width: 100%;
  flex: 1;
  flex-direction: column;
  justify-content: center;
  gap: 14px;
  padding: 6px 0 12px;
}

.marquee-bar {
  display: flex;
  width: 100%;
  max-width: 1100px;
  margin: 0 auto;
  padding: 0 32px;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.marquee-bar-left {
  display: flex;
  align-items: baseline;
  gap: 10px;
}

.bar-label {
  color: var(--ds-text-muted);
  font-size: 12px;
  font-weight: 500;
}

.bar-sync {
  color: var(--ds-text-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  opacity: 0.72;
}

.marquee-bar-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

.bar-btn {
  appearance: none;
  display: inline-flex;
  height: 25px;
  align-items: center;
  gap: 5px;
  padding: 0 9px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 3px;
  background: transparent;
  color: var(--ds-text-muted);
  font-family: inherit;
  font-size: 11px;
  cursor: pointer;
  transition:
    border-color 160ms ease,
    color 160ms ease;
}

.bar-btn:hover:not(:disabled) {
  border-color: var(--ds-border-default);
  color: var(--ds-text-primary);
}

.bar-btn:disabled {
  opacity: 0.52;
  cursor: default;
}

.marquee-stage {
  display: flex;
  width: 100%;
  flex-direction: column;
  gap: 11px;
  overflow: hidden;
  -webkit-mask-image: linear-gradient(90deg, transparent 0%, #000 72px, #000 calc(100% - 72px), transparent 100%);
  mask-image: linear-gradient(90deg, transparent 0%, #000 72px, #000 calc(100% - 72px), transparent 100%);
}

.static-wall {
  display: flex;
  width: 100%;
  max-width: 1100px;
  margin: 0 auto;
  padding: 0 32px;
  flex-wrap: wrap;
  gap: 11px;
}

.lane-viewport {
  width: 100%;
  overflow: hidden;
}

.lane-mover {
  display: flex;
  width: max-content;
  gap: 11px;
  will-change: transform;
  animation: credits-marquee var(--lane-duration, 46s) linear var(--lane-delay, 0s) infinite;
}

.lane-mover.is-reverse {
  animation-direction: reverse;
}

.marquee-section.is-paused .lane-mover {
  animation-play-state: paused;
}

@media (hover: hover) and (pointer: fine) {
  .lane-viewport:hover .lane-mover {
    animation-play-state: paused;
  }
}

.lane-track {
  display: flex;
  flex: none;
  align-items: stretch;
  gap: 11px;
}

// =============== 致谢墙卡片 ===============
.wall-tile {
  appearance: none;
  display: flex;
  min-width: 236px;
  max-width: 368px;
  align-items: center;
  gap: 11px;
  padding: 13px 16px;
  border: 1px solid var(--ds-border-default);
  border-radius: 3px;
  background: var(--wall-surface);
  color: var(--ds-text-primary);
  font-family: inherit;
  text-align: left;
  transition:
    border-color 160ms ease,
    background-color 160ms ease;
}

.wall-tile.is-interactive {
  cursor: pointer;
}

@media (hover: hover) and (pointer: fine) {
  .wall-tile.is-interactive:hover {
    border-color: var(--ds-border-strong);
    background: var(--wall-surface-elevated);
  }

  .wall-tile.is-interactive:hover .tile-ext {
    color: var(--ds-text-primary);
  }
}

.wall-tile.is-flagship {
  border-color: var(--ds-featured-border);
  background: var(--wall-surface-elevated);
}

.wall-tile.is-anonymous {
  border-style: dashed;
}

// 用户赞助卡片左侧头像（圆形裁剪，与社区帖子作者头像规范一致）
.sponsor-avatar {
  display: grid;
  width: 34px;
  height: 34px;
  flex: 0 0 34px;
  place-items: center;
  border: 1px solid var(--ds-border-default);
  border-radius: 50%;
  background: var(--wall-recess);
  object-fit: cover;
}

.sponsor-avatar.is-flagship {
  border-color: var(--ds-title-sponsor-border);
}

.sponsor-avatar.is-anon {
  border-style: dashed;
  color: var(--ds-text-muted);
}

.tile-content {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 3px;
}

.tile-top {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 8px;
}

.tile-name {
  overflow: hidden;
  color: var(--ds-text-primary);
  font-size: 13px;
  font-weight: 600;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: color 160ms ease;
}

.tile-name.tone-sponsor-top {
  color: var(--wall-name-sponsor-top);
}

.tile-name.tone-sponsor {
  color: var(--wall-name-sponsor);
}

.tile-name.tone-sponsor-anon {
  color: var(--ds-text-secondary);
  font-weight: 500;
}

.tile-name.tone-cocreate {
  color: var(--wall-name-cocreate);
}

.tile-name.tone-ecosystem {
  color: var(--wall-name-ecosystem);
}

.tile-name.tone-modders {
  color: var(--wall-name-modders);
}

.tile-meta {
  flex: none;
  color: var(--ds-text-muted);
  font-size: 11px;
  white-space: nowrap;
}

.tile-meta.is-flagship {
  color: var(--wall-gold);
}

.tile-ext {
  flex: none;
  margin-left: auto;
  color: var(--ds-text-muted);
  transition: color 160ms ease;
}

.tile-quote,
.tile-sub {
  margin: 0;
  overflow: hidden;
  font-size: 11.5px;
  line-height: 1.45;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tile-quote {
  color: var(--ds-text-secondary);
}

.tile-sub {
  color: var(--ds-text-muted);
}

.spin-icon {
  animation: wall-btn-spin 0.9s linear infinite;
}

@keyframes wall-btn-spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

@keyframes credits-marquee {
  from {
    transform: translate3d(0, 0, 0);
  }
  to {
    transform: translate3d(calc(-50% - 5.5px), 0, 0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .marquee-stage {
    max-width: 1100px;
    margin: 0 auto;
    padding: 0 32px;
    -webkit-mask-image: none;
    mask-image: none;
  }

  .lane-mover {
    width: 100%;
    animation: none;
  }

  .lane-track[aria-hidden='true'] {
    display: none;
  }

  .lane-track {
    width: 100%;
    flex-wrap: wrap;
  }

  .spin-icon {
    animation: none;
  }
}
</style>
