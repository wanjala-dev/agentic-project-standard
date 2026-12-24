import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

/**
 * Development server: http://localhost:5173. Requests to /api go to the backend (API_PROXY_TARGET, default
 * http://localhost:8080), so the browser sees one origin, as it does behind the production proxy.
 */
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      '/api': { target: process.env['API_PROXY_TARGET'] ?? 'http://localhost:8080', changeOrigin: true },
    },
  },
  build: { outDir: 'dist' },
});
