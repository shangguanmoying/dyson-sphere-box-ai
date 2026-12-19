import DOMPurify from 'dompurify'
import {isSafeExternalHttpsUrl} from './community'

// =============== 活动正文与资源白名单 ===============

const allowedTags = [
  'section', 'article', 'header', 'footer', 'nav', 'div', 'span', 'p', 'br', 'hr',
  'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'ul', 'ol', 'li', 'dl', 'dt', 'dd', 'blockquote',
  'pre', 'code', 'strong', 'em', 'b', 'i', 'u', 's', 'small', 'mark', 'sub', 'sup',
  'figure', 'figcaption', 'table', 'thead', 'tbody', 'tfoot', 'tr', 'th', 'td',
  'details', 'summary', 'a', 'button', 'img', 'time',
]
const allowedAttrs = [
  'class', 'id', 'title', 'role', 'aria-label', 'aria-hidden',
  'href', 'src', 'alt', 'width', 'height', 'loading', 'target', 'rel', 'type',
]
const assetPath = /^\/(?:uploads|public|api)\//
const unsafeUrlChars = /[\s\p{Cc}\\<>]/u
const anchorId = /^[^\s\p{C}#]+$/u

export function isActivityHttpsUrl(value: string): boolean {
  return /^https:\/\//i.test(value) && !unsafeUrlChars.test(value) && isSafeExternalHttpsUrl(value)
}

function resolveActivityAsset(raw: string, serverAddress: string): string {
  if (isActivityHttpsUrl(raw)) return raw
  if (unsafeUrlChars.test(raw) || !assetPath.test(raw)) return ''
  try {
    const base = new URL(serverAddress)
    const url = new URL(raw, base)
    if (!['http:', 'https:'].includes(base.protocol) || base.username || base.password
      || url.origin !== base.origin || !assetPath.test(url.pathname)) return ''
    return url.href
  } catch {
    return ''
  }
}

/** 只净化一次完整正文，保留控件挂载点和结构。跳转由宿主校验，图片不发送来源页。 */
export function sanitizeActivity(sanitizedHtml: string, serverAddress: string): DocumentFragment {
  const root = DOMPurify.sanitize(sanitizedHtml, {
    ALLOWED_TAGS: allowedTags,
    ALLOWED_ATTR: allowedAttrs,
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
    RETURN_DOM_FRAGMENT: true,
  })
  root.querySelectorAll('a[href]').forEach(link => {
    const href = link.getAttribute('href') ?? ''
    if (isActivityHttpsUrl(href)) {
      link.setAttribute('target', '_blank')
      link.setAttribute('rel', 'noopener noreferrer')
    } else {
      link.removeAttribute('target')
      link.removeAttribute('rel')
      if (!href.startsWith('#') || !anchorId.test(href.slice(1))) link.removeAttribute('href')
    }
  })
  root.querySelectorAll('button').forEach(button => { button.type = 'button' })
  root.querySelectorAll('img').forEach(image => {
    const src = resolveActivityAsset(image.getAttribute('src') ?? '', serverAddress)
    if (!src) {
      image.remove()
      return
    }
    image.referrerPolicy = 'no-referrer'
    image.src = src
    if (!image.hasAttribute('loading')) image.loading = 'lazy'
  })
  return root
}
