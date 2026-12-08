<script setup lang="ts">
import { useLatestRequest, isCancelled } from './composables/useLatestRequest'
import MetadataDraftNotice from './modules/catalog/MetadataDraftNotice.vue'
import ConfigIcon from './components/common/ConfigIcon.vue'
import { IconUser, IconLock } from '@arco-design/web-vue/es/icon'
import ActionBar from './modules/catalog/ActionBar.vue'
import { computed, inject, onMounted, onUnmounted, provide, ref, watch } from 'vue'
import { routeLocationKey, routerKey, RouterView, type LocationQuery } from 'vue-router'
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
import ContainerHost from './modules/studio/ContainerHost.vue'
import CommandPalette, { type CommandPaletteTarget } from './components/common/CommandPalette.vue'
import TaskTray from './components/common/TaskTray.vue'
import { studioShellContextKey } from './modules/studio/studioShellContext'
import { containerHostKey, createContainerScheduler } from './router/containerHost'
import { normalizePageKey, toRouteLocation, tryParseNavUrl } from './router/urlProtocol'

const router = inject(routerKey, null)
const route = inject(routeLocationKey, null)
const isRouterActive = Boolean(router && route)

const user = ref<User | null>(null)
const capabilities = ref<Record<string, boolean>>({})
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
const localModule = ref<number>()
const localActive = ref('')
const metadataRecord = ref<MetadataRecord>()
const mobileMenu = ref(false)
const localHome = ref(sessionStorage.getItem('xhsky-home') !== 'false')

const modules = ref<(ShellModule & { subsystemIcon?: string })[]>([])
const accordions = ref<Accordion[]>([])
/** The work home (X3): the navigation address of sys_param portal.home_target
 * (GET /api/b/navigation, `home`), absent when none is configured or allowed. */
const homeTarget = ref<NavigationTarget>()
const navigationReads = useLatestRequest()
const favoriteReads = useLatestRequest()
const capabilityReads = useLatestRequest()
const initialization = useLatestRequest()

const wellKnownAppKeys: Record<string, string> = {
  系统管理: 'system',
  报表分析: 'report',
  客户关系: 'crm',
}

function appKeyForModule(m: ShellModule): string {
  if (m.app_key) return m.app_key
  const mapped = wellKnownAppKeys[m.config_name || m.name]
  if (mapped && !modules.value.some((other) => other.id !== m.id && other.app_key === mapped)) {
    return mapped
  }
  return String(m.id)
}

function resolveModuleByAppKey(
  appKey: string,
): (ShellModule & { subsystemIcon?: string }) | undefined {
  if (!appKey) return undefined
  const lower = appKey.toLowerCase()
  return (
    modules.value.find((m) => m.app_key?.toLowerCase() === lower) ??
    modules.value.find((m) => appKeyForModule(m).toLowerCase() === lower) ??
    (/^\d+$/.test(appKey) ? modules.value.find((m) => m.id === Number(appKey)) : undefined) ??
    modules.value.find((m) =>
      menu.value.some(
        (item) => item.module === m.id && item.table.toLowerCase().startsWith(lower + '_'),
      ),
    )
  )
}

const isStudioRoute = computed(() => Boolean(route?.path.startsWith('/studio')))

const home = computed(() => {
  if (!route) return localHome.value
  return route.name === 'app-home' || route.path === '/'
})

const module = computed<number | undefined>(() => {
  if (!route || route.path === '/' || route.name === 'app-home' || isStudioRoute.value) {
    return localModule.value
  }
  const paramKey = typeof route.params.appKey === 'string' ? route.params.appKey : ''
  const matched = resolveModuleByAppKey(paramKey)
  if (matched) return matched.id
  if (route.name === 'app-table' && typeof route.params.table === 'string') {
    const item = menu.value.find((m) => m.table === route.params.table)
    if (item) return item.module
  }
  return localModule.value ?? modules.value[0]?.id
})

const active = computed(() => {
  if (!route || route.path === '/' || route.name === 'app-home' || isStudioRoute.value) {
    return localActive.value
  }
  if (route.name === 'app-table' && typeof route.params.table === 'string') {
    return route.params.table
  }
  if (route.name === 'app-subsystem') {
    return localActive.value
  }
  return ''
})

