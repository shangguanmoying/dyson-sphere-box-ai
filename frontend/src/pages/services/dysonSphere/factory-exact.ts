import type {factorycontract, quant} from '../../../../wailsjs/go/models'

// =============== 金融级精确数值展示与下游配方索引 ===============
// 职责：为量化画布与面板提供无损 BigInt 有理数运算、零容差比较/格式化、自循环毛/净差值精确计算与下游扩展配方筛选。
// 边界：只做纯有理数桥接、展示格式化与只读数据集检索，不在前端执行任何替代 Go 的求解逻辑。

// 支持蓝图制造产线的六类原版设备 ID（与后端 quant.MachineKind 严格同步）。
const SUPPORTED_FACTORY_IDS = new Set([2302, 2315, 2319, 2303, 2304, 2305, 2318, 2308, 2309, 2317, 2310, 2901, 2902])

/** 统一无损有理数结构：同时兼容 quant.ExactNumber 与 exact.Rational（统计/蓝图诊断共用） */
export interface ExactNumberLike {
  numerator: string
  denominator: string
  decimal: string
}

/** 前端纯 BigInt 最简有理数（分母恒正且已约分） */
export interface BigRat {
  readonly num: bigint
  readonly den: bigint
}

export const ZERO_RAT: BigRat = {num: 0n, den: 1n}
export const ONE_RAT: BigRat = {num: 1n, den: 1n}

export interface DownstreamRecipeOption {
  recipeId: number
  recipeIndex: number
  recipeName: string
  mainItemId: number
  mainItemName: string
  consumeItemId: number
  consumeNetCount: number
  mainNetCount: number
  formulaText: string
  isMultiOutput: boolean
  isSelfLoop: boolean
  /** 产物是否属于建筑/物流/防御设施（type 5..9），用于扩展面板将产线组件与建筑分组呈现 */
  isBuilding: boolean
  /** 配方全部原料项，用于底栏图文公式与补料展示 */
  inputs: {itemId: number; name: string; count: number}[]
  /** 配方全部产物项，用于底栏图文公式展示 */
  outputs: {itemId: number; name: string; count: number}[]
  /** 配方原始生产耗时（tick），用于精确估算单台满负荷速率 */
  timeSpend: number
  /** 配方支持的设施物品 ID 列表 */
  factories: number[]
  /** 配方支持的增产剂能力位掩码 */
  proliferator: number
  /** 若扩展产物的某产物与原输入形成典型闭环/反哺，标记建议角色 */
  suggestedRole: 'forward' | 'consume' | 'cycle'
}

export interface DownstreamUnitRates {
  factoryName: string
  mainPerMachine: BigRat
  consumePerMachine: BigRat
  mainPerConsume: BigRat
}

export interface SelfRecycleEntry {
  itemId: number
  name: string
  decimal: string
  fraction: string
}

// =============== 纯 BigInt 无损有理数内核 ===============
// 职责：在画布校验、目标提升/累加、统计占比与展示中保持与 Go *big.Rat 一致的零容差语义。
// 边界：只接受规范整数/小数/十进制科学计数法/分数，分母恒为正。
function gcdBigInt(a: bigint, b: bigint): bigint {
  let x = a < 0n ? -a : a
  let y = b < 0n ? -b : b
  while (y !== 0n) {
    const t = x % y
    x = y
    y = t
  }
  return x === 0n ? 1n : x
}

export function makeRat(num: bigint, den: bigint): BigRat {
  if (den === 0n) return ZERO_RAT
  if (num === 0n) return ZERO_RAT
  const sign = den < 0n ? -1n : 1n
  const n = num * sign
  const d = den * sign
  const g = gcdBigInt(n, d)
  return {num: n / g, den: d / g}
}

export function addRat(a: BigRat, b: BigRat): BigRat {
  if (a.num === 0n) return b
  if (b.num === 0n) return a
  return makeRat(a.num * b.den + b.num * a.den, a.den * b.den)
}

export function subRat(a: BigRat, b: BigRat): BigRat {
  if (b.num === 0n) return a
  return makeRat(a.num * b.den - b.num * a.den, a.den * b.den)
}

export function mulRat(a: BigRat, b: BigRat): BigRat {
  if (a.num === 0n || b.num === 0n) return ZERO_RAT
  return makeRat(a.num * b.num, a.den * b.den)
}

