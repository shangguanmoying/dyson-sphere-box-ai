import {spawnSync} from 'node:child_process';
import {existsSync, readdirSync, readFileSync, statSync, unlinkSync} from 'node:fs';
import {createRequire} from 'node:module';
import {connect} from 'node:net';
import {basename, resolve} from 'node:path';

// 文件职责：检测并清理 frontend/node_modules/.vite/lock 下残留的失效 Vite 8 命令锁文件，以及在开发启动器主动终止 Vite 子进程时同步回收其锁文件。
// 使用：由 scripts/dev-launch.mjs 与 frontend/tools/dev-watcher.mjs 在启动 Vite 前与关闭 Vite 后调用。
// 边界：仅处理当前 frontendDir 对应的 Vite dev 锁文件与残留 .tmp 文件，绝不误删仍在运行中的 Vite 进程锁。

const TMP_LOCK_STALE_MS = 15_000;
const STARTUP_LOCK_GRACE_MS = 15_000;

/** 规范化路径用于跨斜杠/大小写比对 Vite 锁记录中的 root。 */
function normalizeFsPath(p) {
  if (typeof p !== 'string') return '';
  const normalized = p.replaceAll('\\', '/').replace(/\/+$/, '');
  return process.platform === 'win32' ? normalized.toLowerCase() : normalized;
}

/** 获取 Vite 命令锁目录路径。 */
export function getViteLockDir(frontendDir) {
  return resolve(frontendDir, 'node_modules', '.vite', 'lock');
}

/** 安全删除单个文件，忽略不存在或瞬时占用异常。 */
function safeUnlink(filePath) {
  try {
    unlinkSync(filePath);
    return true;
  } catch {
    return false;
  }
}

/** 使用 process.kill(pid, 0) 探测进程状态：alive / dead / eperm / unknown。 */
function checkPidStatus(pid) {
  try {
    process.kill(pid, 0);
    return 'alive';
  } catch (err) {
    if (err?.code === 'ESRCH') return 'dead';
    if (err?.code === 'EPERM') return 'eperm';
    return 'unknown';
  }
}

/** 探测本地 TCP 端口是否处于监听状态（兼容 IPv4 与 IPv6）。 */
function probeTcpPort(host, port, timeoutMs = 400) {
  return new Promise(resolveProbe => {
    let settled = false;
    const finish = ok => {
      if (settled) return;
      settled = true;
      socket.destroy();
      resolveProbe(ok);
    };
    const socket = connect({host, port});
    socket.setTimeout(timeoutMs, () => finish(false));
    socket.once('connect', () => finish(true));
    socket.once('error', () => finish(false));
  });
}

/** 检查 Vite 锁记录的本地 URL 列表是否存在仍在监听的端口。 */
async function isAnyRecordedLocalUrlListening(urls) {
  const localUrls = Array.isArray(urls?.local) ? urls.local : [];
  const ports = new Set();
  for (const rawUrl of localUrls) {
    if (typeof rawUrl !== 'string') continue;
    try {
      const parsed = new URL(rawUrl);
      const port = parsed.port ? Number(parsed.port) : (parsed.protocol === 'https:' ? 443 : 80);
      if (Number.isInteger(port) && port > 0 && port <= 65535) {
        ports.add(port);
      }
    } catch {
      // 忽略格式异常的 URL。
    }
  }
  if (ports.size === 0) return {hasPorts: false, listening: false};
  for (const port of ports) {
    const [v4, v6] = await Promise.all([
      probeTcpPort('127.0.0.1', port),
      probeTcpPort('::1', port),
    ]);
    if (v4 || v6) return {hasPorts: true, listening: true};
  }
  return {hasPorts: true, listening: false};
}

let cachedWinStartTimeLoader = undefined;

/** 加载 Vite 附带的 napi-windows-process-start-time 原生模块（毫秒级，避免拉起 PowerShell）。 */
function loadWinProcessStartTimeFn(frontendDir) {
  if (cachedWinStartTimeLoader !== undefined) return cachedWinStartTimeLoader;
  try {
    const req = createRequire(resolve(frontendDir, 'package.json'));
    const mod = req('napi-windows-process-start-time');
    if (typeof mod?.getProcessStartTime === 'function') {
      cachedWinStartTimeLoader = mod.getProcessStartTime;
      return cachedWinStartTimeLoader;
    }
  } catch {
    // 模块不可用时降级处理。
  }
  cachedWinStartTimeLoader = null;
  return null;
}