const canEnterStudio = computed(() => {
  if (!user.value) return false
  const caps = capabilities.value
  if (caps && typeof caps === 'object' && !Array.isArray(caps)) {
    if ('permission.manage' in caps || 'metadata.publish' in caps) {
      return Boolean(caps['permission.manage'] || caps['metadata.publish'])
    }
  }
  if (user.value.capabilities) {
    return Boolean(
      user.value.capabilities['permission.manage'] || user.value.capabilities['metadata.publish'],
    )
  }
  return Boolean(user.value.is_admin || user.value.username === 'admin')
})

function setHome(value: boolean) {
  localHome.value = value
  sessionStorage.setItem('xhsky-home', String(value))
  mobileMenu.value = false
  if (value && router) {
    actionTarget.value = undefined
    void router.push('/app/home')
  }
}

function enterStudio() {
  mobileMenu.value = false
  if (router) void router.push('/studio/apps')
}

async function switchToBusiness() {
  setHome(true)
  if (router) await router.push('/app/home')
}

async function loadCapabilities() {
  const signal = capabilityReads.start()
  try {
    const result = await api<Record<string, boolean>>('/b/capabilities', 'GET', undefined, {
      signal,
    })
    if (!signal.aborted && result && typeof result === 'object' && !Array.isArray(result)) {
      capabilities.value = result
    }
  } catch {
    /* Capability badge degrades gracefully if endpoint is unavailable. */
  }
}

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
  modules.value = navigation.modules.map((mod) => ({
    ...mod,
    subsystemIcon: icons.get(mod.id),
  }))
  accordions.value = navigation.accordions
  homeTarget.value = navigation.home
  if (!modules.value.some((m) => m.id === module.value)) {
    localModule.value = modules.value[0]?.id
    selectLanding()
  } else if (route?.name === 'app-subsystem') {
    localModule.value = module.value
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
  } catch (err) {
    if (!isCancelled(err)) throw err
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

const currentAppKey = computed(() => {
  if (route && typeof route.params.appKey === 'string' && route.params.appKey) {
    return route.params.appKey
  }
  const mod = currentModule.value ?? modules.value[0]
  return mod ? appKeyForModule(mod) : 'default'
})

function parseQueryScalar(value: string): string | number | boolean {
  if (/^(?:0|-?[1-9]\d{0,14})$/.test(value)) {
    const parsed = Number(value)
    if (Number.isSafeInteger(parsed)) return parsed
  }
  if (value === 'true') return true
  if (value === 'false') return false
  return value
}

function queryToProps(query: LocationQuery): Record<string, unknown> {
  const props: Record<string, unknown> = {}
  for (const [k, v] of Object.entries(query)) {
    const raw = Array.isArray(v) ? v[0] : v
    if (typeof raw === 'string') props[k] = parseQueryScalar(raw)
  }
  return props
}

function queryToDefaults(query: LocationQuery): Record<string, unknown> | undefined {
  const defaults: Record<string, unknown> = {}
  for (const [k, v] of Object.entries(query)) {
    if (!k.startsWith('default.')) continue
    const raw = Array.isArray(v) ? v[0] : v
    if (typeof raw === 'string') defaults[k.slice('default.'.length)] = parseQueryScalar(raw)
  }
  return Object.keys(defaults).length ? defaults : undefined
}

function queryToFilter(query: LocationQuery): Record<string, string> | undefined {
  const filter: Record<string, string> = {}
  for (const [k, v] of Object.entries(query)) {
    if (!k.startsWith('filter.')) continue
    const raw = Array.isArray(v) ? v[0] : v
    if (typeof raw === 'string') filter[k.slice('filter.'.length)] = raw
  }
  return Object.keys(filter).length ? filter : undefined
}

const routeLayoutId = computed(() => {
  const raw = route?.query.layout
  const val = Array.isArray(raw) ? raw[0] : raw
  return typeof val === 'string' && /^[1-9]\d*$/.test(val) ? Number(val) : undefined
})

const routePortalTarget = computed<NavigationTarget | undefined>(() => {
  if (route?.name !== 'app-portal' || typeof route.params.id !== 'string') return undefined
  return { table: '', portal: route.params.id }
})

const routeReportTarget = computed<NavigationTarget | undefined>(() => {
  if (route?.name !== 'app-report' || typeof route.params.id !== 'string') return undefined
  const id = Number(route.params.id)
  if (!Number.isFinite(id) || id <= 0) return undefined
  return {
    kind: 'report',
    report_id: id,
    bound_template: route.query.template === '1',
    table: '',
  }
})

const routePageTarget = computed<NavigationTarget | undefined>(() => {
  if (route?.name !== 'app-page' || typeof route.params.key !== 'string') return undefined
  const key = normalizePageKey(decodeURIComponent(route.params.key))
  return {
    kind: 'page',
    page_key: key,
    props: queryToProps(route.query),
    table: key,
  }
})

const routeRecordView = computed(() => {
  if (route?.name !== 'app-record' || typeof route.params.table !== 'string') return undefined
  const table = route.params.table
  const rawId = typeof route.params.id === 'string' ? route.params.id : 'new'
  const id = rawId === 'new' ? null : Number.isFinite(Number(rawId)) ? Number(rawId) : null
  const tab = typeof route.query.tab === 'string' ? route.query.tab : undefined
  return {
    table,
    id,
    tab,
    defaults: queryToDefaults(route.query),
    label: menu.value.find((m) => m.table === table)?.label ?? table,
  }
})

function closeRouteRecord() {
  if (!router) return
  if (routeRecordView.value) {
    void router.push(
      `/app/${encodeURIComponent(currentAppKey.value)}/table/${encodeURIComponent(routeRecordView.value.table)}`,
    )
  } else {
    router.back()
  }
}

const containerScheduler = createContainerScheduler({
  navigate: (path) => (router ? router.push(path) : undefined),
  defaultAppKey: () => currentAppKey.value,
})
provide(containerHostKey, containerScheduler)
provide(studioShellContextKey, {
  user,
  environment,
  canEnterStudio,
  logout,
  switchToBusiness,
})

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
  await Promise.all([loadNavigation(), loadFavorites(), loadCapabilities()])
  if (signal.aborted) return
  if (router) {
    await router.isReady()
    if (!signal.aborted && route?.path === '/') {
      await router.replace('/app/home')
    }
  }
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
  capabilityReads.cancel()
  containerScheduler.clear()
  user.value = null
  capabilities.value = {}
  setUser(null)
  menu.value = []
  modules.value = []
  accordions.value = []
  homeTarget.value = undefined
  favorites.value = []
  localActive.value = ''
  metadataRecord.value = undefined
  localModule.value = undefined
  mobileMenu.value = false
  password.value = ''
}

