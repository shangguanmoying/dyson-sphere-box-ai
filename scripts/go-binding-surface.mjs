import {createHash} from 'node:crypto';
import {existsSync, readdirSync, readFileSync, statSync} from 'node:fs';
import {basename, join, relative} from 'node:path';

// 文件职责：从根 package main 沿本地 Go import 可达图计算「Wails 绑定接口面指纹」与「Go 源码内容指纹」，自动跳过未绑定/未引入的新模块及 cmd 独立工具，过滤纯函数体变更。
// 使用：由 scripts/dev-launch.mjs 在启动判断与运行期热监听阶段调用；新模块仅在被注册/引入到主程序依赖图后才触发热更新。
// 边界：只做只读词法扫描，不修改任何 Go 文件；对 Wails 入口与所有 enter.go 采用去注释全量指纹以覆盖 RegisterServices/Bind 变更。

export const BACKEND_ROOT_FILES = ['main.go', 'app.go', 'go.mod'];

// 顶层非 Go 业务/产物目录黑名单；其余非点号顶层目录自动纳入文件监听，实际是否触发重编译由 package main 的 import 可达图决定。
const IGNORED_TOP_LEVEL_DIRS = new Set([
  'build',
  'deploy',
  'docs',
  'frontend',
  'node_modules',
  'remotion',
  'resources',
  'runtime-shots',
  'scripts',
]);

/** 判断目录名是否属于可监听的后端顶层目录（排除点目录与前端/构建产物目录）。 */
export function isWatchableTopLevelDir(dirName) {
  if (!dirName || dirName.startsWith('.')) return false;
  return !IGNORED_TOP_LEVEL_DIRS.has(dirName);
}

/** 自动发现仓库根目录下的全部候选后端顶层目录。 */
export function discoverBackendDirs(rootDir) {
  const dirs = [];
  if (!existsSync(rootDir)) return dirs;
  for (const entry of readdirSync(rootDir, {withFileTypes: true})) {
    if (entry.isDirectory() && isWatchableTopLevelDir(entry.name)) {
      dirs.push(entry.name);
    }
  }
  dirs.sort();
  return dirs;
}

/** 从 go.mod 读取当前 Go 模块路径前缀（例如 "DysonSphereBox/"）。 */
function readGoModulePrefix(rootDir) {
  const goModPath = join(rootDir, 'go.mod');
  if (!existsSync(goModPath)) return '';
  try {
    const content = readFileSync(goModPath, 'utf8');
    const match = content.match(/^\s*module\s+("?)([^\s"]+)\1/m);
    return match?.[2] ? `${match[2]}/` : '';
  } catch {
    return '';
  }
}

/** 去除普通 Go 注释，同时保留 //go:build 与 // +build 条件编译指令以及字符串/原始字符串字面量（含结构体 tag）。 */
function stripGoComments(source) {
  const chunks = [];
  let chunkStart = 0;
  const n = source.length;
  for (let i = 0; i < n;) {
    const ch = source[i];
    const next = source[i + 1];
    if (ch === '/' && next === '/') {
      const lineStart = i;
      i += 2;
      while (i < n && source[i] !== '\n') i++;
      const commentLine = source.slice(lineStart, i);
      if (/^\/\/(?:go:build\b|\s*\+build\b)/.test(commentLine)) {
        // 保留条件编译指令，确保增删 //go:build 标签能被绑定指纹准确捕获。
        continue;
      }
      if (lineStart > chunkStart) chunks.push(source.slice(chunkStart, lineStart));
      chunkStart = i;
      continue;
    }
    if (ch === '/' && next === '*') {
      if (i > chunkStart) chunks.push(source.slice(chunkStart, i));
      i += 2;
      let hasNewline = false;
      while (i + 1 < n && !(source[i] === '*' && source[i + 1] === '/')) {
        if (source[i] === '\n') hasNewline = true;
        i++;
      }
      i += 2;
      chunks.push(hasNewline ? '\n' : ' ');
      chunkStart = i;
      continue;
    }
    if (ch === '`') {
      i++;
      while (i < n && source[i] !== '`') i++;
      if (i < n) i++;
      continue;
    }
    if (ch === '"' || ch === '\'') {
      const quote = ch;
      i++;
      while (i < n && source[i] !== quote) {
        if (source[i] === '\\' && i + 1 < n) i++;
        i++;
      }
      if (i < n) i++;
      continue;
    }
    i++;
  }
  if (chunkStart === 0) return source;
  if (chunkStart < n) chunks.push(source.slice(chunkStart));
  return chunks.join('');
}

