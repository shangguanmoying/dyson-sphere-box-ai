import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {existsSync, mkdirSync, readFileSync, writeFileSync} from 'node:fs';
import {dirname, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {createChronicleSource, repositoryChannels} from './chronicle-sources.mjs';

// 文件职责：在前端构建/打包前，从托管平台的主分支拉取最新提交、版本标签与贡献者资料，
//          自动去重归并并补全贡献者档案，生成供打包内嵌的持久化快照 `src/data/about-chronicle.snapshot.json`。
// 使用：由 `tools/build-runner.mjs` 在生产构建前自动调用，也可通过 `npm run sync:chronicle` 手动执行。
// 边界：并发查询在线适配器并比较快照；在线失败后回退通过 Git 读取主分支，
//       并与既有快照中的已补全贡献者头像/简介无损合并；完全离线时保留既有快照文件，绝不阻断构建。

const FRONTEND_DIR = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const OUTPUT_PATH = resolve(FRONTEND_DIR, 'src/data/about-chronicle.snapshot.json');

const primaryChannel = repositoryChannels[0];
const MAX_PAGES = 5;
const PER_PAGE = 100;
const REQUEST_TIMEOUT_MS = 20_000;

const KNOWN_SEEDS = [
  {
    id: 'darkskl',
    login: 'Dark-Skl',
    name: 'DarkSKL',
    role: '主创 · 架构',
    aliases: ['darkskl', 'dark-skl', '18214780622@163.com'],
  },
  {
    id: 'lalala',
    login: 'suwwll',
    name: '啦啦啦',
    role: '联合开发者',
    aliases: ['啦啦啦', '南萤', '白雨雨', 'suwwll', '15207217+suwwll@user.noreply.gitee.com'],
  },
  {
    id: 'zhitongdaohe',
    name: '志同道合',
    role: '核心共创',
    aliases: ['志同道合', '1700278198@qq.com', 'sharedvalues@foxmail.com'],
  },
];

const GITEE_NOREPLY_PATTERN = /^\d+\+([a-zA-Z0-9_-]+)@user\.noreply\.gitee\.com$/;

const args = new Set(process.argv.slice(2));
const forceWrite = args.has('--force');

if (process.env.DSBOX_SKIP_CHRONICLE_SYNC === '1') {
  console.log('[chronicle] 已设置 DSBOX_SKIP_CHRONICLE_SYNC=1，跳过主分支快照同步。');
  process.exit(0);
}

function extractDateOnly(raw) {
  const s = String(raw || '').trim();
  if (!s) return '';
  const d = new Date(s);
  if (!Number.isNaN(d.getTime())) {
    const yyyy = d.getFullYear();
    const mm = String(d.getMonth() + 1).padStart(2, '0');
    const dd = String(d.getDate()).padStart(2, '0');
    return `${yyyy}-${mm}-${dd}`;
  }
  return s.slice(0, 10);
}

function splitMessage(message) {
  const normalized = String(message || '').replace(/\r\n/g, '\n').trim();
  if (!normalized) return { subject: '', body: '' };
  const idx = normalized.indexOf('\n');
  if (idx < 0) return { subject: normalized, body: '' };
  return {
    subject: normalized.slice(0, idx).trim(),
    body: normalized.slice(idx + 1).trim(),
  };
}

function isDefaultGiteeNoAvatar(avatarUrl) {
  const lower = String(avatarUrl || '').trim().toLowerCase();
  return !lower || lower.includes('no_portrait.png');
}

function slugifyIdentity(raw) {
  const s = String(raw || '')
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9\u4e00-\u9fa5_-]+/g, '-')
    .replace(/^-+|-+$/g, '');
  return s || 'member';
}

function detectCommitModules(subject) {
  const s = String(subject || '');
  const lower = s.toLowerCase();
  const mods = [];
  const add = m => { if (!mods.includes(m)) mods.push(m); };
  if (s.includes('蓝图预览') || lower.includes('preview')) add('蓝图预览');
  else if (s.includes('蓝图') || lower.includes('blueprint')) add('蓝图引擎');
  if (s.includes('模型') || lower.includes('model')) add('模型资源');
  if (s.includes('量化') || lower.includes('factory')) add('量化产线');
  if (s.includes('图鉴') || lower.includes('encyclopedia')) add('离线图鉴');
  if (s.includes('联机') || lower.includes('multiplayer') || lower.includes('p2p')) add('多人联机');
  if (s.includes('模组') || lower.includes('mod') || lower.includes('r2modman')) add('模组管理');
  if (s.includes('资源') || lower.includes('environment')) add('本地资源库');
  if (s.includes('更新') || lower.includes('update')) add('应用更新');
  if (s.includes('论坛') || s.includes('反馈')) add('社区模块');
  return mods;
}

