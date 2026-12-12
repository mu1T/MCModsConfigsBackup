import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import fs from 'fs'
import path from 'path'

export default defineConfig({
  plugins: [
    vue(),
    {
      name: 'preserve-dist-gitkeep',
      closeBundle() {
        const distDir = path.resolve(__dirname, 'dist')
        if (fs.existsSync(distDir)) {
          fs.writeFileSync(path.join(distDir, '.gitkeep'), '')
        }
      },
    },
  ],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})
