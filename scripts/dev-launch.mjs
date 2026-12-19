import {createHash} from 'node:crypto';
import {spawn, spawnSync} from 'node:child_process';
import {
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  renameSync,
  rmSync,
  statSync,
  watch,
  writeFileSync,
} from 'node:fs';
import {connect, createServer} from 'node:net';
import {tmpdir} from 'node:os';
import {dirname, join, relative, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {
  computeBackendFingerprints,
  discoverBackendDirs,
  isWatchableTopLevelDir,
} from './go-binding-surface.mjs';
import {
  cleanupViteLockForPid,
  pruneStaleViteDevLocks,
} from '../frontend/tools/vite-lock.mjs';

// 文件职责：统一编排全自动热重载开发服务器——t=0 并行预热 Vite、按绑定接口面指纹按需热生成 frontend/wailsjs/go、直接构建与原子热重启桌面端，彻底绕过 wails dev 启动 watcher 扫描 node_modules 耗时过长的问题。
// 使用：由 scripts/dev.bat 调用，支持 --bindings、-skipbindings、-nogorebuild、-devserver、-loglevel、-tags、-appargs、-browser、-debug、-f、-race、--bypass-lock。
// 边界：不替代 go mod tidy；增删 go.mod 第三方依赖后请先手动执行一次 go mod tidy；生产打包仍走 wails build / npm run build。

const ROOT_DIR = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const FRONTEND_DIR = resolve(ROOT_DIR, 'frontend');
const WAILS_CONFIG_PATH = resolve(ROOT_DIR, 'wails.json');
const MANIFEST_TEMPLATE_PATH = resolve(ROOT_DIR, 'build', 'windows', 'wails.exe.manifest');
const BUILD_BIN_DIR = resolve(ROOT_DIR, 'build', 'bin');
const TMP_DIR = resolve(ROOT_DIR, '.tmp');
const STATE_FILE = resolve(TMP_DIR, 'wails-bindings-state.json');
const WAILS_JS_DIR = resolve(FRONTEND_DIR, 'wailsjs');
const WAILS_BINDINGS_DIR = resolve(WAILS_JS_DIR, 'go');
const WAILS_RUNTIME_DIR = resolve(WAILS_JS_DIR, 'runtime');
const VITE_BIN = resolve(FRONTEND_DIR, 'node_modules', 'vite', 'bin', 'vite.js');
const HOT_RELOAD_DEBOUNCE_MS = 250;

const sleep = ms => new Promise(resolveSleep => setTimeout(resolveSleep, ms));

/** 解析 CLI 参数，兼容常见 wails dev 标志。 */
function parseCliOptions(argv) {
  const opts = {
    forceBindings: false,
    skipBindings: false,
    noGoRebuild: false,
    devServer: '',
    logLevel: 'Info',
    extraTags: [],
    appArgs: [],
    openBrowser: false,
    debugSymbols: false,
    forceGoBuild: false,
    raceDetector: false,
    bypassViteLock: false,
  };

  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === '--bindings' || arg === '-bindings') {
      opts.forceBindings = true;
    } else if (arg === '-skipbindings' || arg === '--skipbindings') {
      opts.skipBindings = true;
    } else if (arg === '-nogorebuild' || arg === '--nogorebuild') {
      opts.noGoRebuild = true;
    } else if (arg === '-browser' || arg === '--browser') {
      opts.openBrowser = true;
    } else if (arg === '-debug' || arg === '--debug') {
      opts.debugSymbols = true;
    } else if (arg === '-f' || arg === '--force') {
      opts.forceGoBuild = true;
    } else if (arg === '-race' || arg === '--race') {
      opts.raceDetector = true;
    } else if (arg === '--bypass-lock' || arg === '-bypass-lock') {
      opts.bypassViteLock = true;
    } else if (arg === '-devserver' || arg === '--devserver') {
      opts.devServer = argv[++i] ?? '';
    } else if (arg.startsWith('-devserver=') || arg.startsWith('--devserver=')) {
      opts.devServer = arg.slice(arg.indexOf('=') + 1);
    } else if (arg === '-loglevel' || arg === '--loglevel') {
      opts.logLevel = argv[++i] ?? 'Info';
    } else if (arg.startsWith('-loglevel=') || arg.startsWith('--loglevel=')) {
      opts.logLevel = arg.slice(arg.indexOf('=') + 1);
    } else if (arg === '-tags' || arg === '--tags') {
      const val = argv[++i] ?? '';
      if (val) opts.extraTags.push(...val.split(',').map(s => s.trim()).filter(Boolean));
    } else if (arg.startsWith('-tags=') || arg.startsWith('--tags=')) {
      const val = arg.slice(arg.indexOf('=') + 1);
      if (val) opts.extraTags.push(...val.split(',').map(s => s.trim()).filter(Boolean));
    } else if (arg === '-appargs' || arg === '--appargs') {
      const val = argv[++i] ?? '';
      if (val) opts.appArgs.push(...val.split(/\s+/).filter(Boolean));
    } else if (arg.startsWith('-appargs=') || arg.startsWith('--appargs=')) {
      const val = arg.slice(arg.indexOf('=') + 1);
      if (val) opts.appArgs.push(...val.split(/\s+/).filter(Boolean));
    }
  }
  return opts;
}

