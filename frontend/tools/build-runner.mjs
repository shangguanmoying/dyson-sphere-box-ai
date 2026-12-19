import {spawn} from 'node:child_process';
import {createHash} from 'node:crypto';
import {existsSync, readFileSync} from 'node:fs';
import {dirname, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';

// 文件职责：并行执行 vue-tsc 增量类型检查与 Vite 生产构建，将完整前端构建压至两者最大耗时。
// 使用：由 frontend/package.json 的 build 脚本调用，对外保持与串行 build 一致的退出码语义。
// 边界：若 Vite 构建期间刷新了 components.d.ts 或 typed-router.d.ts 且首次类型检查失败，会自动补跑一次增量 vue-tsc 避免竞态误报。

const FRONTEND_DIR = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const GENERATED_DTS_FILES = [
  resolve(FRONTEND_DIR, 'src/components.d.ts'),
  resolve(FRONTEND_DIR, 'src/typed-router.d.ts'),
];
const VUE_TSC_BIN = resolve(FRONTEND_DIR, 'node_modules/vue-tsc/bin/vue-tsc.js');
const VITE_BIN = resolve(FRONTEND_DIR, 'node_modules/vite/bin/vite.js');
const SYNC_CHRONICLE_SCRIPT = resolve(FRONTEND_DIR, 'tools/sync-chronicle.mjs');

/** 计算自动生成声明文件的内容哈希快照，用于识别构建期间是否发生变化。 */
function snapshotGeneratedDts() {
  return GENERATED_DTS_FILES.map(filePath => {
    if (!existsSync(filePath)) return '';
    return createHash('sha256').update(readFileSync(filePath)).digest('hex');
  }).join('|');
}

/** 运行子进程并实时转发输出，返回退出码。 */
function runNodeScript(scriptPath, args) {
  return new Promise(resolveExit => {
    const child = spawn(process.execPath, [scriptPath, ...args], {
      cwd: FRONTEND_DIR,
      stdio: 'inherit',
    });
    child.on('error', err => {
      console.error(`[build] 启动失败 (${scriptPath}):`, err.message);
      resolveExit(1);
    });
    child.on('exit', code => resolveExit(code ?? 1));
  });
}

// 打包前先刷新星纪内嵌快照，各渠道均不可用时沿用已有快照。
const syncCode = await runNodeScript(SYNC_CHRONICLE_SCRIPT, []);
if (syncCode !== 0) process.exit(syncCode);

const vueTscArgs = ['--noEmit', '--incremental', '--tsBuildInfoFile', '.cache/vue-tsc.tsbuildinfo'];
const beforeDtsSnapshot = snapshotGeneratedDts();

const [typecheckCode, viteCode] = await Promise.all([
  runNodeScript(VUE_TSC_BIN, vueTscArgs),
  runNodeScript(VITE_BIN, ['build']),
]);

let finalTypecheckCode = typecheckCode;
if (typecheckCode !== 0 && viteCode === 0 && snapshotGeneratedDts() !== beforeDtsSnapshot) {
  console.log('[build] 检测到路由或组件声明文件已更新，正在补跑一次增量类型检查...');
  finalTypecheckCode = await runNodeScript(VUE_TSC_BIN, vueTscArgs);
}

if (finalTypecheckCode !== 0) process.exit(finalTypecheckCode);
if (viteCode !== 0) process.exit(viteCode);
