import federation from '@originjs/vite-plugin-federation'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// Destinos (nomes dos serviços no Docker Compose; podem ser trocados por variáveis de ambiente).
const gateway = process.env.GATEWAY_URL ?? 'http://gateway:8080'
const catalog = process.env.MF_CATALOG_URL ?? 'http://mf-catalog:5174'
const orders = process.env.MF_ORDERS_URL ?? 'http://mf-orders:5175'

// O shell é o ÚNICO ponto de entrada do frontend: serve a aplicação e encaminha
//   /api/*        -> gateway (a API)
//   /mf-catalog/* -> micro frontend do catálogo
//   /mf-orders/*  -> micro frontend das encomendas
// Assim o browser só fala com uma origem (sem CORS) e só uma porta é publicada.
const proxy = {
  '/api': { target: gateway, changeOrigin: true },
  '/mf-catalog': { target: catalog, changeOrigin: true },
  '/mf-orders': { target: orders, changeOrigin: true },
}

export default defineConfig({
  plugins: [
    react(),
    federation({
      name: 'shell',
      remotes: {
        mf_catalog: '/mf-catalog/assets/remoteEntry.js',
        mf_orders: '/mf-orders/assets/remoteEntry.js',
      },
      shared: ['react', 'react-dom'], // uma só cópia do React para os três
    }),
  ],
  build: { target: 'esnext', minify: false, cssCodeSplit: false },
  preview: { port: 5173, strictPort: true, host: true, allowedHosts: ['localhost', '127.0.0.1'], proxy },
})
