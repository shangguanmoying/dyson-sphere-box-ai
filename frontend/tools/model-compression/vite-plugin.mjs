import {readFile, readdir} from 'node:fs/promises';
import {basename, resolve, sep} from 'node:path';
import {createReport, prepareModel, resolveMaxSize} from './prepare.mjs';

// 职责：只在生产构建中替换模型资产，压缩完成后再交给 Rollup 计算内容哈希。
// 边界：开发服务器不启用插件；仅处理模型目录中的 GLB URL 导入，不改变组件的路径与模型键。
export function modelCompressionPlugin() {
  let root;
  let modelRoot;
  let maxSize;
  let logger;
  const pending = new Map();
  return {
    name: 'dsbox-model-compression',
    apply: 'build',
    enforce: 'pre',
    configResolved(config) {
      root = config.root;
      modelRoot = resolve(root, 'src/data/models');
      maxSize = resolveMaxSize();
      logger = config.logger;
    },
    buildStart() { pending.clear(); },
    load: {
      filter: {id: /\.glb(?:\?|$)/},
      async handler(id) {
        const [file, query = ''] = id.split('?');
        if (!file.startsWith(modelRoot + sep) && !file.startsWith(modelRoot.replaceAll('\\', '/') + '/')) return null;
        if (!file.endsWith('.glb') || !new URLSearchParams(query).has('url')) return null;
        if (!pending.has(file)) pending.set(file, prepareModel(file, maxSize, root));
        const model = await pending.get(file);
        const reference = this.emitFile({type: 'asset', fileName: 'blueprint/models/' + basename(file), source: await readFile(model.output)});
        return `export default import.meta.ROLLUP_FILE_URL_${reference};`;
      },
    },
    async generateBundle() {
      // 立体库还会按名称读取平面视图未导入的模型；两种入口最终指向同一份压缩文件。
      const models = await Promise.all(pending.values());
      const emitted = new Set(models.map(model => model.name));
      const remainingNames = (await readdir(modelRoot)).filter(name => name.endsWith('.glb') && !emitted.has(name)).sort();
      const extraModels = new Array(remainingNames.length);
      let cursor = 0;
      const workerCount = Math.min(6, remainingNames.length);
      await Promise.all(Array.from({length: workerCount}, async () => {
        while (cursor < remainingNames.length) {
          const index = cursor++;
          const name = remainingNames[index];
          const model = await prepareModel(resolve(modelRoot, name), maxSize, root);
          const source = await readFile(model.output);
          extraModels[index] = {name, model, source};
        }
      }));
      for (const item of extraModels) {
        this.emitFile({type: 'asset', fileName: 'blueprint/models/' + item.name, source: item.source});
        models.push(item.model);
      }
      models.sort((a, b) => a.name.localeCompare(b.name));
      const report = createReport(models, maxSize);
      this.emitFile({type: 'asset', fileName: 'model-compression-report.json', source: JSON.stringify(report, null, 2)});
      logger.info(`[models] ${models.length} 个发布模型：${(report.beforeBytes / 1048576).toFixed(2)} → ${(report.afterBytes / 1048576).toFixed(2)} MiB，减少 ${report.reductionPercent}%`);
    },
  };
}