export function divRat(a: BigRat, b: BigRat): BigRat | null {
  if (b.num === 0n) return null
  if (a.num === 0n) return ZERO_RAT
  return makeRat(a.num * b.den, a.den * b.num)
}

export function compareRat(a: BigRat, b: BigRat): -1 | 0 | 1 {
  const lhs = a.num * b.den
  const rhs = b.num * a.den
  return lhs < rhs ? -1 : lhs > rhs ? 1 : 0
}

/** 对正有理数执行无损向上取整，用于机器台数估算（与 Go ceilMachineCount 严格一致）。 */
export function ceilBigRat(r: BigRat): bigint {
  if (r.num <= 0n) return 0n
  return (r.num + r.den - 1n) / r.den
}

export function parseExactNumber(exact: ExactNumberLike | null | undefined): BigRat | null {
  if (!exact?.numerator || !exact?.denominator) return null
  const numStr = exact.numerator.trim()
  const denStr = exact.denominator.trim()
  if (!/^-?\d+$/.test(numStr) || !/^\d+$/.test(denStr)) return null
  try {
    const den = BigInt(denStr)
    if (den <= 0n) return null
    return makeRat(BigInt(numStr), den)
  } catch {
    return null
  }
}

export function parseExactText(text: string | null | undefined): BigRat | null {
  if (typeof text !== 'string') return null
  const trimmed = text.trim()
  if (!trimmed) return null
  let neg = false
  let body = trimmed
  if (body.startsWith('+')) body = body.slice(1)
  else if (body.startsWith('-')) { neg = true; body = body.slice(1) }
  if (!body) return null

  const slash = body.indexOf('/')
  if (slash >= 0) {
    const numStr = body.slice(0, slash)
    const denStr = body.slice(slash + 1)
    if (!/^\d+$/.test(numStr) || !/^\d+$/.test(denStr)) return null
    const den = BigInt(denStr)
    if (den <= 0n) return null
    const num = BigInt(numStr)
    return makeRat(neg ? -num : num, den)
  }

  const match = /^(\d*(?:\.\d*)?)(?:[eE]([+-]?\d+))?$/.exec(body)
  if (!match) return null
  const mantissa = match[1]
  if (!mantissa || mantissa === '.') return null
  const exp = match[2] ? Number.parseInt(match[2], 10) : 0
  if (!Number.isSafeInteger(exp) || Math.abs(exp) > 1000) return null
  const dot = mantissa.indexOf('.')
  const intPart = dot >= 0 ? mantissa.slice(0, dot) : mantissa
  const fracPart = dot >= 0 ? mantissa.slice(dot + 1) : ''
  const digits = `${intPart}${fracPart}`
  if (!digits) return null
  const mant = BigInt(digits)
  if (mant === 0n) return ZERO_RAT
  const totalExp = exp - fracPart.length
  const signed = neg ? -mant : mant
  if (totalExp >= 0) return makeRat(signed * (10n ** BigInt(totalExp)), 1n)
  return makeRat(signed, 10n ** BigInt(-totalExp))
}

export function parseExactOrNumber(exact: ExactNumberLike | string | null | undefined, fallback?: number | null): BigRat | null {
  if (typeof exact === 'string') {
    const parsed = parseExactText(exact)
    if (parsed) return parsed
  } else if (exact) {
    const parsed = parseExactNumber(exact)
    if (parsed) return parsed
  }
  if (typeof fallback === 'number' && Number.isFinite(fallback)) {
    return parseExactText(String(fallback))
  }
  return null
}

export function isPositiveExactValue(exact: ExactNumberLike | string | null | undefined, fallback?: number | null): boolean {
  if (typeof exact === 'string' && exact.trim()) {
    const parsed = parseExactText(exact)
    return parsed !== null && parsed.num > 0n
  }
  if (exact && typeof exact === 'object') {
    const parsed = parseExactNumber(exact)
    return parsed !== null && parsed.num > 0n
  }
  return typeof fallback === 'number' && Number.isFinite(fallback) && fallback > 0
}

export function compareExactOrNumber(
  aExact: ExactNumberLike | null | undefined,
  aFallback: number,
  bExact: ExactNumberLike | null | undefined,
  bFallback: number,
): number {
  const ar = parseExactOrNumber(aExact, aFallback)
  const br = parseExactOrNumber(bExact, bFallback)
  if (ar && br) return compareRat(ar, br)
  return aFallback < bFallback ? -1 : aFallback > bFallback ? 1 : 0
}