/** 读取根目录 wails.json 配置。 */
function readWailsConfig() {
  try {
    return JSON.parse(readFileSync(WAILS_CONFIG_PATH, 'utf8'));
  } catch {
    return {};
  }
}

/** 判断 frontend/wailsjs/go 与 frontend/wailsjs/runtime 是否均已有完整生成产物。 */
function hasGeneratedBindings() {
  if (!existsSync(WAILS_BINDINGS_DIR) || !existsSync(WAILS_RUNTIME_DIR)) return false;
  try {
    return readdirSync(WAILS_BINDINGS_DIR).length > 0 && readdirSync(WAILS_RUNTIME_DIR).length > 0;
  } catch {
    return false;
  }
}

/** 读取上次 bindings 状态（接口面总指纹 + 单文件 mtime/size 缓存）。 */
function readSavedState() {
  try {
    const parsed = JSON.parse(readFileSync(STATE_FILE, 'utf8'));
    return {
      fingerprint: typeof parsed?.fingerprint === 'string' ? parsed.fingerprint : '',
      files: parsed?.files && typeof parsed.files === 'object' ? parsed.files : {},
    };
  } catch {
    return {fingerprint: '', files: {}};
  }
}

/** 写入最新绑定接口面指纹与单文件缓存，供下次启动和热监听加速比对。 */
function saveState(fingerprint, files) {
  try {
    mkdirSync(dirname(STATE_FILE), {recursive: true});
    writeFileSync(STATE_FILE, JSON.stringify({fingerprint, files, updatedAt: new Date().toISOString()}));
  } catch {
    // 状态文件写入失败不影响开发运行。
  }
}

/** 确保前端依赖与 package.json 已同步，缺失或变更时自动执行 npm install。 */
function ensureFrontendDeps() {
  const pkgPath = resolve(FRONTEND_DIR, 'package.json');
  const md5Path = resolve(FRONTEND_DIR, 'package.json.md5');
  const nodeModulesPath = resolve(FRONTEND_DIR, 'node_modules');
  const actualMd5 = createHash('md5').update(readFileSync(pkgPath)).digest('hex');
  const storedMd5 = existsSync(md5Path) ? readFileSync(md5Path, 'utf8').trim().toLowerCase() : '';
  if (existsSync(nodeModulesPath) && existsSync(VITE_BIN) && actualMd5 === storedMd5) {
    return;
  }
  console.log('[dev] 检测到前端依赖缺失或 package.json 变更，正在执行 npm install ...');
  // Windows 下 Node.js 20.12+/22+/24+ 禁止直接 spawnSync('.cmd')（返回 EINVAL），且 shell:true 传 args 会触发 DEP0190；统一经由 ComSpec 调用。
  const res = process.platform === 'win32'
    ? spawnSync(process.env.ComSpec || 'cmd.exe', ['/d', '/s', '/c', 'npm', 'install'], {cwd: FRONTEND_DIR, stdio: 'inherit'})
    : spawnSync('npm', ['install'], {cwd: FRONTEND_DIR, stdio: 'inherit'});
  if (res.error) {
    console.error('[dev] 启动 npm install 失败:', res.error.message);
    process.exit(1);
  }
  if (res.status !== 0) {
    console.error(`[dev] npm install 执行失败（code=${res.status ?? 'null'}）。`);
    process.exit(res.status ?? 1);
  }
  writeFileSync(md5Path, actualMd5);
}

/** 在 Windows 上为开发版二进制写入同名 .manifest（启用 Per-Monitor V2 DPI 与 Common Controls v6，避免界面模糊）。 */
function ensureWindowsDevManifest(binaryPath, wailsConfig) {
  if (process.platform !== 'win32' || !existsSync(MANIFEST_TEMPLATE_PATH)) return;
  const manifestPath = `${binaryPath}.manifest`;
  const appName = typeof wailsConfig?.name === 'string' && wailsConfig.name ? wailsConfig.name : 'DysonSphereBox';
  const version = typeof wailsConfig?.info?.productVersion === 'string' && wailsConfig.info.productVersion
    ? wailsConfig.info.productVersion
    : '1.0.0';
  const rendered = readFileSync(MANIFEST_TEMPLATE_PATH, 'utf8')
    .replaceAll('{{.Name}}', appName)
    .replaceAll('{{.Info.ProductVersion}}', version);
  if (existsSync(manifestPath)) {
    try {
      if (readFileSync(manifestPath, 'utf8') === rendered) return;
    } catch {
      // 读取失败则覆盖写入。
    }
  }
  mkdirSync(dirname(manifestPath), {recursive: true});
  writeFileSync(manifestPath, rendered, 'utf8');
}

