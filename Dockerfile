# Stage 1: Verify Go Raft Core and Compile to WebAssembly
FROM golang:1.23-alpine AS go-wasm-builder
WORKDIR /app

COPY go.mod ./
COPY internal ./internal
COPY cmd ./cmd

RUN go vet ./cmd/cli/... ./internal/... && go test ./internal/...
RUN mkdir -p /app/public && \
    GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o /app/public/raft.wasm ./cmd/wasm && \
    cp "$(go env GOROOT)/misc/wasm/wasm_exec.js" /app/public/wasm_exec.js

# Stage 2: Build TypeScript + Tailwind CSS + Vite Bundle
FROM node:22-alpine AS web-builder
WORKDIR /app

COPY package.json package-lock.json ./
RUN npm ci

COPY index.html tsconfig.json vite.config.ts ./
COPY src ./src
COPY --from=go-wasm-builder /app/public ./public

RUN npx vite build

# Stage 3: Serve Static Wasm + Canvas Bundle via Nginx
FROM nginx:1.27-alpine AS runtime
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=web-builder /app/dist /usr/share/nginx/html

EXPOSE 80
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s \
  CMD wget -q -O /dev/null http://127.0.0.1/ || exit 1
