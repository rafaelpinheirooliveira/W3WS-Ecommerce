import { createRoot } from 'react-dom/client'

// Este micro frontend não corre sozinho: o shell carrega o componente Orders (ver Orders.tsx).
createRoot(document.getElementById('root')!).render(<p>mf-orders: carregado pelo shell através do remoteEntry.js.</p>)
