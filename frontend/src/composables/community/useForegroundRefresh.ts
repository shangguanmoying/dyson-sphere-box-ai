import {onActivated, onBeforeUnmount, onDeactivated, onMounted} from 'vue'

/** 仅在活跃可见页面触发轻量读取，合并相邻的焦点和可见性信号。 */
export function useForegroundRefresh(canRefresh: () => boolean, refresh: () => void): void {
  let heartbeat: ReturnType<typeof setInterval> | undefined
  let resume: ReturnType<typeof setTimeout> | undefined

  function tick(): void {
    if (canRefresh() && document.visibilityState === 'visible' && document.hasFocus()) refresh()
  }

  function schedule(): void {
    clearTimeout(resume)
    resume = setTimeout(tick, 60)
  }

  function start(): void {
    if (heartbeat !== undefined) return
    window.addEventListener('focus', schedule)
    document.addEventListener('visibilitychange', schedule)
    heartbeat = setInterval(tick, 50_000)
  }

  function stop(): void {
    clearInterval(heartbeat)
    clearTimeout(resume)
    heartbeat = undefined
    window.removeEventListener('focus', schedule)
    document.removeEventListener('visibilitychange', schedule)
  }

  onMounted(start)
  onActivated(start)
  onDeactivated(stop)
  onBeforeUnmount(stop)
}
