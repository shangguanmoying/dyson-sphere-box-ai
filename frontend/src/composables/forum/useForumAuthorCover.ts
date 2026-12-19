import {computed, ref, watch} from 'vue'
import {serverAddressReady, serverEffectiveAddress} from '../../pages/services/server'
import {buildForumAuthorBannerUrl} from '../../services/forum'
import {resolveBannerImageUrl} from '../../utils/community'

/** 名片封面优先使用作者自定义横幅，缺失或加载失败时回退到头衔底图。 */
export function useForumAuthorCover(
  authorId: () => number | undefined,
  banner: () => string | undefined,
  titleCover: () => string | undefined,
) {
  const customSource = computed(() => buildForumAuthorBannerUrl(authorId() ?? 0, banner()))
  const titleSource = computed(() => resolveBannerImageUrl(
    titleCover()?.trim() ?? '', serverEffectiveAddress.value, serverAddressReady.value,
  ))
  const failedCustom = ref('')
  const failedTitle = ref('')
  watch(customSource, () => { failedCustom.value = '' })
  watch(titleSource, () => { failedTitle.value = '' })
  const customUrl = computed(() => failedCustom.value === customSource.value ? '' : customSource.value)
  const titleUrl = computed(() => failedTitle.value === titleSource.value ? '' : titleSource.value)
  const coverUrl = computed(() => customUrl.value || titleUrl.value)

  function onError(event: Event): void {
    const image = event.currentTarget
    if (!(image instanceof HTMLImageElement)) return
    const source = image.getAttribute('src')
    if (source && source === customSource.value) failedCustom.value = source
    if (source && source === titleSource.value) failedTitle.value = source
  }

  return {customUrl, titleUrl, coverUrl, onError}
}