function buildContributors(commits, existingContributors = []) {
  const existingById = new Map();
  const existingByKey = new Map();
  for (const rec of existingContributors) {
    if (!rec || typeof rec !== 'object') continue;
    if (rec.id) {
      existingById.set(String(rec.id).toLowerCase(), rec);
      existingByKey.set(String(rec.id).toLowerCase(), rec);
    }
    if (rec.login) existingByKey.set(String(rec.login).toLowerCase(), rec);
    if (rec.name) existingByKey.set(String(rec.name).toLowerCase(), rec);
    for (const em of rec.emails || []) existingByKey.set(String(em).toLowerCase(), rec);
    for (const al of rec.aliases || []) existingByKey.set(String(al).toLowerCase(), rec);
  }

  const keyToId = new Map();
  for (const seed of KNOWN_SEEDS) {
    keyToId.set(seed.name.toLowerCase(), seed.id);
    for (const al of seed.aliases) keyToId.set(al.toLowerCase(), seed.id);
  }

  const aggById = new Map();

  const ensureAgg = c => {
    const keys = [c.authorLogin, c.authorEmail, c.authorName]
      .map(v => String(v || '').trim().toLowerCase())
      .filter(Boolean);

    let id = '';
    for (const k of keys) {
      if (keyToId.has(k)) { id = keyToId.get(k); break; }
    }
    if (!id) {
      for (const k of keys) {
        const prev = existingByKey.get(k);
        if (prev?.id) { id = prev.id; break; }
      }
    }
    if (!id) {
      const base = c.authorLogin || c.authorName || c.authorEmail || 'member';
      id = `contrib-${slugifyIdentity(base)}`;
    }

    let agg = aggById.get(id);
    if (!agg) {
      const seed = KNOWN_SEEDS.find(s => s.id === id);
      const prev = existingById.get(id.toLowerCase());
      const rec = {
        id,
        name: seed ? seed.name : (c.authorName || c.authorLogin || '社区贡献者'),
        role: seed ? seed.role : (prev?.role || ''),
        autoGenerated: !seed,
        commitCount: 0,
        firstCommitDate: '',
        lastCommitDate: '',
      };
      if (seed?.login) {
        rec.login = seed.login;
        rec.profileUrl = `https://gitee.com/${encodeURIComponent(seed.login)}`;
      }
      if (prev?.login) rec.login = prev.login;
      if (prev?.avatarUrl && !isDefaultGiteeNoAvatar(prev.avatarUrl)) rec.avatarUrl = prev.avatarUrl;
      if (prev?.avatarDataUri) rec.avatarDataUri = prev.avatarDataUri;
      if (prev?.profileUrl) rec.profileUrl = prev.profileUrl;
      if (prev?.bio) rec.bio = prev.bio;

      agg = {
        rec,
        emails: new Set(),
        aliases: new Set(seed ? seed.aliases : []),
        moduleHits: new Map(),
        isKnownSeed: Boolean(seed),
      };
      aggById.set(id, agg);
    }

    for (const k of keys) keyToId.set(k, id);
    return agg;
  };

  for (const c of commits) {
    const agg = ensureAgg(c);
    agg.rec.commitCount += 1;
    if (c.date) {
      if (!agg.rec.firstCommitDate || c.date < agg.rec.firstCommitDate) agg.rec.firstCommitDate = c.date;
      if (!agg.rec.lastCommitDate || c.date > agg.rec.lastCommitDate) agg.rec.lastCommitDate = c.date;
    }
    if (c.authorEmail) {
      agg.emails.add(c.authorEmail);
      agg.aliases.add(c.authorEmail.toLowerCase());
      if (!agg.rec.login) {
        const nr = String(c.authorEmail).trim().match(GITEE_NOREPLY_PATTERN);
        if (nr?.[1]) {
          agg.rec.login = nr[1];
          agg.aliases.add(nr[1].toLowerCase());
          if (!agg.rec.profileUrl) agg.rec.profileUrl = `https://gitee.com/${encodeURIComponent(nr[1])}`;
        }
      }
    }
    if (c.authorName) agg.aliases.add(c.authorName);
    if (c.authorLogin) {
      agg.rec.login = c.authorLogin;
      agg.aliases.add(c.authorLogin.toLowerCase());
    }
    if (c.authorAvatar && !isDefaultGiteeNoAvatar(c.authorAvatar)) {
      if (agg.rec.avatarUrl !== c.authorAvatar) {
        agg.rec.avatarUrl = c.authorAvatar;
        delete agg.rec.avatarDataUri;
      }
    }
    if (c.authorUrl) agg.rec.profileUrl = c.authorUrl;
    for (const m of detectCommitModules(c.subject)) {
      agg.moduleHits.set(m, (agg.moduleHits.get(m) || 0) + 1);
    }
  }

  const list = [];
  for (const agg of aggById.values()) {
    const rec = { ...agg.rec };
    rec.emails = [...agg.emails].sort();
    rec.aliases = [...agg.aliases].sort();
    rec.focusModules = [...agg.moduleHits.entries()]
      .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
      .slice(0, 3)
      .map(([m]) => m);

    if (!rec.role) {
      rec.role = rec.commitCount >= 10 ? '核心贡献者' : rec.commitCount >= 3 ? '项目协作者' : '社区贡献者';
    }
    if (!rec.bio && !agg.isKnownSeed) {
      const modText = rec.focusModules.length > 0 ? `，主要参与 ${rec.focusModules.join('、')} 等模块建设` : '';
      rec.bio = rec.firstCommitDate
        ? `自 ${rec.firstCommitDate} 起通过项目主分支参与戴森球盒子开发，累计 ${rec.commitCount} 次提交${modText}。`
        : `通过项目主分支参与戴森球盒子开发，累计 ${rec.commitCount} 次提交${modText}。`;
    }
    list.push(rec);
  }

  list.sort((a, b) => {
    if (a.id === 'darkskl') return -1;
    if (b.id === 'darkskl') return 1;
    if (a.commitCount !== b.commitCount) return b.commitCount - a.commitCount;
    return (a.firstCommitDate || '').localeCompare(b.firstCommitDate || '');
  });
  return list;
}

