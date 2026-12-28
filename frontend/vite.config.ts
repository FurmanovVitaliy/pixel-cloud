import { existsSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// The gateway and the dev server share the mkcert certificate of the repository (tls/).
// The browser talks to the dev server only; it proxies the API to the gateway, so both
// look like one origin and the gateway's cookies (set for host 127.0.0.1) reach every
// request.
const tlsDir = resolve(import.meta.dirname, '../tls')
const https = existsSync(`${tlsDir}/cert.pem`)
  ? { cert: readFileSync(`${tlsDir}/cert.pem`), key: readFileSync(`${tlsDir}/key.pem`) }
  : undefined

const gateway = process.env.PIXEL_GATEWAY ?? 'https://127.0.0.1:8000'
const toGateway = { target: gateway, changeOrigin: false, secure: false }

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // Layers import each other through one root: @/shared/ui, @/entities/game (.agents/services/frontend.md).
  resolve: { alias: { '@': resolve(import.meta.dirname, 'src') } },
  build: {
    // Compress the shared control styles together and load them before a route transition.
    cssCodeSplit: false,
    // Keep even small font subsets out of the stylesheet so unicode-range can skip them.
    assetsInlineLimit: (file) => (file.endsWith('.woff2') ? false : undefined),
    rolldownOptions: {
      output: {
        codeSplitting: {
          // Leave the initial page alone. Combine shared dependencies of lazy routes
          // so a form does not need a separate request for every small helper.
          groups: [
            { name: 'initial', tags: ['$initial'], priority: 10 },
            { name: 'shared', minShareCount: 2, priority: 6 },
            // Both are idle-prefetched and share the settings panel. Keep unrelated routes separate.
            { name: 'collection', test: /[/\\]pages[/\\](library|account)[/\\]/, priority: 5 },
          ],
        },
      },
    },
  },
  server: {
    host: '127.0.0.1',
    port: 3000,
    strictPort: true,
    https,
    proxy: {
      '/auth': toGateway,
      '/games': toGateway,
      '/play': { ...toGateway, ws: true },
    },
  },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.{ts,tsx}'],
    setupFiles: ['src/shared/test/setup.ts'],
    // The token guards (app/guards) read the text of the site's stylesheets, and pageStyles.test.ts that of
    // all; every other CSS stays empty.
    css: { include: [/src\/app\/styles\/.*\.css/, /\.css\?raw&rules$/] },
  },
})
