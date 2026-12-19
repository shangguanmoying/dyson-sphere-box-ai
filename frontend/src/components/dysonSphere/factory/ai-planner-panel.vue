<script setup lang="ts">
import {computed, onBeforeUnmount, onMounted, nextTick, ref, watch} from 'vue'
import {Sparkles, Wand2, Search, BookOpen} from '@lucide/vue'
import type {QuantWorkspace, AiPlanSuggestion} from '../../../composables/dysonSphere/useQuantWorkspace'
import {planWithAi, type AiPlanResult} from '../../../pages/services/dysonSphere/ai'
import {cachedCatalog, loadAllCatalog, loadLocalIconPack, encyclopediaManifest} from '../../../pages/services/encyclopedia/catalog'
import {buildSearchIndex, searchCatalog} from '../../../pages/services/encyclopedia/catalog-core'
import type {EncyclopediaEntry, EncyclopediaKind} from '../../../types/encyclopedia'
import EntryIcon from '../encyclopedia/entry-icon.vue'

// =============== AI 蓝图规划面板 ===============
// 职责：图鉴由描述框旁按钮点击弹出浮层，按图鉴全部分类（物品/建筑/科技/战斗/资源/配方/成就）浏览；选中条目以“图标+词”标签附到需求描述；调用后端 AI 生成受数据集约束的建议并回填工作区。
// 边界：AI 只做配方链与目标决策；物料平衡、台数、布局仍由现有求解器与蓝图生成器完成。

const props = defineProps<{w: QuantWorkspace}>()

type BookCategory = 'item' | 'building' | 'technology' | 'combat' | 'resource' | 'recipe'

interface BookCategoryMeta {key: BookCategory; label: string; kinds: readonly EncyclopediaKind[]; combat: boolean}
const bookCategories: readonly BookCategoryMeta[] = [
  {key: 'item', label: '物品', kinds: ['item'], combat: false},
  {key: 'building', label: '建筑', kinds: ['building'], combat: false},
  {key: 'technology', label: '科技', kinds: ['technology'], combat: false},
  {key: 'combat', label: '战斗', kinds: ['technology'], combat: true},
  {key: 'resource', label: '资源', kinds: ['resource'], combat: false},
  {key: 'recipe', label: '配方', kinds: ['recipe'], combat: false},
]

interface PickedItem {
  id: string
  name: string
  entry: EncyclopediaEntry
}

// 描述框为可编辑内容区：普通文字与图鉴词条（inline-chip）在同一段文本流里混排；
// 词条作为句内彩色词插入，光标落在其前后可继续打字，发送时按纯文本拼回连贯句子。
const editor = ref<HTMLDivElement | null>(null)
const note = ref('')
const loading = ref(false)
const error = ref('')
const result = ref<AiPlanResult | null>(null)

const entries = ref<EncyclopediaEntry[]>([])
const bookOpen = ref(false)
const bookQuery = ref('')
const bookCategory = ref<BookCategory>('item')
const picked = ref<PickedItem[]>([])
const editorText = ref('')

// =============== 执行过程（步骤对话） ===============
// 职责：把一次“生成蓝图”拆成可读步骤（解析需求→调用模型→名称匹配→回填→求解→生成），并展示耗时与 token 消耗。
type StepState = 'running' | 'done' | 'error'
interface StepItem { key: string; title: string; detail: string; elapsed?: string; state: StepState }

const serverSteps = ref<StepItem[]>([])
const applied = ref(false)
const sawGenerate = ref(false)
const liveElapsedMs = ref(0)
let liveTimer: number | undefined

const formatMs = (ms: number): string => ms >= 1000 ? `${(ms / 1000).toFixed(1)}s` : `${Math.round(ms)}ms`

const startLiveTimer = (): void => {
  liveElapsedMs.value = 0
  const startedAt = performance.now()
  window.clearInterval(liveTimer)
  liveTimer = window.setInterval(() => { liveElapsedMs.value = Math.round(performance.now() - startedAt) }, 100)
}
const stopLiveTimer = (): void => { window.clearInterval(liveTimer); liveTimer = undefined }
onBeforeUnmount(stopLiveTimer)
// 工作区进入生成态后才把“生成蓝图”标记为已完成，避免复用到上一次的旧结果。
watch(() => props.w.generating, value => { if (value) sawGenerate.value = true })

// 从可编辑内容区抽取纯文本：词条取其名称，普通文本去多余空白；保证提交给 AI 的是连贯句子。
const readEditorText = (): string => {
  const root = editor.value
  if (!root) return ''
  const walk = (node: Node): string => {
    if (node.nodeType === Node.TEXT_NODE) return node.textContent ?? ''
    const el = node as HTMLElement
    if (el.dataset && el.dataset.chip === '1') return el.dataset.name ?? el.textContent ?? ''
    return Array.from(node.childNodes).map(walk).join('')
  }
  return walk(root).replace(/\s+/g, ' ').trim()
}

const syncEditorText = (): void => { editorText.value = readEditorText() }

const descriptionText = computed(() => editorText.value)
const canPlan = computed(() => !loading.value && descriptionText.value.trim().length > 0)

const activeCategory = computed(() => bookCategories.find(category => category.key === bookCategory.value) ?? bookCategories[0])

const bookEntries = computed<EncyclopediaEntry[]>(() => {
  const index = buildSearchIndex(entries.value)
  return searchCatalog(index, bookQuery.value.trim(), {kinds: activeCategory.value.kinds, combat: activeCategory.value.combat})
})

