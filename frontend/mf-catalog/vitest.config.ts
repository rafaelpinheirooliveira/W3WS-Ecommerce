import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// Sem o plugin de federação: os testes de componentes não precisam dele.
export default defineConfig({
  plugins: [react()],
  test: { environment: 'jsdom', globals: true, setupFiles: ['./src/setupTests.ts'] },
})