/** 解析单个 Go 文件顶层 import 声明中的本仓库子包相对路径（忽略函数体/常量中的普通字符串）。 */
export function extractLocalGoImports(source, modulePrefix) {
  if (!modulePrefix) return [];
  const clean = stripGoComments(source);
  const n = clean.length;
  const imports = new Set();

  const skipSpacesAndDirectives = idx => {
    let i = idx;
    while (i < n) {
      const ch = clean[i];
      if (ch === ' ' || ch === '\t' || ch === '\r' || ch === '\n' || ch === ';') {
        i++;
        continue;
      }
      if (ch === '/' && clean[i + 1] === '/') {
        while (i < n && clean[i] !== '\n') i++;
        continue;
      }
      break;
    }
    return i;
  };

  const readIdent = idx => {
    let i = idx;
    while (i < n && ((clean[i] >= 'a' && clean[i] <= 'z') || (clean[i] >= 'A' && clean[i] <= 'Z') || (clean[i] >= '0' && clean[i] <= '9') || clean[i] === '_')) {
      i++;
    }
    return i;
  };

  const readImportString = idx => {
    const quote = clean[idx];
    if (quote !== '"' && quote !== '`') return {value: null, next: idx};
    let i = idx + 1;
    const start = i;
    if (quote === '`') {
      while (i < n && clean[i] !== '`') i++;
      return {value: clean.slice(start, i), next: i < n ? i + 1 : n};
    }
    while (i < n && clean[i] !== '"') {
      if (clean[i] === '\\' && i + 1 < n) i++;
      i++;
    }
    return {value: clean.slice(start, i), next: i < n ? i + 1 : n};
  };

  const recordImport = pkgPath => {
    if (!pkgPath || !pkgPath.startsWith(modulePrefix)) return;
    const relPkg = pkgPath.slice(modulePrefix.length).replace(/^\/+|\/+$/g, '');
    if (relPkg && !relPkg.includes('..')) {
      imports.add(relPkg);
    }
  };

  let i = skipSpacesAndDirectives(0);
  // 1. 跳过 package <name>
  const pkgWordEnd = readIdent(i);
  if (clean.slice(i, pkgWordEnd) === 'package') {
    i = skipSpacesAndDirectives(pkgWordEnd);
    i = readIdent(i);
  }

  // 2. 顺序读取所有顶层 import 声明；遇到首个非 import 声明（func/type/var/const）即停止。
  while (i < n) {
    i = skipSpacesAndDirectives(i);
    if (i >= n) break;
    const wordEnd = readIdent(i);
    const word = clean.slice(i, wordEnd);
    if (word !== 'import') break;
    i = skipSpacesAndDirectives(wordEnd);
    if (i >= n) break;

    if (clean[i] === '(') {
      i++;
      while (i < n) {
        i = skipSpacesAndDirectives(i);
        if (i >= n || clean[i] === ')') {
          if (i < n) i++;
          break;
        }
        if (clean[i] === '.') {
          i = skipSpacesAndDirectives(i + 1);
        } else if (clean[i] !== '"' && clean[i] !== '`') {
          const aliasEnd = readIdent(i);
          if (aliasEnd === i) {
            i++;
            continue;
          }
          i = skipSpacesAndDirectives(aliasEnd);
        }
        const {value, next} = readImportString(i);
        if (value !== null) {
          recordImport(value);
          i = next;
        } else {
          i++;
        }
      }
    } else {
      if (clean[i] === '.') {
        i = skipSpacesAndDirectives(i + 1);
      } else if (clean[i] !== '"' && clean[i] !== '`') {
        const aliasEnd = readIdent(i);
        if (aliasEnd > i) {
          i = skipSpacesAndDirectives(aliasEnd);
        }
      }
      const {value, next} = readImportString(i);
      if (value !== null) {
        recordImport(value);
        i = next;
      } else {
        break;
      }
    }
  }

  return Array.from(imports).sort();
}

/**
 * 提取单个 Go 文件中可能影响 Wails bindings 的接口面文本：
 * - main.go、main_bindings.go、enter.go、go.mod：保留去注释全量内容（覆盖 Bind 与 RegisterServices 注册逻辑）
 * - 其余 .go 文件：保留 //go:build 指令、顶层 package/import/type/const/var 与顶层 func 签名，跳过函数体 { ... }
 */