const loadBook = async (): Promise<void> => {
  try {
    void loadLocalIconPack()
    entries.value = await loadAllCatalog()
    if (!entries.value.length) entries.value = cachedCatalog()
  } catch (caught) {
    error.value = caught instanceof Error ? caught.message : String(caught)
  }
}

onMounted(() => { void loadBook() })

const pickEntry = (entry: EncyclopediaEntry): void => {
  const id = `${entry.kind}:${entry.id}`
  if (picked.value.some(item => item.id === id)) return
  picked.value.push({id, name: entry.name.zh, entry})
  void insertChip(entry)
}

// 在当前光标（或选区）处插入词条；保存插入点以便后续词条依次追加。
const insertChip = async (entry: EncyclopediaEntry): Promise<void> => {
  const root = editor.value
  if (!root) return
  await nextTick()
  root.focus()

  const chip = document.createElement('span')
  chip.className = `ai-planner__chip ai-planner__chip--${entry.kind}`
  chip.dataset.chip = '1'
  chip.dataset.name = entry.name.zh
  chip.dataset.combat = /黑雾|战斗|武器|舰|炮|炮塔|无人机|护盾|弹头|导弹/.test(`${entry.name.zh} ${entry.tags.join(' ')} ${entry.group}`) ? '1' : '0'
  chip.contentEditable = 'false'
  chip.title = `${entry.name.zh}（${entry.group}）`

  const icon = document.createElement('span')
  icon.className = 'ai-planner__chip-icon'
  icon.dataset.entry = `${entry.kind}:${entry.id}`
  if (entry.icon) {
    const cell = encyclopediaManifest.sprite.cell
    const scale = 18 / cell
    icon.style.backgroundImage = `url("${encyclopediaManifest.sprite.path}")`
    icon.style.backgroundSize = `${encyclopediaManifest.sprite.width * scale}px ${encyclopediaManifest.sprite.height * scale}px`
    icon.style.backgroundPosition = `-${entry.icon.x * scale}px -${entry.icon.y * scale}px`
  }
  const label = document.createElement('span')
  label.className = 'ai-planner__chip-name'
  label.textContent = entry.name.zh
  const close = document.createElement('button')
  close.type = 'button'
  close.className = 'ai-planner__chip-remove'
  close.setAttribute('aria-label', '移除')
  close.innerHTML = '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M18 6 6 18M6 6l12 12"/></svg>'
  close.addEventListener('click', (ev) => {
    ev.stopPropagation()
    chip.remove()
    removePicked(`${entry.kind}:${entry.id}`)
    syncEditorText()
  })

  chip.append(icon, label, close)

  const sel = window.getSelection()
  const range = sel && sel.rangeCount > 0 ? sel.getRangeAt(0) : null
  if (range && root.contains(range.startContainer)) {
    range.deleteContents()
    range.insertNode(chip)
    // 光标移到词条之后，便于继续打字或追加下一个词条。
    const after = document.createTextNode('\u00a0')
    chip.after(after)
    range.setStartAfter(after)
    range.collapse(true)
    if (sel) { sel.removeAllRanges(); sel.addRange(range) }
  } else {
    root.append(chip)
    const after = document.createTextNode('\u00a0')
    chip.after(after)
  }
  syncEditorText()
}

const removePicked = (id: string): void => {
  picked.value = picked.value.filter(item => item.id !== id)
}

const runPlan = async (): Promise<void> => {
  loading.value = true
  error.value = ''
  result.value = null
  serverSteps.value = []
  applied.value = false
  sawGenerate.value = false
  bigPlanOpen.value = false
  bigPlanPending.value = false
  bigPlanDismissed.value = false
  splitNotice.value = ''
  props.w.setAutoGenerateHold(false)
  startLiveTimer()
  try {
    const plan = await planWithAi({description: descriptionText.value.trim(), note: note.value.trim()})
    result.value = plan
    // 本地推理阶段步骤由后端记录（含 token 估算与耗时）；未返回时兜底为空。
    serverSteps.value = (plan.steps ?? []).map(step => ({
      key: step.key,
      title: step.title,
      detail: step.detail ?? '',
      elapsed: step.elapsedMs ? formatMs(step.elapsedMs) : undefined,
      state: 'done' as StepState,
    }))
    // 全自动接管：AI 出方案后直接回填工作区，由现有求解器自动平衡并生成蓝图，无需手动确认。
    applyResult()
  } catch (caught) {
    error.value = caught instanceof Error ? caught.message : String(caught)
  } finally {
    stopLiveTimer()
    loading.value = false
  }
}

const applyResult = (): void => {
  if (!result.value) return
  const raw = result.value.suggestion?.settings
  const suggestion: AiPlanSuggestion = {
    targets: targetList.value.map(item => ({itemId: item.itemId, ratePerMinute: item.ratePerMinute, rateExact: item.rateExact})),
    supplies: supplyList.value.map(item => ({itemId: item.itemId, ratePerMinute: item.ratePerMinute, mode: item.mode === 'cap' ? 'cap' : 'exact', rateExact: item.rateExact})),
    deliverItemIds: [...(result.value.suggestion?.deliverItemIds ?? [])],
    externalNames: [...(result.value.suggestion?.externalNames ?? [])],
    settings: raw ? {
      proliferator: raw.proliferator || undefined,
      proliferatorPoints: raw.proliferatorPoints || undefined,
      beltLv: raw.beltLv || undefined,
      inserterLv: raw.inserterLv || undefined,
      stackLabs: raw.stackLabs || undefined,
      density: raw.density || undefined,
    } : undefined,
  }
  applied.value = false
  sawGenerate.value = false
  // 重新回填视为一次新的 AI 方案：重新评估规模，必要时再次弹出拆分选择。
  bigPlanOpen.value = false
  bigPlanPending.value = false
  bigPlanDismissed.value = false
  splitNotice.value = ''
  props.w.setAutoGenerateHold(false)
  props.w.applyAiPlan(suggestion)
  applied.value = true
}

