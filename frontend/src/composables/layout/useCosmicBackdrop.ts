import {onBeforeUnmount, onMounted, type Ref, watch} from 'vue'
import {useThemeMode} from '../useThemeMode'
import {CosmosRenderer} from './cosmos/renderer'

// =============== 整窗宇宙背景 Vue 胶水 ===============
// 说明：把 CosmosRenderer 接入组件生命周期：尺寸跟随宿主、主题跟随 useThemeMode、
//       指针驱动视差、窗口隐藏时暂停、系统减少动态时只绘制静态星空。
// 使用：仅由 components/layout/cosmic-backdrop.vue 调用，传入其 canvas 引用；画布宿主需撑满背景区域。
// 边界：渲染器创建失败（无 2D 上下文）时静默退化为 CSS 底色；卸载前移除全部监听并停止动画帧。
export const useCosmicBackdrop = (canvasRef: Ref<HTMLCanvasElement | null>): void => {
  const {isDarkMode} = useThemeMode()
  let renderer: CosmosRenderer | null = null
  let resizeObserver: ResizeObserver | null = null
  let motionQuery: MediaQueryList | null = null

  // =============== 尺寸与播放状态同步 ===============
  const syncSize = (): void => {
    const host = canvasRef.value?.parentElement
    if (!renderer || !host) return
    renderer.resize(host.clientWidth, host.clientHeight, window.devicePixelRatio || 1)
  }

  // 后台窗口或减少动态时停止动画帧，前台恢复时继续巡航。
  const syncPlayback = (): void => {
    if (!renderer) return
    if (document.hidden || motionQuery?.matches) {
      renderer.stop()
    } else {
      renderer.start()
    }
  }

  const handleMotionChange = (): void => {
    renderer?.setReducedMotion(Boolean(motionQuery?.matches))
    syncPlayback()
  }

  // =============== 指针视差 ===============
  // 说明：指针相对窗口中心的位置驱动各层不同幅度的偏移；离开窗口或失焦时缓慢回正。
  const handlePointerMove = (event: PointerEvent): void => {
    renderer?.setPointer(event.clientX / window.innerWidth - 0.5, event.clientY / window.innerHeight - 0.5)
  }

  const resetPointer = (): void => {
    renderer?.setPointer(0, 0)
  }

  onMounted(() => {
    const canvas = canvasRef.value
    if (!canvas) return
    motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
    renderer = CosmosRenderer.create(canvas, isDarkMode.value ? 'dark' : 'light', motionQuery.matches)
    if (!renderer) return
    syncSize()
    if (canvas.parentElement) {
      resizeObserver = new ResizeObserver(syncSize)
      resizeObserver.observe(canvas.parentElement)
    }
    // ResizeObserver 不感知跨显示器的缩放比变化，窗口 resize 事件补齐。
    window.addEventListener('resize', syncSize)
    window.addEventListener('pointermove', handlePointerMove, {passive: true})
    window.addEventListener('blur', resetPointer)
    document.documentElement.addEventListener('pointerleave', resetPointer)
    document.addEventListener('visibilitychange', syncPlayback)
    motionQuery.addEventListener('change', handleMotionChange)
    syncPlayback()
  })

  watch(isDarkMode, (dark) => {
    renderer?.setTheme(dark ? 'dark' : 'light')
  })

  onBeforeUnmount(() => {
    resizeObserver?.disconnect()
    resizeObserver = null
    window.removeEventListener('resize', syncSize)
    window.removeEventListener('pointermove', handlePointerMove)
    window.removeEventListener('blur', resetPointer)
    document.documentElement.removeEventListener('pointerleave', resetPointer)
    document.removeEventListener('visibilitychange', syncPlayback)
    motionQuery?.removeEventListener('change', handleMotionChange)
    motionQuery = null
    renderer?.dispose()
    renderer = null
  })
}
