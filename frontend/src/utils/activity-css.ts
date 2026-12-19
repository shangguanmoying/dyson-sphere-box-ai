// =============== 已编译活动样式的宿主校验 ===============

const forbiddenCss = /[<\\]|-->|-moz-binding|(?:url|expression|(?:-webkit-)?image-set|image|src)\s*\(|(?:javascript|vbscript|behavior)\s*:/i
const selectorTokens = /"[^"]*"|'[^']*'|[\[\](),]/g
const scopeTokens = /"[^"]*"|'[^']*'|[\[\]()]|\s+|[>+~|]/g
const mediaFeature = /\(\s*(?:(?:min|max)-width\s*:\s*(?:0|(?:\d+(?:\.\d+)?|\.\d+)(?:px|rem|em))|prefers-reduced-motion\s*:\s*(?:reduce|no-preference))\s*\)/gi

function staysInsideScope(suffix: string): boolean {
  // 同一复合选择器可补充主题、伪类等。首个组合符只能指向容器内。
  let depth = 0
  for (const match of suffix.matchAll(scopeTokens)) {
    const token = match[0]
    if (token === '(' || token === '[') depth++
    else if (token === ')' || token === ']') depth--
    else if (depth === 0) {
      if (token === '>') return true
      if (token === '+' || token === '~' || token === '|') return false
      if (!token.trim()) return !/^[+~|]/.test(suffix.slice(match.index + token.length))
    }
  }
  return true
}

function hasScopedSelectors(selectorText: string, prefix: string): boolean {
  let depth = 0
  let start = 0
  const isScoped = (text: string): boolean => {
    const selector = text.trim()
    return selector.startsWith(prefix) && staysInsideScope(selector.slice(prefix.length))
  }
  for (const match of selectorText.matchAll(selectorTokens)) {
    const token = match[0]
    if (token === '(' || token === '[') depth++
    if (token === ')' || token === ']') depth--
    if (token === ',' && depth === 0) {
      if (!isScoped(selectorText.slice(start, match.index))) return false
      start = match.index + 1
    }
  }
  return isScoped(selectorText.slice(start))
}

/** 使用 WebView 的 CSSOM 核对编译后的每条规则及每个并列选择器。 */
export function hasScopedActivityRules(css: string, slug: string): boolean {
  if (!css.trim()) return true
  const source = css.replace(/\/\*[\s\S]*?\*\//g, '')
  if (forbiddenCss.test(css) || forbiddenCss.test(source)) return false
  const unquoted = source.replace(/"[^"]*"|'[^']*'/g, '')
  if (/@(?!media\b|container\b|keyframes\b)/i.test(unquoted)) return false

  const prefix = `.dsb-act-scope[data-activity="${slug}"]`
  const keyframesPrefix = `dsb-act-kf-${slug}_`
  const hasSafePosition = ({position}: CSSStyleDeclaration): boolean =>
    !position || position === 'static' || position === 'relative' || position === 'absolute'
  const rulesAreScoped = (rules: CSSRuleList): boolean => Array.from(rules).every((rule) => {
    if (rule instanceof CSSStyleRule) {
      return !rule.cssRules?.length && hasSafePosition(rule.style) && hasScopedSelectors(rule.selectorText, prefix)
    }
    if (rule instanceof CSSMediaRule || (typeof CSSContainerRule !== 'undefined' && rule instanceof CSSContainerRule)) {
      const conditions = rule.conditionText.replace(mediaFeature, 'feature')
      return /^feature(?:\s*(?:and|,)\s*feature)*$/i.test(conditions) && rulesAreScoped(rule.cssRules)
    }
    if (rule instanceof CSSKeyframesRule) {
      const name = rule.name.slice(keyframesPrefix.length)
      return rule.name.startsWith(keyframesPrefix) && /^(?:day|dark)_[a-z_][a-z0-9_-]*$/i.test(name)
        && Array.from(rule.cssRules).every(frame => frame instanceof CSSKeyframeRule && hasSafePosition(frame.style))
    }
    return false
  })
  try {
    const stylesheet = new CSSStyleSheet()
    stylesheet.replaceSync(css)
    return (Boolean(stylesheet.cssRules.length) || !source.trim()) && rulesAreScoped(stylesheet.cssRules)
  } catch {
    return false
  }
}