// 工作区阶段步骤：回填 → 求解器推导配方链 → 生成蓝图；随工作区状态实时更新。
const workspaceSteps = computed<StepItem[]>(() => {
  if (!applied.value) return []
  const w = props.w
  const list: StepItem[] = []
  const failure = w.error
  const applyDetail = `目标 ${targetList.value.length} 个、外供 ${supplyList.value.length} 个${settingList.value.length ? `；${settingList.value.join('、')}` : ''}；已开启实时模式与蓝图联动`
  list.push({key: 'apply', title: '回填工作区', detail: applyDetail, state: 'done'})
  if (w.solving) {
    list.push({key: 'solve', title: '求解器推导配方链', detail: '沿内置配方表反推上游链并平衡物料…', state: 'running'})
  } else if (w.plan) {
    const lineCount = w.plan.productions?.length ?? 0
    const rawCount = w.plan.rawInputs?.length ?? 0
    list.push({key: 'solve', title: '求解器推导配方链', detail: `完成：${lineCount} 条产线 / ${w.plan.machineCount ?? 0} 台设备，外供原料 ${rawCount} 种`, state: 'done'})
  } else if (failure && failure.source !== 'generation') {
    list.push({key: 'solve', title: '求解器推导配方链', detail: failure.message, state: 'error'})
  } else {
    list.push({key: 'solve', title: '求解器推导配方链', detail: '等待求解…', state: 'running'})
  }
  if (w.generating) {
    list.push({key: 'generate', title: '生成蓝图', detail: w.generationProgress || '正在生成蓝图…', state: 'running'})
  } else if (bigPlanPending.value && w.plan) {
    list.push({key: 'generate', title: '生成蓝图', detail: '方案规模较大，已暂停并等待你选择生成方式（前面有成品 / 拆出分厂 / 降低产量 / 仍然完整生成）', state: 'running'})
  } else if (failure && failure.source === 'generation') {
    // 本次生成失败时优先显示失败原因，不能把上一次成功结果的建筑数误显示成“完成”。
    list.push({key: 'generate', title: '生成蓝图', detail: failure.message, state: 'error'})
  } else if (sawGenerate.value && w.generated && w.plan) {
    list.push({key: 'generate', title: '生成蓝图', detail: `完成：${w.expectedBuildings ?? 0} 个建筑`, state: 'done'})
  } else if (w.plan) {
    list.push({key: 'generate', title: '生成蓝图', detail: sawGenerate.value ? '正在整理蓝图结果…' : '求解完成后自动生成…', state: 'running'})
  }
  return list
})

// 步骤对话：后端阶段记录 + 工作区阶段实时步骤；请求进行中显示本地小模型推理中。
const stepFeed = computed<StepItem[]>(() => {
  if (loading.value) {
    const running: StepItem = {key: 'model', title: '本地小模型推理', detail: 'Qwen3-0.6B-dyson 轻量版正在本机解析需求（纯 CPU、不联网，首次使用会先释放约 305MB 模型到本地缓存）…', state: 'running'}
    return [...serverSteps.value, running]
  }
  return [...serverSteps.value, ...workspaceSteps.value]
})

const usageText = computed<string>(() => {
  if (result.value?.engine === 'local') return '本地离线规则解析 · 不消耗 token'
  const usage = result.value?.usage
  if (result.value?.engine === 'small_model') {
    if (!usage) return '本地小模型推理 · 不联网'
    const total = usage.totalTokens || (usage.promptTokens ?? 0) + (usage.completionTokens ?? 0)
    return `本地推理 · 约 ${total} tokens（输入约 ${usage.promptTokens ?? 0} / 输出约 ${usage.completionTokens ?? 0}）· 不联网`
  }
  if (!usage) return result.value ? '本地推理完成' : ''
  const total = usage.totalTokens || (usage.promptTokens ?? 0) + (usage.completionTokens ?? 0)
  return `约 ${total} tokens（输入 ${usage.promptTokens ?? 0} / 输出 ${usage.completionTokens ?? 0}）`
})
const elapsedText = computed(() => result.value ? formatMs(result.value.elapsedMs ?? 0) : '')

// 可选偏好摘要：只展示 AI 实际识别出的项；缺省项沿用工作区当前设置。
const settingList = computed<string[]>(() => {
  const s = result.value?.suggestion?.settings
  if (!s) return []
  const rows: string[] = []
  if (s.proliferator === 'none') rows.push('喷涂：不喷涂')
  else if (s.proliferator === 'speed') rows.push(`喷涂：加速 ${s.proliferatorPoints || 4} 点`)
  else if (s.proliferator === 'extra') rows.push(`喷涂：额外产出 ${s.proliferatorPoints || 4} 点`)
  const levelNames = ['', '普通', '高速', '极速']
  if (s.beltLv) rows.push(`传送带：${levelNames[s.beltLv] ?? `${s.beltLv} 级`}`)
  if (s.inserterLv) rows.push(`分拣器：${levelNames[s.inserterLv] ?? `${s.inserterLv} 级`}`)
  if (s.stackLabs) rows.push(`研究站堆叠：${s.stackLabs} 层`)
  if (s.density) rows.push(s.density === 'dense' ? '布局：密铺' : '布局：标准')
  return rows
})

