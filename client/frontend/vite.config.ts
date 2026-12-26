import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [react()],
  // For "vite dev" next to "go run .", which serves the rest.
  server: { proxy: { '/api': 'http://127.0.0.1:8090', '/client': 'http://127.0.0.1:8090' } },
});
