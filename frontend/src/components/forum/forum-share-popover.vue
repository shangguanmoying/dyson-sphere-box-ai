<script setup lang="ts">
import {Share2} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed, onDeactivated, ref, watch} from 'vue'

import {accountSessionKey} from '../../pages/services/account'
import {copyForumShareText} from '../../services/forum'
import {useForumPostShare} from '../../services/forum-repository'
import {formatErrorMessage} from '../../utils/format'
import {createQrCodeSvg} from '../../utils/qrcode'

// =============== 分享浮层状态 ===============
// 说明：浮层展示本次打开时服务端确认的规范短链，关闭或切号时释放当前回执。
const props = defineProps<{readonly postId: number}>()
const message = useMessage()
const open = ref(false)
const copying = ref<'text' | 'url'>()
const {data: share, error, isPending: loading, mutate, reset} = useForumPostShare()
const qrSource = computed(() => {
  if (!share.value) return ''
  try {
    return `data:image/svg+xml,${encodeURIComponent(createQrCodeSvg(share.value.shareUrl))}`
  } catch (error) {
    if (error instanceof RangeError) return ''
    throw error
  }
})

watch(accountSessionKey, () => { open.value = false })
watch(open, (shown) => {
  if (shown) loadShare()
  else reset()
})
onDeactivated(() => { open.value = false })

/** 请求当前帖子的分享回执，失败时允许显式重试。 */
function loadShare(): void {
  if (!loading.value) mutate(props.postId)
}

/** 复制回执中的原始文案或规范短链，避免并发写入剪贴板。 */
async function copyShare(kind: 'text' | 'url'): Promise<void> {
  if (!share.value || copying.value) return
  copying.value = kind
  try {
    await copyForumShareText(kind === 'text' ? share.value.copyText : share.value.shareUrl)
    message.success(kind === 'text' ? '已复制标题和链接' : '已复制短链')
  } catch (error) {
    message.error(formatErrorMessage(error))
  } finally {
    copying.value = undefined
  }
}
</script>

<template>
  <!-- ~ 公开帖子分享浮层 -->
  <!-- * 说明：展示规范短链、两种复制方式、白底矢量二维码和访客权限范围。 -->
  <!-- * 交互：点击分享拉取回执，失败展示重试；二维码不依赖网络。 -->
  <n-popover v-model:show="open" trigger="click" placement="bottom-end" raw :show-arrow="false">
    <template #trigger>
      <n-button size="small" type="primary" secondary :aria-expanded="open">
        <template #icon><Share2 :size="14" aria-hidden="true" /></template>
        分享
      </n-button>
    </template>
    <section class="share-panel" aria-label="帖子分享" @keydown.esc.stop="open = false">
      <div v-if="error" class="share-status">
        <p role="alert">{{ formatErrorMessage(error) }}</p>
        <n-button size="small" secondary @click="loadShare">重试</n-button>
      </div>
      <template v-else-if="share">
        <p class="share-url type-mono" aria-label="规范短链">{{ share.shareUrl }}</p>
        <div class="share-actions">
          <n-button size="small" type="primary" :loading="copying === 'text'" :disabled="copying === 'url'" @click="copyShare('text')">
            复制标题和链接
          </n-button>
          <n-button size="small" secondary :loading="copying === 'url'" :disabled="copying === 'text'" @click="copyShare('url')">
            仅复制短链
          </n-button>
        </div>
        <img v-if="qrSource" class="share-qr" :src="qrSource" width="160" height="160" alt="帖子分享链接二维码" />
        <p v-else class="share-hint">链接过长，无法生成二维码，请复制短链。</p>
        <p class="share-hint">访客打开仅可阅读正文与配图，蓝图预览与附件需在盒子内打开</p>
      </template>
      <p v-else class="share-status" role="status">正在获取分享链接…</p>
    </section>
  </n-popover>
</template>

<style scoped lang="scss">
.share-panel {
  display: grid;
  gap: 10px;
  width: min(350px, calc(100vw - 24px));
  padding: 12px;
  border: 1px solid var(--ds-border-default);
  border-radius: 4px;
  background: var(--ds-bg-panel-elevated);
  color: var(--ds-text-primary);
  font-size: 12px;
}

.share-url {
  padding: 7px 8px;
  border: 1px solid var(--ds-border-subtle);
  border-radius: 4px;
  color: var(--ds-text-secondary);
  overflow-wrap: anywhere;
  user-select: text;
}

.share-actions,
.share-status {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.share-status [role='alert'] {
  color: var(--ds-error);
}

.share-qr {
  display: block;
  justify-self: center;
}

.share-hint {
  color: var(--ds-text-secondary);
  line-height: 1.55;
}
</style>
