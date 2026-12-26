import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// The API serves the result.
export default defineConfig({
  plugins: [react()],
  build: { outDir: '../internal/webapp/catalogue', emptyOutDir: true },
  server: { proxy: { '/delar/api': 'http://localhost:8080' } },
});