/** 探测从指定端口起的可用空闲端口。 */
function findFreePort(startPort = 5173) {
  return new Promise((resolvePort, rejectPort) => {
    const tryPort = port => {
      const server = createServer();
      server.unref();
      server.once('error', err => {
        if (err && err.code === 'EADDRINUSE' && port < startPort + 100) {
          tryPort(port + 1);
        } else {
          rejectPort(err);
        }
      });
      server.listen(port, '127.0.0.1', () => {
        const address = server.address();
        const chosen = typeof address === 'object' && address ? address.port : port;
        server.close(() => resolvePort(chosen));
      });
    };
    tryPort(startPort);
  });
}

/** 尝试连接指定主机和端口，用于检测本地监听是否就绪。 */
function probeTcpPort(host, port) {
  return new Promise(resolveProbe => {
    const socket = connect({host, port});
    socket.once('connect', () => {
      socket.destroy();
      resolveProbe(true);
    });
    socket.once('error', () => {
      socket.destroy();
      resolveProbe(false);
    });
  });
}

/** 等待本地 TCP 端口进入监听状态（兼容 127.0.0.1 与 ::1 双栈 localhost 绑定）。 */
async function waitForTcpPort(port, {timeoutMs = 30000, abortCheck = null} = {}) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (abortCheck && abortCheck()) {
      throw new Error('Vite 进程在端口就绪前异常退出');
    }
    const [ipv4Ok, ipv6Ok] = await Promise.all([
      probeTcpPort('127.0.0.1', port),
      probeTcpPort('::1', port),
    ]);
    if (ipv4Ok || ipv6Ok) return 'ok';
    await sleep(100);
  }
  throw new Error(`等待 Vite 端口 localhost:${port} 就绪超时（${timeoutMs}ms）`);
}

/** 异步运行子命令并收集输出，避免阻塞热监听事件循环。 */
function runCommandCaptured(command, args, options = {}) {
  return new Promise(resolveResult => {
    const child = spawn(command, args, {...options, stdio: ['ignore', 'pipe', 'pipe']});
    let stdout = '';
    let stderr = '';
    child.stdout?.on('data', chunk => { stdout += chunk.toString('utf8'); });
    child.stderr?.on('data', chunk => { stderr += chunk.toString('utf8'); });
    child.on('error', err => resolveResult({code: 1, stdout, stderr: `${stderr}\n${err.message}`.trim()}));
    child.on('close', code => resolveResult({code: code ?? 1, stdout, stderr}));
  });
}

/** 递归收集目录下所有文件的相对路径（统一 `/` 分隔）。 */
function collectRelativeFilePaths(baseDir) {
  const result = [];
  if (!existsSync(baseDir)) return result;
  const walk = dir => {
    for (const entry of readdirSync(dir, {withFileTypes: true})) {
      const fullPath = join(dir, entry.name);
      if (entry.isDirectory()) {
        walk(fullPath);
      } else if (entry.isFile()) {
        result.push(relative(baseDir, fullPath).replaceAll('\\', '/'));
      }
    }
  };
  walk(baseDir);
  return result;
}

/** 递归清理同步删文件后遗留的空子目录（保留根目录本身）。 */
function pruneEmptySubdirs(dirPath, isRoot = true) {
  if (!existsSync(dirPath)) return;
  for (const entry of readdirSync(dirPath, {withFileTypes: true})) {
    if (entry.isDirectory()) {
      pruneEmptySubdirs(join(dirPath, entry.name), false);
    }
  }
  if (!isRoot && readdirSync(dirPath).length === 0) {
    try {
      rmSync(dirPath, {recursive: true, force: true});
    } catch {
      // 忽略 Windows 目录句柄瞬时占用。
    }
  }
}

/** 按字节内容差异增量同步 staging wailsjs 到正式目录，避免直接 RemoveAll 引发 Windows 锁冲突与 Vite 全量重载。 */
function syncDirectoryDiff(sourceDir, targetDir) {
  mkdirSync(targetDir, {recursive: true});
  const sourceRelPaths = collectRelativeFilePaths(sourceDir);
  const sourceSet = new Set(sourceRelPaths);
  const targetRelPaths = collectRelativeFilePaths(targetDir);

  let added = 0;
  let updated = 0;
  let removed = 0;

  for (const relPath of sourceRelPaths) {
    const srcPath = resolve(sourceDir, relPath);
    const dstPath = resolve(targetDir, relPath);
    const nextContent = readFileSync(srcPath);
    if (existsSync(dstPath)) {
      const prevContent = readFileSync(dstPath);
      if (prevContent.equals(nextContent)) continue;
      writeFileSync(dstPath, nextContent);
      updated++;
    } else {
      mkdirSync(dirname(dstPath), {recursive: true});
      writeFileSync(dstPath, nextContent);
      added++;
    }
  }

  for (const relPath of targetRelPaths) {
    if (sourceSet.has(relPath)) continue;
    rmSync(resolve(targetDir, relPath), {force: true});
    removed++;
  }

  if (removed > 0) {
    pruneEmptySubdirs(targetDir, true);
  }

  return {added, updated, removed};
}