/** 读取指定 PID 的进程启动时间标记（格式与 Vite 8 锁记录保持一致）。 */
function readProcessStartTime(pid, frontendDir) {
  try {
    if (process.platform === 'win32') {
      const nativeFn = loadWinProcessStartTimeFn(frontendDir);
      if (nativeFn) {
        return nativeFn(pid) ?? null;
      }
      const res = spawnSync(
        'powershell.exe',
        [
          '-NoLogo',
          '-NoProfile',
          '-NonInteractive',
          '-Command',
          `(Get-Process -Id ${pid} -ErrorAction Stop).StartTime.ToUniversalTime().Ticks`,
        ],
        {encoding: 'utf8', windowsHide: true, timeout: 5000},
      );
      if (res.status === 0) {
        const ticks = String(res.stdout ?? '').trim();
        if (/^\d+$/.test(ticks)) return `win32:${ticks}`;
      }
      return null;
    }

    if (process.platform === 'linux') {
      const stat = readFileSync(`/proc/${pid}/stat`, 'utf8');
      const systemStat = readFileSync('/proc/stat', 'utf8');
      const ticks = stat.slice(stat.lastIndexOf(')') + 1).trim().split(/\s+/)[19];
      const bootTime = /^btime (\d+)$/m.exec(systemStat)?.[1];
      if (bootTime && ticks && /^\d+$/.test(ticks)) {
        return `linux:${bootTime}:${ticks}`;
      }
      return null;
    }

    const res = spawnSync('ps', ['-p', String(pid), '-o', 'lstart='], {
      encoding: 'utf8',
      timeout: 5000,
      env: {...process.env, LC_ALL: 'C', TZ: 'UTC'},
    });
    if (res.status === 0) {
      const startTime = String(res.stdout ?? '').trim();
      if (startTime) return `${process.platform}:${startTime}`;
    }
  } catch {
    // 权限不足或进程已退出。
  }
  return null;
}

/** 在 Windows 上通过 tasklist CSV 查询 PID 对应的进程映像名，用于区分死/僵尸 PID、系统进程复用与真实高权限 Node 进程。 */
function queryWindowsProcessImageName(pid) {
  const res = spawnSync('tasklist', ['/FO', 'CSV', '/NH', '/FI', `PID eq ${pid}`], {
    encoding: 'utf8',
    windowsHide: true,
    timeout: 5000,
  });
  if (res.error || res.status !== 0) {
    return {known: false, imageName: null};
  }
  const lines = String(res.stdout ?? '').split(/\r?\n/).map(line => line.trim()).filter(Boolean);
  for (const line of lines) {
    const match = /^"([^"]+)","(\d+)"/.exec(line);
    if (match && Number(match[2]) === pid) {
      return {known: true, imageName: match[1].toLowerCase()};
    }
  }
  return {known: true, imageName: null};
}

/** 判断 Windows 进程映像名是否属于可能托管 Vite 的 JS 运行时。 */
function isJsRuntimeImageName(imageName) {
  if (!imageName) return false;
  const selfName = basename(process.execPath).toLowerCase();
  return imageName === selfName || imageName === 'node.exe' || imageName === 'bun.exe' || imageName === 'deno.exe';
}

/**
 * 清理指定 PID 留下的 Vite 锁文件与 .tmp 文件（同步执行，适配 Windows 强制结束进程树后 Vite 无法自行释放锁的场景）。
 * 返回删除的文件数量。
 */
export function cleanupViteLockForPid(frontendDir, pid) {
  if (!Number.isInteger(pid) || pid <= 0) return 0;
  const lockDir = getViteLockDir(frontendDir);
  if (!existsSync(lockDir)) return 0;

  let removed = 0;
  let files;
  try {
    files = readdirSync(lockDir);
  } catch {
    return 0;
  }

  for (const file of files) {
    const fullPath = resolve(lockDir, file);
    if (file.endsWith('.tmp') && file.includes(`.${pid}.`)) {
      if (safeUnlink(fullPath)) removed++;
      continue;
    }
    if (!file.endsWith('.json')) continue;
    try {
      const parsed = JSON.parse(readFileSync(fullPath, 'utf8'));
      if (parsed?.pid === pid && safeUnlink(fullPath)) {
        removed++;
      }
    } catch {
      // 忽略正在写入或损坏的锁文件。
    }
  }
  return removed;
}

/**
 * 启动 Vite 前扫描并自动清理已失效的 dev 锁文件与孤儿 .tmp 文件。
 * 专门修补 Windows 上 Vite 8 `vite:command-lock` 对 EPERM（僵尸 PID / 系统进程复用 PID）误判为存活进程导致的启动失败。
 * 返回 `{ removedFiles: string[], activeLocks: Array<{ pid: number, url: string | null, file: string }> }`。
 */