async function downloadAvatarDataUri(avatarUrl) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  try {
    const res = await fetch(avatarUrl, {
      signal: controller.signal,
      headers: { 'User-Agent': 'DysonSphereBox-Chronicle-Builder' },
    });
    if (!res.ok) return '';
    const mime = String(res.headers.get('content-type') || '').split(';')[0].trim().toLowerCase();
    if (!mime.startsWith('image/')) return '';
    const buf = Buffer.from(await res.arrayBuffer());
    if (buf.length === 0 || buf.length > 256 * 1024) return '';
    return `data:${mime};base64,${buf.toString('base64')}`;
  } catch {
    return '';
  } finally {
    clearTimeout(timer);
  }
}

function buildAvatarCandidateUrls(c) {
  const urls = [];
  const add = u => {
    const trimmed = String(u || '').trim();
    if (trimmed && !urls.includes(trimmed)) urls.push(trimmed);
  };
  if (c.avatarUrl && !isDefaultGiteeNoAvatar(c.avatarUrl)) {
    add(c.avatarUrl);
  }
  for (const rawEmail of c.emails || []) {
    const email = String(rawEmail || '').trim().toLowerCase();
    if (!email || email.includes('noreply')) continue;
    const qqMatch = email.match(/^([1-9][0-9]{4,11})@qq\.com$/);
    if (qqMatch) add(`https://q1.qlogo.cn/g?b=qq&nk=${qqMatch[1]}&s=100`);
  }
  for (const rawEmail of c.emails || []) {
    const email = String(rawEmail || '').trim().toLowerCase();
    if (!email || email.includes('noreply')) continue;
    const md5 = createHash('md5').update(email).digest('hex');
    add(`https://cravatar.cn/avatar/${md5}?s=128&d=404`);
  }
  return urls;
}

async function resolveMissingContributorAvatars(contributors) {
  for (const c of contributors) {
    if (c.avatarDataUri) continue;
    for (const candidate of buildAvatarCandidateUrls(c)) {
      const dataUri = await downloadAvatarDataUri(candidate);
      if (!dataUri) continue;
      c.avatarDataUri = dataUri;
      if (!c.avatarUrl) c.avatarUrl = candidate;
      break;
    }
  }
}

