import { readFileSync } from 'node:fs';

// 职责：将各平台的鉴权和路径适配为统一的星纪读取入口。
// 使用：构建期快照脚本按与 Go 相同的仓库清单尝试来源。
// 边界：这里只处理平台请求，不排序提交、下载头像或决定回退。
export const repositoryChannels = JSON.parse(
  readFileSync(new URL('../../apiDefinition/system/repository-channels.json', import.meta.url), 'utf8'),
);

const REQUEST_TIMEOUT_MS = 25_000;

const platforms = {
  gitee: {
    apiBase: 'https://gitee.com/api/v5',
    profileHost: 'gitee.com',
    authorize(url) {
      const token = (process.env.GITEE_TOKEN || '').trim();
      if (token) url.searchParams.set('access_token', token);
      return { Accept: 'application/json' };
    },
  },
  github: {
    apiBase: 'https://api.github.com',
    profileHost: 'github.com',
    authorize() {
      const token = (process.env.GITHUB_TOKEN || '').trim();
      const headers = { Accept: 'application/vnd.github+json' };
      if (token) headers.Authorization = `Bearer ${token}`;
      return headers;
    },
  },
};

export function createChronicleSource(channel) {
  const platform = platforms[channel.id];
  if (!platform) throw new Error(`未知星纪来源 ${channel.id}`);

  const repoPath = `/repos/${encodeURIComponent(channel.owner)}/${encodeURIComponent(channel.repo)}`;
  async function getJson(path, query = {}) {
    const url = new URL(platform.apiBase + path);
    url.search = new URLSearchParams(query).toString();
    const headers = platform.authorize(url);
    const response = await fetch(url, {
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
      headers: { ...headers, 'User-Agent': 'DysonSphereBox-Chronicle-Builder' },
    });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    return response.json();
  }

  return {
    profileHost: platform.profileHost,
    getCommits: (page, perPage) => getJson(`${repoPath}/commits`, { sha: channel.branch, page, per_page: perPage }),
    getTags: (perPage) => getJson(`${repoPath}/tags`, { per_page: perPage }),
    getProfile: (login) => getJson(`/users/${encodeURIComponent(login)}`),
  };
}
