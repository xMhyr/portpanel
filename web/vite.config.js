import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// Dev: PANEL=http://SERVER:PORT/PATH/ npm run dev  (proxies the API to a real panel)
const panel = process.env.PANEL || 'http://127.0.0.1:2087/'
const u = new URL(panel)

export default defineConfig({
  plugins: [vue()],
  base: './',
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
    assetsInlineLimit: 0,
    chunkSizeWarningLimit: 400,
  },
  server: {
    proxy: {
      '/api': {
        target: u.origin,
        changeOrigin: true,
        rewrite: (p) => u.pathname.replace(/\/$/, '') + p,
      },
    },
  },
})
