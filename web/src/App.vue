<script setup lang="ts">
import { useLatestRequest, isCancelled } from './composables/useLatestRequest'
import MetadataDraftNotice from './modules/catalog/MetadataDraftNotice.vue'
import ConfigIcon from './components/common/ConfigIcon.vue'
import { IconUser, IconLock } from '@arco-design/web-vue/es/icon'
import ActionBar from './modules/catalog/ActionBar.vue'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  api,
  setUser,
  type Environment,
  type MenuItem,
  type NavigationTarget,
  type User,
} from './api'
import ManagedNavigationPage from './modules/catalog/ManagedNavigationPage.vue'
import SubsystemPage from './modules/catalog/SubsystemPage.vue'
import ShellMenu from './modules/catalog/ShellMenu.vue'
import type { Accordion, ShellModule, ShellSubsystem } from './modules/catalog/navigation'
import type { MetadataRecord } from './modules/catalog/systemCommandTypes'
import { DataPage, resolveTableView } from './views/registry'
import { hasControlledDataSource, registerSourceTables } from './views/dataSources'
import UserSettings from './modules/system/UserSettings.vue'
import NotificationCenter from './modules/system/NotificationCenter.vue'
import { loadOptions } from './modules/system/options'
const user = ref<User | null>(null)
const booting = ref(true)
/** The login page names the current top-level modules (GET /api/login/modules, public). */
const loginModules = ref<string[]>([])
const loginModuleCaption = computed(() => loginModules.value.join(' · '))
/** sys_param environment name: public on the login page, then from /login and /me. */
const loginEnvironment = ref<Environment>()
const environment = computed(() => user.value?.environment ?? loginEnvironment.value)
const avatar = computed(() => Array.from(user.value?.name || user.value?.username || '')[0] ?? '')
const username = ref(localStorage.getItem('xhsky-username') ?? '')
const remember = ref(!!username.value)
const password = ref('')
const busy = ref(false)
const error = ref('')
const menu = ref<MenuItem[]>([])
const module = ref<number>()
const active = ref('')
const metadataRecord = ref<MetadataRecord>()
const mobileMenu = ref(false)
const home = ref(sessionStorage.getItem('xhsky-home') !== 'false')
function setHome(value: boolean) {
  home.value = value
  sessionStorage.setItem('xhsky-home', String(value))
  mobileMenu.value = false
}
const modules = ref<(ShellModule & { subsystemIcon?: string })[]>([])
const accordions = ref<Accordion[]>([])
/** The work home (X3): the navigation address of sys_param portal.home_target
 * (GET /api/b/navigation, `home`), absent when none is configured or allowed. */
const homeTarget = ref<NavigationTarget>()
const navigationReads = useLatestRequest()
const favoriteReads = useLatestRequest()
const initialization = useLatestRequest()
async function loadNavigation() {
  const signal = navigationReads.start()
  const [items, navigation] = await Promise.all([
    api<MenuItem[]>('/menu', 'GET', undefined, { signal }),
    api<{
      modules: ShellModule[]
      accordions: Accordion[]
      subsystems: ShellSubsystem[]
      home?: NavigationTarget
    }>('/b/navigation', 'GET', undefined, { signal }),
  ])
  if (signal.aborted) return
  registerSourceTables(items)
  menu.value = items
  const icons = new Map(navigation.subsystems?.map((subsystem) => [subsystem.id, subsystem.icon]))
  modules.value = navigation.modules.map((module) => ({
    ...module,
    subsystemIcon: icons.get(module.id),
  }))
  accordions.value = navigation.accordions
  homeTarget.value = navigation.home
  if (!modules.value.some((m) => m.id === module.value)) {
    module.value = modules.value[0]?.id
    selectLanding()
  } else if (active.value && !currentItem.value) {
    selectLanding()
  }
}

