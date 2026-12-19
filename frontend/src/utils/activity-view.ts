import {isSafeActivityCss, type ActivityPageDTO} from '../types/activity'
import type {ActivityView, Control, FieldValue, Item, PreparedView, Row} from '../types/activity-view'
import {sanitizeActivity} from './activity-html'

// =============== 声明式视图校验 ===============
// 边界：只接受可以完整展示和执行的当前视图；不猜测未知能力，不透传任意属性。
const blocked = new Set([...Object.getOwnPropertyNames(Object.prototype), 'prototype'])
const namePattern = /^[a-zA-Z][a-zA-Z0-9_-]{0,63}$/
const fields = new Set(['text', 'textarea', 'select', 'multi', 'repeat'])
const isId = (value: unknown): value is string => typeof value === 'string' && namePattern.test(value) && !blocked.has(value)
// 安全边界：活动不能冒充登录窗口，也不能把用户权限或凭据拼入提交载荷。
const reserved = /^(?:userid|accountid|authorityid|role|roleids?|roles|privileges|permissions|entitlements|handler|urlmethod|password|passwd|token|accesstoken|refreshtoken|authorization|apikey|secret|otp|verificationcode|session|sessionid)$/i
const isField = (value: unknown): value is string => isId(value) && !reserved.test(value.replace(/[-_]/g, ''))
const record = (value: unknown): value is Record<string, unknown> =>
  !!value && typeof value === 'object' && !Array.isArray(value) && Object.getPrototypeOf(value) === Object.prototype
const validText = (s: unknown): s is string => typeof s === 'string' && Boolean(s.trim())
const list = (s: unknown, max: number): s is unknown[] => Array.isArray(s) && s.length <= max
function check(condition: unknown): asserts condition {
  if (!condition) throw new Error('无法安全显示这份活动，请刷新页面或升级客户端。')
}

function checkRules(c: Item | Control): void {
  const cap = c.kind === 'url' ? 512 : c.kind === 'select' ? 1 : c.kind === 'multi' ? c.options?.length ?? 0
    : c.kind === 'repeat' ? 10 : 4096
  for (const n of [c.min, c.max]) check(n === undefined || (Number.isSafeInteger(n) && n >= 0 && n <= cap))
  check(c.max === undefined || c.max >= Math.max(1,c.min ?? 0))
  check(c.required === undefined || typeof c.required === 'boolean')
  check(c.placeholder === undefined || typeof c.placeholder === 'string')
}

function checkField(c: Control): void {
  checkRules(c)
  if (c.kind === 'select' || c.kind === 'multi') {
    check(list(c.options, 64) && c.options.length > 0)
    const values = new Set<string>()
    for (const option of c.options) {
      check(record(option) && validText(option.value) && validText(option.label) && !values.has(option.value))
      check(option.example === undefined || typeof option.example === 'string')
      values.add(option.value)
    }
    if (c.kind === 'multi') check((c.min ?? 0) <= values.size)
  } else if (c.kind === 'repeat') {
    check(list(c.items, 8) && c.items.length > 0 && (c.max ?? 10) <= 10 && (c.min ?? 0) <= 10)
    const used = new Set<string>()
    for (const item of c.items) {
      check(record(item) && isField(item.bind) && !used.has(item.bind) && validText(item.label))
      check(item.kind === 'text' || item.kind === 'url')
      checkRules(item)
      used.add(item.bind)
    }
  }
}

/** 关联同一字段的控件共享值。只比较影响输入合法性与隐私的声明，不限制标签和提示文案。 */
export function compatible(left: Control, right: Control): boolean {
  const signature = (c: Control) => JSON.stringify([c.kind, !!c.sensitive, !!c.required, c.min, c.max,
    c.options?.map(o => o.value), c.items?.map(i => [i.kind, i.bind, !!i.required, i.min, i.max])])
  return signature(left) === signature(right)
}

function checkInitial(c: Control, value: FieldValue): void {
  check(!c.sensitive)
  const allowed = new Set(c.options?.map(o => o.value))
  if (c.kind === 'multi') {
    check(list(value, Math.min(c.max ?? 64, 64)) && value.every(v => typeof v === 'string' && allowed.has(v)))
    check(new Set<unknown>(value).size === value.length)
  } else if (c.kind === 'repeat') {
    const keys = new Set(c.items!.map(i => i.bind))
    check(list(value, c.max ?? 10) && value.every(row => record(row)
      && Object.entries(row).every(([k,v]) => keys.has(k) && typeof v === 'string')))
  } else {
    check(typeof value === 'string' && (c.kind !== 'select' || !value || allowed.has(value)))
  }
}

