import { createRoot } from 'react-dom/client'

// Este micro frontend não corre sozinho: o shell carrega o componente Catalog (ver Catalog.tsx).
createRoot(document.getElementById('root')!).render(<p>mf-catalog: carregado pelo shell através do remoteEntry.js.</p>)
