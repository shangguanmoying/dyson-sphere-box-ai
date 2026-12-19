import {nextTick, readonly, ref} from 'vue'
import {usePageAnimations} from '../usePageAnimations'

/** 只在一次静默投影提交或列表增删的渲染周期中启用列表过渡。 */
export function useForumListMotion(options?: {readonly allowReducedMotionFade?: boolean}) {
  const {pageAnimationsEnabled} = usePageAnimations()
  const animate = ref(false)
  let revision = 0

  function stop(): void {
    revision++
    animate.value = false
  }

  function start(): void {
    if (!pageAnimationsEnabled.value) return
    if (!options?.allowReducedMotionFade && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const current = ++revision
    animate.value = true
    void nextTick(() => {
      if (current === revision) stop()
    })
  }

  return {animate: readonly(animate), start, stop}
}