/** 挂载点必须仍为空 div，祖先不可交互。控件名和事件只按固定集合解释。 */
function checkControls(view: ActivityView, ids: Map<string, Element>): Map<string, Control> {
  const byBind = new Map<string, Control>()
  const used = new Set<string>()
  for (const c of view.controls) {
    check(record(c) && !('when' in c) && isId(c.at) && !used.has(c.at))
    used.add(c.at)
    const el = ids.get(c.at)
    check(el && el.tagName === 'DIV' && !el.children.length && !el.textContent?.trim()
      && !el.closest('button,a,summary,label,[role="button"],[role="link"]'))
    check(fields.has(c.kind) || ['button','notice','example'].includes(c.kind))
    for (const text of [c.label,c.text,c.hint,c.placeholder,c.className]) check(text === undefined || typeof text === 'string')
    check(c.sensitive === undefined || typeof c.sensitive === 'boolean')
    const classes = c.className?.trim().split(/\s+/).filter(Boolean) ?? []
    check((c.className?.length ?? 0) <= 256 && classes.every(name => /^[_a-zA-Z][_a-zA-Z0-9-]*$/.test(name)))
    check(c.options === undefined || (list(c.options,64) && (!c.options.length || ['multi','select'].includes(c.kind))))
    check(c.items === undefined || (list(c.items,8) && (!c.items.length || c.kind === 'repeat')))
    el.classList.add('ac-control', 'ac-' + c.kind, ...classes)
    if (fields.has(c.kind)) {
      check(isField(c.bind) && validText(c.label))
      checkField(c)
      const previous = byBind.get(c.bind)
      if (previous) check(compatible(previous, c))
      else byBind.set(c.bind, c)
    } else {
      check(!c.required && !c.sensitive && c.min === undefined && c.max === undefined)
      if (c.kind !== 'example') check(validText(c.text) && !c.bind)
    }
  }
  for (const c of view.controls) {
    if (c.kind === 'example') check(isId(c.bind) && ['multi','select'].includes(byBind.get(c.bind)?.kind ?? ''))
  }
  return byBind
}

/** 仅显式按钮允许调用已授权操作。toggle 不能隐藏表单或自身，事件不能触发事件。 */
function checkEvents(view: ActivityView, ids: Map<string, Element>, byBind: Map<string, Control>): void {
  const actions = new Set<string>()
  for (const op of view.actions) {
    check(record(op) && !('handler' in op) && !('when' in op) && isId(op.id) && !actions.has(op.id))
    check(list(op.fields, 128) && op.fields.every(f => isId(f) && byBind.has(f)) && new Set(op.fields).size === op.fields.length)
    actions.add(op.id)
  }
  const invoked = new Set<string>()
  for (const c of view.controls) {
    if (c.on === undefined) continue
    check(record(c.on))
    const events = Object.entries(c.on)
    check(events.length <= 1)
    for (const [event, action] of events) {
      check(record(action) && typeof action.type === 'string')
      if (event === 'change') {
        check(fields.has(c.kind) && ['none','scrollTo','focus','toggle'].includes(action.type))
      } else check(c.kind === 'button' && ['click','submit'].includes(event))
      if (action.type === 'invoke') {
        check(isId(action.target) && actions.has(action.target))
        invoked.add(action.target)
      } else if (['scrollTo','focus','toggle'].includes(action.type)) {
        check(isId(action.target) && ids.has(action.target))
        if (action.type === 'toggle') {
          const target = ids.get(action.target)!
          check(target.matches('div,section,article,p,blockquote,details') && !target.closest('button,a,summary')
            && !target.matches('.ac-control') && !target.querySelector('.ac-control'))
        }
      } else check(['none','refresh','login','account'].includes(action.type) && !action.target)
    }
  }
  check(actions.size === invoked.size)
}

