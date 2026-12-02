<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { fetchDashboard, reloadConfigs } from './api/admin'

const statusText = ref('未连接（请先启动 adminserver :8081）')
const summary = ref<Record<string, number>>({})

async function load() {
  try {
    const res = await fetchDashboard()
    if (res.code === 0 && res.data) {
      statusText.value = `运行中 · 区服 ${res.data.server_id}`
      summary.value = res.data.config_summary
    } else {
      statusText.value = `错误: ${res.msg}`
    }
  } catch (e) {
    statusText.value = `连接失败: ${String(e)}`
  }
}

async function onReload() {
  const res = await reloadConfigs()
  if (res.code === 0 && res.data) {
    summary.value = res.data.summary
    statusText.value = '配置表热重载成功'
  }
}

onMounted(load)
</script>

<template>
  <main style="font-family: system-ui, sans-serif; max-width: 720px; margin: 40px auto; padding: 0 16px;">
    <h1>三国 SLG · GM 管理后台（骨架）</h1>
    <p>状态：<strong>{{ statusText }}</strong></p>
    <div style="display: flex; gap: 12px; margin: 16px 0;">
      <button @click="load">刷新区服状态</button>
      <button @click="onReload">热重载共享配置表</button>
    </div>
    <pre style="background: #f5f5f5; padding: 12px; border-radius: 6px;">{{ JSON.stringify(summary, null, 2) }}</pre>
  </main>
</template>
