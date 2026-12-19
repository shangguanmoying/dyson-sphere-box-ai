<script setup lang="ts">
import {AlertCircle, ArrowRight, ChevronRight, PenSquare, RefreshCw} from '@lucide/vue'
import {computed, nextTick, ref, watch} from 'vue'
import CommunityBannerCarousel from '../../components/community/community-banner-carousel.vue'
import CommunityPostCard from '../../components/community/community-post-card.vue'
import CommunityPostCardSkeleton from '../../components/community/community-post-card-skeleton.vue'
import {useBlockScrollRail} from '../../composables/community/useBlockScrollRail'
import {useCommunityHome} from '../../composables/community/useCommunityHome'
import {accountSessionKey} from '../../pages/services/account'

definePage({meta: {layout: 'main', title: '首页', keepAlive: true}})

// =============== 社区首页编排 ===============
// 说明：两层纯横向结构：顶部 3D 景深轮播 + 下方「大家正在聊」双行 16:9 网易云无底框通透卡区块横滑轨。
// 边界：两块数据各自独立加载与重试；轮播为空时展示紧凑焦点空态引导；讨论墙按可视完整列划分为离散区块并采用强缓出滚动，触达尾部自动追加分页。

const home = useCommunityHome()
const {
  active,
  isAuthenticated,
  serverAddress,
  serverAddressReady,
  visibleBanners,
  bannersLoading,
  bannersLoaded,
  bannersError,
  bannersUnsupported,
  activeBannerIndex,
  busyBannerId,
  discussionPageSize,
  posts,
  postsHasMore,
  postsCapped,
  postsLoading,
  postsLoadingMore,
  postsError,
} = home

// =============== 讨论墙区块进度横滑绑定 ===============
const discussionRailRef = ref<HTMLElement | null>(null)
const discussionGridRef = ref<HTMLElement | null>(null)
const railSentinelRef = ref<HTMLElement | null>(null)

const rail = useBlockScrollRail({
  railRef: discussionRailRef,
  gridRef: discussionGridRef,
  sentinelRef: railSentinelRef,
  itemCount: computed(() => posts.value.length),
  hasMore: postsHasMore,
  loading: postsLoading,
  loadingMore: postsLoadingMore,
  onLoadMore: () => {
    void home.loadMorePosts()
  },
})

const {
  colsPerBlock,
  gridStyle,
  blockCount,
  activeBlockIndex,
} = rail

const showRailProgress = computed(() => posts.value.length > 0 && (blockCount.value > 1 || postsHasMore.value || postsCapped.value))
const skeletonSlotCount = computed(() => Math.max(4, colsPerBlock.value * 2))
const coverRetryEpoch = ref(0)

// 同步当前横向视口所在的热门讨论页码，供切回前台时仅按需校准首页与当前停留页。
watch([activeBlockIndex, colsPerBlock, () => posts.value.length], () => {
  const cardsPerBlock = Math.max(2, colsPerBlock.value * 2)
  const visibleEndIndex = (activeBlockIndex.value + 1) * cardsPerBlock
  home.setVisiblePage(Math.ceil(visibleEndIndex / discussionPageSize))
}, {immediate: true})

// 刷新首页或切换账号作用域时将讨论墙横滑轨道复位到起点，避免停留在已失效区块；同时允许先前加载失败的帖子封面重试。
async function handleRefreshAll(): Promise<void> {
  rail.resetToStart()
  await home.refreshAll()
  coverRetryEpoch.value += 1
  await nextTick()
  rail.resetToStart()
}

watch(accountSessionKey, () => {
  rail.resetToStart()
})
</script>

