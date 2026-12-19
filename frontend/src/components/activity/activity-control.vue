<script setup lang="ts">
import {computed, nextTick} from 'vue'
import type {Control, FieldValue, LocalAction, Row} from '../../types/activity-view'
import {blankRow} from '../../utils/activity-view'

// =============== 原生控件与绑定 ===============
// 只接收明确列出的输入。静态 div、层级和样式由外层画布提供。
const props = defineProps<{
  control: Control
  target: HTMLElement
  value?: FieldValue
  source?: Control
  error?: string
  disabled: boolean
  blocked: boolean
  pending: boolean
}>()
const emit = defineEmits<{
  update: [value: FieldValue]
  item: [index: number, key: string, value: string]
  action: [action: LocalAction]
}>()
const c = computed(() => props.control)
const action = computed(() => c.value.on?.click ?? c.value.on?.submit)
const write = computed(() => action.value?.type === 'invoke')
const scalar = computed(() => typeof props.value === 'string' ? props.value : '')
const choices = computed(() => (props.value ?? []) as string[])
const rows = computed(() => (props.value ?? []) as Row[])
const maximum = computed(() => c.value.max ?? (c.value.kind === 'repeat' ? 10 : 64))
const minimum = computed(() => Math.max(c.value.required ? 1 : 0, c.value.min ?? 0))
const example = computed(() => {
  const options = props.source?.options
  const selected = Array.isArray(props.value) ? props.value.at(-1) : props.value
  return options?.find(o => o.value === selected) ?? options?.find(o => o.example)
})

function valueOf(event: Event): string {
  return (event.target as HTMLInputElement).value
}
function changed(): void {
  const event = c.value.on?.change
  if (!props.disabled && event) emit('action', event)
}
function commit(value: FieldValue): void {
  if (props.disabled) return
  emit('update', value)
  changed()
}
function toggle(value: string): void {
  const selected = choices.value
  if (selected.includes(value)) commit(selected.filter(v => v !== value))
  else if (selected.length < maximum.value) commit([...selected, value])
}

// =============== 可重复输入组 ===============
// 新增、移除和编辑都替换整个绑定，不直接修改服务端下发的默认值。
async function add(): Promise<void> {
  if (rows.value.length >= maximum.value || props.disabled) return
  commit([...rows.value, blankRow(c.value)])
  await nextTick()
  Array.from(props.target.querySelectorAll('.ac-row')).at(-1)?.querySelector('input')?.focus()
}
async function remove(index: number): Promise<void> {
  if (rows.value.length <= minimum.value || props.disabled) return
  commit(rows.value.filter((_,i) => i !== index))
  await nextTick()
  props.target.querySelector<HTMLButtonElement>('.ac-add')?.focus()
}
</script>

<template>
  <!-- ~ 声明式按钮和提示 -->
  <!-- * 说明：只响应用户明确激活的按钮，任何服务端字符串都按纯文本显示。 -->
  <button v-if="control.kind === 'button'" type="button"
    :disabled="disabled || (write && blocked)" :aria-busy="pending"
    @click="action && emit('action', action)">
    {{ pending ? '正在提交…' : control.text }}
  </button>
  <template v-else-if="control.kind === 'notice'">{{ control.text }}</template>
  <template v-else-if="control.kind === 'example'">
    <h3>{{ example?.label }}</h3>
    <p aria-live="polite">{{ example?.example || control.text }}</p>
  </template>

  <!-- ~ 选项与重复列表 -->
  <!-- * 交互：原生按钮支持空格和回车；必要的最小行数、已选项和错误均有可读状态。 -->
  <template v-else>
    <label v-if="control.kind === 'multi' || control.kind === 'repeat'">
      {{ control.label }}<span v-if="control.required" class="ac-required"> *</span>
    </label>
    <div v-if="control.kind === 'multi'" class="ac-options" role="group" :aria-label="control.label">
      <button v-for="option in control.options" :key="option.value" type="button"
        :aria-pressed="choices.includes(option.value)"
        :disabled="disabled || (!choices.includes(option.value) && choices.length >= maximum)"
        @click="toggle(option.value)">{{ option.label }}</button>
    </div>
    <template v-else-if="control.kind === 'repeat'">
      <div v-for="(row,index) in rows" :key="index" class="ac-row" role="group" :aria-label="control.label + ' ' + (index + 1)">
        <input v-for="item in control.items" :key="item.bind" :type="item.kind" :value="row[item.bind]"
          :aria-label="item.label + ' ' + (index + 1)" :placeholder="item.placeholder || item.label"
          :disabled="disabled" :required="item.required" :aria-invalid="Boolean(error)"
          autocomplete="off" :spellcheck="false" @input="emit('item', index, item.bind, valueOf($event))" @change="changed" />
        <button v-if="rows.length > minimum" type="button" class="ac-remove" :aria-label="'移除第 ' + (index + 1) + ' 项'"
          :disabled="disabled" @click="remove(index)">移除</button>
      </div>
      <button type="button" class="ac-add" :disabled="disabled || rows.length >= maximum" @click="add">＋ 添加一项</button>
    </template>

    <!-- ~ 单值字段 -->
    <!-- * 边界：输入时同步草稿，离开输入框时才执行声明的本地 change 事件。 -->
    <label v-else>
      <span>{{ control.label }}<span v-if="control.required" class="ac-required"> *</span></span>
      <select v-if="control.kind === 'select'" :value="scalar" :disabled="disabled"
        :required="control.required" :aria-invalid="Boolean(error)" @change="commit(valueOf($event))">
        <option value="" :disabled="control.required">{{ control.placeholder || '请选择' }}</option>
        <option v-for="option in control.options" :key="option.value" :value="option.value">{{ option.label }}</option>
      </select>
      <component v-else :is="control.kind === 'textarea' ? 'textarea' : 'input'"
        :value="scalar" :rows="control.kind === 'textarea' ? 4 : undefined"
        :placeholder="control.placeholder" :required="control.required" :disabled="disabled"
        :aria-invalid="Boolean(error)" autocomplete="off" :spellcheck="false"
        @input="emit('update', valueOf($event))" @change="changed" />
    </label>
    <span v-if="control.hint" class="ac-hint">{{ control.hint }}</span>
    <span v-if="control.max && ['text','textarea'].includes(control.kind)" class="ac-count">
      {{ Array.from(scalar).length }} / {{ control.max }}
    </span>
  </template>
  <p v-if="error" class="ac-error" role="alert">{{ error }}</p>
</template>
