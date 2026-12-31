# LINUX DO Credit 微应用

## 技术栈

- React 19 和 Vite 8
- Tailwind CSS 4、Radix UI 和 Lucide React
- Discourse Mini App SDK 0.4

## 快速开始

### 前置要求

- Node.js 24
- Corepack 和 pnpm 11.29.2

### 安装与运行

小程序独立维护 `mapp/pnpm-lock.yaml`。依赖版本覆盖和 Radix Scroll Area、Sonner 的样式补丁在 `mapp/pnpm-workspace.yaml` 中配置，补丁文件位于 `mapp/patches/`。

```bash
cd mapp
corepack pnpm install --frozen-lockfile
corepack pnpm dev
```

开发端口为 `5194`。Vite 默认将 API 请求代理到 `http://localhost:8000`，可通过 `CREDIT_PREVIEW_API` 修改。 [打开本地开发页面](http://127.0.0.1:5194/)

用与 Credit 网页登录时相同的主机名打开开发页面，即可复用网页登录会话。附带 `?order_no=<订单号>` 可打开收银台。

## 项目结构

- `src/` 包含应用入口、首页和收银台。
- `src/components/` 包含 UI 和业务组件。
- `src/lib/` 包含接口调用、宿主适配和工具函数。
- `manifest.json` 声明应用权限和 API 端点。
- `sdk/` 和 `scripts/` 分别存放平台 SDK 和构建脚本。

## 脚本

- `corepack pnpm dev` 启动开发服务器。
- `corepack pnpm build` 构建到 `dist/web/`。
- `corepack pnpm preview` 在端口 `4194` 预览构建产物。
- `corepack pnpm typecheck` 检查 TypeScript 类型。
- `corepack pnpm test` 运行测试。
- `corepack pnpm test:package` 验证构建后的 ZIP。

## 沙箱打包

将应用 ID 和 API 地址替换为沙箱实际值。版本默认取自 `manifest.json`，可用 `MINI_APP_VERSION` 覆盖。

```bash
MINI_APP_ID=YOUR_APP_ID \
MINI_APP_API_ORIGIN=https://sandbox.example.com \
MINI_APP_VERSION=0.1.0 \
corepack pnpm pack:app
```

上传生成的 `dist/package/app.zip`，在 Linux DO 沙箱验证平台登录、查单和付款。

沙箱后端需启用 `mapp.enabled`，并配置与包一致的 `mapp.app_id` 和 `mapp.public_origin`。反向代理需允许论坛来源对 `/api/v1/mapp/` 发起跨域请求，预检允许 `Authorization`、`Content-Type` 和 `X-Requested-With`。