function pushAppTable(modId: number | undefined, table: string) {
  if (!router) return
  const mod = modules.value.find((m) => m.id === modId) ?? modules.value[0]
  const key = mod ? appKeyForModule(mod) : String(modId ?? 'default')
  void router.push(`/app/${encodeURIComponent(key)}/table/${encodeURIComponent(table)}`)
}

function navigateFavorite(table: string) {
  setHome(false)
  localActive.value = table
  localModule.value =
    currentItem.value?.module ??
    menu.value.find((item) => item.table === table)?.module ??
    modules.value[0]?.id
  mobileMenu.value = false
  pushAppTable(localModule.value, table)
}

function navigate(item: MenuItem) {
  setHome(false)
  localActive.value = item.table
  localModule.value = item.module
  mobileMenu.value = false
  pushAppTable(item.module, item.table)
}

function changeModule(id: number) {
  actionTarget.value = undefined
  setHome(false)
  localModule.value = id
  mobileMenu.value = false
  selectLandingFor(id)
  if (router) {
    const mod = modules.value.find((m) => m.id === id)
    const key = mod ? appKeyForModule(mod) : String(id)
    void router.push(`/app/${encodeURIComponent(key)}`)
  }
}

function selectLandingFor(modId: number | undefined = module.value) {
  const selected = modules.value.find((m) => m.id === modId)
  // A home opened from a menu entry highlights that entry (home_menu).
  localActive.value =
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

function selectLanding() {
  selectLandingFor(module.value)
}

async function refreshPolicy() {
  if (!user.value) return
  try {
    await Promise.all([loadNavigation(), loadFavorites(), loadCapabilities()])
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
watch(
  () => route?.fullPath,
  () => {
    if (route?.name === 'app-subsystem') {
      actionTarget.value = undefined
      localModule.value = module.value
      selectLandingFor(module.value)
    }
  },
)

function openPageTarget(target: NavigationTarget) {
  const pageKey = normalizePageKey(target.page_key ?? '')
  setHome(false)
  // No menu entry is selected while the page is shown; choosing one returns to it.
  localActive.value = ''
  mobileMenu.value = false
  actionTarget.value = {
    target: { kind: 'page', page_key: pageKey, props: target.props ?? {}, table: pageKey },
    label:
      menu.value.find((m) => m.target?.kind === 'page' && m.target.page_key === pageKey)?.label ??
      pageKey,
    module: module.value,
    key: JSON.stringify([module.value, pageKey, target.props]),
  }
  if (router) {
    const query: Record<string, string> = {}
    for (const [k, v] of Object.entries(target.props ?? {})) {
      if (v !== undefined && v !== null) query[k] = String(v)
    }
    void router.push({
      path: `/app/${encodeURIComponent(currentAppKey.value)}/page/${encodeURIComponent(pageKey)}`,
      query,
    })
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
  if (item) {
    navigate(item)
    return
  }
  if (typeof detail === 'string') {
    if (detail.startsWith('/') && router) {
      void router.push(detail)
      return
    }
    const parsed = tryParseNavUrl(detail)
    if (parsed.ok) {
      if (router) {
        void router.push(toRouteLocation(parsed.target, currentAppKey.value))
      } else if (parsed.target.kind === 'page') {
        openPageTarget({
          kind: 'page',
          page_key: parsed.target.pageKey,
          props: parsed.target.props,
          table: parsed.target.pageKey,
        })
      }
    }
  }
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

function handleCommandNavigate(target: CommandPaletteTarget) {
  if (target.kind === 'home') {
    setHome(true)
    return
  }
  if (target.kind === 'module') {
    changeModule(target.moduleId)
    return
  }
  navigate(target.item)
}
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
  <template v-else>
    <RouterView v-if="isRouterActive && isStudioRoute" />
    <div v-else class="app-shell">
      <header class="topbar">
        <a
          class="brand shell-brand"
          href="/"
          aria-label="SKY-BOS 首页"
          @click.prevent="setHome(true)"
        >
          <span class="brand-mark">X</span>
          <span>
            SKY-BOS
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
          <a-button
            v-if="canEnterStudio"
            type="outline"
            size="small"
            class="studio-entry-btn"
            aria-label="进入 Studio"
            @click="enterStudio"
          >
            进入 Studio
          </a-button>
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
        <DataPage
          v-else-if="routeRecordView"
          :key="`${routeRecordView.table}:${routeRecordView.id ?? 'new'}`"
          :table="routeRecordView.table"
          :label="routeRecordView.label"
          :record="{ table: routeRecordView.table, id: routeRecordView.id }"
          :initial-tab="routeRecordView.tab"
          :default-values="routeRecordView.defaults"
          :embedded="true"
          @record-close="closeRouteRecord"
        />
        <ManagedNavigationPage
          v-else-if="routePortalTarget"
          :key="'portal:' + routePortalTarget.portal"
          :target="routePortalTarget"
          label="门户"
        />
        <ManagedNavigationPage
          v-else-if="routeReportTarget"
          :key="'report:' + routeReportTarget.report_id + ':' + routeReportTarget.bound_template"
          :target="routeReportTarget"
          label="统计报表"
        />
        <ManagedNavigationPage
          v-else-if="actionPage"
          :key="actionPage.key"
          :target="actionPage.target"
          :label="actionPage.label"
        />
        <ManagedNavigationPage
          v-else-if="routePageTarget"
          :key="'page:' + routePageTarget.page_key + JSON.stringify(routePageTarget.props)"
          :target="routePageTarget"
          :label="routePageTarget.page_key || ''"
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
          :initial-layout="routeLayoutId"
          :initial-filter="route ? queryToFilter(route.query) : undefined"
          :generic-list="!!routeLayoutId"
        />
        <component
          :is="activeView"
          v-else-if="route?.name === 'app-table' && active"
          :key="'route-table:' + active"
          :table="active"
          :label="active"
          :initial-layout="routeLayoutId"
          :initial-filter="route ? queryToFilter(route.query) : undefined"
          :generic-list="!!routeLayoutId"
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
    <ContainerHost :scheduler="containerScheduler" />
    <CommandPalette
      :modules="modules"
      :menu-items="menu"
      :can-studio="canEnterStudio"
      @navigate="handleCommandNavigate"
      @open-studio="enterStudio()"
    />
    <TaskTray />
  </template>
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
