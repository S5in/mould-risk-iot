import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    // Also listen on the Wi-Fi network, so a phone can open the dashboard.
    host: true,
    // Forward API calls to the Go API, so the browser sees a single origin
    // and the API needs no CORS settings.
    proxy: {
      '/v1': 'http://localhost:8080',
      '/health': 'http://localhost:8080',
    },
  },
})