<template>
  <!-- ~ 社区首页主画布 -->
  <!-- * 说明：直接浮于宇宙背景之上，呈现「3D 景深轮播」与「大家正在聊」两层横向结构 -->
  <!-- * 交互：轮播支持切换与帖子/公告/外链跳转；下方支持横向滚动、区块进度切换、追加分页与刷新 -->
  <!-- * 依赖：useCommunityHome、CommunityBannerCarousel 与 CommunityPostCard -->
  <!-- * 边界：未登录态由 MainLayout 门禁拦截；任一区块异常独立展示重试，不牵连另一区块 -->
  <section class="community-home" aria-label="社区首页">
    <div v-if="!isAuthenticated" class="home-auth-hint">
      <h2>登录后浏览社区首页</h2>
      <p>点击左侧栏头像登录戴森球盒子账号，即可查看最新社区动态与讨论。</p>
    </div>

    <div v-else class="home-bands">
      <!-- ~ 第一层：顶部 3D 景深层叠轮播 -->
      <!-- * 说明：首次加载展示昼夜配对的 3D 景深哑光占位底图与轻柔扫光；异常展示独立重试条；空数据时呈现紧凑焦点空态，有数据时切换完整 3D 轮播 -->
      <!-- * 边界：轮播异常或空态均不阻断下方讨论墙加载与浏览 -->
      <div v-if="bannersLoading && !bannersLoaded" class="banner-skeleton-stage" role="status" aria-label="正在读取社区轮播">
        <div class="banner-skeleton-deck" aria-hidden="true">
          <div class="banner-skeleton-wing is-left" />

          <article class="banner-skeleton-center">
            <div class="banner-skeleton-media">
              <div class="banner-skeleton-sheen" />
              <div class="banner-skeleton-rim" />
            </div>

            <div class="banner-skeleton-overlay">
              <div class="banner-skeleton-copy">
                <span class="banner-skeleton-title ds-skel" />
                <span class="banner-skeleton-sub ds-skel ds-skel-soft" />
              </div>
            </div>
          </article>

          <div class="banner-skeleton-wing is-right" />
        </div>
        <div class="banner-skeleton-dots" aria-hidden="true">
          <span class="is-active" />
          <span />
          <span />
        </div>
      </div>

      <div v-else-if="bannersError && visibleBanners.length === 0" class="banner-error-strip" role="alert">
        <div class="banner-error-copy">
          <AlertCircle :size="15" aria-hidden="true" />
          <span>{{ bannersError }}</span>
        </div>
        <n-button size="tiny" secondary @click="home.loadBanners(true)">重新加载轮播</n-button>
      </div>

      <CommunityBannerCarousel
        v-else-if="visibleBanners.length > 0"
        v-model:active-index="activeBannerIndex"
        :items="visibleBanners"
        :busy-banner-id="busyBannerId"
        :server-address="serverAddress"
        :server-address-ready="serverAddressReady"
        :active="active"
        @select="home.handleBannerSelect"
      />

      <section v-else class="banner-empty-stage" aria-label="社区焦点轮播空状态">
        <div class="banner-empty-copy">
          <span class="banner-empty-kicker type-display">COMMUNITY DISPATCH</span>
          <h2 class="banner-empty-title">
            {{ bannersUnsupported ? '当前服务器暂未开启社区焦点轮播' : '暂无进行中的社区焦点轮播' }}
          </h2>
          <p class="banner-empty-desc">
            {{
              bannersUnsupported
                ? '旧版社区服务未提供轮播接口，你仍可直接浏览下方讨论墙或前往论坛发帖交流。'
                : '版本新闻、社区活动、合作推广与精选推荐在管理后台启用并进入排期窗口后将自动展示于此。'
            }}
          </p>
        </div>

        <div class="banner-empty-actions">
          <button
            v-if="!bannersUnsupported"
            type="button"
            class="empty-action-btn"
            :disabled="bannersLoading"
            @click="home.loadBanners(true)"
          >
            <RefreshCw :size="13" :class="{'is-spin': bannersLoading}" aria-hidden="true" />
            <span>{{ bannersLoading ? '刷新中…' : '刷新焦点' }}</span>
          </button>
          <button
            type="button"
            class="empty-action-btn is-primary"
            @click="home.openForum()"
          >
            <span>进入论坛</span>
            <ArrowRight :size="13" aria-hidden="true" />
          </button>
        </div>
      </section>

      <!-- ~ 第二层：大家正在聊（双行横向滑轨 · 16:9 网易云无底框通透卡） -->
      <!-- * 说明：左侧标题直达论坛，右侧保留刷新入口 -->
      <!-- * 交互：点击卡片跳入论坛帖子详情；横滑或滚轮触达尾部时自动加载下一页并按 ID 去重 -->
      <!-- * 边界：无可见滚动条与加载更多按钮；空态引导前往论坛，失败态支持单独重试 -->
      <section class="discussion-band" aria-label="大家正在聊">
        <header class="band-head">
          <div class="band-head-left">
            <button type="button" class="band-title-btn" @click="home.openForum()">
              <span>大家正在聊</span>
              <ChevronRight :size="16" class="band-title-chevron" aria-hidden="true" />
            </button>
          </div>

          <div class="band-head-right">
            <div class="rail-controls">
              <n-tooltip>
                <template #trigger>
                  <button
                    type="button"
                    class="rail-icon-btn"
                    :class="{'is-spinning': postsLoading || bannersLoading}"
                    :disabled="postsLoading || bannersLoading"
                    aria-label="刷新社区首页"
                    @click="handleRefreshAll()"
                  >
                    <RefreshCw :size="14" aria-hidden="true" />
                  </button>
                </template>
                刷新首页
              </n-tooltip>
            </div>
          </div>
        </header>

        <div v-if="postsError && posts.length === 0" class="band-state is-error" role="alert">
          <p>{{ postsError }}</p>
          <n-button size="small" secondary @click="home.loadPosts(true, true)">重新加载</n-button>
        </div>

        <div v-else-if="postsLoading && posts.length === 0" class="dual-row-rail" role="status" aria-label="正在加载帖子">
          <div class="dual-row-grid" :style="gridStyle">
            <CommunityPostCardSkeleton
              v-for="index in skeletonSlotCount"
              :key="index"
              :variant-index="index - 1"
            />
          </div>
        </div>

        <div v-else-if="posts.length === 0" class="band-state is-empty">
          <h3>暂时还没有讨论</h3>
          <p>前往社区论坛分享你的蓝图、存档、模组心得或建设思路。</p>
          <n-button type="primary" secondary size="small" @click="home.openForum()">
            <template #icon><PenSquare :size="14" /></template>
            前往论坛
          </n-button>
        </div>

        <template v-else>
          <div
            ref="discussionRailRef"
            class="dual-row-rail"
            @scroll.passive="rail.handleRailScroll"
            @wheel="rail.handleRailWheel"
            @pointerdown="rail.handleRailPointerDown"
            @keydown="rail.handleRailKeydown"
          >
            <div ref="discussionGridRef" class="dual-row-grid" :style="gridStyle">
              <CommunityPostCard
                v-for="item in posts"
                :key="item.id"
                :post="item"
                :server-address="serverAddress"
                :server-address-ready="serverAddressReady"
                :active="active"
                :retry-epoch="coverRetryEpoch"
                @open="home.openPost"
              />

              <template v-if="postsLoadingMore">
                <CommunityPostCardSkeleton
                  v-for="index in 2"
                  :key="`more-${index}`"
                  :variant-index="posts.length + index - 1"
                  aria-label="正在加载更多帖子"
                />
              </template>
            </div>

            <div
              v-if="postsHasMore"
              ref="railSentinelRef"
              class="rail-sentinel"
              aria-hidden="true"
            />
          </div>

          <!-- ~ 讨论墙区块进度指示条 -->
          <!-- * 说明：可视化呈现当前区块进度，视觉语言与顶部焦点轮播指示条保持一致 -->
          <!-- * 交互：点击任一区块段缓动跳转至对应区块；末尾若仍有远端分页可点击尾点触发预加载并续滑 -->
          <!-- * 依赖：blockCount、activeBlockIndex、postsHasMore 与 postsLoadingMore -->
          <!-- * 边界：仅 1 个区块且无后续分页时自动隐藏；超过 12 个区块时转为连续进度轨道避免指示条过长 -->
          <div
            v-if="showRailProgress"
            class="rail-progress"
            aria-label="讨论墙区块进度"
          >
            <div
              v-if="blockCount <= 12"
              class="rail-progress-segments"
              role="tablist"
              aria-label="切换讨论墙区块"
            >
              <button
                v-for="blockNum in blockCount"
                :key="blockNum"
                type="button"
                role="tab"
                class="rail-progress-seg"
                :class="{
                  'is-active': blockNum - 1 === activeBlockIndex,
                  'is-passed': blockNum - 1 < activeBlockIndex,
                }"
                :aria-selected="blockNum - 1 === activeBlockIndex"
                :aria-label="`第 ${blockNum} / ${blockCount} 区块`"
                @click="rail.scrollToBlock(blockNum - 1)"
              />
              <button
                v-if="postsHasMore"
                type="button"
                class="rail-progress-more"
                :class="{'is-loading': postsLoadingMore}"
                :disabled="postsLoadingMore"
                :aria-label="postsLoadingMore ? '正在加载更多讨论区块' : '加载下一批讨论区块'"
                @click="rail.requestMoreAndAdvance()"
              />
            </div>

            <div
              v-else
              class="rail-progress-track"
              role="progressbar"
              :aria-valuenow="activeBlockIndex + 1"
              :aria-valuemin="1"
              :aria-valuemax="blockCount"
              aria-label="讨论墙区块进度"
            >
              <span
                class="rail-progress-fill"
                :style="{transform: `scaleX(${(activeBlockIndex + 1) / blockCount})`}"
              />
            </div>

            <button
              v-if="postsCapped"
              type="button"
              class="rail-progress-forum-link"
              @click="home.openForum()"
            >
              <span>前往论坛看全部</span>
              <ArrowRight :size="12" aria-hidden="true" />
            </button>
          </div>
        </template>
      </section>
    </div>
  </section>