const bigPlanOpen = ref(false)
// 已暂停自动生成，等待用户选择拆分方式（面板内保留入口可重新打开选项）。
const bigPlanPending = ref(false)
// 本次方案已作出选择或不是 AI 触发的求解，不再弹出确认框。
const bigPlanDismissed = ref(false)
const externalSelected = ref<number[]>([])
const splitSelected = ref<number | null>(null)
const reduceRatio = ref<0.5 | 0.25>(0.5)
const splitNotice = ref('')

// 超过该设备台数的方案视为“大厂”，生成前先询问用户怎么拆。
const BIG_PLAN_MACHINES = 600

interface HeavyIntermediate {itemId: number; name: string; machines: number; ratePerMinute: number}
// 按产线机器台数汇总中间产物（排除目标本身与已设为外部供给的物品），供用户选择“前面已有成品/分厂”。
const heavyIntermediates = computed<HeavyIntermediate[]>(() => {
  const plan = props.w.plan
  if (!plan) return []
  const targetIds = new Set((plan.targets ?? []).map(target => target.itemId))
  const external = new Set(props.w.mineralized)
  const agg = new Map<number, {machines: number; rate: number}>()
  for (const production of plan.productions ?? []) {
    const id = production.mainItemId
    if (!id || targetIds.has(id) || external.has(props.w.itemName(id))) continue
    const item = agg.get(id) ?? {machines: 0, rate: 0}
    item.machines += production.machineCount || 0
    const output = production.outputs?.find(entry => entry.itemId === id)
    item.rate += output?.ratePerMinute ?? 0
    agg.set(id, item)
  }
  return [...agg.entries()]
    .map(([itemId, value]) => ({itemId, name: props.w.itemName(itemId), machines: Math.round(value.machines), ratePerMinute: Math.round(value.rate * 100) / 100}))
    .filter(item => item.machines >= 6 && item.ratePerMinute > 0)
    .sort((a, b) => b.machines - a.machines)
    .slice(0, 8)
})
const bigPlanMachines = computed(() => props.w.plan?.machineCount ?? 0)

// 求解完成且是 AI 面板触发的流程时，若规模过大：暂停自动生成并弹出选择框，避免用户白等数分钟。
watch(() => [props.w.plan?.planId, props.w.plan?.machineCount] as const, () => {
  const plan = props.w.plan
  if (!applied.value || !plan || bigPlanDismissed.value || bigPlanPending.value) return
  if ((plan.machineCount ?? 0) < BIG_PLAN_MACHINES || props.w.generating) return
  props.w.setAutoGenerateHold(true)
  bigPlanPending.value = true
  externalSelected.value = []
  splitSelected.value = heavyIntermediates.value[0]?.itemId ?? null
  reduceRatio.value = 0.5
  bigPlanOpen.value = true
})

const toggleBigSelection = (id: number): void => {
  externalSelected.value = externalSelected.value.includes(id) ? externalSelected.value.filter(value => value !== id) : [...externalSelected.value, id]
}
const finishBigPlan = (): void => {
  bigPlanOpen.value = false
  bigPlanPending.value = false
  bigPlanDismissed.value = true
}
// ① 前面已有成品：把所选中间产物设为外部供给，工作区自动重解并生成更小的蓝图。
const confirmExternal = (): void => {
  if (!externalSelected.value.length) return
  const names = heavyIntermediates.value.filter(item => externalSelected.value.includes(item.itemId)).map(item => item.name)
  const ids = [...externalSelected.value]
  finishBigPlan()
  props.w.setAutoGenerateHold(false)
  for (const id of ids) props.w.toggleExternal(id, true)
  splitNotice.value = `已把「${names.join('、')}」设为外部供给（前面已有成品）：本次蓝图不再计算它们的上游，保存后在游戏里把它们当成品输入即可。`
}
// ② 分星球 / 分厂：把所选中间产物作为唯一目标重新规划并单独生成一张蓝图；保存后再回来把主计划里同一项设为外供。
const confirmSplit = (): void => {
  const item = heavyIntermediates.value.find(entry => entry.itemId === splitSelected.value)
  if (!item || !result.value) return
  const suggestion: AiPlanSuggestion = {
    targets: [{itemId: item.itemId, ratePerMinute: item.ratePerMinute, rateExact: undefined}],
    supplies: (result.value.suggestion?.supplies ?? []).map(supply => ({
      itemId: supply.itemId,
      ratePerMinute: supply.ratePerMinute,
      mode: supply.mode === 'cap' ? 'cap' : 'exact',
      rateExact: supply.rateExact,
    })),
    deliverItemIds: [],
    externalNames: [...(result.value.suggestion?.externalNames ?? [])],
  }
  finishBigPlan()
  props.w.setAutoGenerateHold(false)
  props.w.applyAiPlan(suggestion)
  splitNotice.value = `已拆出分厂「${item.name}」（约 ${item.ratePerMinute}/min）：本次先生成它的独立蓝图，请保存/下载。之后回到主计划，把「${item.name}」设为外部供给（前面已有成品），即可生成剩余部分——相当于把这一块放到另一颗星球单独生产。`
}
// ③ 降低产量：按比例下调所有目标速率后重新求解生成。
const confirmReduce = (): void => {
  const targets = result.value?.suggestion?.targets ?? []
  if (!targets.length) return
  const ratio = reduceRatio.value
  finishBigPlan()
  props.w.setAutoGenerateHold(false)
  for (const target of targets) {
    if (!target.itemId) continue
    props.w.setTargetRate(target.itemId, Math.max(1, Math.ceil((target.ratePerMinute ?? 0) * ratio)))
  }
  splitNotice.value = `已把目标产量降为原来的 ${ratio === 0.5 ? '一半' : '四分之一'} 并重新求解生成。`
}
// ④ 仍然完整生成：释放闸门立即按放宽后的预算生成。
const confirmFull = (): void => {
  finishBigPlan()
  props.w.resumeAutoGenerate()
}
const pauseBigPlan = (): void => { bigPlanOpen.value = false }
const reopenBigPlan = (): void => { bigPlanOpen.value = true }

