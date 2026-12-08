<script setup lang="ts">
import { inject } from 'vue'
import { routerKey } from 'vue-router'

const router = inject(routerKey, null)
</script>

<template>
  <section class="studio-page" aria-label="Studio 运行追溯">
    <header class="studio-page-header">
      <div>
        <h1>运行追溯</h1>
        <p>脚本动作执行日志、生命周期钩子回溯与后台任务状态追踪（V2-13 / V2-16 占位视图）</p>
      </div>
      <a-button @click="router?.push('/studio/apps')">返回应用中心</a-button>
    </header>
    <section class="studio-panel">
      <a-empty description="暂无运行追溯记录" />
    </section>
  </section>
</template>

<style scoped>
.studio-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.studio-page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding: 16px 20px;
  background: #ffffff;
  border: 1px solid var(--border, #e5eaf1);
  border-radius: 6px;
}
.studio-page-header h1 {
  font-size: 18px;
  margin: 0 0 4px;
}
.studio-page-header p {
  font-size: 12px;
  color: #6b7b93;
  margin: 0;
}
.studio-panel {
  background: #ffffff;
  border: 1px solid var(--border, #e5eaf1);
  border-radius: 6px;
  padding: 24px;
}
</style>
