<script setup lang="ts">
import '../../styles/activity-view.scss'
import {ArrowLeft, RefreshCw} from '@lucide/vue'
import {computed} from 'vue'
import {useRouter} from 'vue-router'
import {useThemeMode} from '../../composables/useThemeMode'
import {useActivityView, type ViewProps} from '../../composables/community/useActivityView'
import {activityErrorMessage} from '../../services/activity'
import ActivityControl from './activity-control.vue'

// =============== 可信宿主 ===============
// 说明：返回、刷新、操作反馈均在活动 CSS 之外；任何新版协议校验失败都只显示恢复入口。
const props = defineProps<ViewProps>()
const router = useRouter()
const {isDarkMode} = useThemeMode()
const {view, canvas, values, activeBindings, errors, feedback, failure, busyAt, locked, cannotWrite,
  cooldown, expired, edit, editItem, dispatch, locate, link, imageFailed, refresh} = useActivityView(props)

// 服务异常、旧服务端和不支持的视图分别说明，不把协议缺失当成活动下线。
const unavailable = computed(() => {
  if (props.reason) return activityErrorMessage(props.reason)
  return Object.hasOwn(props.page?.meta ?? {}, 'page')
    ? '当前页面内容或功能与客户端不兼容，请刷新页面或升级客户端。'
    : '服务端尚未提供新版活动页面，请稍后重试或联系管理员升级服务。'
})

function back(): void {
  if (window.history.state?.back) router.back()
  else void router.push('/community')
}
</script>

<template>
  <!-- ~ 主导航与操作结果 -->
  <!-- * 交互：窄窗横向浏览目录，键盘焦点只在本页有效目标间定位。 -->
  <div class="activity-view" :class="{'is-immersive': view?.layout === 'immersive'}">
    <header class="av-tools">
      <button type="button" @click="back"><ArrowLeft :size="15" />返回</button>
      <strong v-if="page && view?.layout === 'standard'">{{ page.title }}</strong>
      <nav v-if="view?.nav.length" aria-label="活动导航">
        <button v-for="(item,i) in view.nav" :key="i" type="button" @click="locate(item.target)">{{ item.text }}</button>
      </nav>
      <button type="button" aria-label="刷新活动" :disabled="fetching || locked" @click="refresh">
        <RefreshCw :size="15" :class="{'av-spin': fetching}" />
      </button>
    </header>
    <!-- ~ 加载与安全降级 -->
    <!-- * 边界：未获得有效 View 时不插入正文、控件和页面 CSS，始终保留宿主导航。 -->
    <div v-if="loading" class="av-unavailable" role="status">
      <n-spin size="small" />
      <p>正在加载活动…</p>
    </div>
    <div v-else-if="!view || !page" class="av-unavailable" role="alert">
      <h2>暂时无法展示此活动</h2>
      <p>{{ unavailable }}</p>
      <n-button :loading="fetching" @click="refresh">重新加载</n-button>
    </div>
    <template v-else>
      <div v-if="reason || failure || feedback || expired || cooldown" class="av-message"
        :class="{'av-warning': reason || failure}" :role="reason || failure ? 'alert' : 'status'">
        <span>{{ reason ? activityErrorMessage(reason) : failure || feedback || (expired ? '本次活动已结束，无法继续提交。' : '') }}</span>
        <span v-if="cooldown">请在 {{ cooldown }} 秒后重试。</span>
        <button v-if="reason" type="button" :disabled="fetching" @click="refresh">重试</button>
      </div>
      <!-- ~ 一次性插入净化正文，保留所有原始祖先与占位 div -->
      <!-- * 边界：只有校验过的当前视图可挂载控件，不用服务端属性构造 Vue 标签。 -->
      <div class="av-frame">
        <div ref="canvas" class="dsb-act-scope av-canvas" tabindex="-1"
          :data-activity="page.slug" :data-activity-theme="isDarkMode ? 'dark' : 'light'"
          @click.capture="link" @error.capture="imageFailed" v-html="view.html" />
        <Teleport v-for="{control, target} in activeBindings" :key="control.at" :to="target">
          <ActivityControl
            :control="control" :target="target" :source="view.fields.get(control.bind || '')"
            :value="values[control.bind || '']" :error="control.kind !== 'example' ? errors[control.bind || ''] : undefined"
            :disabled="locked" :blocked="cannotWrite" :pending="busyAt === control.at"
            @update="edit(control.bind!, $event)" @item="(i, key, text) => editItem(control.bind!, i, key, text)"
            @action="dispatch(control, $event)"
          />
        </Teleport>
      </div>
    </template>
  </div>
</template>