let bindingsRunSeq = 0;

/** 单次生成 Wails Go 绑定（隔离 staging + 差异同步）。 */
async function generateBindingsOnce({silentOnCompileError = false, reason = 'startup', wailsConfig = null} = {}) {
  const stageDir = resolve(TMP_DIR, `wails-bindings-stage-${process.pid}-${++bindingsRunSeq}`);
  const stageOutDir = resolve(stageDir, 'out');
  const ext = process.platform === 'win32' ? '.exe' : '';
  const binaryPath = resolve(stageDir, `wailsbindings${ext}`);
  const t0 = performance.now();
  try {
    mkdirSync(stageOutDir, {recursive: true});
    const baseConfig = wailsConfig ?? readWailsConfig();
    const tsGen = baseConfig?.bindings?.ts_generation ?? {};
    const stageConfig = {
      ...baseConfig,
      wailsjsdir: stageOutDir,
    };
    delete stageConfig.projectdir;
    writeFileSync(resolve(stageDir, 'wails.json'), JSON.stringify(stageConfig, null, 2));

    const buildRes = await runCommandCaptured(
      'go',
      ['build', '-buildvcs=false', '-tags', 'bindings', '-o', binaryPath],
      {cwd: ROOT_DIR},
    );
    if (buildRes.code !== 0) {
      if (!silentOnCompileError) {
        if (buildRes.stdout) process.stdout.write(buildRes.stdout);
        if (buildRes.stderr) process.stderr.write(buildRes.stderr);
      }
      return {code: buildRes.code, diff: null, elapsed: ((performance.now() - t0) / 1000).toFixed(2)};
    }

    const runRes = await runCommandCaptured(binaryPath, [], {
      cwd: stageDir,
      env: {
        ...process.env,
        tsprefix: typeof tsGen.prefix === 'string' ? tsGen.prefix : '',
        tssuffix: typeof tsGen.suffix === 'string' ? tsGen.suffix : '',
        tsoutputtype: typeof tsGen.outputType === 'string' && tsGen.outputType ? tsGen.outputType : 'classes',
      },
    });
    if (runRes.code !== 0) {
      if (runRes.stdout) process.stdout.write(runRes.stdout);
      if (runRes.stderr) process.stderr.write(runRes.stderr);
      return {code: runRes.code, diff: null, elapsed: ((performance.now() - t0) / 1000).toFixed(2)};
    }

    const stageWailsJsDir = resolve(stageOutDir, 'wailsjs');
    if (!existsSync(stageWailsJsDir)) {
      console.error('[dev] Bindings 生成完成但未找到 staging 产物目录:', stageWailsJsDir);
      return {code: 1, diff: null, elapsed: ((performance.now() - t0) / 1000).toFixed(2)};
    }
    const diff = syncDirectoryDiff(stageWailsJsDir, WAILS_JS_DIR);
    const totalChanged = diff.added + diff.updated + diff.removed;
    const elapsed = ((performance.now() - t0) / 1000).toFixed(2);
    if (reason === 'startup') {
      console.log(`[dev] Bindings 生成完成（${elapsed}s，新增 ${diff.added} / 更新 ${diff.updated} / 删除 ${diff.removed}）。`);
    } else if (totalChanged === 0) {
      console.log(`[dev] Bindings 校验完成（${elapsed}s），前端绑定产物无差异，无需刷新。`);
    } else {
      console.log(`[dev] Bindings 热更新完成（${elapsed}s，新增 ${diff.added} / 更新 ${diff.updated} / 删除 ${diff.removed}），前端 Vite 将自动热重载。`);
    }
    return {code: 0, diff, elapsed};
  } finally {
    try {
      rmSync(stageDir, {recursive: true, force: true});
    } catch {
      // 忽略临时目录清理失败。
    }
  }
}