const targetCount = computed(() => targetList.value.length)
const supplyCount = computed(() => supplyList.value.length)
// 归一化：Wails 模型转换在字段缺失时会回传 null，这里兜底为空数组，避免模板直接读 .length 崩溃。
const targetList = computed(() => result.value?.suggestion?.targets ?? [])
const supplyList = computed(() => result.value?.suggestion?.supplies ?? [])
const warningList = computed(() => result.value?.warnings ?? [])
</script>

<template>
  <div class="ai-planner">
    <div class="ai-planner__head">
      <span class="ai-planner__badge"><Sparkles :size="15" /></span>
      <div>
        <h2>AI 蓝图规划</h2>
        <p>点「图鉴」选择产物/建筑，或直接描述需求，AI 给出配方链建议后由本机求解器复核。</p>
      </div>
    </div>

    <n-alert type="info" class="ai-planner__alert">
      纯本地推理：内置戴森球指令解析小模型 Qwen3-0.6B-dyson 轻量版（词表裁剪 + Q5_K_M 量化，约 305MB，CPU 即可运行），不联网、不需要 API 密钥；结果由本机求解器复核并生成蓝图。
    </n-alert>
    <n-alert v-if="error" type="error" closable class="ai-planner__alert" @close="error = ''">{{ error }}</n-alert>
    <n-alert v-if="bigPlanPending && w.plan" type="warning" class="ai-planner__alert">
      <div>方案规模较大（{{ w.plan.productions?.length ?? 0 }} 条产线 / {{ bigPlanMachines }} 台设备），已暂停生成，等你选择怎么拆。</div>
      <n-button size="tiny" type="warning" secondary style="margin-top:6px" @click="reopenBigPlan">打开生成方式选项</n-button>
    </n-alert>
    <n-alert v-if="splitNotice" type="success" closable class="ai-planner__alert" @close="splitNotice = ''">{{ splitNotice }}</n-alert>

    <div class="ai-planner__field">
      <span>需求描述</span>
      <div
        ref="editor"
        class="ai-planner__editor"
        contenteditable="true"
        role="textbox"
        aria-label="需求描述"
        data-placeholder="例如：电磁矩阵 60/min，铁矿铜矿外供，标准布局"
        @input="syncEditorText"
        @keydown.enter.exact.prevent
      />

      <n-popover v-model:show="bookOpen" trigger="click" placement="bottom-start" :show-arrow="false" :overlap="false" :style="{width: '400px', maxWidth: 'calc(100vw - 32px)'}">
        <template #trigger>
          <button type="button" class="ai-planner__book-btn" aria-label="打开图鉴" :aria-expanded="bookOpen">
            <BookOpen :size="14" />图鉴
          </button>
        </template>
        <div class="ai-planner__book">
          <div class="ai-planner__book-head">
            <n-input v-model:value="bookQuery" size="small" class="ai-planner__book-search" placeholder="搜索名称 / 英文名" clearable aria-label="搜索图鉴">
              <template #prefix><Search :size="14" /></template>
            </n-input>
          </div>
          <div class="ai-planner__tabs" role="tablist">
            <button
              v-for="category in bookCategories"
              :key="category.key"
              type="button"
              class="ai-planner__tab"
              :class="{'is-active': bookCategory === category.key}"
              role="tab"
              :aria-selected="bookCategory === category.key"
              @click="bookCategory = category.key"
            >{{ category.label }}</button>
          </div>
          <div class="ai-planner__grid">
            <button
              v-for="entry in bookEntries"
              :key="`${entry.kind}:${entry.id}`"
              type="button"
              class="ai-planner__entry"
              :class="{'is-picked': picked.some(item => item.id === `${entry.kind}:${entry.id}`)}"
              :title="`${entry.name.zh}（${entry.group}）`"
              @click="pickEntry(entry)"
            >
              <EntryIcon :entry="entry" :size="36" />
              <span class="ai-planner__entry-name">{{ entry.name.zh }}</span>
            </button>
            <div v-if="!bookEntries.length" class="ai-planner__book-empty">没有找到相关条目</div>
          </div>
        </div>
      </n-popover>
    </div>

    <label class="ai-planner__field">
      <span>偏好（可选）</span>
      <input v-model="note" placeholder="例如：三级加速增产、极速传送带、密铺" />
    </label>

    <div class="ai-planner__actions">
      <n-button type="primary" :loading="loading" :disabled="!canPlan" @click="runPlan">
        <template #icon><Wand2 :size="15" /></template>生成蓝图
      </n-button>
      <n-button v-if="result" secondary :disabled="targetCount === 0" @click="applyResult">
        重新回填（{{ targetCount }} 目标 / {{ supplyCount }} 外供）
      </n-button>
    </div>

    <div v-if="loading || stepFeed.length" class="ai-planner__console">
      <div class="ai-planner__console-head">
        <span class="ai-planner__console-title">执行过程</span>
        <span v-if="loading" class="ai-planner__live">已用时 {{ (liveElapsedMs / 1000).toFixed(1) }}s</span>
        <span v-else-if="result" class="ai-planner__stats">用时 {{ elapsedText }} · {{ usageText }}</span>
      </div>
      <ol class="ai-planner__steps">
        <li v-for="step in stepFeed" :key="step.key" class="ai-planner__step" :class="`is-${step.state}`">
          <span class="ai-planner__step-dot" aria-hidden="true" />
          <div class="ai-planner__step-body">
            <div class="ai-planner__step-title">
              <span>{{ step.title }}</span>
              <span v-if="step.elapsed" class="ai-planner__step-time">{{ step.elapsed }}</span>
            </div>
            <div v-if="step.detail" class="ai-planner__step-detail">{{ step.detail }}</div>
          </div>
        </li>
      </ol>
    </div>

    <div v-if="result" class="ai-planner__result">
      <p v-if="result.rationale" class="ai-planner__rationale">{{ result.rationale }}</p>
      <div class="ai-planner__meta">
        <span>总用时 {{ elapsedText }}</span>
        <span>消耗 {{ usageText }}</span>
        <span v-if="result.engine === 'local'">引擎 本地规则解析</span>
        <span v-else-if="result.engine === 'small_model'">引擎 本地小模型 {{ result.model || 'Qwen3-0.6B-dyson' }}</span>
        <span v-else-if="result.model">模型 {{ result.model }}</span>
      </div>
      <ul v-if="warningList.length" class="ai-planner__warnings">
        <li v-for="warning in warningList" :key="warning">{{ warning }}</li>
      </ul>
      <div v-if="targetList.length" class="ai-planner__group">
        <h3>目标产物</h3>
        <div v-for="item in targetList" :key="item.itemId" class="ai-planner__item">
          <span>{{ item.name }}</span><span>{{ item.ratePerMinute }}/min</span>
        </div>
      </div>
      <div v-if="supplyList.length" class="ai-planner__group">
        <h3>外部供给</h3>
        <div v-for="item in supplyList" :key="item.itemId" class="ai-planner__item">
          <span>{{ item.name }}</span><span>{{ item.ratePerMinute }}/min · {{ item.mode === 'cap' ? '限量' : '吃满' }}</span>
        </div>
      </div>
      <div v-if="settingList.length" class="ai-planner__group">
        <h3>偏好设置（已应用）</h3>
        <div v-for="row in settingList" :key="row" class="ai-planner__item">
          <span>{{ row }}</span>
        </div>
      </div>
    </div>

    <n-modal v-model:show="bigPlanOpen" preset="card" title="方案规模较大，先确认怎么生成" :style="{width: '560px', maxWidth: 'calc(100vw - 32px)'}" :mask-closable="false">
      <p class="ai-bigplan__lead">共 {{ w.plan?.productions?.length ?? 0 }} 条产线 / {{ bigPlanMachines }} 台设备。一次性完整生成可能要数分钟，也更容易超时；先选一种拆分方式会快很多：</p>
      <div class="ai-bigplan__options">
        <section class="ai-bigplan__option">
          <h4>① 前面已有成品（推荐）</h4>
          <p>下面这些中间产物占的设备最多。勾选你「前面已经有 / 别处已生产」的，把它们改成外部供给，本次不再计算它们的上游。</p>
          <div class="ai-bigplan__chips">
            <label v-for="item in heavyIntermediates" :key="item.itemId" class="ai-bigplan__chip" :class="{'is-active': externalSelected.includes(item.itemId)}">
              <input type="checkbox" :checked="externalSelected.includes(item.itemId)" @change="toggleBigSelection(item.itemId)" />
              <span>{{ item.name }}</span><small>{{ item.machines }} 台</small>
            </label>
            <span v-if="!heavyIntermediates.length" class="ai-bigplan__empty">没有可拆的中间产物，可改用降低产量或完整生成。</span>
          </div>
          <n-button size="small" type="primary" :disabled="!externalSelected.length" @click="confirmExternal">设为外供并重新生成</n-button>
        </section>
        <section class="ai-bigplan__option">
          <h4>② 分星球 / 分厂：先单独生成这一份</h4>
          <p>选一个中间产物，把它当作唯一目标先生成一张独立蓝图（保存后可放到另一颗星球）；之后回到主计划把同一项设为外部供给即可。</p>
          <n-select v-model:value="splitSelected" size="small" :options="heavyIntermediates.map(item => ({label: `${item.name}（${item.machines} 台 · 约 ${item.ratePerMinute}/min）`, value: item.itemId}))" :disabled="!heavyIntermediates.length" />
          <n-button size="small" style="margin-top:8px" :disabled="splitSelected == null" @click="confirmSplit">先单独生成该分厂蓝图</n-button>
        </section>
        <section class="ai-bigplan__option">
          <h4>③ 降低产量</h4>
          <p>配方不变，把目标降到一半或四分之一，设备与耗时随之减少。</p>
          <div class="ai-bigplan__radios">
            <label><input v-model="reduceRatio" type="radio" :value="0.5" /> 降到一半{{ result?.suggestion?.targets?.[0] ? `（${Math.max(1, Math.ceil((result.suggestion.targets[0].ratePerMinute ?? 0) * 0.5))}/min）` : '' }}</label>
            <label><input v-model="reduceRatio" type="radio" :value="0.25" /> 降到四分之一{{ result?.suggestion?.targets?.[0] ? `（${Math.max(1, Math.ceil((result.suggestion.targets[0].ratePerMinute ?? 0) * 0.25))}/min）` : '' }}</label>
          </div>
          <n-button size="small" @click="confirmReduce">降产量重新生成</n-button>
        </section>
        <section class="ai-bigplan__option">
          <h4>④ 仍然一次性完整生成</h4>
          <p>预算已放宽（718 台规模约 390 秒，上限 15 分钟），耗时较长；真超时也会给出中文建议，不再报英文内部错误。</p>
          <n-button size="small" type="warning" secondary @click="confirmFull">仍然完整生成</n-button>
        </section>
      </div>
      <template #footer>
        <n-button @click="pauseBigPlan">暂不生成（稍后再选）</n-button>
      </template>
    </n-modal>
  </div>