export function extractGoBindingSurface(source, relPath) {
  const normalizedRel = relPath.replaceAll('\\', '/');
  if (normalizedRel === 'go.mod') {
    return source.replace(/\s+/g, ' ').trim();
  }
  const clean = stripGoComments(source);
  const base = basename(normalizedRel);
  if (normalizedRel === 'main.go' || normalizedRel === 'main_bindings.go' || base === 'enter.go') {
    return clean.replace(/\s+/g, ' ').trim();
  }

  let out = '';
  const n = clean.length;
  let braceDepth = 0;
  let parenDepth = 0;
  let bracketDepth = 0;
  let skippingFuncBody = false;
  let funcBodyStartDepth = 0;
  let inTopLevelFuncSig = false;
  let atTopLevelStmtStart = true;
  let lastIdent = '';

  const readStringLiteral = start => {
    const quote = clean[start];
    let i = start + 1;
    if (quote === '`') {
      while (i < n && clean[i] !== '`') i++;
      return i < n ? i + 1 : n;
    }
    while (i < n && clean[i] !== quote) {
      if (clean[i] === '\\' && i + 1 < n) i++;
      i++;
    }
    return i < n ? i + 1 : n;
  };

  for (let i = 0; i < n;) {
    const ch = clean[i];
    if (ch === '/' && clean[i + 1] === '/') {
      const start = i;
      i += 2;
      while (i < n && clean[i] !== '\n') i++;
      if (!skippingFuncBody) {
        out += clean.slice(start, i);
      }
      continue;
    }

    if (ch === '"' || ch === '\'' || ch === '`') {
      const end = readStringLiteral(i);
      if (!skippingFuncBody) {
        out += clean.slice(i, end);
        lastIdent = '';
        atTopLevelStmtStart = false;
      }
      i = end;
      continue;
    }

    if (!skippingFuncBody && ((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch === '_')) {
      const start = i;
      while (i < n && ((clean[i] >= 'a' && clean[i] <= 'z') || (clean[i] >= 'A' && clean[i] <= 'Z') || (clean[i] >= '0' && clean[i] <= '9') || clean[i] === '_')) {
        i++;
      }
      const word = clean.slice(start, i);
      if (braceDepth === 0 && parenDepth === 0 && bracketDepth === 0 && atTopLevelStmtStart) {
        if (word === 'func') {
          inTopLevelFuncSig = true;
        } else if (word === 'type' || word === 'const' || word === 'var' || word === 'import' || word === 'package') {
          inTopLevelFuncSig = false;
        }
      }
      lastIdent = word;
      atTopLevelStmtStart = false;
      out += word;
      continue;
    }

    if (ch === '{') {
      const isFuncBodyStart =
        !skippingFuncBody &&
        inTopLevelFuncSig &&
        braceDepth === 0 &&
        parenDepth === 0 &&
        bracketDepth === 0 &&
        lastIdent !== 'interface' &&
        lastIdent !== 'struct';
      if (isFuncBodyStart) {
        skippingFuncBody = true;
        funcBodyStartDepth = 0;
        inTopLevelFuncSig = false;
        braceDepth = 1;
        lastIdent = '';
        atTopLevelStmtStart = false;
        out += '{};';
        i++;
        continue;
      }
      braceDepth++;
      if (!skippingFuncBody) {
        lastIdent = '';
        atTopLevelStmtStart = false;
        out += ch;
      }
      i++;
      continue;
    }

    if (ch === '}') {
      braceDepth = Math.max(0, braceDepth - 1);
      if (skippingFuncBody) {
        if (braceDepth === funcBodyStartDepth) {
          skippingFuncBody = false;
          atTopLevelStmtStart = true;
        }
        i++;
        continue;
      }
      lastIdent = '';
      if (braceDepth === 0 && parenDepth === 0 && bracketDepth === 0) {
        atTopLevelStmtStart = true;
      }
      out += ch;
      i++;
      continue;
    }

    if (!skippingFuncBody) {
      if (ch === '(') {
        parenDepth++;
        lastIdent = '';
        atTopLevelStmtStart = false;
      } else if (ch === ')') {
        parenDepth = Math.max(0, parenDepth - 1);
        lastIdent = '';
        atTopLevelStmtStart = false;
      } else if (ch === '[') {
        bracketDepth++;
        lastIdent = '';
        atTopLevelStmtStart = false;
      } else if (ch === ']') {
        bracketDepth = Math.max(0, bracketDepth - 1);
        lastIdent = '';
        atTopLevelStmtStart = false;
      } else if (ch === '\n') {
        if (braceDepth === 0 && parenDepth === 0 && bracketDepth === 0) {
          atTopLevelStmtStart = true;
        }
      } else if (ch === ';') {
        lastIdent = '';
        if (braceDepth === 0 && parenDepth === 0 && bracketDepth === 0) {
          atTopLevelStmtStart = true;
        }
      } else if (ch !== ' ' && ch !== '\t' && ch !== '\r') {
        lastIdent = '';
        atTopLevelStmtStart = false;
      }
      out += ch;
    }
    i++;
  }

  return out.replace(/\s+/g, ' ').trim();
}

/**
 * 从根目录 package main 沿本地 import 可达图计算后端指纹：
 * - 未被主程序引入/绑定的新模块（或 cmd 独立工具）不会进入可达图，修改保存时不触发热重载与 bindings；
 * - 单次 BFS 同时计算绑定接口面指纹与源码全量内容指纹，复用单文件 (mtime, size) 缓存。
 */
export function computeBackendFingerprints(rootDir, fileCache = null) {
  const modulePrefix = readGoModulePrefix(rootDir);
  const nextCache = fileCache ? {} : null;
  const visitedPkgs = new Set(['']);
  const queue = [''];
  const reachableEntries = [];

  const processFile = (fullPath, parseImports) => {
    const relPath = relative(rootDir, fullPath).replaceAll('\\', '/');
    let surfaceDigest = '';
    let rawDigest = '';
    let localImports = null;
    let mtimeMs = 0;
    let size = 0;

    if (fileCache) {
      const st = statSync(fullPath);
      mtimeMs = Math.trunc(st.mtimeMs);
      size = st.size;
      const cached = fileCache[relPath];
      if (
        cached &&
        cached.m === mtimeMs &&
        cached.s === size &&
        typeof cached.h === 'string' &&
        typeof cached.r === 'string' &&
        (!parseImports || Array.isArray(cached.i))
      ) {
        surfaceDigest = cached.h;
        rawDigest = cached.r;
        localImports = parseImports ? cached.i : [];
      }
    }

    if (!surfaceDigest || !rawDigest || localImports === null) {
      const source = readFileSync(fullPath, 'utf8');
      rawDigest = createHash('sha256').update(source).digest('hex');
      const surface = extractGoBindingSurface(source, relPath);
      surfaceDigest = createHash('sha256').update(surface).digest('hex');
      localImports = parseImports ? extractLocalGoImports(source, modulePrefix) : [];
    }

    if (nextCache) {
      nextCache[relPath] = parseImports
        ? {m: mtimeMs, s: size, h: surfaceDigest, r: rawDigest, i: localImports}
        : {m: mtimeMs, s: size, h: surfaceDigest, r: rawDigest};
    }

    reachableEntries.push({relPath, surfaceDigest, rawDigest});
    return localImports;
  };

  const goModPath = join(rootDir, 'go.mod');
  if (existsSync(goModPath)) {
    processFile(goModPath, false);
  }

  while (queue.length > 0) {
    const pkgRel = queue.shift();
    const pkgDir = pkgRel ? join(rootDir, pkgRel) : rootDir;
    if (!existsSync(pkgDir)) continue;

    const goFileNames = [];
    for (const entry of readdirSync(pkgDir, {withFileTypes: true})) {
      if (entry.isFile() && entry.name.endsWith('.go') && !entry.name.endsWith('_test.go')) {
        goFileNames.push(entry.name);
      }
    }
    goFileNames.sort();

    for (const fileName of goFileNames) {
      const fullPath = join(pkgDir, fileName);
      const localImports = processFile(fullPath, true);
      for (const impPkg of localImports) {
        if (!visitedPkgs.has(impPkg)) {
          visitedPkgs.add(impPkg);
          queue.push(impPkg);
        }
      }
    }
  }

  reachableEntries.sort((a, b) => (a.relPath < b.relPath ? -1 : a.relPath > b.relPath ? 1 : 0));

  const bindingHash = createHash('sha256');
  const sourceHash = createHash('sha256');
  for (const item of reachableEntries) {
    bindingHash.update(`${item.relPath}\0${item.surfaceDigest}\n`);
    sourceHash.update(`${item.relPath}\0${item.rawDigest}\n`);
  }

  if (fileCache && nextCache) {
    for (const key of Object.keys(fileCache)) {
      if (!(key in nextCache)) delete fileCache[key];
    }
    Object.assign(fileCache, nextCache);
  }

  return {
    bindingFingerprint: bindingHash.digest('hex'),
    sourceFingerprint: sourceHash.digest('hex'),
    reachableFiles: reachableEntries.map(item => item.relPath),
    reachablePackageCount: visitedPkgs.size,
  };
}

/** 收集从 package main 通过本地 import 可达的全部非测试 Go 源码（含 go.mod）。 */
export function collectBackendGoFiles(rootDir) {
  return computeBackendFingerprints(rootDir, null).reachableFiles.map(relPath => join(rootDir, relPath));
}

/** 计算全仓库可达包的 Wails 绑定接口面 SHA-256 指纹；可传入按文件 mtime+size 缓存表加速热检查。 */
export function computeBindingSurfaceFingerprint(rootDir, fileCache = null) {
  return computeBackendFingerprints(rootDir, fileCache).bindingFingerprint;
}
