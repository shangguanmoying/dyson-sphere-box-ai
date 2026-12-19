import {computed, nextTick, onBeforeUnmount, ref, shallowRef, watch} from 'vue'
import {useRoute} from 'vue-router'
import {BrowserOpenURL} from '../../../wailsjs/runtime/runtime'
import {accountModalClosed, accountSessionKey, requestOpenAccountModal} from '../../pages/services/account'
import {serverEffectiveAddress} from '../../pages/services/server'
import {ActivityError, activityErrorMessage} from '../../services/activity'
import {hasCommunityBridgeMethod} from '../../services/community'
import {performActivityAction} from '../../services/activity-repository'
import type {ActivityPageDTO} from '../../types/activity'
import type {Control, FieldValue, FormValues, LocalAction, OperationRequest, PreparedView, Row} from '../../types/activity-view'
import {compatible, defaultValue, prepareView, validateField} from '../../utils/activity-view'
import {isActivityHttpsUrl} from '../../utils/activity-html'
import {useForegroundRefresh} from './useForegroundRefresh'

export interface ViewProps {
  page: ActivityPageDTO | null
  loading: boolean
  fetching: boolean
  reason: string
  reload: () => Promise<void>
}

// =============== 当前视图、交互与私有草稿 ===============
// 仅使用已裁决的控件与操作。草稿与超时意图只存在于当前页面实例，切号或退出立即释放。
export function useActivityView(props: ViewProps) {
  const route = useRoute()
  const session = accountSessionKey.value
  let alive = true
  const current = () => alive && Boolean(session) && session === accountSessionKey.value
  const canvas = ref<HTMLElement | null>(null)
  const view = computed<PreparedView | null>(() => {
    if (!props.page || !Object.hasOwn(props.page.meta ?? {}, 'page')) return null
    try {
      const result = prepareView(props.page, serverEffectiveAddress.value)
      if (result.actions.length && (!hasCommunityBridgeMethod('InvokeActivityAction') || !globalThis.crypto?.randomUUID)) return null
      return result
    } catch { return null }
  })
  const mounts = shallowRef(new Map<string, HTMLElement>())
  const values = ref<FormValues>({})
  const dirty = new Set<string>()
  const errors = ref<Record<string,string>>({})
  const feedback = ref('')
  const failure = ref('')
  const busyAt = ref('')
  const blocked = ref(false)
  const cooldown = ref(0)
  const expired = ref(false)
  const retry = shallowRef<OperationRequest | null>(null)
  const locked = computed(() => Boolean(busyAt.value))
  const cannotWrite = computed(() => locked.value || expired.value || props.fetching || !!props.reason
    || cooldown.value > 0 || blocked.value || !view.value)
  const activeBindings = computed(() => view.value?.controls.flatMap(control => {
    const target = mounts.value.get(control.at)
    return target ? [{target, control}] : []
  }) ?? [])
  let generation = 0
  let cooldownTimer: ReturnType<typeof setInterval> | undefined
  let deadlineTimer: ReturnType<typeof setTimeout> | undefined
  let style: HTMLStyleElement | undefined
  let expiredFor = ''
  const pageClosed = () => !props.page || props.page.effectiveStatus === 'ended' || props.page.status === 'ended'
    || Boolean(props.page.endsAt && Date.parse(props.page.endsAt) <= Date.now())

  // =============== 局部样式、期限与定位 ===============
  function applyStyle(css?: string): void {
    style?.remove()
    style = undefined
    if (!props.page || !css || !current()) return
    style = document.createElement('style')
    style.dataset.dsbActivityStyle = ''
    style.dataset.activitySlug = props.page.slug
    style.textContent = css
    document.head.appendChild(style)
  }

  function scheduleDeadline(): void {
    clearTimeout(deadlineTimer)
    expired.value = Boolean(view.value && pageClosed())
    if (!view.value || !props.page?.endsAt || props.page.effectiveStatus === 'ended' || props.page.status === 'ended') return
    const remaining = Date.parse(props.page.endsAt) - Date.now()
    if (remaining > 0) {
      deadlineTimer = setTimeout(scheduleDeadline, Math.min(remaining, 2_147_483_647))
    } else if (expiredFor !== props.page.endsAt && !locked.value) {
      expiredFor = props.page.endsAt
      expired.value = true
      failure.value = ''
      void refresh()
    }
  }

  function element(id: string): HTMLElement | undefined {
    return Array.from(canvas.value?.querySelectorAll<HTMLElement>('[id]') ?? []).find(el => el.id === id)
  }
  /** 只在本画布内按原始 ID 匹配；不把服务端文本插入 CSS 选择器。 */
  function locate(id?: string, focus = true, instant = false): void {
    if (!current()) return
    const section = id ? element(id) : canvas.value
    if (!section) return
    for (let node: HTMLElement | null = section; node && node !== canvas.value; node = node.parentElement) {
      if (node instanceof HTMLDetailsElement) node.open = true
    }
    const input = focus && id ? section.querySelector<HTMLElement>('input:not(:disabled),textarea:not(:disabled),select:not(:disabled),button:not(:disabled)') : null
    const target = input || section
    if (target.tabIndex < 0) target.tabIndex = -1
    target.focus({preventScroll:true})
    section.scrollIntoView({block:'start',behavior:instant || matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth'})
  }
  function link(event: MouseEvent): void {
    const anchor = event.target instanceof Element ? event.target.closest('a') : null
    if (!anchor || !canvas.value?.contains(anchor)) return
    event.preventDefault()
    const href = anchor.getAttribute('href') ?? ''
    if (href.startsWith('#')) locate(href.slice(1))
    else if (current() && isActivityHttpsUrl(href)) BrowserOpenURL(href)
  }
  function imageFailed(event: Event): void {
    if (event.target instanceof HTMLImageElement) event.target.hidden = true
  }

  /** 异步更新正文时先卸载 Teleport，再把所有控件挂回对应原节点。 */
  watch(view, async (next, previous) => {
    const sequence = ++generation
    applyStyle(next?.css)
    scheduleDeadline()
    const draft: FormValues = {}
    const changed = next?.revision !== previous?.revision
    if (changed || !next) {
      retry.value = null
      errors.value = {}
    } else if (retry.value) {
      // 同一发布版也可能切换资格分支。字段、权限或默认值改变后禁止重放先前的私有载荷。
      const intent = retry.value
      const action = next.actions.find(item => item.id === intent.actionId)
      if (!action || action.fields.length !== Object.keys(intent.values).length ||
        action.fields.some(key => !Object.hasOwn(intent.values, key))) retry.value = null
    }
    next?.fields.forEach((field,key) => {
      const before = previous?.fields.get(key)
      if (dirty.has(key) && before && compatible(before,field) && !(changed && field.sensitive)) {
        draft[key] = values.value[key]
      } else {
        dirty.delete(key)
        draft[key] = defaultValue(field, next.initial[key])
      }
    })
    values.value = draft
    if (retry.value && Object.entries(retry.value.values).some(([key,value]) =>
      JSON.stringify(value) !== JSON.stringify(draft[key]))) retry.value = null
    if (!next || !previous || previous.html !== next.html) mounts.value = new Map()
    if (!next) return
    await nextTick()
    if (!current() || sequence !== generation) return
    const map = new Map<string, HTMLElement>()
    canvas.value?.querySelectorAll<HTMLElement>('.ac-control[id]').forEach(el => map.set(el.id, el))
    mounts.value = map
    await nextTick()
    if (!current() || sequence !== generation) return
    if (!previous && route.hash && element(route.hash.slice(1))) locate(route.hash.slice(1), true, true)
    else if (next.focus && (!previous || changed || previous.focus !== next.focus)) locate(next.focus, true, true)
  }, {immediate:true})
  watch(() => route.hash, hash => { if (hash) locate(hash.slice(1), true, true) }, {flush:'post'})

  function clear(): void {
    alive = false
    generation++
    applyStyle()
    clearTimeout(deadlineTimer)
    clearInterval(cooldownTimer)
    values.value = {}
    retry.value = null
    feedback.value = failure.value = ''
    errors.value = {}
    dirty.clear()
  }
  watch(accountSessionKey, clear, {flush:'sync'})
  onBeforeUnmount(clear)

  // =============== 授权操作与回执 ===============
  async function refresh(): Promise<void> {
    if (!current() || locked.value) return
    await props.reload()
    await nextTick()
    if (!current()) return
    if (!props.reason) blocked.value = false
    canvas.value?.querySelectorAll<HTMLImageElement>('img[hidden][src]').forEach(img => {
      img.hidden = false
      const source = img.getAttribute('src')
      if (source) img.setAttribute('src',source)
    })
  }
  watch(accountModalClosed, () => void refresh())
  useForegroundRefresh(() => current() && !!view.value && !locked.value && !props.fetching && !retry.value, () => void refresh())

  function edit(field: string, value: FieldValue): void {
    if (!current() || locked.value || !view.value?.fields.has(field)) return
    values.value[field] = value
    dirty.add(field)
    delete errors.value[field]
    if (retry.value && Object.hasOwn(retry.value.values,field)) retry.value = null
    failure.value = feedback.value = ''
  }

  // 自动填充可能在同一轮渲染内同时更改多列，每次都从最新草稿合并。
  function editItem(field: string, index: number, key: string, text: string): void {
    const rows = values.value[field] as Row[]
    edit(field, rows.map((row,i) => i === index ? {...row, [key]: text} : row))
  }

  function startCooldown(seconds: number): void {
    clearInterval(cooldownTimer)
    const until = Date.now() + 1000 * seconds
    cooldown.value = seconds
    cooldownTimer = setInterval(() => {
      cooldown.value = Math.max(0, Math.ceil((until-Date.now())/1000))
      if (!cooldown.value) clearInterval(cooldownTimer)
    }, 1000)
  }

  function firstError(): void {
    const field = view.value?.controls.find(c => c.kind !== 'example' && c.bind && Object.hasOwn(errors.value,c.bind))
    if (field) locate(field.at)
  }
  /** 仅取本次操作列出的值。超时后原样重发同一快照；用户修改有效载荷后才生成新号。 */
  async function submit(control: Control, id: string): Promise<void> {
    const page = view.value
    const op = page?.actions.find(candidate => candidate.id === id)
    if (!current() || !props.page || !page || !op || cannotWrite.value || !mounts.value.get(control.at)?.isConnected) return
    if (pageClosed()) { scheduleDeadline(); return }
    errors.value = {}
    failure.value = feedback.value = ''
    const payload: FormValues = {}
    for (const key of op.fields) {
      const value = values.value[key]
      const issue = validateField(page.fields.get(key)!, value)
      if (issue) errors.value[key] = issue
      payload[key] = value
    }
    if (Object.keys(errors.value).length) { firstError(); return }
    const pending = retry.value
    const body: OperationRequest = pending?.actionId === id && pending.revision === page.revision
      ? pending : {revision:page.revision, actionId:id, requestId:crypto.randomUUID(), values:JSON.parse(JSON.stringify(payload))}
    if (new TextEncoder().encode(JSON.stringify(body)).length > 32768) {
      failure.value = activityErrorMessage('tooLarge')
      return
    }
    busyAt.value = control.at
    let refreshAfter = false
    try {
      const message = await performActivityAction(props.page.slug, body, current)
      if (!current()) return
      retry.value = null
      dirty.clear()
      const updated = view.value
      if (updated) {
        values.value = Object.fromEntries([...updated.fields].map(([k,c]) => [k, defaultValue(c, updated.initial[k])]))
      }
      feedback.value = message || '操作成功。'
      await nextTick()
      locate(updated?.focus || (element(control.at) ? control.at : undefined), true, true)
    } catch (cause) {
      if (!current()) return
      const error = cause instanceof ActivityError ? cause : new ActivityError('requestFailed')
      failure.value = error.fields._form || error.message
      errors.value = Object.fromEntries(Object.entries(error.fields).filter(([field]) => op.fields.includes(field)))
      retry.value = ['timeout','unavailable','requestFailed','canceled'].includes(error.reason) ? body : null
      if (error.reason === 'rateLimited') startCooldown(error.retryAfter || 1)
      if (['stale','conflict','forbidden','notFound','unauthorized','passwordRequired'].includes(error.reason)) {
        blocked.value = refreshAfter = true
        failure.value = '页面状态已改变，请核对刷新后的信息再操作。'
      }
    } finally {
      busyAt.value = ''
      if (current()) {
        await nextTick()
        if (refreshAfter) await refresh()
        else if (pageClosed()) scheduleDeadline()
        else if (Object.keys(errors.value).length) firstError()
      }
    }
  }

  /** 事件不接受脚本、方法名、任意选择器或动态请求路径。 */
  function dispatch(control: Control, action: LocalAction): void {
    if (!current() || !view.value?.controls.includes(control) || locked.value) return
    const event = control.on
    if (!event || !Object.values(event).includes(action)) return
    switch (action.type) {
      case 'none': return
      case 'scrollTo': locate(action.target, false); return
      case 'focus': locate(action.target); return
      case 'toggle': {
        const target = element(action.target!)
        if (target) target.hidden = !target.hidden
        return
      }
      case 'refresh': void refresh(); return
      case 'login':
      case 'account': requestOpenAccountModal(); return
      case 'invoke': if (control.kind === 'button') void submit(control, action.target!)
    }
  }
  return {view, canvas, values, activeBindings, errors, feedback, failure, busyAt, locked, cannotWrite,
    cooldown, expired, edit, editItem, dispatch, locate, link, imageFailed, refresh}
}
