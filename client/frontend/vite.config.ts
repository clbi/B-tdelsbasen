import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// "--mode web" builds the browser version, which the API serves. The path is auth.WebPath in Go.
export default defineConfig(({ mode }) => ({
  plugins: [react()],
  ...(mode === 'web'
    ? {
        base: '/stmarin/',
        build: { outDir: '../../internal/webapp/dist', emptyOutDir: true },
        server: { proxy: { '/stmarin/api': 'http://localhost:8080', '/stmarin/client': 'http://localhost:8080' } },
      }
    : {
        // For "vite dev" next to "go run .", which serves the rest.
        server: { proxy: { '/api': 'http://127.0.0.1:8090', '/client': 'http://127.0.0.1:8090' } },
      }),
}));
