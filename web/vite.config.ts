import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  server: {
    // During `make dev`, the page comes from Vite (port 5173, with instant reload on save)
    // and every /api call is passed through to the Go server.
    proxy: { '/api': 'http://localhost:8080' },
  },
  build: {
    outDir: 'dist', // embedded into the Go binary by web/embed.go
    emptyOutDir: true,
  },
});