/** 编译开发版桌面端二进制到临时目标文件，成功后再原子替换运行中的 exe。 */
async function buildDevBinary(outputPath, cliOpts) {
  mkdirSync(dirname(outputPath), {recursive: true});
  const tags = Array.from(new Set(['dev', 'devtools', ...cliOpts.extraTags]));
  const args = ['build', '-buildvcs=false'];
  if (cliOpts.debugSymbols) args.push('-gcflags', 'all=-N -l');
  if (cliOpts.forceGoBuild) args.push('-a');
  if (cliOpts.raceDetector) args.push('-race');
  args.push('-tags', tags.join(','), '-o', outputPath);

  const t0 = performance.now();
  const res = await runCommandCaptured('go', args, {cwd: ROOT_DIR});
  const elapsed = ((performance.now() - t0) / 1000).toFixed(2);
  if (res.code !== 0) {
    if (res.stdout) process.stdout.write(res.stdout);
    if (res.stderr) process.stderr.write(res.stderr);
  }
  return {code: res.code, elapsed};
}

/** 同步发出子进程树终止指令，保证 Windows Ctrl+C 快速退出时不遗留孤儿进程。 */
function killProcessTreeSync(child) {
  if (!child || child.exitCode !== null || !child.pid) return;
  if (process.platform === 'win32') {
    spawnSync('taskkill', ['/PID', String(child.pid), '/T', '/F'], {stdio: 'ignore'});
  } else {
    try {
      child.kill('SIGTERM');
    } catch {
      // 忽略已退出进程。
    }
  }
}

/** 结束子进程树并等待进程退出，避免残留后台进程或 Windows 镜像锁。 */
async function stopProcessTree(child) {
  if (!child || child.exitCode !== null || !child.pid) return;
  const exited = new Promise(resolveExit => {
    child.once('exit', () => resolveExit());
    setTimeout(() => resolveExit(), 3000);
  });
  killProcessTreeSync(child);
  await exited;
}

/** 在 Windows 上带短暂重试完成新旧二进制原子切换，规避进程刚退出时的短暂文件锁。 */
async function replaceBinaryWithRetry(nextPath, targetPath) {
  let lastErr = null;
  for (let attempt = 0; attempt < 25; attempt++) {
    try {
      if (existsSync(targetPath)) {
        rmSync(targetPath, {force: true});
      }
      renameSync(nextPath, targetPath);
      return;
    } catch (err) {
      lastErr = err;
      await sleep(100);
    }
  }
  throw lastErr ?? new Error(`无法替换开发版二进制：${targetPath}`);
}

/** 在默认浏览器打开指定地址（仅在显式传入 -browser 时调用）。 */
function openInBrowser(url) {
  if (process.platform === 'win32') {
    spawn('cmd', ['/c', 'start', '', url], {stdio: 'ignore', detached: true}).unref();
  } else if (process.platform === 'darwin') {
    spawn('open', [url], {stdio: 'ignore', detached: true}).unref();
  } else {
    spawn('xdg-open', [url], {stdio: 'ignore', detached: true}).unref();
  }
}

const tLaunchStart = performance.now();
const cliOpts = parseCliOptions(process.argv.slice(2));
const wailsConfig = readWailsConfig();

ensureFrontendDeps();

const viteLockCheck = await pruneStaleViteDevLocks(FRONTEND_DIR);
if (viteLockCheck.removedFiles.length > 0) {
  console.log(`[dev] 已自动清理 ${viteLockCheck.removedFiles.length} 个失效的 Vite 锁文件（上次异常或强制退出残留）。`);
}
if (viteLockCheck.activeLocks.length > 0 && !cliOpts.bypassViteLock) {
  const firstLock = viteLockCheck.activeLocks[0];
  const addrText = firstLock.url ? `，${firstLock.url}` : '';
  console.error(`[dev] 检测到当前项目已有运行中的 Vite 开发服务器（PID ${firstLock.pid}${addrText}）。`);
  console.error('[dev] 请先关闭原有开发终端后重试；若确认需要强制并发启动，请附加 --bypass-lock 参数。');
  process.exit(1);
}

const rawOutputName = (typeof wailsConfig?.outputfilename === 'string' && wailsConfig.outputfilename
  ? wailsConfig.outputfilename
  : 'DysonSphereBox'
).replace(/\.exe$/i, '');
const exeExt = process.platform === 'win32' ? '.exe' : '';
const APP_BINARY_PATH = resolve(BUILD_BIN_DIR, `${rawOutputName}-dev${exeExt}`);
const APP_NEXT_BINARY_PATH = resolve(BUILD_BIN_DIR, `${rawOutputName}-dev.next${exeExt}`);

ensureWindowsDevManifest(APP_BINARY_PATH, wailsConfig);

const savedState = readSavedState();
const surfaceFileCache = savedState.files;
const initialFingerprints = computeBackendFingerprints(ROOT_DIR, surfaceFileCache);
const initialFingerprint = initialFingerprints.bindingFingerprint;
const initialSourceFingerprint = initialFingerprints.sourceFingerprint;
const needsInitialBindings = !cliOpts.skipBindings && (
  cliOpts.forceBindings || !hasGeneratedBindings() || savedState.fingerprint !== initialFingerprint
);