async function enrichContributors(contributors, source) {
  let fetched = 0;
  for (const c of contributors) {
    const prevAvatarUrl = c.avatarUrl || '';
    if (fetched < 6 && c.profileUrl && (!c.avatarUrl || (!c.bio && c.autoGenerated))) {
      try {
        const profileUrl = new URL(c.profileUrl);
        if (profileUrl.hostname === source.profileHost) {
          fetched += 1;
          const login = decodeURIComponent(profileUrl.pathname.replace(/^\/|\/$/g, ''));
          const profile = await source.getProfile(login);
          if (profile?.avatar_url && !isDefaultGiteeNoAvatar(profile.avatar_url)) c.avatarUrl = String(profile.avatar_url).trim();
          if (profile?.html_url) c.profileUrl = String(profile.html_url).trim();
          if (profile?.bio && c.autoGenerated) c.bio = String(profile.bio).trim();
        }
      } catch {
        // 单个用户资料接口失败忽略
      }
    }
    if (c.avatarUrl && c.avatarUrl !== prevAvatarUrl) {
      delete c.avatarDataUri;
    }
  }
  await resolveMissingContributorAvatars(contributors);
}

async function fetchFromRemote(channel, existingContributors) {
  const source = createChronicleSource(channel);
  const rawCommits = [];

  for (let page = 1; page <= MAX_PAGES; page++) {
    const batch = await source.getCommits(page, PER_PAGE);
    if (!Array.isArray(batch)) throw new Error('提交列表响应格式无效');
    rawCommits.push(...batch);
    if (batch.length < PER_PAGE) break;
  }

  let rawTags = [];
  try {
    const list = rawCommits.length ? await source.getTags(PER_PAGE) : [];
    if (Array.isArray(list)) rawTags = list;
  } catch {
    // 标签失败不丢弃提交记录
  }

  const seen = new Set();
  const commitDateBySha = new Map();
  const commits = [];

  for (const item of rawCommits) {
    const sha = String(item?.sha || '').trim();
    if (!sha || seen.has(sha)) continue;
    seen.add(sha);
    const ts = String(item?.commit?.author?.date || item?.commit?.committer?.date || '').trim();
    const date = extractDateOnly(ts);
    commitDateBySha.set(sha, date);
    const { subject, body } = splitMessage(item?.commit?.message);
    const rec = {
      sha,
      date,
      timestamp: ts,
      authorName: String(item?.commit?.author?.name || item?.author?.name || '').trim(),
      authorEmail: String(item?.commit?.author?.email || '').trim(),
      subject,
      parentCount: Array.isArray(item?.parents) ? item.parents.length : 1,
    };
    if (body) rec.body = body;
    if (item?.author?.login) rec.authorLogin = String(item.author.login).trim();
    if (item?.author?.avatar_url) rec.authorAvatar = String(item.author.avatar_url).trim();
    const authorUrl = String(item?.author?.html_url || '').trim();
    if (authorUrl) rec.authorUrl = authorUrl;
    else if (rec.authorLogin) rec.authorUrl = `https://${source.profileHost}/${encodeURIComponent(rec.authorLogin)}`;
    commits.push(rec);
  }

  if (commits.length === 0) throw new Error('主分支没有有效的提交记录');
  const latestSha = commits[0].sha;
  commits.sort((a, b) => a.timestamp.localeCompare(b.timestamp) || a.sha.localeCompare(b.sha));

  const tags = [];
  for (const item of rawTags) {
    const name = String(item?.name || '').trim();
    const sha = String(item?.commit?.sha || '').trim();
    if (!name || !sha || !commitDateBySha.has(sha)) continue;
    tags.push({
      name,
      sha,
      date: commitDateBySha.get(sha) || extractDateOnly(item?.commit?.date),
    });
  }
  tags.sort((a, b) => a.date.localeCompare(b.date) || a.name.localeCompare(b.name));

  const contributors = buildContributors(commits, existingContributors);
  await enrichContributors(contributors, source);

  return {
    owner: channel.owner,
    repo: channel.repo,
    branch: channel.branch,
    source: 'build-snapshot',
    generatedAt: new Date().toISOString(),
    latestSha,
    totalCommits: commits.length,
    commits,
    tags,
    contributors,
  };
}