function bitLength(n: bigint): number {
  if (n <= 0n) return 0
  const hex = n.toString(16)
  const top = Number.parseInt(hex[0], 16)
  const topBits = top >= 8 ? 4 : top >= 4 ? 3 : top >= 2 ? 2 : 1
  return (hex.length - 1) * 4 + topBits
}

function scalePow2(value: number, exp: number): number {
  let out = value
  let e = exp
  while (e < -1022 && out !== 0) {
    out *= Math.pow(2, -1022)
    e += 1022
  }
  while (e > 1023 && Number.isFinite(out)) {
    out *= Math.pow(2, 1023)
    e -= 1023
  }
  return out * Math.pow(2, e)
}

/** 将任意位宽最简分数单次舍入（最近偶数）转换为 IEEE-754 float64，避免大数溢出为 NaN 或二次舍入漂移。 */
export function ratToNumber(r: BigRat): number {
  if (r.num === 0n) return 0
  const neg = r.num < 0n
  const num = neg ? -r.num : r.num
  const den = r.den
  const shift = bitLength(num) - bitLength(den)
  if (shift > 1024) return neg ? -Infinity : Infinity
  if (shift < -1076) return 0

  let k = 53 - shift
  const subnormal = k > 1074
  if (subnormal) k = 1074

  let scaledNum = k >= 0 ? (num << BigInt(k)) : num
  let scaledDen = k >= 0 ? den : (den << BigInt(-k))
  let q = scaledNum / scaledDen
  let rem = scaledNum % scaledDen

  if (!subnormal) {
    const minSig = 1n << 52n
    const maxSig = 1n << 53n
    while (q >= maxSig) {
      scaledDen <<= 1n
      k -= 1
      q = scaledNum / scaledDen
      rem = scaledNum % scaledDen
    }
    while (q < minSig && k < 1074) {
      scaledNum <<= 1n
      k += 1
      q = scaledNum / scaledDen
      rem = scaledNum % scaledDen
    }
  }

  const twice = rem << 1n
  if (twice > scaledDen || (twice === scaledDen && (q & 1n) === 1n)) {
    q += 1n
    if (!subnormal && q === (1n << 53n)) {
      q >>= 1n
      k -= 1
    }
  }
  const absVal = scalePow2(Number(q), -k)
  return neg ? -absVal : absVal
}

/** 转为 Go exact.ParseRat 可无损回读的规范整数或最简分数文本（如 "60"、"1/3"、"1/1000000000000"）。 */
export function ratToExactInputText(r: BigRat): string {
  if (r.num === 0n) return '0'
  return r.den === 1n ? r.num.toString() : `${r.num}/${r.den}`
}

export function exactToInputText(exact: ExactNumberLike | null | undefined): string | undefined {
  const r = parseExactNumber(exact)
  return r ? ratToExactInputText(r) : undefined
}

export function ratToExactNumberLike(r: BigRat, displayScale = 18): ExactNumberLike {
  return {
    numerator: r.num.toString(),
    denominator: r.den.toString(),
    decimal: ratToDecimalString(r, displayScale),
  }
}

// =============== 精确十进制与分数格式化 ===============
// 说明：优先从分子分母做纯 BigInt 无损格式化，防止极小正分数（如 1/(3×10²⁰)）因后端 18 位十进制截断为 "0" 而误显为零。
export function formatRatDisplay(r: BigRat, maxDecimals = 2): string {
  if (r.num === 0n) return '0'
  const scale = Math.max(0, Math.min(36, Math.floor(maxDecimals)))
  const rounded = ratToDecimalString(r, scale)
  if (rounded !== '0') return rounded

  const neg = r.num < 0n
  const absNum = neg ? -r.num : r.num
  const den = r.den
  let k = Math.max(1, den.toString().length - absNum.toString().length)
  while (k > 1 && absNum * (10n ** BigInt(k - 1)) >= den) k--
  while (absNum * (10n ** BigInt(k)) < den) k++

  const scaled = absNum * (10n ** BigInt(k + 2))
  let sig = scaled / den
  const rem = scaled % den
  if (rem * 2n >= den) sig += 1n
  if (sig >= 1000n) {
    sig = 100n
    k -= 1
  }
  const sigStr = sig.toString().padStart(3, '0')
  const trimmedSig = sigStr.replace(/0+$/, '') || '1'
  if (k <= 0) return neg ? '-1' : '1'
  if (k <= 12) {
    return `${neg ? '-' : ''}0.${'0'.repeat(k - 1)}${trimmedSig}`
  }
  const frac = trimmedSig.slice(1)
  const mantissa = frac ? `${trimmedSig[0]}.${frac}` : trimmedSig[0]
  return `${neg ? '-' : ''}${mantissa}e-${k}`
}

