FROM node:18-bookworm-slim AS deps
WORKDIR /app
COPY package*.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --fund=false

FROM node:18-bookworm-slim AS builder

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
RUN npm run build

FROM node:18-bookworm-slim AS runner

# 设置时区
ENV TZ=Asia/Shanghai

# 设置环境变量
ENV NODE_ENV=production

# 创建应用用户
RUN groupadd --gid 1001 appuser && \
    useradd --uid 1001 --gid appuser --create-home --shell /usr/sbin/nologin appuser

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
    CMD node -e "fetch('http://localhost:3001').then((response) => { if (!response.ok) process.exit(1); }).catch(() => process.exit(1));"

# 启动应用
CMD ["npm", "start"]
