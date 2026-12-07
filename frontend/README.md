# Frontend (R5): micro frontends em React com Module Federation

```
shell/        aplicação anfitriã: login, sessão, carrinho (Zustand), consultas SPARQL, reputação
mf-catalog/   micro frontend do catálogo unificado (expõe ./Catalog)
mf-orders/    micro frontend do carrinho, encomendas e avaliação de fornecedores (expõe ./Orders)
```

## Como funciona

- Cada aplicação é independente (o seu `package.json`, o seu build, o seu contentor) e compila com **Vite**;
  a federação usa `@originjs/vite-plugin-federation`.
- O **shell** carrega os dois micro frontends em tempo de execução (`remoteEntry.js`) e partilha com eles uma única
  cópia do React.
- O shell é o **único ponto de entrada**: serve a aplicação e encaminha `/api/*` para o gateway, `/mf-catalog/*` e
  `/mf-orders/*` para os micro frontends. O browser fala com uma só origem (sem CORS) e só a porta do shell é publicada.
- **Estado**: sessão e carrinho vivem no shell (Zustand) e chegam aos micro frontends por *props*, tal como um
  cliente da API (`api.get/post`) que junta o token. Os micro frontends nunca veem o token.
- **Autenticação**: o token JWT fica só em memória. Não há `localStorage` nem `sessionStorage`; recarregar a página
  obriga a entrar outra vez. Se a API responder 401 a um pedido autenticado, o shell termina a sessão.
- Cada micro frontend está isolado numa `RemoteBoundary`: se um falhar a carregar, o resto continua a funcionar.
- Os estilos comuns estão no shell (`styles.css`); os micro frontends usam as suas classes.

## Comandos (em cada pasta)

```powershell
npm ci
npm test            # testes de componentes (Vitest + Testing Library)
npm run typecheck
npm run build       # compila para dist/
npm run preview     # serve o build (o shell precisa dos dois micro frontends a correr)
```

Em Docker tudo arranca com `docker compose up --build`; a interface fica em http://localhost:5173.
