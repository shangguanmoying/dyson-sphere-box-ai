import {existsSync, readFileSync} from 'node:fs';
import {dirname, resolve} from 'node:path';

// 职责：在 Vite 生产构建中将大型总入口包（图标、UI 组件、图表）的按名导入改写为叶模块直连导入。
// 使用：注册在 vite.config.ts 的 vue() 与 Components() 插件之后，避免 Rollup 扫描解析上万个未使用的子模块。
// 边界：仅在 build 模式生效，不改变开发期行为与 TypeScript 类型导入；无法映射的导出自动回退到原包入口。

const BARREL_PACKAGE_ENTRIES = Object.freeze({
  '@lucide/vue': 'node_modules/@lucide/vue/dist/esm/lucide-vue.mjs',
  '@tabler/icons-vue': 'node_modules/@tabler/icons-vue/dist/esm/tabler-icons-vue.mjs',
  'naive-ui': 'node_modules/naive-ui/es/index.mjs',
  'echarts/charts': 'node_modules/echarts/lib/export/charts.js',
  'echarts/components': 'node_modules/echarts/lib/export/components.js',
  'echarts/renderers': 'node_modules/echarts/lib/export/renderers.js',
});

const BARREL_PACKAGE_NAMES = Object.keys(BARREL_PACKAGE_ENTRIES);
const NAMED_REEXPORT_PATTERN = /^export\s*\{([^}]+)\}\s*from\s*['"](\.[^'"]+)['"]\s*;?\s*$/gm;
const STAR_REEXPORT_PATTERN = /^export\s*\*\s*from\s*['"](\.[^'"]+)['"]\s*;?\s*$/gm;
const NAMED_IMPORT_PATTERN = /(?<=^|[\r\n;])\s*import\s*\{([^}]+)\}\s*from\s*(['"])(@lucide\/vue|@tabler\/icons-vue|naive-ui|echarts\/charts|echarts\/components|echarts\/renderers)\2\s*;?/g;

const toPosixPath = filePath => filePath.replaceAll('\\', '/');

/** 递归解析总入口及其 export * 桶文件，建立 导出名 -> { imported, filePath } 映射表。 */
function collectBarrelExports(entryPath, exportMap, visited) {
  const normalizedPath = toPosixPath(entryPath);
  if (visited.has(normalizedPath) || !existsSync(entryPath)) return;
  visited.add(normalizedPath);

  const baseDir = dirname(entryPath);
  const content = readFileSync(entryPath, 'utf8');

  NAMED_REEXPORT_PATTERN.lastIndex = 0;
  let match;
  while ((match = NAMED_REEXPORT_PATTERN.exec(content)) !== null) {
    const targetPath = toPosixPath(resolve(baseDir, match[2]));
    const specifiers = match[1].split(',');
    for (const rawSpecifier of specifiers) {
      const cleaned = rawSpecifier.trim();
      if (!cleaned) continue;
      const parts = cleaned.split(/\s+as\s+/);
      const imported = parts[0].trim();
      const exported = (parts[1] ?? parts[0]).trim();
      if (!imported || !exported || exported === 'default') continue;
      if (!exportMap.has(exported)) exportMap.set(exported, {imported, filePath: targetPath});
    }
  }

  STAR_REEXPORT_PATTERN.lastIndex = 0;
  while ((match = STAR_REEXPORT_PATTERN.exec(content)) !== null) {
    const childPath = resolve(baseDir, match[1]);
    collectBarrelExports(childPath, exportMap, visited);
  }
}

/** 加载并缓存指定包的总入口导出映射。 */
function loadExportMap(root, packageName) {
  const entryRelativePath = BARREL_PACKAGE_ENTRIES[packageName];
  if (!entryRelativePath) return null;
  const entryPath = resolve(root, entryRelativePath);
  if (!existsSync(entryPath)) return null;
  const exportMap = new Map();
  collectBarrelExports(entryPath, exportMap, new Set());
  return exportMap;
}

/** 将单条按名导入拆分为叶模块直连导入，保留未映射项回退到原入口。 */
function rewriteImportStatement(specifiersRaw, packageName, exportMap) {
  const stripped = specifiersRaw.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/[^\r\n]*/g, '');
  const specifiers = stripped.split(',').map(item => item.trim()).filter(Boolean);
  if (!specifiers.length) return null;

  const rewrittenLines = [];
  const fallbackSpecifiers = [];
  for (const specifier of specifiers) {
    const parts = specifier.split(/\s+as\s+/);
    const importedName = parts[0].trim();
    const localName = (parts[1] ?? parts[0]).trim();
    const entry = exportMap.get(importedName);
    if (!entry) {
      fallbackSpecifiers.push(specifier);
      continue;
    }
    if (entry.imported === 'default') {
      rewrittenLines.push(`import ${localName} from '${entry.filePath}';`);
    } else if (entry.imported === localName) {
      rewrittenLines.push(`import { ${entry.imported} } from '${entry.filePath}';`);
    } else {
      rewrittenLines.push(`import { ${entry.imported} as ${localName} } from '${entry.filePath}';`);
    }
  }

  if (!rewrittenLines.length) return null;
  if (fallbackSpecifiers.length) {
    rewrittenLines.push(`import { ${fallbackSpecifiers.join(', ')} } from '${packageName}';`);
  }
  return `\n${rewrittenLines.join('\n')}`;
}

export function barrelImportOptimizerPlugin() {
  let root = '';
  const exportMaps = new Map();

  const getExportMap = packageName => {
    if (!exportMaps.has(packageName)) {
      exportMaps.set(packageName, loadExportMap(root, packageName));
    }
    return exportMaps.get(packageName);
  };

  return {
    name: 'dsbox-barrel-import-optimizer',
    apply: 'build',
    enforce: 'post',
    configResolved(config) {
      root = config.root;
      exportMaps.clear();
    },
    transform: {
      filter: {
        id: {exclude: /node_modules/},
        code: /@lucide\/vue|@tabler\/icons-vue|naive-ui|echarts\/(?:charts|components|renderers)/,
      },
      handler(code, id) {
        if (id.includes('node_modules')) return null;
        if (!BARREL_PACKAGE_NAMES.some(pkg => code.includes(pkg))) return null;

        let changed = false;
        const transformed = code.replace(
          NAMED_IMPORT_PATTERN,
          (fullMatch, specifiersRaw, _quote, packageName) => {
            const exportMap = getExportMap(packageName);
            if (!exportMap || !exportMap.size) return fullMatch;
            const replacement = rewriteImportStatement(specifiersRaw, packageName, exportMap);
            if (!replacement) return fullMatch;
            changed = true;
            return replacement;
          },
        );

        return changed ? {code: transformed, map: null} : null;
      },
    },
  };
}