const favorites = ref<{ table: string; label: string }[]>([])
async function loadFavorites() {
  const signal = favoriteReads.start()
  if (!user.value) return
  try {
    const items = await api<typeof favorites.value>('/favorites', 'GET', undefined, { signal })
    if (!signal.aborted) favorites.value = items
  } catch (error) {
    if (!isCancelled(error)) throw error
  }
}
const currentModule = computed(() => modules.value.find((m) => m.id === module.value))
const currentItem = computed(() =>
  menu.value.find((m) => m.table === active.value && m.module === module.value),
)
const managedTarget = computed(() =>
  active.value === '' ? currentModule.value?.home_target : currentItem.value?.target,
)
const activeView = computed(() => resolveTableView(active.value))
const sidebarActions = computed(
  () =>
    !managedTarget.value &&
    active.value &&
    activeView.value === DataPage &&
    !hasControlledDataSource(active.value),
)
async function initialize(u: User) {
  const signal = initialization.start()
  setUser(u)
  try {
    await loadOptions(signal)
  } catch {
    /* Existing shell remains available if settings temporarily fail. */
  }
  if (signal.aborted) return
  user.value = u
  await Promise.all([loadNavigation(), loadFavorites()])
}
async function login() {
  busy.value = true
  error.value = ''
  try {
    const identity = await api<User>('/login', 'POST', {
      username: username.value,
      password: password.value,
    })
    if (remember.value) localStorage.setItem('xhsky-username', username.value)
    else localStorage.removeItem('xhsky-username')
    await initialize(identity)
    password.value = ''
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function logout() {
  try {
    await api('/logout', 'POST')
  } finally {
    expired()
  }
}
function expired() {
  initialization.cancel()
  navigationReads.cancel()
  favoriteReads.cancel()
  user.value = null
  setUser(null)
  menu.value = []
  modules.value = []
  accordions.value = []
  homeTarget.value = undefined
  favorites.value = []
  active.value = ''
  metadataRecord.value = undefined
  module.value = undefined
  mobileMenu.value = false
  password.value = ''
}
function navigateFavorite(table: string) {
  setHome(false)
  active.value = table
  module.value =
    currentItem.value?.module ??
    menu.value.find((item) => item.table === table)?.module ??
    modules.value[0]?.id
  mobileMenu.value = false
}
function navigate(item: MenuItem) {
  setHome(false)
  active.value = item.table
  module.value = item.module
  mobileMenu.value = false
}
function changeModule(id: number) {
  actionTarget.value = undefined
  setHome(false)
  module.value = id
  mobileMenu.value = false
  selectLanding()
}
function selectLanding() {
  const selected = currentModule.value
  // A home opened from a menu entry highlights that entry (home_menu).
  active.value =
    selected && !selected.home_target
      ? (menu.value.find(
          (item) => item.module === selected.id && selected.link === `table:${item.table}`,
        )?.table ?? '')
      : (selected?.home_menu &&
          menu.value.find(
            (item) => item.module === selected.id && item.table === selected.home_menu,
          )?.table) ||
        ''
}
async function refreshPolicy() {
  if (!user.value) return
  try {
    await Promise.all([loadNavigation(), loadFavorites()])
  } catch {
    /* The session handler displays the login screen when needed. */
  }
}
/** The page a url action opened (X2a): shown until the user navigates away from it. */
const actionTarget = ref<{
  target: NavigationTarget
  label: string
  module: number | undefined
  key: string
}>()
// Choosing a menu entry or another subsystem changes module / active and ends it.
const actionPage = computed(() =>
  actionTarget.value && actionTarget.value.module === module.value && active.value === ''
    ? actionTarget.value
    : undefined,
)
// The home page comes first; leaving it for the same subsystem must not bring the page back.
watch(home, (shown) => {
  if (shown) actionTarget.value = undefined
})
function openPageTarget(target: NavigationTarget) {
  const pageKey = target.page_key ?? ''
  setHome(false)
  // No menu entry is selected while the page is shown; choosing one returns to it.
  active.value = ''
  mobileMenu.value = false
  actionTarget.value = {
    target: { kind: 'page', page_key: pageKey, props: target.props ?? {}, table: pageKey },
    label:
      menu.value.find((m) => m.target?.kind === 'page' && m.target.page_key === pageKey)?.label ??
      pageKey,
    module: module.value,
    key: JSON.stringify([module.value, pageKey, target.props]),
  }
}
function actionNavigate(event: Event) {
  const detail = (event as CustomEvent<string | NavigationTarget>).detail
  // A page target (a url action) opens by its key whether or not a menu entry carries it.
  if (detail && typeof detail === 'object' && detail.kind === 'page' && detail.page_key) {
    openPageTarget(detail)
    return
  }
  // A report target opens its menu entry by report and template binding (G8n).
  const item =
    typeof detail === 'string'
      ? menu.value.find((m) => m.table === detail)
      : detail?.kind === 'report' && detail.report_id
        ? (menu.value.find(
            (m) =>
              m.target?.kind === 'report' &&
              m.target.report_id === detail.report_id &&
              !!m.target.bound_template === !!detail.bound_template,
          ) ??
          menu.value.find(
            (m) => m.target?.kind === 'report' && m.target.report_id === detail.report_id,
          ) ??
          menu.value.find((m) => m.table === detail.table))
        : menu.value.find((m) => m.table === detail?.table)
  if (item) navigate(item)
}
function revalidateRestoredPage(event: PageTransitionEvent) {
  if (event.persisted) {
    expired()
    void api<User>('/me')
      .then(initialize)
      .catch(() => {})
  }
}
onMounted(async () => {
  void api<{ modules: string[]; environment?: Environment }>('/login/modules')
    .then((result) => {
      loginModules.value = result?.modules ?? []
      loginEnvironment.value = result?.environment
    })
    .catch(() => {})
  window.addEventListener('xhsky-policy-changed', refreshPolicy)
  window.addEventListener('xhsky-navigate', actionNavigate)
  window.addEventListener('pageshow', revalidateRestoredPage)
  window.addEventListener('xhsky-session-expired', expired)
  window.addEventListener('xhsky-favorites-changed', loadFavorites)
  try {
    await initialize(await api<User>('/me'))
  } catch {
    // An expired session opens the login screen.
  } finally {
    booting.value = false
  }
})
onUnmounted(() => {
  window.removeEventListener('xhsky-policy-changed', refreshPolicy)
  window.removeEventListener('xhsky-navigate', actionNavigate)
  window.removeEventListener('pageshow', revalidateRestoredPage)
  window.removeEventListener('xhsky-session-expired', expired)
  window.removeEventListener('xhsky-favorites-changed', loadFavorites)
})
</script>
<template>
  <div v-if="booting" class="boot-screen">正在连接 sky-xhsoft-bos…</div>
  <main v-else-if="!user" class="login-screen">
    <section class="login-story">
      <a class="brand login-brand" href="/" aria-label="sky-xhsoft-bos 首页">
        <span class="brand-mark">X</span>
        <span>
          sky-xhsoft-bos
          <span class="brand-dot">.</span>
        </span>
      </a>
      <div class="story-copy">
        <h1>业务系统</h1>
        <p v-if="loginModuleCaption">{{ loginModuleCaption }}</p>
      </div>
    </section>
    <section class="login-panel">
      <div class="mobile-brand">
        <span class="brand-mark">X</span>
        sky-xhsoft-bos.
      </div>
      <div class="login-form-wrap">
        <h2 aria-label="登录工作空间">登录</h2>
        <p class="login-subtitle">
          <span v-if="loginModuleCaption" class="mobile-login-modules">
            {{ loginModuleCaption }}
          </span>
          <span class="login-instruction">使用 sky-xhsoft-bos 账号登录</span>
        </p>
        <a-alert v-if="error" type="error" class="error-alert">{{ error }}</a-alert>
        <form @submit.prevent="login">
          <label class="login-field">
            <span>用户名</span>
            <a-input
              v-model="username"
              :input-attrs="{ 'aria-label': '用户名' }"
              autocomplete="username"
              placeholder="请输入用户名"
              size="large"
            >
              <template #prefix><IconUser /></template>
            </a-input>
          </label>
          <label class="login-field">
            <span>密码</span>
            <a-input-password
              v-model="password"
              :input-attrs="{ 'aria-label': '密码' }"
              autocomplete="current-password"
              placeholder="请输入密码"
              size="large"
            >
              <template #prefix><IconLock /></template>
            </a-input-password>
          </label>
          <a-checkbox v-model="remember">记住用户名</a-checkbox>
          <a-button
            class="login-submit"
            type="primary"
            html-type="submit"
            size="large"
            long
            :loading="busy"
          >
            登录
          </a-button>
        </form>
        <div class="login-note">
          <template v-if="environment?.name">
            <span class="status-dot"></span>
            {{ environment.name }}
            <span>·</span>
          </template>
          sky-xhsoft-bos
        </div>
      </div>
    </section>
  </main>
  <div v-else class="app-shell">
    <header class="topbar">
      <a class="brand shell-brand" href="/" aria-label="sky-xhsoft-bos 首页" @click.prevent="setHome(true)">
        <span class="brand-mark">X</span>
        <span>
          sky-xhsoft-bos
          <span class="brand-dot">.</span>
        </span>
      </a>
      <nav class="module-nav" aria-label="模块导航">
        <button
          v-for="m in modules"
          :key="m.id"
          :class="{ active: !home && module === m.id }"
          @click="changeModule(m.id)"
        >
          <img v-if="m.icon" :src="m.icon" alt="" width="20" height="20" @error="m.icon = ''" />
          <ConfigIcon
            v-if="m.subsystemIcon"
            class="subsystem-icon"
            :data-subsystem="m.id"
            :src="m.subsystemIcon"
          />
          {{ m.name }}
        </button>
      </nav>
      <div class="user-area">
        <span v-if="environment?.name" class="environment">{{ environment.name }}</span>
        <span class="avatar">{{ avatar }}</span>
        <span class="user-name">{{ user.name }}</span>
        <NotificationCenter />
        <UserSettings />
        <a-button type="text" size="small" aria-label="退出登录" @click="logout">退出</a-button>
      </div>
    </header>
    <div class="mobile-toolbar">
      <a-button aria-label="展开菜单" @click="mobileMenu = !mobileMenu">☰ 菜单</a-button>
      <span>{{ home ? '首页' : modules.find((m) => m.id === module)?.name }}</span>
      <span v-if="environment?.short" class="environment">{{ environment.short }}</span>
    </div>
    <button
      v-if="mobileMenu"
      class="menu-scrim"
      aria-label="关闭菜单"
      @click="mobileMenu = false"
    ></button>
    <aside
      :class="[
        'sidebar',
        { opened: mobileMenu, 'report-sidebar': currentModule?.sidebar_style === 'report' },
      ]"
    >
      <div class="sidebar-caption">
        {{ modules.find((m) => m.id === module)?.name }}
        <span>工作空间</span>
      </div>
      <ActionBar
        v-if="sidebarActions"
        :table="active"
        :placements="['treenode']"
        @refresh="refreshPolicy"
      />
      <ShellMenu
        v-if="module !== undefined"
        :menu="menu"
        :accordions="accordions"
        :module="module"
        :user="user.id"
        :active="active"
        :home="home"
        :favorites="favorites"
        @navigate="navigate"
        @favorite="navigateFavorite"
        @action="mobileMenu = false"
      />
    </aside>
    <main class="workspace">
      <MetadataDraftNotice @jump="metadataRecord = $event" />
      <DataPage
        v-if="metadataRecord"
        :table="metadataRecord.table"
        label="元数据记录"
        :record="metadataRecord"
        @record-close="metadataRecord = undefined"
      />
      <ManagedNavigationPage
        v-if="home && homeTarget"
        :key="JSON.stringify(homeTarget)"
        :target="homeTarget"
        label="工作首页"
      />
      <section v-else-if="home" class="module-placeholder">
        <span class="placeholder-symbol">▥</span>
        <h1>首页</h1>
      </section>
      <ManagedNavigationPage
        v-else-if="actionPage"
        :key="actionPage.key"
        :target="actionPage.target"
        :label="actionPage.label"
      />
      <ManagedNavigationPage
        v-else-if="managedTarget"
        :key="JSON.stringify([module, active, managedTarget])"
        :target="managedTarget"
        :menu-key="currentItem?.table"
        :label="currentItem?.label ?? currentModule?.name ?? ''"
      />
      <component
        :is="activeView"
        v-else-if="currentItem && currentItem.module === module"
        :key="active"
        :table="active"
        :label="currentItem.label"
      />
      <SubsystemPage
        v-else-if="currentModule"
        :module="currentModule"
        :items="menu"
        :accordions="accordions"
      />
      <section v-else class="module-placeholder">
        <span class="placeholder-symbol">▥</span>
        <h1>{{ home ? '首页' : '未选择子系统' }}</h1>
      </section>
    </main>
  </div>
</template>

<style scoped>
.workspace:has(> .draft-notice) {
  height: calc(100dvh - var(--density-topbar));
}
.workspace:has(> .draft-notice) > :deep(.report-query-page),
.workspace:has(> .draft-notice) > :deep(.data-page) {
  height: auto;
  min-height: 0;
  flex: 1;
}
@media (max-width: 700px) {
  .workspace:has(> .draft-notice) {
    height: auto;
  }
}
.module-nav .subsystem-icon {
  width: 20px;
  height: 20px;
}
.report-sidebar {
  height: calc(100dvh - var(--density-topbar));
  min-height: 0;
}
.report-sidebar :deep(.arco-menu) {
  min-height: 0;
}
@media (max-width: 760px) {
  .report-sidebar {
    height: 100dvh;
  }
}
.mobile-login-modules {
  display: none;
}
@media (max-width: 700px) {
  .mobile-login-modules {
    display: inline;
  }
  .mobile-login-modules + .login-instruction {
    display: none;
  }
}
</style>
