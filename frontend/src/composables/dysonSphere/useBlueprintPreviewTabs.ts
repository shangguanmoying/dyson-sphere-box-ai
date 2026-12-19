import {readonly, ref} from 'vue'

type PreviewTab = 'preview' | 'algorithm' | 'analysis'

const previewTabs: {key: PreviewTab; label: string}[] = [
  {key: 'preview', label: '立体蓝图预览'},
  {key: 'algorithm', label: '平面预览（内测版）'},
  {key: 'analysis', label: '量化分析'},
]

// =============== 预览标签页 ===============
// 职责：记录用户选择的预览标签和各面板的首次挂载状态。
// 边界：只有标签选择入口可切换视图，已挂载的舞台由页面控制可见性。
export const useBlueprintPreviewTabs = () => {
  const tab = ref<PreviewTab>('preview')
  const algorithmMounted = ref(false)
  const analysisMounted = ref(false)

  const selectTab = (key: PreviewTab): void => {
    if (key === 'algorithm') algorithmMounted.value = true
    if (key === 'analysis') analysisMounted.value = true
    tab.value = key
  }
  return {tab: readonly(tab), previewTabs, algorithmMounted, analysisMounted, selectTab}
}
