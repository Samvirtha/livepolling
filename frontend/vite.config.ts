import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    host: true, // listen on LAN too, so phones/other devices can test
    proxy: {
      // Dev only: forward /api to the Go backend so VITE_API_URL can stay
      // empty (same-origin). SSE works through the proxy out of the box.
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
        secure: false,
      },
    },
  },
})
