FROM node:22-alpine
WORKDIR /app
# O Vite escreve um ficheiro temporário ao lado do vite.config.ts quando arranca; por isso /app tem de
# pertencer ao utilizador sem privilégios, e tudo (instalação e build) corre já como esse utilizador.
RUN chown node:node /app
USER node
COPY --chown=node:node package.json package-lock.json ./
RUN npm ci
COPY --chown=node:node . .
RUN npm run build
ENV NODE_ENV=production
EXPOSE 5174
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=6 \
  CMD wget -qO- http://127.0.0.1:5174/mf-catalog/assets/remoteEntry.js >/dev/null || exit 1
CMD ["npm", "run", "preview"]
