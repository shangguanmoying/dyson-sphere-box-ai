// 解码器的第三方模块只在独立线程求值，分析和解压均不会修改宿主页面的主题或阻塞绘制。
import {parseBlueprint} from '../../dsp-blueprint-editor/dsp-blueprint-editor.esm.js'
import {analyzeFloorplanDocument} from './analyze'
import type {AnalysisOptions} from './types'

self.onmessage = ({data}: MessageEvent<{code: string; options: Omit<AnalysisOptions, 'signal'>}>) => {
  try {
    const scene = analyzeFloorplanDocument(parseBlueprint(data.code), data.options)
    self.postMessage({scene: {...scene, checksum: data.code.slice(data.code.lastIndexOf('"') + 1)}})
  } catch (reason) {
    self.postMessage({error: reason instanceof Error ? reason.message : String(reason)})
  }
}
