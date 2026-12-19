import {onBeforeUnmount, onDeactivated, ref, watch} from 'vue'
import {useMessage} from 'naive-ui'
import {releaseForumLocalPreviews, selectForumCropImage, type CropImageKind} from '../services/forum'
import {formatErrorMessage} from '../utils/format'

// =============== 头像与个人主页封面的原生选图 ===============
// 说明：将受控本地预览读成裁剪器接受的文件，与拖入图片共用同一套裁剪流程。
// 边界：关闭、切换账号或离开页面时丢弃过期结果；读取结束后释放预览令牌。
export function useCropImagePicker(
  kind: CropImageKind,
  scope: () => string | undefined,
  onSelect: (file: File) => void,
) {
  const message = useMessage()
  const picking = ref(false)
  let activeRequest: AbortController | undefined

  const invalidate = (): void => activeRequest?.abort()
  watch(scope, invalidate, {flush: 'sync'})
  onBeforeUnmount(invalidate)
  onDeactivated(invalidate)

  async function pick(): Promise<void> {
    if (!scope() || picking.value) return
    const request = new AbortController()
    activeRequest = request
    picking.value = true
    let previewToken: string | undefined
    try {
      const selected = await selectForumCropImage(kind)
      previewToken = selected?.previewToken
      if (request.signal.aborted || !selected?.previewUrl) return

      const response = await fetch(selected.previewUrl, {signal: request.signal})
      if (!response.ok) throw new Error('无法读取所选图片，请重新选择。')
      const blob = await response.blob()
      if (!blob.size) throw new Error('所选图片内容为空，请重新选择。')
      if (!request.signal.aborted) {
        onSelect(new File([blob], selected.name, {type: blob.type}))
      }
    } catch (error) {
      if (!request.signal.aborted) message.error(formatErrorMessage(error))
    } finally {
      activeRequest = undefined
      picking.value = false
      if (previewToken) void releaseForumLocalPreviews([previewToken])
    }
  }

  return {pick, picking}
}
