import federation from '@originjs/vite-plugin-federation'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// Micro frontend do catálogo. Serve-se em /mf-catalog/ (o shell encaminha esse prefixo para aqui)
// e expõe o componente Catalog através do remoteEntry.js.
export default defineConfig({
  base: '/mf-catalog/',
  plugins: [
    react(),
    federation({
      name: 'mf_catalog',
      filename: 'remoteEntry.js',
      exposes: { './Catalog': './src/Catalog.tsx' },
      shared: ['react', 'react-dom'],
    }),
  ],
  build: { target: 'esnext', minify: false, cssCodeSplit: false },
  // O pedido chega do shell por proxy, com o nome do serviço no cabeçalho Host.
  preview: { port: 5174, strictPort: true, host: true, allowedHosts: ['localhost', '127.0.0.1', 'mf-catalog'] },
})