export function formatExactDecimalDisplay(exact: ExactNumberLike | null | undefined, fallback: number | undefined, maxDecimals = 2): string {
  const rat = parseExactNumber(exact)
  if (rat) return formatRatDisplay(rat, maxDecimals)
  const raw = exact?.decimal?.trim()
  if (raw) return trimDecimalDisplay(raw, maxDecimals)
  const value = fallback ?? 0
  if (!Number.isFinite(value)) return '0'
  if (value === 0) return '0'
  const parsedFallback = parseExactText(String(value))
  if (parsedFallback) return formatRatDisplay(parsedFallback, maxDecimals)
  return value.toLocaleString('zh-CN', {maximumFractionDigits: Math.max(0, Math.min(8, maxDecimals))})
}

// 说明：将无损比例精确乘 100 格式化为百分比文本，避免直接用浮点乘 100 引入尾数误差，也避免极小正占比误显为 0%。
export function formatExactPercentDisplay(exact: ExactNumberLike | null | undefined, fallback: number | undefined, maxDecimals = 2): string {
  const rat = parseExactNumber(exact)
  if (rat) {
    const pct = makeRat(rat.num * 100n, rat.den)
    return `${formatRatDisplay(pct, maxDecimals)}%`
  }
  const value = (fallback ?? 0) * 100
  if (!Number.isFinite(value)) return '0%'
  return `${value.toLocaleString('zh-CN', {maximumFractionDigits: Math.max(0, Math.min(8, maxDecimals))})}%`
}

// 说明：悬停提示同时展示高精度十进制与无损最简分数（整数不重复显示分母 1；极小正分数避免展示“精确十进制：0”）。
export function formatExactTooltip(exact: ExactNumberLike | null | undefined, unit = '/min'): string {
  if (!exact) return ''
  const rat = parseExactNumber(exact)
  const frac = exact.denominator === '1' ? exact.numerator : `${exact.numerator}/${exact.denominator}`
  if (exact.denominator === '1') return `精确值：${exact.numerator}${unit}`
  const dec = exact.decimal?.trim()
  const displayDec = (dec && !(dec === '0' && rat && rat.num !== 0n)) ? dec : (rat ? formatRatDisplay(rat, 6) : (dec || '0'))
  return `精确十进制：${displayDec}${unit}（无损分数 ${frac}${unit}）`
}

// 说明：把任意十进制文本按四舍五入截断到展示小数位并去尾零；极小非零正数保留有效首位，防止把真实微量流误显为 0。
function trimDecimalDisplay(decimal: string, maxDecimals: number): string {
  const neg = decimal.startsWith('-')
  const body = neg ? decimal.slice(1) : decimal
  const dot = body.indexOf('.')
  if (dot < 0) return decimal
  const intPart = body.slice(0, dot)
  const fracPart = body.slice(dot + 1)
  if (fracPart.length <= maxDecimals) return decimal
  const scale = Math.max(0, maxDecimals)
  if (scale === 0) {
    const roundUp = Number(fracPart[0] ?? '0') >= 5
    const next = roundUp ? (BigInt(intPart || '0') + 1n).toString() : (intPart || '0')
    if (next === '0' && /[1-9]/.test(fracPart)) return formatTinyPositive(body, neg)
    return neg && next !== '0' ? `-${next}` : next
  }
  const keep = fracPart.slice(0, scale)
  const nextDigit = Number(fracPart[scale] ?? '0')
  let digits = (intPart || '0') + keep
  if (nextDigit >= 5) digits = (BigInt(digits) + 1n).toString()
  if (digits.length <= scale) digits = '0'.repeat(scale - digits.length + 1) + digits
  const outInt = digits.slice(0, digits.length - scale)
  const outFrac = digits.slice(digits.length - scale).replace(/0+$/, '')
  if (outInt === '0' && outFrac === '' && /[1-9]/.test(fracPart)) return formatTinyPositive(body, neg)
  const combined = outFrac ? `${outInt}.${outFrac}` : outInt
  return neg && combined !== '0' ? `-${combined}` : combined
}

