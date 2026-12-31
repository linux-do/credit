# Linux Do Credit Frontend

Modern frontend application for the Linux Do Credit system.

[中文](./README_zh.md) | English

## Tech Stack

- **Framework**: [Next.js 16](https://nextjs.org/)
- **Styling**: [Tailwind CSS 4](https://tailwindcss.com/)
- **UI Components**: [Radix UI](https://www.radix-ui.com/)
- **Icons**: [Lucide React](https://lucide.dev/)
- **Package Manager**: [pnpm](https://pnpm.io/)

## Getting Started

### Prerequisites

- Node.js 24
- pnpm 11.29.2 (via mise or Corepack)

### Installation

Run these commands from `frontend/`. This directory has its own `pnpm-lock.yaml` and `pnpm-workspace.yaml`. Keep dependency overrides and install script permissions in the latter.

1. Install dependencies:
   ```bash
   corepack pnpm install --frozen-lockfile
   ```

2. Run the development server:
   ```bash
   corepack pnpm dev
   ```

   Open [http://localhost:3000](http://localhost:3000) (or the port shown in your terminal) with your browser to see the result.

## Project Structure

- `app/`: Next.js App Router pages and layouts
- `components/`: Reusable UI components
  - `ui/`: Base UI components (buttons, inputs, etc.)
  - `common/`: Shared business components
- `lib/`: Utility functions and service definitions
- `public/`: Static assets

## Scripts

- `corepack pnpm dev`: Start development server with Turbopack
- `corepack pnpm build`: Build the application for production
- `corepack pnpm start`: Start production server
- `corepack pnpm lint`: Run ESLint

Run `corepack pnpm exec eslint . --max-warnings 0 --no-inline-config` to check all files with inline overrides disabled.
