<script setup lang="ts">
import { computed, inject } from 'vue'
import { routeLocationKey, routerKey, RouterView } from 'vue-router'
import { studioShellContextKey } from './studioShellContext'

const router = inject(routerKey, null)
const route = inject(routeLocationKey, null)
const shell = inject(studioShellContextKey, null)

const activeNav = computed(() => {
  const path = route?.path ?? '/studio/apps'
  if (path.startsWith('/studio/publish')) return 'publish'
  if (path.startsWith('/studio/extensions')) return 'extensions'
  if (path.startsWith('/studio/trace')) return 'trace'
  return 'apps'
})

const environment = computed(() => shell?.environment.value)
const user = computed(() => shell?.user.value)
const avatar = computed(() =>
  user.value ? (Array.from(user.value.name || user.value.username || '')[0] ?? '') : '',
)

function go(path: string) {
  if (router) void router.push(path)
}

function switchToBusiness() {
  if (shell) void shell.switchToBusiness()
  else if (router) void router.push('/app/home')
}

function logout() {
  void shell?.logout()
}
</script>

<template>
  <div class="studio-shell">
    <header class="topbar studio-topbar">
      <a
        class="brand shell-brand studio-brand"
        href="/studio/apps"
        aria-label="SKY-BOS Studio 首页"
        @click.prevent="go('/studio/apps')"
      >
        <span class="brand-mark studio-brand-mark">S</span>
        <span>
          SKY-BOS Studio
          <span class="brand-dot">.</span>
        </span>
      </a>
      <nav class="module-nav studio-nav" aria-label="Studio 平台导航">
        <button type="button" :class="{ active: activeNav === 'apps' }" @click="go('/studio/apps')">
          应用
        </button>
        <button
          type="button"
          :class="{ active: activeNav === 'publish' }"
          @click="go('/studio/publish')"
        >
          变更与发布
        </button>
        <button
          type="button"
          :class="{ active: activeNav === 'extensions' }"
          @click="go('/studio/extensions')"
        >
          扩展目录
        </button>
        <button
          type="button"
          :class="{ active: activeNav === 'trace' }"
          @click="go('/studio/trace')"
        >
          运行追溯
        </button>
      </nav>
      <div class="user-area studio-user-area">
        <a-button
          type="outline"
          size="small"
          class="studio-switch-btn"
          aria-label="切换业务端"
          @click="switchToBusiness"
        >
          切换业务端
        </a-button>
        <span v-if="environment?.name" class="environment">{{ environment.name }}</span>
        <template v-if="user">
          <span class="avatar">{{ avatar }}</span>
          <span class="user-name">{{ user.name }}</span>
          <a-button type="text" size="small" aria-label="退出登录" @click="logout">退出</a-button>
        </template>
      </div>
    </header>
    <main class="studio-workspace">
      <RouterView v-if="route" />
      <slot v-else />
    </main>
  </div>
</template>

<style scoped>
.studio-shell {
  min-height: 100dvh;
  display: flex;
  flex-direction: column;
  background: #f3f5f9;
}
.studio-topbar {
  background: #172d4c;
  color: #f4f7fb;
  border-bottom: 1px solid #26436d;
  height: var(--density-topbar, 48px);
  padding-right: var(--density-gap, 8px);
}
.studio-brand {
  color: #ffffff;
  width: auto;
  min-width: var(--density-sidebar, 212px);
  font-size: 18px;
  padding-left: 16px;
  padding-right: 16px;
}
.studio-brand-mark {
  background: #3575e5;
  width: 28px;
  height: 28px;
  font-size: 18px;
}
.studio-nav {
  margin-left: 8px;
  gap: 4px;
}
.studio-nav button {
  color: #b7c8e0;
  font-size: 13px;
  font-weight: 500;
  padding: 0 16px;
}
.studio-nav button:hover {
  color: #ffffff;
}
.studio-nav button.active {
  color: #ffffff;
  font-weight: 600;
}
.studio-nav button.active::after {
  background: #73a6ff;
}
.studio-user-area {
  gap: 10px;
}
.studio-switch-btn {
  color: #e6f0ff;
  border-color: #4a77be;
  background: rgba(53, 117, 229, 0.22);
}
.studio-user-area .environment {
  background: rgba(255, 255, 255, 0.08);
  border-color: rgba(255, 255, 255, 0.2);
  color: #dbe8fb;
}
.studio-user-area .arco-btn-text {
  color: #b7c8e0;
}
.studio-workspace {
  flex: 1;
  min-height: 0;
  padding: 16px 24px 24px;
}
@media (max-width: 760px) {
  .studio-topbar {
    flex-wrap: wrap;
    height: auto;
    padding: 8px;
    gap: 8px;
  }
  .studio-brand {
    min-width: 0;
    padding: 0 4px;
  }
  .studio-nav {
    order: 3;
    width: 100%;
    margin-left: 0;
    height: 36px;
    overflow-x: auto;
  }
  .studio-workspace {
    padding: 12px;
  }
}
</style>
