FROM node:18-alpine AS deps
WORKDIR /app
COPY package*.json ./
RUN npm install

FROM node:18-alpine AS builder

# 设置工作目录
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .
ARG NEXT_PUBLIC_API_BASE_URL
ARG NEXT_PUBLIC_RAG_PUBLIC_BASE_URL
ARG NEXT_PUBLIC_MCP_PUBLIC_URL
ARG API_PROXY_TARGET
ENV NEXT_PUBLIC_API_BASE_URL=${NEXT_PUBLIC_API_BASE_URL:-/api}
ENV NEXT_PUBLIC_RAG_PUBLIC_BASE_URL=${NEXT_PUBLIC_RAG_PUBLIC_BASE_URL}
ENV NEXT_PUBLIC_MCP_PUBLIC_URL=${NEXT_PUBLIC_MCP_PUBLIC_URL}
ENV API_PROXY_TARGET=${API_PROXY_TARGET:-http://localhost:8899}
RUN apk add --no-cache libc6-compat && \
    npm cache clean --force && \
    npm install --no-save @next/swc-linux-x64-musl
RUN npm run build

FROM node:18-alpine AS runner
RUN apk add --no-cache curl

# 设置时区
ENV TZ=Asia/Shanghai

# 设置环境变量
ENV NODE_ENV=production

# 创建应用用户
RUN addgroup -g 1001 appuser && \
    adduser -D -u 1001 -G appuser appuser

# 设置工作目录
WORKDIR /app

# 只复制必要文件，并在复制时直接设置归属，避免额外 chown 扫描整个依赖目录
COPY --from=builder --chown=appuser:appuser /app/.next ./.next
COPY --from=builder --chown=appuser:appuser /app/node_modules ./node_modules
COPY --from=builder --chown=appuser:appuser /app/package*.json ./
COPY --from=builder --chown=appuser:appuser /app/public ./public

# 切换到非root用户
USER appuser

# 暴露端口
EXPOSE 3001

# 健康检查
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD curl -f http://localhost:3001 || exit 1

# 启动应用
CMD ["npm", "start"]
