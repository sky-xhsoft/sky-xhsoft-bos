import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
export default defineConfig({
  plugins: [vue()],
  // Worktrees share node_modules through a symlink; a separate cache keeps two dev servers
  // from re-optimizing each other's dependencies mid-run.
  cacheDir: process.env.VITE_CACHE_DIR ?? 'node_modules/.vite',
  // Both are imported by the lazy rich-text editor. Discovering the direct editor import
  // after opening an object changes the adapter's bundle and forces a full-page reload.
  optimizeDeps: { include: ['@wangeditor/editor', '@wangeditor/editor-for-vue'] },
  server: {
    host: process.env.WEB_HOST ?? '0.0.0.0',
    port: Number(process.env.WEB_PORT ?? 5180),
    strictPort: true,
    proxy: {
      '/api': `http://${process.env.XHSKY_ADDR ?? '127.0.0.1:' + (process.env.API_PORT ?? 8090)}`,
    },
  },
  build: {
    // P1: libraries in their own long-cached chunks; pages split by dynamic import.
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: 'vue', test: /node_modules[\\/](vue|@vue)[\\/]/ },
            { name: 'arco', test: /node_modules[\\/]@arco-design[\\/]/ },
            { name: 'ag-grid', test: /node_modules[\\/]ag-grid/ },
          ],
        },
      },
    },
  },
  test: {
    environment: 'jsdom',
    env: { TZ: 'Asia/Shanghai' },
    include: ['src/**/*.test.ts'],
    maxWorkers: 1,
  },
})
