import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The build goes where the Go binary embeds it (internal/web). In
// development, `npm run dev` serves the client and passes API calls through
// to an `hhf serve` on its default port.
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: '../internal/web/dist',
    emptyOutDir: true,
    target: 'es2020',
  },
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:8127',
      '/guide.pdf': 'http://127.0.0.1:8127',
    },
  },
})
