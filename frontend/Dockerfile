# ---- base stage ----
FROM node:24-alpine AS base

ENV PNPM_HOME="/pnpm"
ENV PATH="$PNPM_HOME:$PATH"

WORKDIR /app
COPY package.json ./
# 构建和运行阶段都使用 packageManager 指定的 pnpm 版本和校验值。
RUN corepack enable && corepack install

# ---- build stage ----
FROM base AS builder

COPY pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile

ENV NODE_ENV=production
ENV NEXT_PUBLIC_LINUX_DO_CREDIT_BACKEND_URL=https://build-placeholder.invalid
ENV LINUX_DO_CREDIT_SESSION_COOKIE_NAME=__LINUX_DO_CREDIT_SESSION_COOKIE_NAME__
ENV LINUX_DO_CREDIT_RATE_LIMIT_ENABLED=__LINUX_DO_CREDIT_RATE_LIMIT_ENABLED__
ENV LINUX_DO_CREDIT_BACKEND_URL=https://build-placeholder-2.invalid

ARG VERSION=""
ARG BUILD_DATE=""

COPY . .

RUN if [ -n "$VERSION" ] || [ -n "$BUILD_DATE" ]; then \
  VERSION="$VERSION" BUILD_DATE="$BUILD_DATE" node -e "const fs = require('fs'); const pkg = require('./package.json'); const version = process.env.VERSION; const buildDate = process.env.BUILD_DATE; if (version) pkg.version = version; if (buildDate) pkg.buildDate = buildDate; fs.writeFileSync('./package.json', JSON.stringify(pkg, null, 2) + '\\n')"; \
fi

RUN pnpm build

RUN grep -rl \
    -e "https://build-placeholder.invalid" \
    -e "https://build-placeholder-2.invalid" \
    -e "__LINUX_DO_CREDIT_SESSION_COOKIE_NAME__" \
    -e "__LINUX_DO_CREDIT_RATE_LIMIT_ENABLED__" \
    /app/.next > /app/.replace.files

# ---- runner stage ----
FROM base AS runner

COPY --from=builder /app .

EXPOSE 3000

ENTRYPOINT ["./entrypoint.sh"]
CMD ["pnpm", "start"]