export async function pruneStaleViteDevLocks(frontendDir) {
  const lockDir = getViteLockDir(frontendDir);
  const removedFiles = [];
  const activeLocks = [];
  if (!existsSync(lockDir)) {
    return {removedFiles, activeLocks};
  }

  let files;
  try {
    files = readdirSync(lockDir);
  } catch {
    return {removedFiles, activeLocks};
  }

  const normalizedFrontendDir = normalizeFsPath(frontendDir);
  const now = Date.now();

  for (const file of files) {
    const fullPath = resolve(lockDir, file);

    // 1. 清理写入中途被强制终止遗留的 .tmp 文件
    if (file.endsWith('.tmp')) {
      let shouldRemoveTmp = false;
      const pidMatch = /\.json\.(\d+)\.[^.]+\.tmp$/.exec(file);
      if (pidMatch) {
        const tmpPid = Number(pidMatch[1]);
        if (checkPidStatus(tmpPid) === 'dead') {
          shouldRemoveTmp = true;
        }
      }
      if (!shouldRemoveTmp) {
        try {
          if (now - statSync(fullPath).mtimeMs > TMP_LOCK_STALE_MS) {
            shouldRemoveTmp = true;
          }
        } catch {
          // 忽略已被删的文件。
        }
      }
      if (shouldRemoveTmp && safeUnlink(fullPath)) {
        removedFiles.push(file);
      }
      continue;
    }

    if (!file.endsWith('.json')) continue;

    let record;
    let mtimeMs = 0;
    try {
      record = JSON.parse(readFileSync(fullPath, 'utf8'));
      mtimeMs = statSync(fullPath).mtimeMs;
    } catch {
      continue;
    }

    if (record?.command !== 'dev' || !Number.isInteger(record?.pid) || record.pid <= 0) {
      continue;
    }
    if (record.root && normalizeFsPath(record.root) !== normalizedFrontendDir) {
      continue;
    }

    const pid = record.pid;
    const primaryUrl = record.urls?.local?.[0] ?? record.urls?.network?.[0] ?? null;
    const pidStatus = checkPidStatus(pid);

    // 情况 1：进程已不存在（ESRCH）-> 明确失效
    if (pidStatus === 'dead') {
      if (safeUnlink(fullPath)) removedFiles.push(file);
      continue;
    }

    // 情况 2：尝试读取进程真实启动时间，比对是否发生 PID 复用
    const actualStartTime = readProcessStartTime(pid, frontendDir);
    if (actualStartTime) {
      if (record.startTime && actualStartTime !== record.startTime) {
        if (safeUnlink(fullPath)) removedFiles.push(file);
        continue;
      }
      // PID 与启动时间完全匹配 -> 确认为存活中的同项目 Vite
      activeLocks.push({pid, url: primaryUrl, file});
      continue;
    }

    // 情况 3：Windows EPERM / 无法读取启动时间（僵尸 PID、高权限系统进程复用 PID 或管理员终端中的 Vite）
    if (process.platform === 'win32') {
      const procInfo = queryWindowsProcessImageName(pid);
      if (procInfo.known && (!procInfo.imageName || !isJsRuntimeImageName(procInfo.imageName))) {
        // tasklist 确认该 PID 已不在任务列表中（僵尸句柄）或已被非 Node 进程（如 svchost.exe）复用 -> 明确失效
        if (safeUnlink(fullPath)) removedFiles.push(file);
        continue;
      }
    }

    // 情况 4：进程仍可能是高权限 JS 运行时或无法通过 tasklist 排除 -> 用本地监听端口实测兜底
    const portProbe = await isAnyRecordedLocalUrlListening(record.urls);
    if (portProbe.hasPorts && !portProbe.listening) {
      // 锁记录的监听端口并未在监听 -> 明确失效
      if (safeUnlink(fullPath)) removedFiles.push(file);
      continue;
    }
    if (!portProbe.hasPorts && mtimeMs > 0 && now - mtimeMs > STARTUP_LOCK_GRACE_MS) {
      // 超过启动宽限期仍未写入监听地址且无法读取进程信息 -> 属于启动中途崩溃残留锁
      if (safeUnlink(fullPath)) removedFiles.push(file);
      continue;
    }

    activeLocks.push({pid, url: primaryUrl, file});
  }

  return {removedFiles, activeLocks};
}
