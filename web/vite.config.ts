import { defineConfig } from 'vite'
import type { ProxyOptions } from 'vite'
import vue from '@vitejs/plugin-vue'

// The local Go helper serves /api/v1 on a loopback origin and is strict about
// the request authority: it rejects any Host it did not bind and any Origin it
// did not issue. The browser therefore talks to this dev/preview server on the
// same origin and the proxy rewrites Host and drops Origin for the helper.
//
// Bind both servers to 127.0.0.1. The proxy deliberately removes the browser's
// Origin/Referer before forwarding, so it must never be reachable from a LAN
// interface: loopback binding is what keeps that header rewrite local-only.
const helper = (process.env.CF_HELPER_URL ?? 'http://127.0.0.1:8090').replace(/\/+$/, '')

const apiProxy: Record<string, ProxyOptions> = {
  '/api/v1': {
    target: helper,
    changeOrigin: true,
    ws: false,
    configure(server) {
      server.on('proxyReq', (request) => {
        request.removeHeader('origin')
        request.removeHeader('referer')
        // The helper accepts only "same-origin" (or no header) for browser
        // requests. The proxy hop is same-origin by construction; make that
        // explicit instead of forwarding an alias-dependent browser value.
        request.setHeader('sec-fetch-site', 'same-origin')
      })
    }
  }
}

export default defineConfig({
  // Relative asset URLs let the built bundle be served from any path.
  base: './',
  plugins: [vue()],
  server: {
    host: '127.0.0.1',
    port: 5173,
    strictPort: false,
    proxy: apiProxy
  },
  preview: {
    host: '127.0.0.1',
    port: 4173,
    strictPort: false,
    proxy: apiProxy
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
    target: 'es2022',
    reportCompressedSize: false
  }
})
