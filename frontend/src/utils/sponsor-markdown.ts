import DOMPurify from 'dompurify'
import MarkdownIt from 'markdown-it'

// =============== 赞助方案 Markdown 规范化与安全渲染 ===============
// 说明：支持标准 Markdown 语法（标题、加粗、斜体、删除线、无序/有序列表、引用、代码、表格、链接），
//       同时自动将爱发电常见的中文项目符号行（· / • / ▪ 等）规范化为标准列表并分离列表导语行，
//       让纯文本与 Markdown 混合文案均具备清晰的分行排版。
// 使用：由 components/system/about/sponsor-popover.vue 渲染当前选中档位的权益说明。
// 边界：禁用原始 HTML 注入；仅允许安全 HTTPS 外链并改写为 data-external-href，由调用方交由系统浏览器打开。

const sponsorMd = new MarkdownIt({
  html: false,
  breaks: true,
  linkify: true,
  typographer: false,
})

const allowedTags = [
  'p', 'br', 'hr',
  'h1', 'h2', 'h3', 'h4', 'h5', 'h6',
  'strong', 'em', 'b', 'i', 's', 'del',
  'ul', 'ol', 'li',
  'blockquote', 'pre', 'code',
  'table', 'thead', 'tbody', 'tr', 'th', 'td',
  'a',
]

const allowedAttrs = ['href', 'title']

const UNICODE_BULLET_RE = /^(\s*)[·•▪▫●○◆◇]\s*(.+)$/
const STANDARD_LIST_RE = /^\s*(?:[-*+]|\d+[.)])\s+/
const FENCE_RE = /^\s*(?:`{3,}|~{3,})/

function validHttps(raw: string): string | null {
  if (!/^https:\/\//i.test(raw) || /[\u0000-\u0020\u007f\\]/.test(raw)) return null
  try {
    const url = new URL(raw)
    if (url.protocol !== 'https:' || url.username || url.password) return null
    return url.toString()
  } catch {
    return null
  }
}

// 说明：在保留围栏代码块原样的前提下，将爱发电常用的「· 项」转为 Markdown 列表，并在列表前补齐块级分隔空行。
function normalizeSponsorMarkdownSource(source: string): string {
  const rawLines = source.replace(/\r\n?/g, '\n').split('\n')
  const normalized: string[] = []
  let inFence = false

  for (let i = 0; i < rawLines.length; i += 1) {
    const rawLine = rawLines[i]
    if (FENCE_RE.test(rawLine)) {
      inFence = !inFence
      normalized.push(rawLine)
      continue
    }
    if (inFence) {
      normalized.push(rawLine)
      continue
    }

    let line = rawLine
    const unicodeBullet = line.match(UNICODE_BULLET_RE)
    if (unicodeBullet) {
      line = `${unicodeBullet[1]}- ${unicodeBullet[2].trim()}`
    }

    const isListLine = STANDARD_LIST_RE.test(line)
    if (isListLine && normalized.length > 0) {
      const prev = normalized[normalized.length - 1]
      const prevTrimmed = prev.trim()
      if (prevTrimmed !== '' && !STANDARD_LIST_RE.test(prev) && !FENCE_RE.test(prev)) {
        // 列表紧贴上一段导语（如「你将获得：」）时补空行，确保 markdown-it 解析为独立列表块
        normalized.push('')
      }
    }

    normalized.push(line)
  }

  return normalized.join('\n').trim()
}

// 说明：为无显式 Markdown 加粗的中文「权益名：详情」列表项高亮前缀标题，提升多条权益扫读效率。
function enhancePlainPerkLeads(root: DocumentFragment): void {
  root.querySelectorAll('li').forEach((li) => {
    const firstBlock = li.firstElementChild?.tagName === 'P' ? li.firstElementChild : li
    const firstNode = firstBlock.firstChild
    if (!firstNode || firstNode.nodeType !== Node.TEXT_NODE) return
    const text = firstNode.textContent ?? ''
    const sepIndex = text.indexOf('：')
    if (sepIndex <= 0 || sepIndex > 24) return
    const lead = text.slice(0, sepIndex).trim()
    const rest = text.slice(sepIndex)
    if (!lead || /[\n\r]/.test(lead)) return

    const strong = document.createElement('strong')
    strong.textContent = lead
    const restNode = document.createTextNode(rest)
    firstBlock.insertBefore(strong, firstNode)
    firstBlock.insertBefore(restNode, firstNode)
    firstBlock.removeChild(firstNode)
  })
}

/** 将赞助档位描述（支持标准 Markdown 与中文列表文本）安全渲染为可用于 v-html 的 HTML 字符串。 */
export function renderSponsorMarkdown(source: string): string {
  const prepared = normalizeSponsorMarkdownSource(source || '')
  if (!prepared) return ''

  const rendered = sponsorMd.render(prepared)
  const clean = DOMPurify.sanitize(rendered, {
    ALLOWED_TAGS: allowedTags,
    ALLOWED_ATTR: allowedAttrs,
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
    FORBID_TAGS: ['style', 'script', 'iframe', 'form', 'input', 'object', 'embed', 'svg', 'img'],
    FORBID_ATTR: ['id', 'name', 'srcset', 'style', 'target', 'rel', 'class'],
  })

  const template = document.createElement('template')
  template.innerHTML = clean

  template.content.querySelectorAll<HTMLAnchorElement>('a').forEach((node) => {
    const href = validHttps(node.getAttribute('href') ?? '')
    if (!href) {
      node.replaceWith(...Array.from(node.childNodes))
      return
    }
    node.dataset.externalHref = href
    node.removeAttribute('href')
    node.setAttribute('role', 'link')
    node.tabIndex = 0
  })

  enhancePlainPerkLeads(template.content)
  return template.innerHTML.trim()
}