function runGit(cwd, gitArgs, timeout = 8000) {
  return execFileSync('git', gitArgs, {
    cwd,
    timeout,
    encoding: 'utf8',
    maxBuffer: 16 * 1024 * 1024,
    env: { ...process.env, GIT_TERMINAL_PROMPT: '0' },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
}

function findGitRoot() {
  let dir = FRONTEND_DIR;
  for (let i = 0; i < 6; i++) {
    if (existsSync(resolve(dir, '.git'))) return dir;
    const parent = dirname(dir);
    if (parent === dir) break;
    dir = parent;
  }
  return '';
}

async function fetchFromGitRemote(existingContributors) {
  const repoRoot = findGitRoot();
  if (!repoRoot) throw new Error('未找到本地 git 仓库');
  const { owner, repo, branch } = primaryChannel;

  try {
    runGit(repoRoot, ['fetch', 'origin', branch, '--tags', '--quiet'], 8000);
  } catch {
    // 离线环境跳过 fetch
  }

  let ref = `origin/${branch}`;
  try {
    runGit(repoRoot, ['rev-parse', '--verify', '--quiet', ref], 3000);
  } catch {
    ref = branch;
  }

  const rawLog = runGit(
    repoRoot,
    [
      'log',
      ref,
      `--max-count=${MAX_PAGES * PER_PAGE}`,
      '--reverse',
      '--format=%H%x1f%aI%x1f%an%x1f%ae%x1f%P%x1f%s%x1f%b%x1e',
    ],
    8000,
  );

  const commits = [];
  const commitDateBySha = new Map();
  for (const chunk of rawLog.split('\x1e')) {
    const trimmed = chunk.trim();
    if (!trimmed) continue;
    const parts = trimmed.split('\x1f');
    if (parts.length < 6) continue;
    const sha = parts[0].trim();
    const ts = parts[1].trim();
    if (!sha) continue;
    const date = extractDateOnly(ts);
    commitDateBySha.set(sha, date);
    const parents = parts[4].trim() ? parts[4].trim().split(/\s+/) : [];
    const body = (parts[6] || '').trim();
    const rec = {
      sha,
      date,
      timestamp: ts,
      authorName: parts[2].trim(),
      authorEmail: parts[3].trim(),
      subject: parts[5].trim(),
      parentCount: parents.length,
    };
    if (body) rec.body = body;
    commits.push(rec);
  }

  if (commits.length === 0) {
    throw new Error(`git log ${ref} 返回为空`);
  }

  let rawTags = '';
  try {
    rawTags = runGit(
      repoRoot,
      ['tag', '--merged', ref, '--format=%(refname:short)%09%(creatordate:short)%09%(*objectname)%09%(objectname)'],
      5000,
    );
  } catch {
    rawTags = '';
  }

  const tags = [];
  for (const line of rawTags.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const cols = trimmed.split('\t');
    if (cols.length < 4) continue;
    const name = cols[0].trim();
    const sha = (cols[2] || cols[3] || '').trim();
    if (!name || !sha || !commitDateBySha.has(sha)) continue;
    tags.push({
      name,
      sha,
      date: commitDateBySha.get(sha) || cols[1].trim(),
    });
  }
  tags.sort((a, b) => a.date.localeCompare(b.date) || a.name.localeCompare(b.name));

  const contributors = buildContributors(commits, existingContributors);
  await resolveMissingContributorAvatars(contributors);

  return {
    owner,
    repo,
    branch,
    source: 'build-snapshot',
    generatedAt: new Date().toISOString(),
    latestSha: commits[commits.length - 1]?.sha || '',
    totalCommits: commits.length,
    commits,
    tags,
    contributors,
  };
}

function isSameContent(existing, next) {
  if (!existing || typeof existing !== 'object') return false;
  if (existing.latestSha !== next.latestSha) return false;
  if (existing.totalCommits !== next.totalCommits) return false;
  if ((existing.tags?.length || 0) !== next.tags.length) return false;
  if ((existing.contributors?.length || 0) !== (next.contributors?.length || 0)) return false;
  const oldTagNames = (existing.tags || []).map(t => `${t.name}@${t.sha}`).join(',');
  const newTagNames = next.tags.map(t => `${t.name}@${t.sha}`).join(',');
  if (oldTagNames !== newTagNames) return false;
  const oldContribs = JSON.stringify(existing.contributors || []);
  const newContribs = JSON.stringify(next.contributors || []);
  return oldContribs === newContribs;
}

// 已经有更新的主仓库历史时保留该快照，避免旧镜像缩短星纪时间线。
// 判断包含关系以及 HEAD 的时间，保持与后端同步的快照比较规则一致。
function containsCommit(snapshot, sha) {
  return snapshot.commits?.some(commit => commit.sha === sha) ?? false;
}

function headTime(snapshot) {
  const commit = snapshot.commits?.find(item => item.sha === snapshot.latestSha) ?? snapshot.commits?.at(-1);
  const timestamp = commit?.timestamp;
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/.test(timestamp ?? '')) return NaN;
  return Date.parse(timestamp);
}

function isOlderMirror(existing, candidate) {
  if (!existing || existing.latestSha === candidate.latestSha) return false;
  const ahead = containsCommit(candidate, existing.latestSha);
  const behind = containsCommit(existing, candidate.latestSha);
  return ahead !== behind ? behind : headTime(candidate) < headTime(existing);
}

// Promise.allSettled 保留清单顺序，完全平局时沿用已选中的结果。
function isNewerSnapshot(candidate, best) {
  if (candidate.latestSha !== best.latestSha) {
    const ahead = containsCommit(candidate, best.latestSha);
    const behind = containsCommit(best, candidate.latestSha);
    if (ahead !== behind) return ahead;
    const timeDifference = headTime(candidate) - headTime(best);
    if (timeDifference) return timeDifference > 0;
    if (candidate.totalCommits !== best.totalCommits) return candidate.totalCommits > best.totalCommits;
  }
  if (candidate.tags.length !== best.tags.length) return candidate.tags.length > best.tags.length;
  return candidate.totalCommits > best.totalCommits;
}

async function main() {
  let existing = null;
  if (existsSync(OUTPUT_PATH)) {
    try {
      existing = JSON.parse(readFileSync(OUTPUT_PATH, 'utf8'));
    } catch {
      existing = null;
    }
  }
  const existingContributors = Array.isArray(existing?.contributors) ? existing.contributors : [];

  let snapshot = null;
  let via = '';

  const failures = [];
  const outcomes = await Promise.allSettled(
    repositoryChannels.map(async channel => {
      const candidate = await fetchFromRemote(channel, existingContributors);
      if (isOlderMirror(existing, candidate)) {
        throw new Error('镜像还未同步到快照已有提交');
      }
      return candidate;
    }),
  );
  for (const [index, outcome] of outcomes.entries()) {
    const channel = repositoryChannels[index];
    if (outcome.status === 'rejected') {
      failures.push(`${channel.id}: ${outcome.reason.message}`);
    } else if (!snapshot || isNewerSnapshot(outcome.value, snapshot)) {
      snapshot = outcome.value;
      via = channel.id;
    }
  }
  if (!snapshot) {
    try {
      const candidate = await fetchFromGitRemote(existingContributors);
      if (isOlderMirror(existing, candidate)) throw new Error('本地 Git 引用还未同步到快照已有提交');
      snapshot = candidate;
      via = `git origin/${primaryChannel.branch}`;
    } catch (gitErr) {
      failures.push(`git: ${gitErr.message}`);
      if (existing) {
        console.warn(`[chronicle] 无法同步远端记录（${failures.join('；')}），沿用既有快照。`);
        return;
      }
      console.error(`[chronicle] 无法生成初始星纪快照（${failures.join('；')}）`);
      process.exit(1);
    }
  }

  if (!forceWrite && isSameContent(existing, snapshot)) {
    console.log(`[chronicle] 主分支快照已是最新（${via}，${snapshot.totalCommits} 次提交，${snapshot.tags.length} 个标签，${snapshot.contributors.length} 位贡献者，HEAD ${snapshot.latestSha.slice(0, 7)}）。`);
    return;
  }

  mkdirSync(dirname(OUTPUT_PATH), { recursive: true });
  writeFileSync(OUTPUT_PATH, `${JSON.stringify(snapshot, null, 2)}\n`, 'utf8');
  console.log(`[chronicle] 已生成星纪打包快照（${via}，${snapshot.totalCommits} 次提交，${snapshot.tags.length} 个标签，${snapshot.contributors.length} 位贡献者，HEAD ${snapshot.latestSha.slice(0, 7)}）。`);
}

await main();
