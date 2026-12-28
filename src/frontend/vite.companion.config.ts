import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import path from 'path'
import { defineConfig } from 'vite'

export default defineConfig({
  root: path.resolve(__dirname, 'companion'),
  publicDir: path.resolve(__dirname, 'public'),
  plugins: [vue(), tailwindcss()],
  build: {
    outDir: path.resolve(__dirname, '../backend/cmd/companion/ui/dist'),
    emptyOutDir: true,
  },
})
