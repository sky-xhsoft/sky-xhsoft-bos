import { defineComponent } from 'vue'
import {
  createMemoryHistory,
  createRouter,
  createWebHistory,
  type Router,
  type RouterHistory,
  type RouteRecordRaw,
} from 'vue-router'
import { hasSession } from '../api'
import AppCenter from '../modules/studio/AppCenter.vue'
import AppOverview from '../modules/studio/AppOverview.vue'
import ExtensionsCatalog from '../modules/studio/ExtensionsCatalog.vue'
import FormWorkbench from '../modules/studio/FormWorkbench.vue'
import PublishWorkbench from '../modules/studio/PublishWorkbench.vue'
import RuntimeTrace from '../modules/studio/RuntimeTrace.vue'
import StudioLayout from '../modules/studio/StudioLayout.vue'

const BusinessRouteStub = defineComponent({
  name: 'BusinessRouteStub',
  render: () => null,
})

export const routes: RouteRecordRaw[] = [
  {
    path: '/',
    name: 'root',
    component: BusinessRouteStub,
  },
  {
    path: '/app',
    redirect: '/app/home',
  },
  {
    path: '/app/home',
    name: 'app-home',
    component: BusinessRouteStub,
  },
  {
    path: '/app/:appKey',
    name: 'app-subsystem',
    component: BusinessRouteStub,
  },
  {
    path: '/app/:appKey/table/:table',
    name: 'app-table',
    component: BusinessRouteStub,
  },
  {
    path: '/app/:appKey/portal/:id',
    name: 'app-portal',
    component: BusinessRouteStub,
  },
  {
    path: '/app/:appKey/report/:id',
    name: 'app-report',
    component: BusinessRouteStub,
  },
  {
    path: '/app/:appKey/record/:table/:id',
    name: 'app-record',
    component: BusinessRouteStub,
  },
  {
    path: '/app/:appKey/page/:key',
    name: 'app-page',
    component: BusinessRouteStub,
  },
  {
    path: '/studio',
    component: StudioLayout,
    redirect: '/studio/apps',
    children: [
      {
        path: 'apps',
        name: 'studio-apps',
        component: AppCenter,
      },
      {
        path: 'apps/:appKey',
        name: 'studio-app-overview',
        component: AppOverview,
      },
      {
        path: 'apps/:appKey/forms/:table',
        name: 'studio-form-workbench',
        component: FormWorkbench,
      },
      {
        path: 'publish',
        name: 'studio-publish',
        component: PublishWorkbench,
      },
      {
        path: 'extensions',
        name: 'studio-extensions',
        component: ExtensionsCatalog,
      },
      {
        path: 'trace',
        name: 'studio-trace',
        component: RuntimeTrace,
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'not-found',
    component: BusinessRouteStub,
  },
]

export interface AppRouterOptions {
  isAuthenticated?: () => boolean
}

/**
 * Create the application router. Defaults to HTML5 History (`createWebHistory()`),
 * and accepts `createMemoryHistory()` for Vitest suites.
 */
export function createAppRouter(
  history: RouterHistory = createWebHistory(),
  options: AppRouterOptions = {},
): Router {
  const isAuthenticated = options.isAuthenticated ?? hasSession
  const router = createRouter({
    history,
    routes,
  })

  router.beforeEach((to) => {
    if (to.path === '/' && isAuthenticated()) {
      return { path: '/app/home', replace: true }
    }
    if (to.name === 'not-found') {
      return { path: isAuthenticated() ? '/app/home' : '/', replace: true }
    }
    return true
  })

  return router
}

/** Convenience factory for Vitest using `createMemoryHistory`. */
export function createMemoryAppRouter(initialPath = '/', options: AppRouterOptions = {}): Router {
  const history = createMemoryHistory()
  if (initialPath && initialPath !== '/') {
    history.replace(initialPath)
  }
  return createAppRouter(history, options)
}
