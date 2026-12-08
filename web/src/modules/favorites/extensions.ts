import { defineAsyncComponent } from 'vue'
export const tableExtensions = {
  't-favorite-fields': defineAsyncComponent(() => import('./FavoriteFields.vue')),
  't-favorite-list': defineAsyncComponent(() => import('./FavoriteList.vue')),
}