let devServerAddr = cliOpts.devServer;
if (!devServerAddr) {
  const devPort = await findFreePort(34115);
  if (devPort !== 34115) {
    console.log(`[dev] 默认 DevServer 端口 34115 已被占用，自动切换至 localhost:${devPort}`);
  }
  devServerAddr = `localhost:${devPort}`;
}

const vitePort = await findFreePort(5173);
const viteUrl = `http://localhost:${vitePort}/`;

// 为当前 worktree 分配系统临时目录下的独立 WebView2 数据目录：既避免多 worktree 冲突，也不污染仓库根目录。
const worktreeHash = createHash('sha1').update(ROOT_DIR).digest('hex').slice(0, 10);
const webviewDataDir = process.env.DSBOX_WEBVIEW_DATA_DIR || join(tmpdir(), `dsbox-webview2-${worktreeHash}`);
mkdirSync(webviewDataDir, {recursive: true});

let appChild = null;
let restartingApp = false;
let shuttingDown = false;
let stopBackendWatcher = () => {};

// 1. t=0 启动 Vite（与 bindings 生成、Go 开发版编译完全三路并行）
let viteExited = false;
const viteArgs = [VITE_BIN, '--port', String(vitePort), '--strictPort'];
if (cliOpts.bypassViteLock) {
  viteArgs.push('--bypass-lock');
}
const viteChild = spawn(process.execPath, viteArgs, {
  cwd: FRONTEND_DIR,
  stdio: 'inherit',
});
viteChild.on('exit', code => {
  viteExited = true;
  if (!shuttingDown) {
    console.error(`[dev] 警告：Vite 开发服务器意外退出（code=${code ?? 'null'}），前端页面将无法加载或热更新。`);
  }
});
viteChild.on('error', err => {
  console.error('[dev] 启动 Vite 失败:', err.message);
});

const cleanupNextBinary = () => {
  try {
    if (existsSync(APP_NEXT_BINARY_PATH)) rmSync(APP_NEXT_BINARY_PATH, {force: true});
  } catch {
    // 忽略清理失败。
  }
};

// 2. 启动期并行执行：Vite 就绪探测 +（按需）bindings 单次生成 + Go 开发版编译
if (needsInitialBindings) {
  console.log('[dev] 检测到 Go 绑定接口变更，并行启动 Vite、生成 bindings 与编译桌面端...');
} else {
  console.log('[dev] Go 绑定接口未变更，跳过启动期 bindings，并行启动 Vite 与编译桌面端...');
}

const [bindingsInitRes, devBuildInitRes, viteReadyRes] = await Promise.all([
  needsInitialBindings
    ? generateBindingsOnce({silentOnCompileError: false, reason: 'startup', wailsConfig})
    : Promise.resolve({code: 0}),
  buildDevBinary(APP_NEXT_BINARY_PATH, cliOpts),
  waitForTcpPort(vitePort, {timeoutMs: 30000, abortCheck: () => viteExited}).catch(err => {
    console.error(`[dev] ${err.message}`);
    return 'vite-failed';
  }),
]);

if (bindingsInitRes.code !== 0 || devBuildInitRes.code !== 0 || viteReadyRes !== 'ok' || viteExited) {
  await shutdownAll(1);
}

saveState(initialFingerprint, surfaceFileCache);

// Wails v2.17+ DevServer 启用了 Host 白名单（DNS 重绑定防护），Windows WebView2 的 HMR WebSocket 携带 wails.localhost；
// 自动信任 wails.localhost（并保留外部自定义值），避免开发期 HMR 403 断开及动态依赖重优化后无法恢复。
const allowedDevHosts = (process.env.WAILS_DEV_ALLOWED_HOSTS || '')
  .split(',')
  .map(item => item.trim())
  .filter(Boolean);
if (!allowedDevHosts.some(host => host.toLowerCase() === 'wails.localhost')) {
  allowedDevHosts.push('wails.localhost');
}

const appEnv = {
  ...process.env,
  devserver: devServerAddr,
  frontenddevserverurl: viteUrl,
  loglevel: cliOpts.logLevel,
  assetdir: '',
  DSBOX_WEBVIEW_DATA_DIR: webviewDataDir,
  DSBOX_DEV_INSTANCE_SUFFIX: `.dev.${worktreeHash}`,
  WAILS_DEV_ALLOWED_HOSTS: allowedDevHosts.join(','),
};

/** 统一回收所有子进程、监听器和临时产物并退出（先同步发出两个进程树的终止指令，防止 Windows Ctrl+C 遗留孤儿）。 */
async function shutdownAll(exitCode = 0) {
  if (shuttingDown) return;
  shuttingDown = true;
  stopBackendWatcher();
  const vitePid = viteChild.pid;
  killProcessTreeSync(appChild);
  killProcessTreeSync(viteChild);
  cleanupViteLockForPid(FRONTEND_DIR, vitePid);
  await Promise.all([stopProcessTree(appChild), stopProcessTree(viteChild)]);
  cleanupViteLockForPid(FRONTEND_DIR, vitePid);
  cleanupNextBinary();
  process.exit(exitCode);
}

