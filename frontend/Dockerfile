FROM node:24-bookworm-slim AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY index.html tsconfig.json vite.config.ts components.json ./
COPY src/ ./src/
COPY public/ ./public/
RUN npm run build

FROM node:24-bookworm-slim
ENV NODE_ENV=production FRONTEND_HOST=0.0.0.0 FRONTEND_PORT=4173
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev && npm cache clean --force
COPY --from=build /app/dist ./dist
COPY server/ ./server/
USER node
EXPOSE 4173
CMD ["node", "server/index.mjs"]
