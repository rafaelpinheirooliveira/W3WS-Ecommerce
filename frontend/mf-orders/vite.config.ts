import federation from '@originjs/vite-plugin-federation'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// Micro frontend das encomendas: carrinho, encomendas, confirmação de entrega e avaliação dos
// fornecedores (que fica registada na blockchain). Serve-se em /mf-orders/.
export default defineConfig({
  base: '/mf-orders/',
  plugins: [
    react(),
    federation({
      name: 'mf_orders',
      filename: 'remoteEntry.js',
      exposes: { './Orders': './src/Orders.tsx' },
      shared: ['react', 'react-dom'],
    }),
  ],
  build: { target: 'esnext', minify: false, cssCodeSplit: false },
  preview: { port: 5175, strictPort: true, host: true, allowedHosts: ['localhost', '127.0.0.1', 'mf-orders'] },
})
