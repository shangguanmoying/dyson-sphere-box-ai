import {useMessage} from 'naive-ui';
import {onBeforeUnmount, onMounted, shallowRef, watch} from 'vue';
import {useRouter} from 'vue-router';

import {ConsumePendingDeepLink} from '../../../wailsjs/go/main/App';
import {EventsOn} from '../../../wailsjs/runtime/runtime';
import {accountSessionKey, accountSessionReady, requestOpenAccountModal} from '../../pages/services/account';
import {serverAddressReady} from '../../pages/services/server';

// =============== 待处理的论坛分享 ===============
// 说明：桌面唤起与搜索栏共同提交意图，论坛激活后按当前会话解析。
export const pendingShareCode = shallowRef<string>();
export const pendingShareRevision = shallowRef(0);

/** 暂存要打开的分享短码；重复唤起同一短码时递增修订号以重新触发登录引导或页面跳转。 */
export function requestForumShare(code: string): void {
  pendingShareCode.value = code;
  pendingShareRevision.value += 1;
}

// =============== 桌面事件与登录续跳 ===============
// 说明：应用根部只安装一个监听。Wails 事件用来唤醒读取，绑定统一交付冷启动和热启动参数。
/** 监听桌面深链、引导登录，并在会话和服务器地址就绪后导航至论坛。 */
export function useForumDeepLink(): void {
  const router = useRouter();
  const message = useMessage();
  let unsubscribe: (() => void) | undefined;
  let disposed = false;
  let draining = false;
  let drainRequested = false;
  let loginPromptRevision = -1;

  async function drainPendingLinks(): Promise<void> {
    drainRequested = true;
    if (draining) return;
    draining = true;
    try {
      while (drainRequested && !disposed) {
        drainRequested = false;
        while (!disposed) {
          const target = await ConsumePendingDeepLink();
          if (!target || disposed) break;
          requestForumShare(target.shareCode);
        }
      }
    } catch (error) {
      console.warn('读取桌面分享深链失败', error);
    } finally {
      draining = false;
    }
  }

  watch([pendingShareCode, pendingShareRevision, accountSessionReady, accountSessionKey, serverAddressReady], ([code, revision, ready, key, serverReady]) => {
    if (!code || key) loginPromptRevision = -1;
    if (!code || !ready) return;
    if (!key) {
      if (loginPromptRevision === revision) return;
      loginPromptRevision = revision;
      message.info('请先登录社区账号以查看分享的帖子');
      requestOpenAccountModal();
      return;
    }
    if (serverReady && router.currentRoute.value.path !== '/community/forum') {
      void router.push('/community/forum').catch((error: unknown) => {
        console.warn('打开论坛分享页面失败', error);
        message.error('无法打开论坛页面，请稍后重试');
      });
    }
  });

  onMounted(() => {
    const runtime = (window as Window & {runtime?: {EventsOnMultiple?: unknown}}).runtime;
    if (typeof runtime?.EventsOnMultiple !== 'function') return;
    unsubscribe = EventsOn('system:deepLink', () => { void drainPendingLinks(); });
    void drainPendingLinks();
  });
  onBeforeUnmount(() => {
    disposed = true;
    unsubscribe?.();
  });
}