</template>

<style scoped>
.ai-planner { display: flex; flex-direction: column; gap: 12px; padding: 14px; height: 100%; min-height: 0; overflow-y: auto; overflow-x: hidden; box-sizing: border-box; }
.ai-planner__head { display: flex; align-items: flex-start; gap: 10px; }
.ai-planner__badge { display: inline-flex; padding: 8px; border-radius: 10px; background: rgba(120, 120, 255, .14); }
.ai-planner__head h2 { margin: 0; font-size: 15px; }
.ai-planner__head p { margin: 2px 0 0; font-size: 12px; opacity: .7; }
.ai-planner__alert { margin: 0; }
.ai-planner__field { display: flex; flex-direction: column; gap: 4px; font-size: 12px; }
.ai-planner__field span { opacity: .75; }
.ai-planner__field textarea, .ai-planner__field input {
  resize: vertical; padding: 8px 10px; border-radius: 8px; border: 1px solid rgba(128, 128, 128, .3);
  background: rgba(128, 128, 128, .08); color: inherit; font: inherit;
}

/* 需求描述：可编辑内容区，普通文字与图鉴词条内联混排 */
.ai-planner__editor {
  min-height: 72px; padding: 8px 10px; border-radius: 8px; border: 1px solid rgba(128, 128, 128, .3);
  background: rgba(128, 128, 128, .08); color: inherit; font: inherit; line-height: 1.9;
  outline: none; overflow-y: auto; white-space: pre-wrap; word-break: break-word;
}
.ai-planner__editor:focus { border-color: rgba(120, 120, 255, .6); }
.ai-planner__editor:empty::before { content: attr(data-placeholder); opacity: .45; }

