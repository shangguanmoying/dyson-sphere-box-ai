// =============== 联机显示格式与剪贴板 ===============
// 说明：统一格式化端口与安全复制文本，供大厅、房间、弹窗与诊断抽屉复用；不改变后端状态。
import {ClipboardSetText} from '../../wailsjs/runtime/runtime'
import type {PortDecl} from '../types/multiplayer'

export function portText(decl: PortDecl): string {
  const range = decl.count > 1 ? `${decl.port}–${decl.port + decl.count - 1}` : `${decl.port}`
  return `${decl.proto === 'both' ? 'TCP+UDP' : decl.proto.toUpperCase()} ${range}`
}

export function protoLabel(proto: string): string {
  return proto === 'tcp' ? 'TCP' : proto === 'udp' ? 'UDP' : 'TCP+UDP'
}

// 说明：优先调用 Wails 原生剪贴板；纯浏览器预览环境（npm run dev）自动回退到 Web Clipboard API。
export async function copyMultiplayerText(text: string): Promise<void> {
  const win = window as Window & {runtime?: {ClipboardSetText?: unknown}}
  if (typeof win.runtime?.ClipboardSetText === 'function') {
    await ClipboardSetText(text)
    return
  }
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(text)
    return
  }
  const textarea = document.createElement('textarea')
  textarea.value = text
  textarea.style.position = 'fixed'
  textarea.style.opacity = '0'
  document.body.appendChild(textarea)
  textarea.select()
  document.execCommand('copy')
  document.body.removeChild(textarea)
}
