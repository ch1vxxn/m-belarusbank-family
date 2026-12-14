import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

const base = '/m-belarusbank-family/'

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  // GitHub Pages хостит проект по адресу /m-belarusbank-family/
  // (имя репозитория). Не меняем вручную пути в index.html —
  // base решает это на этапе сборки.
  base,
  server: {
    proxy: {
      [`${base}api`]: {
        target: process.env.FAMILY_PROXY_TARGET || 'http://127.0.0.1:8080',
        rewrite: (path) => path.slice(base.length - 1),
      },
    },
  },
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  build: {
    target: 'es2018',
  },
})