.ai-planner__book-btn { align-self: flex-start; display: inline-flex; align-items: center; gap: 5px; border: 1px solid rgba(128,128,128,.3); background: rgba(128,128,128,.08); color: inherit; font: inherit; font-size: 12px; padding: 5px 10px; border-radius: 8px; cursor: pointer; opacity: .85; }
.ai-planner__book-btn:hover { border-color: rgba(120,120,255,.6); opacity: 1; }

/* 弹出图鉴（半透明浮层，不遮挡后续对话框） */
.ai-planner__book { display: flex; flex-direction: column; gap: 8px; background: var(--ds-bg-panel, rgba(60,60,80,.82)); border: 1px solid var(--ds-border-subtle, rgba(128,128,128,.25)); border-radius: 10px; padding: 10px; backdrop-filter: blur(6px); }
.ai-planner__book-head { display: flex; align-items: center; gap: 8px; }
.ai-planner__tabs { display: inline-flex; gap: 4px; padding: 2px; border-radius: 8px; background: rgba(128,128,128,.12); }
.ai-planner__tab { border: 0; background: transparent; color: inherit; font: inherit; font-size: 12px; padding: 5px 12px; border-radius: 6px; cursor: pointer; opacity: .7; }
.ai-planner__tab.is-active { background: rgba(120,120,255,.18); opacity: 1; }
.ai-planner__book-search { flex: 1; min-width: 0; }
.ai-planner__grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(60px, 1fr)); gap: 6px; max-height: 220px; overflow-y: auto; padding-right: 2px; }
.ai-planner__entry { display: flex; min-width: 0; flex-direction: column; align-items: center; gap: 4px; border: 1px solid transparent; border-radius: 8px; padding: 8px 4px 6px; background: rgba(128,128,128,.08); color: inherit; cursor: pointer; transition: border-color 150ms, background-color 150ms, transform 150ms; }
.ai-planner__entry:hover, .ai-planner__entry:focus-visible { outline: none; border-color: rgba(120,120,255,.6); background: rgba(120,120,255,.14); transform: translateY(-1px); }
.ai-planner__entry.is-picked { border-color: var(--ds-brand, rgba(120,120,255,.7)); background: rgba(120,120,255,.16); }
.ai-planner__entry:active { transform: scale(.96); }
.ai-planner__entry-name { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 11px; line-height: 1.3; }
.ai-planner__book-empty { grid-column: 1 / -1; padding: 18px 0; text-align: center; font-size: 12px; opacity: .6; }

