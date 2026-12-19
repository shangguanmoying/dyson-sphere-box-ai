import {defineConfig} from 'vite'
import {existsSync, readFileSync} from 'node:fs'
import {fileURLToPath, URL} from 'node:url'
import VueRouter from 'unplugin-vue-router/vite'
import vue from '@vitejs/plugin-vue'
import Components from 'unplugin-vue-components/vite'
import {NaiveUiResolver} from 'unplugin-vue-components/resolvers'
import {modelCompressionPlugin} from './tools/model-compression/vite-plugin.mjs'
import {barrelImportOptimizerPlugin} from './tools/vite-barrel-optimizer/plugin.mjs'

// 默认头像位于 frontend 外的 client/resources，开发服务器只额外允许读取该目录；
// 显式设置 allow 会覆盖默认值，因此同时保留 frontend 根目录。
const frontendDir = fileURLToPath(new URL('.', import.meta.url))
const resourcesDir = fileURLToPath(new URL('../resources', import.meta.url))

// https://vitejs.dev/config/
export default defineConfig({
  build: {
    // 关闭仅用于终端展示的逐文件 gzip 统计，减少数百个产物文件的压缩开销。
    reportCompressedSize: false,
  },
  optimizeDeps: {
    // 预构建首屏与全部懒加载页面/面板的第三方 ESM 依赖，避免开发期切页（如平面预览/量化分析/论坛/图鉴）
    // 触发临时依赖重打包，进而引发 504 Outdated Optimize Dep 导致异步面板加载失败或整页重载。
    include: [
      'unplugin-vue-router/runtime',
      'mitt',
      'three',
      'three/examples/jsm/loaders/GLTFLoader.js',
      'three/examples/jsm/loaders/KTX2Loader.js',
      'three/examples/jsm/postprocessing/EffectComposer.js',
      'three/examples/jsm/postprocessing/RenderPass.js',
      'three/examples/jsm/postprocessing/UnrealBloomPass.js',
      'three/examples/jsm/postprocessing/OutputPass.js',
      'echarts/core',
      'echarts/charts',
      'echarts/components',
      'echarts/renderers',
      'vue-echarts',
      '@antv/g6',
      '@vue-flow/core',
      '@vue-flow/background',
      'dompurify',
      'markdown-it',
      'driver.js',
      'lottie-web/build/player/lottie_light',
      '@tiptap/core',
      '@tiptap/starter-kit',
      '@tiptap/vue-3',
      '@tiptap/extension-code',
      '@tiptap/extension-link',
      '@tiptap/extension-placeholder',
      '@tiptap/extension-table',
      '@tiptap/extension-table-cell',
      '@tiptap/extension-table-header',
      '@tiptap/extension-table-row',
      '@tiptap/pm/state',
      '@tiptap/pm/tables',
      '@iconify/vue',
      '@iconify-icons/game-icons/armor-blueprint',
      '@iconify-icons/game-icons/cargo-crate',
      '@iconify-icons/game-icons/chemical-drop',
      '@iconify-icons/game-icons/cog',
      '@iconify-icons/game-icons/crossed-swords',
      '@iconify-icons/game-icons/crystal-cluster',
      '@iconify-icons/game-icons/factory',
      '@iconify-icons/game-icons/gears',
      '@iconify-icons/game-icons/habitat-dome',
      '@iconify-icons/game-icons/open-book',
      '@iconify-icons/game-icons/processor',
      '@iconify-icons/game-icons/radar-dish',
      '@iconify-icons/game-icons/ringed-planet',
      '@iconify-icons/game-icons/trophy-cup',
    ],
  },
  server: {
    fs: {
      allow: [frontendDir, resourcesDir],
    },
  },
  plugins: [
    {
      name: 'blueprint-dev-models',
      configureServer(server) {
        // 立体预览按文件名读取 GLB；开发期直接复用平面预览的原始模型。
        server.middlewares.use((req, _res, next) => {
          if (req.url?.startsWith('/blueprint/models/')) req.url = req.url.replace('/blueprint/models/', '/src/data/models/')
          next()
        })
      },
    },
    {
      name: 'blueprint-editor-missing-sourcemap',
      apply: 'serve',
      load(id) {
        // 第三方预构建产物末尾携带了仓库未附带的 .map 引用；缺失时在开发态剥离该注释，避免 Vite 8 输出 ENOENT 告警与浏览器 404。
        const normalized = id.replaceAll('\\', '/')
        if (!normalized.endsWith('/packages/dsp-blueprint-editor/dsp-blueprint-editor.esm.js')) return null
        if (existsSync(`${id}.map`)) return null
        const code = readFileSync(id, 'utf8').replace(/\r?\n\/\/# sourceMappingURL=[^\r\n]*\s*$/, '')
        return {code, map: {mappings: ''}}
      },
    },
    modelCompressionPlugin(),
    VueRouter({
      routesFolder: 'src/pages',
      dts: 'src/typed-router.d.ts',
    }),
    vue(),
    Components({
      dts: 'src/components.d.ts',
      directoryAsNamespace: true,
      resolvers: [NaiveUiResolver()],
    }),
    barrelImportOptimizerPlugin(),
  ]
})
