import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [react()],
  root: './',
  server: {
    port: 5173,
    // Loopback-only: CVE-2026-140097 / GHSA-p4f5-76q4-ffq7 allows RCE via a
    // network-exposed Vite dev server. Do not use host: true or --host 0.0.0.0.
    host: '127.0.0.1',
    proxy: {
      '/api': {
        target: 'http://localhost:3000',
        changeOrigin: true
      }
    }
  },
  preview: {
    host: '127.0.0.1'
  },
  build: {
    outDir: 'dist/client',
    rollupOptions: {
      output: {
        // Split React itself into its own chunk so browsers can cache it
        // separately from app/CopilotKit code that changes more often on
        // each deploy. Per-language syntax-highlighter chunks are already
        // split automatically by react-syntax-highlighter's own dynamic
        // imports - this only targets the vendor baseline.
        manualChunks(id) {
          if (id.includes('node_modules/react') || id.includes('node_modules/react-dom')) {
            return 'vendor-react';
          }
        }
      }
    }
  },
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./client', import.meta.url))
    }
  }
})