function formatTinyPositive(absDecimal: string, neg: boolean): string {
  const dot = absDecimal.indexOf('.')
  if (dot < 0) return neg ? `-${absDecimal}` : absDecimal
  const frac = absDecimal.slice(dot + 1)
  const firstNonZero = frac.search(/[1-9]/)
  if (firstNonZero < 0) return '0'
  const compact = `0.${frac.slice(0, Math.min(frac.length, firstNonZero + 2)).replace(/0+$/, '')}`
  return neg ? `-${compact}` : compact
}

// 说明：将用户输入数值规范化为无损十进制或分数文本，避免在 Wails 桥接层经由非必要浮点转换。
export function toExactInputText(value: number | string | null | undefined): string {
  if (typeof value === 'string') return value.trim()
  if (typeof value !== 'number' || !Number.isFinite(value)) return ''
  return String(value)
}

function ratToDecimalString(r: BigRat, scale = 4): string {
  if (r.num === 0n) return '0'
  const neg = r.num < 0n
  const num = neg ? -r.num : r.num
  const factor = 10n ** BigInt(scale)
  const scaled = num * factor
  let q = scaled / r.den
  const rem = scaled % r.den
  if (rem * 2n >= r.den) q += 1n
  let s = q.toString()
  if (scale === 0) return neg && s !== '0' ? `-${s}` : s
  if (s.length <= scale) s = '0'.repeat(scale - s.length + 1) + s
  const intPart = s.slice(0, s.length - scale)
  const fracPart = s.slice(s.length - scale).replace(/0+$/, '')
  const out = fracPart ? `${intPart}.${fracPart}` : intPart
  return neg && out !== '0' ? `-${out}` : out
}

// =============== 纯 BigInt 有理数自循环回流计算 ===============
// 说明：从产线 capacity.grossInputs 与期望负载率（utilizationExact）直接做精确分数乘减，得出内部自回流速率（如重整精炼 2/3 精炼油回流）。
export function exactSelfRecycleRates(production: quant.Production | undefined): SelfRecycleEntry[] {
  const capacity = production?.capacity
  if (!production || !capacity) return []
  const util = parseExactNumber(capacity.utilizationExact)
  if (!util || util.num <= 0n) return []
  const netInMap = new Map<number, BigRat>()
  for (const item of production.inputs ?? []) {
    const r = parseExactNumber(item.exact)
    if (r) netInMap.set(item.itemId, r)
  }
  const grossOutIds = new Set((capacity.grossOutputs ?? []).map(item => item.itemId))
  const entries: SelfRecycleEntry[] = []
  for (const grossIn of capacity.grossInputs ?? []) {
    if (!grossOutIds.has(grossIn.itemId)) continue
    const gRat = parseExactNumber(grossIn.exact)
    if (!gRat) continue
    // 期望毛输入 = 满负荷毛输入 * 精确负载率；自回流 = 期望毛输入 - 期望净输入。
    const expectedGross = mulRat(gRat, util)
    const netIn = netInMap.get(grossIn.itemId) ?? ZERO_RAT
    const recycle = subRat(expectedGross, netIn)
    if (recycle.num > 0n) {
      entries.push({
        itemId: grossIn.itemId,
        name: grossIn.name,
        decimal: formatRatDisplay(recycle, 4),
        fraction: recycle.den === 1n ? recycle.num.toString() : `${recycle.num}/${recycle.den}`,
      })
    }
  }
  return entries
}

// =============== 下游扩展配方索引与精确预览换算 ===============
// 说明：找出所有以 itemId 为严格净消耗原料（net[itemId] < 0）且制造设施受支持的真实配方，供画布卡片扩展面板展示。
// 边界：例如 X 射线裂解（1 精炼油 + 2 氢 -> 3 氢 + 1 高能石墨）对氢净产出为 +1，不会误列为“消耗氢”的下游配方，但会正常列为“消耗精炼油”的下游配方。
const BUILDING_ITEM_TYPES = new Set([5, 6, 7, 8, 9])

