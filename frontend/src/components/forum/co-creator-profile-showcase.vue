<script setup lang="ts">
import {ExternalLink, FolderGit2} from '@lucide/vue'
import {useMessage} from 'naive-ui'
import {computed} from 'vue'
import {useThemeMode} from '../../composables/useThemeMode'
import {isSafeCoCreatorHttpsUrl, type AuthorCoCreator} from '../../types/cocreator'
import {
  buildCoCreatorAccentStyle,
  extractCoCreatorUrlHost,
  getProjectKindDotColor,
  getProjectKindLabel,
  openSafeCoCreatorUrl,
} from './forum-author-profile-meta'

// =============== 共创开发者主页精选项目与简介陈列区 ===============
// 说明：在活跃共创者个人主页中呈现完整个人简介（bio）与 GitHub Pinned Projects 风格精选项目卡片网格（最多 6 项）。
// 交互：点击任意项目卡先做 HTTPS 安全校验，再调用 BrowserOpenURL 在系统浏览器打开。
// 边界：简介与项目均未填写时整个区块自动折叠不渲染，绝不留空框；遵循作者选定的昼夜强调色板。

const props = defineProps<{
  readonly coCreator: AuthorCoCreator
}>()

const message = useMessage()
const {isDarkMode} = useThemeMode()

const profile = computed(() => props.coCreator.profile)
const bioText = computed(() => profile.value?.bio?.trim() ?? '')
const projects = computed(() => (profile.value?.projects ?? []).slice(0, 6))
const hasShowcaseContent = computed(() => Boolean(props.coCreator.active && (bioText.value || projects.value.length > 0)))
const accentStyle = computed(() => buildCoCreatorAccentStyle(profile.value?.accentTheme, isDarkMode.value))

function handleOpenProject(url: string): void {
  if (!isSafeCoCreatorHttpsUrl(url) || !openSafeCoCreatorUrl(url)) {
    message.warning('该项目外链地址无效，已阻止打开')
  }
}
</script>

<template>
  <!-- ~ 共创开发者简介与精选项目陈列区 -->
  <!-- * 说明：展示作者定制的个人简介与最多 6 项精选开源/Mod/蓝图/工具项目卡 -->
  <!-- * 交互：点击项目卡片安全打开外部 HTTPS 仓库或主页 -->
  <!-- * 依赖：AuthorCoCreator.profile、buildCoCreatorAccentStyle 与 BrowserOpenURL -->
  <!-- * 边界：简介与项目皆为空时自动折叠不占位 -->
  <section
    v-if="hasShowcaseContent"
    class="showcase-panel"
    :style="accentStyle"
    aria-label="共创开发者简介与精选项目"
  >
    <!-- 个人简介 -->
    <div v-if="bioText" class="showcase-bio-block">
      <div class="showcase-subhead">
        <span>关于创作者</span>
      </div>
      <p class="showcase-bio-text">{{ bioText }}</p>
    </div>

    <!-- 精选项目与开源主页（GitHub Pinned Projects 网格） -->
    <div v-if="projects.length > 0" class="showcase-projects-block">
      <div class="showcase-subhead">
        <FolderGit2 :size="14" class="subhead-icon" aria-hidden="true" />
        <span>精选项目与开源主页</span>
        <span class="showcase-count type-display">{{ projects.length }}</span>
      </div>

      <div class="pinned-projects-grid" :class="{'is-single': projects.length === 1}">
        <button
          v-for="(project, idx) in projects"
          :key="`${project.url}-${idx}`"
          type="button"
          class="project-card ds-bracket-hover"
          :title="`${project.name} · ${extractCoCreatorUrlHost(project.url)}`"
          @click="handleOpenProject(project.url)"
        >
          <div class="project-head">
            <span
              class="project-dot"
              :style="{background: getProjectKindDotColor(project.kind, isDarkMode)}"
              aria-hidden="true"
            />
            <span class="project-name">{{ project.name }}</span>
            <span v-if="project.badge" class="project-badge">{{ project.badge }}</span>
            <ExternalLink :size="12.5" class="project-ext" aria-hidden="true" />
          </div>

          <div v-if="project.repoSlug" class="project-slug type-mono" :title="project.repoSlug">
            {{ project.repoSlug }}
          </div>

          <p v-if="project.summary" class="project-summary">{{ project.summary }}</p>

          <div class="project-foot">
            <span class="project-kind">{{ getProjectKindLabel(project.kind) }}</span>
            <span v-if="extractCoCreatorUrlHost(project.url)" class="project-host type-mono">
              {{ extractCoCreatorUrlHost(project.url) }}
            </span>
          </div>
        </button>
      </div>
    </div>
  </section>
</template>

<style scoped lang="scss">
.showcase-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 16px 20px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel-elevated);
  box-shadow: 0 1px 3px rgb(0 0 0 / 0.04);
}

.showcase-subhead {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13.5px;
  font-weight: 700;
  color: var(--ds-text-primary);
}

.subhead-icon {
  color: var(--cc-accent-text);
  flex-shrink: 0;
}

.showcase-count {
  font-size: 12px;
  font-weight: 600;
  color: var(--ds-text-muted);
}

.showcase-bio-block {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.showcase-bio-text {
  margin: 0;
  padding-left: 11px;
  border-left: 2px solid var(--cc-accent-border);
  font-size: 13.5px;
  line-height: 1.72;
  color: var(--ds-text-secondary);
  white-space: pre-wrap;
  word-break: break-word;
}

.showcase-projects-block {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.showcase-bio-block + .showcase-projects-block {
  padding-top: 12px;
  border-top: 1px solid var(--ds-border-subtle);
}

.pinned-projects-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 10px;

  &.is-single {
    grid-template-columns: minmax(0, 520px);
  }
}

.project-card {
  --bracket-color: var(--cc-accent);
  --bracket-size: 14px;
  --bracket-inset: -1px;

  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px 13px 10px;
  border-radius: 4px;
  border: 1px solid var(--ds-border-subtle);
  background: var(--ds-bg-panel);
  color: inherit;
  text-align: left;
  font: inherit;
  cursor: pointer;
  transition: border-color 140ms ease, background-color 140ms ease;

  &:hover,
  &:focus-visible {
    border-color: var(--cc-accent-border);
    background: var(--ds-hover-bg);
    outline: none;

    .project-name {
      color: var(--cc-accent-text);
    }

    .project-ext {
      opacity: 1;
      color: var(--cc-accent-text);
    }
  }
}

.project-head {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.project-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.project-name {
  flex: 1;
  min-width: 0;
  font-size: 13.5px;
  font-weight: 700;
  color: var(--ds-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: color 140ms ease;
}

.project-badge {
  display: inline-flex;
  align-items: center;
  height: 18px;
  padding: 0 6px;
  border-radius: 3px;
  border: 1px solid var(--cc-accent-border);
  background: var(--cc-accent-soft);
  color: var(--cc-accent-text);
  font-size: 10.5px;
  line-height: 1;
  white-space: nowrap;
  flex-shrink: 0;
}

.project-ext {
  color: var(--ds-text-muted);
  opacity: 0.48;
  flex-shrink: 0;
  transition: opacity 140ms ease, color 140ms ease;
}

.project-slug {
  font-size: 11.5px;
  color: var(--ds-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-summary {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--ds-text-secondary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-word;
}

.project-foot {
  margin-top: auto;
  padding-top: 6px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 11px;
  color: var(--ds-text-muted);
}

.project-kind {
  white-space: nowrap;
}

.project-host {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  opacity: 0.85;
}
</style>