</template>

<style scoped lang="scss">
.community-home {
  width: 100%;
  height: 100%;
  overflow-y: auto;
  overflow-x: hidden;
  padding: clamp(18px, 2.2vw, 28px) var(--ds-page-padding-x) var(--ds-page-padding-bottom);
  color: var(--ds-text-primary);
  scrollbar-width: none;
  -ms-overflow-style: none;

  &::-webkit-scrollbar {
    display: none;
  }
}

.home-auth-hint {
  max-width: 420px;
  margin: 96px auto 0;
  text-align: center;

  h2 {
    margin: 0 0 10px;
    font-size: 19px;
    font-weight: 700;
  }

  p {
    margin: 0;
    font-size: 13px;
    color: var(--ds-text-muted);
    line-height: 1.8;
  }
}

.home-bands {
  // 轮播主舞台与加载骨架共用同一套响应式高度公式，大屏按容器宽与视口高协同增高，避免加载完成后发生高度跳变。
  --community-banner-stage-height: clamp(244px, min(26cqi, 35vh), 420px);
  --community-banner-stage-height-flat: clamp(232px, min(24.5cqi, 33.5vh), 400px);
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.banner-skeleton-stage {
  width: 100%;
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 10px;
  user-select: none;
}

.banner-skeleton-deck {
  position: relative;
  height: var(--community-banner-stage-height);
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  perspective: 1200px;
}

.banner-skeleton-center {
  position: relative;
  z-index: 4;
  width: 70%;
  height: 100%;
  border-radius: 4px;
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  background-color: var(--ds-bg-panel);
  box-shadow: 0 10px 28px rgb(0 0 0 / 0.08);
}

:root[data-theme='dark'] .banner-skeleton-center {
  background-color: #050a14;
  box-shadow: 0 14px 38px rgb(0 0 0 / 0.52);
}

// 轮播骨架底图：日间为纯无彩色哑光浮雕，夜间为深空戴森环地平线静帧；仅叠加一道柔和光带扫掠。
.banner-skeleton-media {
  position: absolute;
  inset: 0;
  background-image: url('../../assets/images/community/banner-loading-light.webp');
  background-size: cover;
  background-position: center;
  background-repeat: no-repeat;
}

:root[data-theme='dark'] .banner-skeleton-media {
  background-image: url('../../assets/images/community/banner-loading-dark.webp');
}

.banner-skeleton-sheen {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;

  &::after {
    content: '';
    position: absolute;
    inset: 0 -35%;
    transform: translateX(-100%);
    background: linear-gradient(
      104deg,
      transparent 30%,
      rgb(255 255 255 / 0.36) 50%,
      transparent 70%
    );
    animation: banner-loading-sheen 2.4s cubic-bezier(0.4, 0, 0.2, 1) infinite;
  }
}

:root[data-theme='dark'] .banner-skeleton-sheen::after {
  background: linear-gradient(
    104deg,
    transparent 30%,
    rgb(168 214 255 / 0.09) 50%,
    transparent 70%
  );
}

@keyframes banner-loading-sheen {
  100% {
    transform: translateX(100%);
  }
}

.banner-skeleton-rim {
  position: absolute;
  inset: 0;
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.45);
  pointer-events: none;
}

