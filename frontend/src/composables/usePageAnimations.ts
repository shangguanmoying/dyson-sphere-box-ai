import { readonly, ref } from 'vue';
import { GetConfig, SetConfig } from '../../wailsjs/go/system/ConfigurationService';

// =============== 页面动画偏好 ===============
// 说明：启动读取前直接切页。没有保存过偏好时默认开启。
const configGroup = 'System';
const configKey = 'PageAnimations';
const pageAnimationsEnabled = ref(false);
const pageAnimationsReady = ref(false);
const savingPageAnimations = ref(false);

async function loadPageAnimations(): Promise<void> {
  if (pageAnimationsReady.value) {
    return;
  }
  try {
    pageAnimationsEnabled.value = await GetConfig(configGroup, configKey) !== 'false';
  } catch {
    pageAnimationsEnabled.value = true;
  } finally {
    pageAnimationsReady.value = true;
  }
}

// 写入成功后统一切换路由和内部视图的过渡。失败时保留上次已保存的值。
async function setPageAnimations(enabled: boolean): Promise<void> {
  if (!pageAnimationsReady.value || savingPageAnimations.value || pageAnimationsEnabled.value === enabled) {
    return;
  }
  savingPageAnimations.value = true;
  try {
    await SetConfig(configGroup, configKey, String(enabled));
    pageAnimationsEnabled.value = enabled;
  } finally {
    savingPageAnimations.value = false;
  }
}

/** 提供全局设置与各页面过渡共用的动画偏好。 */
export function usePageAnimations() {
  return {
    pageAnimationsEnabled: readonly(pageAnimationsEnabled),
    pageAnimationsReady: readonly(pageAnimationsReady),
    savingPageAnimations: readonly(savingPageAnimations),
    loadPageAnimations,
    setPageAnimations,
  };
}
