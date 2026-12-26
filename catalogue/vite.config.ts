import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// The API serves the result. The path is cataloguePath in Go.
export default defineConfig({
  plugins: [react()],
  base: '/delar/',
  build: { outDir: '../internal/webapp/catalogue', emptyOutDir: true },
  server: { proxy: { '/delar/api': 'http://localhost:8080' } },
});