export function downstreamRecipesFor(
  detail: factorycontract.DatasetDetail | null,
  itemId: number,
  itemName: (id: number) => string,
): DownstreamRecipeOption[] {
  if (!detail || itemId <= 0) return []
  const itemTypeById = new Map<number, number>()
  for (const item of detail.items ?? []) itemTypeById.set(item.id, item.type)

  const options: DownstreamRecipeOption[] = []
  detail.recipes.forEach((recipe, recipeIndex) => {
    if (recipe.type === -1 || !(recipe.factories?.length)) return
    if (!recipe.factories.some(factoryId => SUPPORTED_FACTORY_IDS.has(factoryId))) return
    let inCount = 0
    let outCount = 0
    recipe.items.forEach((id, idx) => { if (id === itemId) inCount += recipe.itemCounts[idx] ?? 0 })
    recipe.results.forEach((id, idx) => { if (id === itemId) outCount += recipe.resultCounts[idx] ?? 0 })
    const consumeNet = inCount - outCount
    if (consumeNet <= 0) return

    // 计算该配方的净产出候选，优先选非自循环的主产物。
    const netResults: {id: number; net: number}[] = []
    let isSelfLoop = false
    for (let i = 0; i < recipe.results.length; i++) {
      const rid = recipe.results[i]
      const rOut = recipe.resultCounts[i] ?? 0
      let rIn = 0
      for (let j = 0; j < recipe.items.length; j++) {
        if (recipe.items[j] === rid) rIn += recipe.itemCounts[j] ?? 0
      }
      if (rIn > 0 && rOut > 0) isSelfLoop = true
      if (rOut - rIn > 0) netResults.push({id: rid, net: rOut - rIn})
    }
    if (!netResults.length) return
    // X 射线裂解（#58）同时净产氢与高能石墨，展示主产物优先取高能石墨（非自循环产物）或首个净产物。
    const preferred = netResults.find(entry => !recipe.items.includes(entry.id)) ?? netResults[0]
    const inputs = recipe.items.map((id, idx) => ({itemId: id, name: itemName(id), count: recipe.itemCounts[idx] ?? 0}))
    const outputs = recipe.results.map((id, idx) => ({itemId: id, name: itemName(id), count: recipe.resultCounts[idx] ?? 0}))
    const inputsText = inputs.map(i => `${i.count}${i.name}`).join(' + ')
    const outputsText = outputs.map(o => `${o.count}${o.name}`).join(' + ')
    const suggestedRole: DownstreamRecipeOption['suggestedRole'] = isSelfLoop ? 'cycle' : 'forward'
    const mainType = itemTypeById.get(preferred.id) ?? 3
    options.push({
      recipeId: recipe.id,
      recipeIndex,
      recipeName: recipe.name,
      mainItemId: preferred.id,
      mainItemName: itemName(preferred.id),
      consumeItemId: itemId,
      consumeNetCount: consumeNet,
      mainNetCount: preferred.net,
      formulaText: `${inputsText} → ${outputsText}`,
      isMultiOutput: recipe.results.length > 1,
      isSelfLoop,
      isBuilding: BUILDING_ITEM_TYPES.has(mainType),
      inputs,
      outputs,
      timeSpend: recipe.timeSpend,
      factories: recipe.factories,
      proliferator: recipe.proliferator,
      suggestedRole,
    })
  })
  return options
}

/** 计算产线主产物当前配置满负荷与期望产出之间的精确可复用余量（≤ 0 时返回 null）。 */
export function exactSpareRate(
  capacity: quant.ProductionCapacity | undefined,
  expectedExact: ExactNumberLike | undefined,
  expectedRate: number,
  activeItemId: number,
  mainItemId: number,
): BigRat | null {
  if (!capacity || activeItemId !== mainItemId) return null
  const capRat = parseExactOrNumber(capacity.outputPerMinuteExact, capacity.outputPerMinute)
  const expRat = parseExactOrNumber(expectedExact, expectedRate)
  if (!capRat || !expRat) return null
  const diff = subRat(capRat, expRat)
  return diff.num > 0n ? diff : null
}

