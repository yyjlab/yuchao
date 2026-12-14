import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: {
    fs: {
      deny: [
        '.env', '.env.*', '*.{crt,pem}', '**/.git/**',
        '**/data/**', '**/backups/**', '*.sqlite{,-shm,-wal,-journal}',
      ],
    },
    proxy: { '/api': 'http://127.0.0.1:8080' },
  },
})
