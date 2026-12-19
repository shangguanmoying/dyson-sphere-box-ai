<script setup lang="ts">
import {Link2} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {ref} from 'vue'

import {copyForumShareText} from '../../services/forum'
import {forumActions} from '../../services/forum-repository'
import {formatErrorMessage} from '../../utils/format'

// =============== 快捷复制分享 ===============
// 说明：列表和详情共用无浮层按钮，直接复制服务端返回的标题与短链。
const props = defineProps<{readonly postId: number}>()
const message = useMessage()
const copying = ref(false)

/** 在请求或复制期间忽略重复点击。 */
async function copyShare(): Promise<void> {
  if (copying.value) return
  copying.value = true
  try {
    const {copyText} = await forumActions.createShare(props.postId)
    await copyForumShareText(copyText)
    message.success('已复制标题和链接')
  } catch (error) {
    message.error(formatErrorMessage(error))
  } finally {
    copying.value = false
  }
}
</script>

<template>
  <!-- ~ 一键复制分享入口 -->
  <!-- * 交互：点击直接写入剪贴板，加载期间禁止重复提交，操作不会打开所在帖子。 -->
  <!-- * 边界：由调用方按帖子公开状态决定是否渲染。 -->
  <n-tooltip>
    <template #trigger>
      <n-button
        text
        size="tiny"
        class="share-copy-button"
        aria-label="复制标题和链接"
        :loading="copying"
        @click.stop="copyShare"
        @keydown.enter.stop
        @keydown.space.stop
      >
        <template #icon><Link2 :size="14" aria-hidden="true" /></template>
      </n-button>
    </template>
    复制标题和链接
  </n-tooltip>
</template>

<style scoped lang="scss">
.share-copy-button {
  inline-size: 24px;
  block-size: 24px;
  color: var(--ds-text-secondary);

  &:hover,
  &:focus-visible {
    color: var(--ds-brand);
  }
}
</style>