/** 按 Go exactEffects 规则计算喷涂档位对应的精确增产与加速倍率。 */
function exactSprayMultipliers(mode: number, rawPoints: number, proliferatorMask: number): {produce: BigRat; speed: BigRat} {
  const effectiveMode = proliferatorMask === 8 && mode === 0 ? 4 : mode
  if (effectiveMode <= 0 || (proliferatorMask & (1 << (effectiveMode - 1))) === 0) {
    return {produce: ONE_RAT, speed: ONE_RAT}
  }
  const points = rawPoints > 0 ? rawPoints : 4
  const inc = points === 1 ? makeRat(9n, 8n) : makeRat(BigInt(46 + points), 40n)
  const spd = points === 1 ? makeRat(5n, 4n) : makeRat(BigInt(4 + points), 4n)
  if (effectiveMode === 1) return {produce: ONE_RAT, speed: spd}
  if (effectiveMode === 2) return {produce: inc, speed: ONE_RAT}
  if (effectiveMode === 3) return {produce: spd, speed: ONE_RAT}
  if (effectiveMode === 4) return {produce: ONE_RAT, speed: makeRat(BigInt(points), 10n)}
  return {produce: ONE_RAT, speed: ONE_RAT}
}

/**
 * 以纯 BigInt 有理数估算下游配方在当前设备与喷涂配置下的单机满负荷速率与主产物/耗料比。
 * 边界：仅用于扩展面板实时预览与“下游 1 台 / 吃满余量”无损目标速率构造，最终守恒仍由 Go 求解器裁决。
 */
export function estimateDownstreamUnit(
  detail: factorycontract.DatasetDetail | null,
  option: DownstreamRecipeOption,
  override: {building: number; productionMode: number; increasePoints: number},
  itemName: (id: number) => string,
): DownstreamUnitRates | null {
  const factoryId = option.factories[override.building] ?? option.factories[0]
  if (!factoryId) return null
  const factory = detail?.items?.find(item => item.id === factoryId)
  const timeRat = parseExactOrNumber(undefined, option.timeSpend)
  if (!timeRat || timeRat.num <= 0n) return null
  const rawSpeed = factory?.speed && factory.speed > 0 ? factory.speed : 1
  const speedRat = parseExactOrNumber(undefined, rawSpeed) ?? ONE_RAT
  const {produce, speed: spraySpeed} = exactSprayMultipliers(override.productionMode, override.increasePoints, option.proliferator)

  // 计算喷涂生效后单次执行的精确净消耗与主产物净产出。
  let consumeIn = ZERO_RAT
  let consumeOut = ZERO_RAT
  for (const inp of option.inputs) {
    if (inp.itemId === option.consumeItemId) {
      const c = parseExactOrNumber(undefined, inp.count)
      if (c) consumeIn = addRat(consumeIn, c)
    }
  }
  for (const out of option.outputs) {
    if (out.itemId === option.consumeItemId) {
      const c = parseExactOrNumber(undefined, out.count)
      if (c) consumeOut = addRat(consumeOut, mulRat(c, produce))
    }
  }
  const consumeNet = subRat(consumeIn, consumeOut)
  if (consumeNet.num <= 0n) return null

  let mainIn = ZERO_RAT
  let mainOut = ZERO_RAT
  for (const inp of option.inputs) {
    if (inp.itemId === option.mainItemId) {
      const c = parseExactOrNumber(undefined, inp.count)
      if (c) mainIn = addRat(mainIn, c)
    }
  }
  for (const out of option.outputs) {
    if (out.itemId === option.mainItemId) {
      const c = parseExactOrNumber(undefined, out.count)
      if (c) mainOut = addRat(mainOut, mulRat(c, produce))
    }
  }
  const mainNet = subRat(mainOut, mainIn)
  if (mainNet.num <= 0n) return null

  const baseRuns = divRat(makeRat(3600n, 1n), timeRat)
  if (!baseRuns) return null
  const runsPerMin = mulRat(mulRat(baseRuns, speedRat), spraySpeed)
  const mainPerMachine = mulRat(runsPerMin, mainNet)
  const consumePerMachine = mulRat(runsPerMin, consumeNet)
  const mainPerConsume = divRat(mainNet, consumeNet)
  if (!mainPerConsume || mainPerMachine.num <= 0n || consumePerMachine.num <= 0n) return null
  return {
    factoryName: factory?.name ?? itemName(factoryId),
    mainPerMachine,
    consumePerMachine,
    mainPerConsume,
  }
}