/** 整棵 DOM 一次净化并按节点补齐控件类名；保留层级、顺序、原有类及折叠语义。 */
export function prepareView(page: ActivityPageDTO, server: string): PreparedView {
  const data = page.meta.page
  check(record(data) && data.version === 2 && validText(data.revision) && !('provider' in data) && !('blocks' in data))
  check((data.layout === 'standard' || data.layout === 'immersive') && list(data.controls, 128))
  check(list(data.nav ?? [], 12) && list(data.actions ?? [], 16) && record(data.initial ?? {}))
  check(typeof page.sanitizedHtml === 'string' && typeof page.compiledCss === 'string' && isSafeActivityCss(page.compiledCss, page.slug))
  check(!page.endsAt || typeof page.endsAt === 'string' && Number.isFinite(Date.parse(page.endsAt)))
  const view = {version: 2, revision: data.revision, layout: data.layout, controls: data.controls,
    nav: data.nav ?? [], actions: data.actions ?? [], initial: data.initial ?? {}, focus: data.focus} as ActivityView
  const template = document.createElement('template')
  template.content.append(sanitizeActivity(page.sanitizedHtml, server))
  const ids = new Map<string, Element>()
  template.content.querySelectorAll('[id]').forEach(el => {
    check(isId(el.id) && !ids.has(el.id))
    ids.set(el.id, el)
  })
  for (const link of view.nav) check(record(link) && validText(link.text) && isId(link.target) && ids.has(link.target))
  if (view.focus !== undefined && view.focus !== '') check(isId(view.focus) && ids.has(view.focus))
  const byBind = checkControls(view, ids)
  checkEvents(view, ids, byBind)
  for (const [key,value] of Object.entries(view.initial)) {
    const field = byBind.get(key)
    check(field)
    checkInitial(field, value)
  }
  // 桌面导航占用窗口的一部分。将已校验的宽度规则对应到活动容器，字符串和减弱动效规则保持原样。
  const css = page.compiledCss.replace(/"[^"]*"|'[^']*'|@media\s*(?=\(\s*(?:min|max)-width\s*:)(?![^{]*prefers-)|(?<![\w-])\d+(?:\.\d+)?vw\b/gi, token => {
    if (token.startsWith('@')) return '@container av-shell '
    return /^\d/.test(token) ? token.slice(0,-2) + 'cqw' : token
  })
  return {...view, fields: byBind, html: template.innerHTML, css}
}

// =============== 本地草稿与基础校验 ===============
export function blankRow(c: Control): Row {
  return Object.fromEntries(c.items!.map(i => [i.bind, '']))
}

export function defaultValue(c: Control, initial?: FieldValue): FieldValue {
  if (c.kind === 'repeat') {
    const rows = ((initial ?? []) as Row[]).map(row => ({...blankRow(c), ...row}))
    while (rows.length < Math.max(c.min ?? 0, c.required ? 1 : 0)) rows.push(blankRow(c))
    return rows
  }
  return Array.isArray(initial) ? [...initial] as string[] : initial ?? (c.kind === 'multi' ? [] : '')
}

function textError(c: Item | Control, raw: string): string {
  const value = raw.trim()
  if (!value) return c.required || (c.min ?? 0) > 0 ? '请填写此项。' : ''
  const count = Array.from(value).length
  if (c.min && count < c.min) return `请至少填写 ${c.min} 个字符。`
  const limit = c.max ?? (c.kind === 'url' ? 512 : 4096)
  if (count > limit) return `请缩短到 ${limit} 个字符以内。`
  if (c.kind === 'url') {
    if (new TextEncoder().encode(value).length > 512) return '链接过长，请使用 512 字节以内的 HTTPS 地址。'
    try {
      const url = new URL(value)
      if (/^https:\/\/[^/?#]+/i.test(value) && !/[\s\\<>\p{Cc}]/u.test(value) && !url.username && !url.password
        && !value.split('/')[2].includes('@')) return ''
    } catch { /* 统一展示 HTTPS 要求。 */ }
    return '请填写有效的 HTTPS 作品链接，不能包含空格或账号凭据。'
  }
  return ''
}

/** 只校验当前操作声明的字段。重复行按显示顺序报告第一个无效输入。 */
export function validateField(c: Control, value: FieldValue): string {
  const minimum = Math.max(c.required ? 1 : 0, c.min ?? 0)
  if (c.kind === 'select' || c.kind === 'multi') {
    const selected = c.kind === 'select' ? (value ? [value] : []) : value
    const allowed = new Set(c.options!.map(option => option.value))
    if (!Array.isArray(selected) || selected.some(v => typeof v !== 'string' || !allowed.has(v))
      || new Set<unknown>(selected).size !== selected.length) return '请从当前可用选项中选择，不能重复。'
    if (selected.length < minimum) return `请至少选择 ${minimum} 项。`
    if (c.max !== undefined && selected.length > c.max) return `最多允许 ${c.max} 项。`
    return ''
  }
  if (!Array.isArray(value)) return textError(c,value)
  if (value.length < minimum) return `请至少添加 ${minimum} 项。`
  if (c.max !== undefined && value.length > c.max) return `最多允许 ${c.max} 项。`
  if (c.kind === 'repeat') {
    for (const [index,row] of (value as Row[]).entries()) {
      for (const item of c.items!) {
        const issue = textError(item, row[item.bind])
        if (issue) return `第 ${index+1} 项 · ${item.label}，${issue}`
      }
    }
  }
  return ''
}