.ai-planner__actions { display: flex; gap: 10px; flex-wrap: wrap; }
.ai-planner__console { display: flex; flex-direction: column; gap: 8px; padding: 10px; border-radius: 10px; background: rgba(128,128,128,.08); border: 1px solid rgba(128,128,128,.2); }
.ai-planner__console-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 12px; }
.ai-planner__console-title { opacity: .78; font-weight: 600; }
.ai-planner__live { color: #7aa2ff; }
.ai-planner__stats { opacity: .78; text-align: right; }
.ai-planner__steps { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
.ai-planner__step { display: flex; gap: 8px; }
.ai-planner__step-dot { flex: none; width: 8px; height: 8px; margin-top: 5px; border-radius: 50%; background: rgba(128,128,128,.45); }
.ai-planner__step.is-done .ai-planner__step-dot { background: #4caf7a; }
.ai-planner__step.is-running .ai-planner__step-dot { background: #7aa2ff; animation: ai-step-pulse 1s infinite ease-in-out; }
.ai-planner__step.is-error .ai-planner__step-dot { background: #e56767; }
.ai-planner__step-body { min-width: 0; flex: 1; }
.ai-planner__step-title { display: flex; align-items: baseline; gap: 6px; font-size: 12px; }
.ai-planner__step-time { font-size: 11px; opacity: .55; }
.ai-planner__step-detail { font-size: 11px; line-height: 1.5; opacity: .7; word-break: break-word; }
.ai-planner__meta { display: flex; flex-wrap: wrap; gap: 4px 12px; font-size: 11px; opacity: .65; }
@keyframes ai-step-pulse { 0%, 100% { opacity: .35; transform: scale(.85); } 50% { opacity: 1; transform: scale(1.15); } }
.ai-planner__result { display: flex; flex-direction: column; gap: 10px; }
.ai-planner__rationale { margin: 0; font-size: 12px; opacity: .8; }
.ai-planner__warnings { margin: 0; padding-left: 18px; font-size: 12px; color: #e8a33d; }
.ai-planner__group h3 { margin: 0 0 6px; font-size: 12px; opacity: .75; }
.ai-planner__item { display: flex; justify-content: space-between; padding: 4px 0; font-size: 13px; }

/* 大方案生成方式选择弹窗 */
.ai-bigplan__lead { margin: 0 0 10px; font-size: 13px; line-height: 1.6; opacity: .85; }
.ai-bigplan__options { display: flex; flex-direction: column; gap: 10px; }
.ai-bigplan__option { border: 1px solid rgba(128, 128, 128, .28); border-radius: 10px; padding: 10px 12px; background: rgba(128, 128, 128, .06); }
.ai-bigplan__option h4 { margin: 0 0 4px; font-size: 13px; }
.ai-bigplan__option p { margin: 0 0 8px; font-size: 12px; line-height: 1.55; opacity: .72; }
.ai-bigplan__chips { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 8px; }
.ai-bigplan__chip { display: inline-flex; align-items: center; gap: 4px; padding: 3px 8px; border-radius: 8px; border: 1px solid rgba(128, 128, 128, .3); font-size: 12px; cursor: pointer; }
.ai-bigplan__chip.is-active { border-color: rgba(120, 120, 255, .7); background: rgba(120, 120, 255, .14); }
.ai-bigplan__chip small { opacity: .6; }
.ai-bigplan__empty { font-size: 12px; opacity: .6; }
.ai-bigplan__radios { display: flex; gap: 14px; margin-bottom: 8px; font-size: 12px; }
.ai-bigplan__radios label { display: inline-flex; align-items: center; gap: 4px; cursor: pointer; }
</style>

<!-- 词条由 createElement 动态插入，不带 scoped 属性，故样式放全局块以命中。 -->
<style>
.ai-planner__chip { display: inline-flex; align-items: center; gap: 4px; margin: 0 2px; padding: 0 5px 0 3px; border-radius: 6px; border: 1px solid; font-size: 12px; line-height: 1.4; user-select: none; vertical-align: middle; }
.ai-planner__chip-icon { display: inline-flex; align-items: center; justify-content: center; width: 14px; height: 14px; border-radius: 4px; background-repeat: no-repeat; background-position: center; background-color: rgba(255,255,255,.14); flex: none; }
.ai-planner__chip-name { max-width: 120px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ai-planner__chip-remove { display: inline-flex; align-items: center; justify-content: center; border: 0; background: transparent; color: inherit; cursor: pointer; opacity: .6; padding: 0; }
.ai-planner__chip-remove:hover { opacity: 1; }

/* 分类配色：物品 / 建筑 / 科技 / 战斗 / 资源 / 配方 */
.ai-planner__chip--item { border-color: rgba(120, 180, 255, .55); background: linear-gradient(135deg, rgba(90,150,255,.28), rgba(120,180,255,.18)); }
.ai-planner__chip--building { border-color: rgba(160, 160, 200, .55); background: linear-gradient(135deg, rgba(140,140,190,.28), rgba(160,160,200,.18)); }
.ai-planner__chip--technology { border-color: rgba(190, 140, 255, .55); background: linear-gradient(135deg, rgba(170,110,255,.28), rgba(190,140,255,.18)); }
.ai-planner__chip--resource { border-color: rgba(130, 200, 140, .55); background: linear-gradient(135deg, rgba(100,190,120,.28), rgba(130,200,140,.18)); }
.ai-planner__chip--recipe { border-color: rgba(230, 180, 110, .55); background: linear-gradient(135deg, rgba(220,160,80,.28), rgba(230,180,110,.18)); }
.ai-planner__chip[data-combat="1"] { border-color: rgba(230, 120, 120, .55); background: linear-gradient(135deg, rgba(220,90,90,.28), rgba(230,120,120,.18)); }
</style>