:root[data-theme='dark'] .banner-skeleton-rim {
  box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.09);
}

.banner-skeleton-overlay {
  position: relative;
  z-index: 2;
  height: 100%;
  padding: 24px 28px;
  display: flex;
  flex-direction: column;
  justify-content: center;
}

.banner-skeleton-copy {
  max-width: min(340px, 46%);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.banner-skeleton-title {
  width: clamp(168px, 78%, 248px);
  height: 16px;
  border-radius: 3px;
}

.banner-skeleton-sub {
  width: clamp(124px, 56%, 184px);
  height: 10px;
  border-radius: 3px;
}

:root[data-theme='dark'] .banner-skeleton-title {
  background: rgb(210 228 255 / 0.11);
  --ds-skel-active-shine: rgb(168 214 255 / 0.16);
}

:root[data-theme='dark'] .banner-skeleton-sub {
  background: rgb(210 228 255 / 0.065);
  --ds-skel-active-shine: rgb(168 214 255 / 0.14);
}

// 左右 3D 景深侧翼：使用柔和对称的哑光渐变底面烘托居中主视觉，避免侧翼重复露出主图的地平线弧影造成视觉重影。
.banner-skeleton-wing {
  position: absolute;
  top: 0;
  z-index: 2;
  width: 70%;
  height: 100%;
  border-radius: 4px;
  overflow: hidden;
  border: 1px solid var(--ds-border-default);
  background: linear-gradient(135deg, #ededef 0%, #e1e1e5 100%);
  opacity: 0.78;

  &.is-left {
    transform: translate3d(-30%, 0, -60px) scale(0.84) rotateY(4deg);
  }

  &.is-right {
    transform: translate3d(30%, 0, -60px) scale(0.84) rotateY(-4deg);
  }
}

:root[data-theme='dark'] .banner-skeleton-wing {
  border-color: rgb(140 170 230 / 0.12);
  background: linear-gradient(135deg, #09101f 0%, #0d172b 100%);
  opacity: 0.72;
}

.banner-skeleton-dots {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 7px;

  span {
    width: 16px;
    height: 4px;
    border-radius: 2px;
    background: var(--ds-border-subtle);

    &.is-active {
      width: 36px;
      background: var(--ds-border-default);
    }
  }
}

.ds-page-animations-off .banner-skeleton-sheen::after {
  display: none;
  animation: none;
}

.banner-error-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 16px;
  border: 1px solid var(--ds-error-border);
  border-radius: 4px;
  background: var(--ds-error-bg);
  color: var(--ds-error);
  font-size: 12.5px;
}

.banner-error-copy {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.banner-empty-stage {
  position: relative;
  min-height: 144px;
  padding: 20px 24px;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  overflow: hidden;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 16px 24px;
  background-color: var(--ds-bg-panel);
  background-image:
    linear-gradient(
      96deg,
      color-mix(in srgb, var(--ds-bg-panel) 94%, transparent) 0%,
      color-mix(in srgb, var(--ds-bg-panel) 78%, transparent) 52%,
      color-mix(in srgb, var(--ds-bg-panel) 28%, transparent) 100%
    ),
    url('../../assets/images/community/banner-loading-light.webp');
  background-size: cover;
  background-position: right center;
  background-repeat: no-repeat;
}

:root[data-theme='dark'] .banner-empty-stage {
  background-color: #050a14;
  background-image:
    linear-gradient(
      96deg,
      rgb(5 10 20 / 0.9) 0%,
      rgb(5 10 20 / 0.68) 54%,
      rgb(5 10 20 / 0.24) 100%
    ),
    url('../../assets/images/community/banner-loading-dark.webp');
}

.banner-empty-copy {
  position: relative;
  z-index: 1;
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-width: 560px;
}

.banner-empty-kicker {
  font-size: 10.5px;
  font-weight: 600;
  color: var(--ds-text-muted);
}

.banner-empty-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
  line-height: 1.35;
  color: var(--ds-text-primary);
}

.banner-empty-desc {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.65;
  color: var(--ds-text-secondary);
}

.banner-empty-actions {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.empty-action-btn {
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-secondary);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: border-color 140ms ease, color 140ms ease, background-color 140ms ease;

  &:hover:not(:disabled) {
    border-color: var(--ds-border-strong);
    color: var(--ds-text-primary);
    background: var(--ds-hover-bg);
  }

  &:disabled {
    opacity: 0.56;
    cursor: wait;
  }

  &.is-primary {
    border-color: var(--ds-brand);
    background: var(--ds-brand);
    color: var(--ds-brand-contrast-text);

    &:hover {
      border-color: var(--ds-brand-hover);
      background: var(--ds-brand-hover);
      color: var(--ds-brand-contrast-text);
    }
  }
}

// =============== 第二层：大家正在聊 ===============
.discussion-band {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.band-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px 16px;
}

.band-head-left {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 14px;
  min-width: 0;
}

.band-title-btn {
  appearance: none;
  border: none;
  background: transparent;
  padding: 0;
  font: inherit;
  font-size: 16px;
  font-weight: 700;
  color: var(--ds-text-primary);
  display: inline-flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;

  &:hover .band-title-chevron {
    color: var(--ds-brand);
    transform: translateX(2px);
  }
}

.band-title-chevron {
  color: var(--ds-text-muted);
  transition: transform 150ms ease, color 150ms ease;
}

.band-head-right {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
}

.rail-controls {
  display: flex;
  align-items: center;
  gap: 5px;
}

.rail-icon-btn {
  appearance: none;
  width: 28px;
  height: 26px;
  padding: 0;
  border-radius: 4px;
  border: 1px solid var(--ds-border-default);
  background: transparent;
  color: var(--ds-text-secondary);
  display: grid;
  place-items: center;
  cursor: pointer;
  transition:
    border-color 140ms ease,
    color 140ms ease,
    background-color 140ms ease,
    transform 140ms cubic-bezier(0.23, 1, 0.32, 1);

  &:active:not(:disabled) {
    transform: scale(0.95);
  }

  @media (hover: hover) and (pointer: fine) {
    &:hover:not(:disabled) {
      border-color: var(--ds-border-strong);
      color: var(--ds-text-primary);
      background: var(--ds-hover-bg);
    }
  }

  &:disabled {
    opacity: 0.42;
    cursor: not-allowed;
  }

  &.is-spinning svg {
    animation: community-spin 0.9s linear infinite;
  }
}

// 双行横向区块滑轨：按容器宽度自动铺满完整整数列，避免边缘截断半张卡片；配合缓动步进、滚动链隔离与底部区块进度指示。
.dual-row-rail {
  display: flex;
  align-items: stretch;
  overflow-x: auto;
  overflow-y: hidden;
  overscroll-behavior: contain;
  padding: 2px;
  scrollbar-width: none;
  -ms-overflow-style: none;

  &::-webkit-scrollbar {
    display: none;
  }
}

.dual-row-grid {
  position: relative;
  display: grid;
  flex: 0 0 auto;
  grid-auto-flow: column;
  grid-template-rows: repeat(2, auto);
  grid-auto-columns: var(--rail-col-width, minmax(236px, 256px));
  row-gap: 18px;
  column-gap: var(--rail-col-gap, 16px);
}

.rail-sentinel {
  flex: 0 0 1px;
  width: 1px;
  margin-left: -1px;
  pointer-events: none;
}

.rail-progress {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 8px 14px;
  padding-top: 2px;
}

.rail-progress-forum-link {
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: transparent;
  color: var(--ds-text-muted);
  font: inherit;
  font-size: 11.5px;
  line-height: 1.5;
  cursor: pointer;
  transition: color 140ms ease, border-color 140ms ease, background-color 140ms ease;

  @media (hover: hover) and (pointer: fine) {
    &:hover {
      color: var(--ds-brand);
      border-color: var(--ds-brand);
      background: var(--ds-hover-bg);
    }
  }
}

.rail-progress-segments {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
}

.rail-progress-seg {
  position: relative;
  width: 18px;
  height: 4px;
  padding: 0;
  border: none;
  border-radius: 2px;
  background: var(--ds-border-default);
  cursor: pointer;
  transition:
    width 240ms cubic-bezier(0.23, 1, 0.32, 1),
    background-color 180ms ease;

  // 扩大点击命中热区，保持 4px 纤细视觉的同时易于点选。
  &::before {
    content: '';
    position: absolute;
    inset: -8px -3px;
  }

  &.is-passed {
    background: color-mix(in srgb, var(--ds-brand) 42%, var(--ds-border-default));
  }

  &.is-active {
    width: 36px;
    background: var(--ds-brand);
  }

  @media (hover: hover) and (pointer: fine) {
    &:hover:not(.is-active) {
      background: var(--ds-text-muted);
    }
  }
}

.rail-progress-more {
  position: relative;
  width: 10px;
  height: 4px;
  padding: 0;
  border: 1px dashed var(--ds-text-muted);
  border-radius: 2px;
  background: transparent;
  cursor: pointer;
  opacity: 0.72;
  transition: opacity 160ms ease, border-color 160ms ease;

  &::before {
    content: '';
    position: absolute;
    inset: -8px -4px;
  }

  &.is-loading {
    cursor: wait;
    animation: rail-more-pulse 1s ease-in-out infinite;
  }

  @media (hover: hover) and (pointer: fine) {
    &:hover:not(:disabled) {
      opacity: 1;
      border-color: var(--ds-brand);
    }
  }
}

.rail-progress-track {
  position: relative;
  width: min(220px, 60%);
  height: 4px;
  border-radius: 2px;
  overflow: hidden;
  background: var(--ds-border-default);
}

.rail-progress-fill {
  display: block;
  width: 100%;
  height: 100%;
  border-radius: inherit;
  background: var(--ds-brand);
  transform-origin: left center;
  transition: transform 240ms cubic-bezier(0.23, 1, 0.32, 1);
}

.band-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 56px 20px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  text-align: center;
  color: var(--ds-text-muted);
  font-size: 13px;

  h3 {
    margin: 0;
    font-size: 16px;
    font-weight: 700;
    color: var(--ds-text-primary);
  }

  p {
    margin: 0;
    max-width: 400px;
    line-height: 1.7;
  }

  &.is-error {
    color: var(--ds-error);
    border-color: var(--ds-error-border);
    background: var(--ds-error-bg);
  }
}

.is-spin {
  animation: community-spin 0.9s linear infinite;
}

@keyframes community-spin {
  to { transform: rotate(360deg); }
}

@keyframes rail-more-pulse {
  0%, 100% { opacity: 0.38; }
  50% { opacity: 0.95; }
}

@media (min-width: 1440px) {
  .banner-skeleton-overlay {
    padding: 28px 34px;
  }

  .banner-empty-stage {
    min-height: 168px;
    padding: 24px 32px;
  }
}

@media (min-width: 1800px) {
  .banner-skeleton-overlay {
    padding: 32px 40px;
  }
}

@media (max-width: 820px) {
  .banner-skeleton-deck {
    height: 204px;
  }

  .banner-skeleton-center {
    width: 100%;
  }

  .banner-skeleton-wing {
    display: none;
  }

  .banner-skeleton-copy {
    max-width: 90%;
  }
}

@media (max-width: 720px) {
  .dual-row-grid {
    row-gap: 14px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .rail-icon-btn,
  .rail-progress-seg,
  .rail-progress-more,
  .rail-progress-fill,
  .rail-progress-forum-link {
    transition: none;
  }

  .rail-icon-btn:active:not(:disabled) {
    transform: none;
  }

  .rail-progress-more.is-loading {
    animation: none;
  }

  .banner-skeleton-sheen::after {
    display: none;
    animation: none;
  }
}
</style>
