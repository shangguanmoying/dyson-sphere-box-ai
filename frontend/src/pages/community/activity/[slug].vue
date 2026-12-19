<script setup lang="ts">
import {useRoute} from 'vue-router'
import ActivityView from '../../../components/activity/activity-view.vue'
import {useActivityDetail} from '../../../composables/community/useActivityPage'
import {accountSessionKey} from '../../services/account'

// =============== 社区通用活动承载路由 ===============
// 说明：按活动标识订阅当前账号的活动视图。
// 边界：不解析具体活动的模板或业务条件。
definePage({meta: {layout: 'main', title: '活动', keepAlive: false}})

const route = useRoute('/community/activity/[slug]')

// App.vue 按工作区 path 缓存页面；固定实例的 slug，不从另一个活动的活跃路由读值。
const raw = route.params.slug
const slug = (Array.isArray(raw) ? raw[0] : raw)?.trim() ?? ''
const detail = useActivityDetail(slug)
const {activity, active, fetching, loading, reason} = detail
</script>

<template>
  <!-- ~ 社区通用活动承载页 -->
  <!-- * 说明：由首页 3D 轮播或站内动作进入，根据路由 slug 渲染对应服务端受控活动页 -->
  <!-- * 边界：缺少页面协议、未知版本和无效视图只提供重试与返回。 -->
  <ActivityView
    v-if="active"
    :key="accountSessionKey"
    :page="activity" :fetching="fetching" :loading="loading" :reason="reason" :reload="detail.reload"
  />
</template>