/** 启动或热重启开发版桌面进程。 */
async function swapAndLaunchApp() {
  restartingApp = true;
  try {
    await stopProcessTree(appChild);
    await replaceBinaryWithRetry(APP_NEXT_BINARY_PATH, APP_BINARY_PATH);
    if (shuttingDown) return;

    const spawned = spawn(APP_BINARY_PATH, cliOpts.appArgs, {
      cwd: ROOT_DIR,
      stdio: 'inherit',
      env: appEnv,
    });
    appChild = spawned;

    spawned.on('error', err => {
      console.error('[dev] 启动桌面端失败:', err.message);
    });
    spawned.on('exit', code => {
      if (appChild !== spawned) return;
      appChild = null;
      if (shuttingDown || restartingApp) return;
      if (code === 0) {
        console.log('[dev] 桌面窗口已关闭，正在退出开发模式...');
        void shutdownAll(0);
      } else {
        console.log(`[dev] 桌面进程异常退出（code=${code ?? 'null'}），监听器保持运行，修复并保存 Go 文件后将自动重启。`);
      }
    });
  } finally {
    restartingApp = false;
  }
}

try {
  await swapAndLaunchApp();
} catch (err) {
  console.error('[dev] 替换或启动开发版二进制失败（请确认没有其他进程占用 build/bin 中的 dev exe）:', err.message);
  await shutdownAll(1);
}

const startupElapsed = ((performance.now() - tLaunchStart) / 1000).toFixed(2);
console.log(`\nUsing DevServer URL: http://${devServerAddr}`);
console.log(`Using Frontend DevServer URL: ${viteUrl}`);
console.log(`[dev] 全自动热重载已就绪（启动耗时 ${startupElapsed}s，后端编译 ${devBuildInitRes.elapsed}s）：`);
console.log('[dev]   • 前端变更：Vite 秒级 HMR（含新增 pages 路由自动注册）');
console.log('[dev]   • 未绑定/未引入的新后端模块与 cmd 工具：静默不触发热重载，写完接入后再统一热更');
console.log('[dev]   • 已接入 Go 函数体变更：自动热重编译并重启桌面端（跳过 bindings）');
console.log('[dev]   • 新模块绑定 / 改导出方法 / 改 DTO：自动并行热更新 frontend/wailsjs/go + 热重启桌面端');

if (cliOpts.openBrowser) {
  openInBrowser(`http://${devServerAddr}`);
}

/** 在热重编译完成后安全切换桌面端二进制；若遇短暂文件锁则打印提示并保持监听器存活。 */
async function restartDesktopAfterBuild(buildRes) {
  if (buildRes.code !== 0) {
    cleanupNextBinary();
    console.log('[dev] 后端编译未通过，保留当前运行中的桌面端；修复保存后将自动重试。');
    return false;
  }
  try {
    await swapAndLaunchApp();
    console.log(`[dev] 桌面端热重启完成（编译 ${buildRes.elapsed}s）。`);
    return true;
  } catch (err) {
    cleanupNextBinary();
    console.error('[dev] 桌面端二进制替换失败（可能被杀毒软件或外部进程锁定，保存文件后将重试）:', err.message);
    return false;
  }
}

