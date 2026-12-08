import { createApp } from 'vue'
import ArcoVue from '@arco-design/web-vue'
import '@arco-design/web-vue/dist/arco.css'
import App from './App.vue'
import { createAppRouter } from './router'
import './style.css'
import './density.css'
import './components/list/listStyles.css'

createApp(App).use(ArcoVue).use(createAppRouter()).mount('#app')
