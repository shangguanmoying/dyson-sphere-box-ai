// =============== 活动页面运行时协议 ===============
// 仅用于已裁决的 View，不接收后台设计或业务处理器。
export type Row = Record<string, string>
export type FieldValue = string | string[] | Row[]
export type FormValues = Record<string, FieldValue>
export type ControlKind = 'button' | 'notice' | 'text' | 'textarea' | 'select' | 'multi' | 'repeat' | 'example'
export type LocalAction = {type: 'scrollTo' | 'focus' | 'toggle' | 'refresh' | 'login' | 'account' | 'none' | 'invoke'; target?: string}
export interface Option {value: string; label: string; example?: string}
export interface Item {
  kind: 'text' | 'url'
  bind: string
  label: string
  placeholder?: string
  required?: boolean
  min?: number
  max?: number
}
export interface Control {
  at: string
  kind: ControlKind
  label?: string
  text?: string
  hint?: string
  placeholder?: string
  className?: string
  bind?: string
  sensitive?: boolean
  required?: boolean
  min?: number
  max?: number
  options?: Option[]
  items?: Item[]
  on?: Partial<Record<'click' | 'change' | 'submit', LocalAction>>
}
export interface ActivityView {
  version: 2
  layout: 'standard' | 'immersive'
  revision: string
  focus?: string
  controls: Control[]
  actions: {id: string; fields: string[]}[]
  nav: {text: string; target: string}[]
  initial: FormValues
}
export interface PreparedView extends ActivityView {
  html: string
  css: string
  fields: Map<string, Control>
}
export interface OperationRequest {
  revision: string
  actionId: string
  requestId: string
  values: FormValues
}