/** 启动统一后端文件监听（自动发现并监听全部非忽略顶层后端目录，毫秒级就绪，零 node_modules 遍历开销）。 */
function startUnifiedBackendWatcher(startBindingFingerprint, startSourceFingerprint) {
  let lastSyncedFingerprint = startBindingFingerprint;
  let lastBuiltSourceFingerprint = startSourceFingerprint;
  let debounceTimer = null;
  let running = false;
  let pendingReload = false;
  let stopped = false;
  const watchers = [];
  const watchedTopDirs = new Set();

  const runReloadCycle = async () => {
    if (stopped || shuttingDown) return;
    if (running) {
      pendingReload = true;
      return;
    }
    running = true;
    try {
      while (!stopped && !shuttingDown) {
        pendingReload = false;
        let currentFingerprints;
        try {
          currentFingerprints = computeBackendFingerprints(ROOT_DIR, surfaceFileCache);
        } catch {
          // 文件正在原子写入或删除瞬间可能读取失败，稍后由下一次事件接续处理。
          break;
        }

        const currentBindingFingerprint = currentFingerprints.bindingFingerprint;
        const currentSourceFingerprint = currentFingerprints.sourceFingerprint;
        const bindingsChanged = !cliOpts.skipBindings && (
          currentBindingFingerprint !== lastSyncedFingerprint || !hasGeneratedBindings()
        );
        const goSourceChanged = currentSourceFingerprint !== lastBuiltSourceFingerprint;

        // 非 Go 文件删改、_test.go 变更、空目录或 Windows 父目录元数据抖动不产生 Go 源码差异，直接跳过。
        if (!bindingsChanged && !goSourceChanged) {
          if (!pendingReload) break;
          continue;
        }

        if (bindingsChanged) {
          console.log('[dev] 检测到后端新模块或绑定签名变更，并行热生成 bindings + 重编译桌面端...');
          const tasks = [
            generateBindingsOnce({silentOnCompileError: true, reason: 'hot-reload', wailsConfig}),
            cliOpts.noGoRebuild ? Promise.resolve({code: 0, elapsed: '0.00'}) : buildDevBinary(APP_NEXT_BINARY_PATH, cliOpts),
          ];
          const [bindingsRes, buildRes] = await Promise.all(tasks);
          if (bindingsRes.code === 0) {
            lastSyncedFingerprint = currentBindingFingerprint;
            saveState(currentBindingFingerprint, surfaceFileCache);
          } else {
            console.log('[dev] Bindings 热生成暂缓（Go 代码尚未编译通过，修复保存后将自动重试）。');
          }
          if (!cliOpts.noGoRebuild) {
            if (await restartDesktopAfterBuild(buildRes)) {
              lastBuiltSourceFingerprint = currentSourceFingerprint;
            }
          }
        } else if (!cliOpts.noGoRebuild) {
          console.log('[dev] 检测到 Go 内部实现变更（跳过 bindings），正在热重编译桌面端...');
          const buildRes = await buildDevBinary(APP_NEXT_BINARY_PATH, cliOpts);
          saveState(lastSyncedFingerprint, surfaceFileCache);
          if (await restartDesktopAfterBuild(buildRes)) {
            lastBuiltSourceFingerprint = currentSourceFingerprint;
          }
        }

        if (!pendingReload) break;
      }
    } finally {
      running = false;
    }
  };

  const scheduleReload = filename => {
    if (stopped || shuttingDown) return;
    if (filename && typeof filename === 'string') {
      const normalized = filename.replaceAll('\\', '/');
      if (normalized.endsWith('_test.go')) return;
      if (normalized.includes('.') && !normalized.endsWith('.go') && normalized !== 'go.mod') return;
    }
    if (debounceTimer) clearTimeout(debounceTimer);
    debounceTimer = setTimeout(() => {
      debounceTimer = null;
      void runReloadCycle();
    }, HOT_RELOAD_DEBOUNCE_MS);
  };

  const watchSubtreeDir = dirName => {
    if (watchedTopDirs.has(dirName)) return;
    const dirPath = join(ROOT_DIR, dirName);
    if (!existsSync(dirPath)) return;
    try {
      const watcher = watch(dirPath, {recursive: true}, (_eventType, filename) => {
        scheduleReload(filename);
      });
      watcher.on('error', () => {
        watchedTopDirs.delete(dirName);
      });
      watchers.push(watcher);
      watchedTopDirs.add(dirName);
    } catch {
      // 平台不支持或目录不可监听时静默降级。
    }
  };

  try {
    const rootWatcher = watch(ROOT_DIR, {recursive: false}, (_eventType, filename) => {
      if (!filename) return;
      const name = String(filename);
      if ((name.endsWith('.go') && !name.endsWith('_test.go')) || name === 'go.mod') {
        scheduleReload(name);
        return;
      }
      if (isWatchableTopLevelDir(name)) {
        const fullPath = join(ROOT_DIR, name);
        try {
          if (existsSync(fullPath) && statSync(fullPath).isDirectory()) {
            watchSubtreeDir(name);
            scheduleReload(name);
          }
        } catch {
          // 忽略瞬时目录删除竞争。
        }
      }
    });
    rootWatcher.on('error', () => {
      // 忽略根目录瞬时监听异常。
    });
    watchers.push(rootWatcher);
  } catch {
    // 根目录不可监听时静默降级。
  }

  for (const dirName of discoverBackendDirs(ROOT_DIR)) {
    watchSubtreeDir(dirName);
  }

  return () => {
    stopped = true;
    if (debounceTimer) clearTimeout(debounceTimer);
    for (const watcher of watchers) {
      try {
        watcher.close();
      } catch {
        // 忽略关闭异常。
      }
    }
  };
}

stopBackendWatcher = startUnifiedBackendWatcher(initialFingerprint, initialSourceFingerprint);

process.on('SIGINT', () => {
  console.log('\n[dev] 收到中断信号，正在清理桌面端与 Vite 进程...');
  void shutdownAll(0);
});
process.on('SIGTERM', () => {
  void shutdownAll(0);
});
process.on('SIGHUP', () => {
  void shutdownAll(0);
});
