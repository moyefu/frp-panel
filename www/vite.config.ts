import { execFileSync } from "node:child_process"
import path from "node:path"
import { fileURLToPath } from "node:url"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig, loadEnv } from "vite"
import { resolveBuildRepoUrl } from "./src/lib/repo-url.ts"

const projectDirectory = path.dirname(fileURLToPath(import.meta.url))

function readGitOriginUrl(): string | undefined {
  try {
    return execFileSync("git", ["remote", "get-url", "origin"], {
      cwd: projectDirectory,
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
    }).trim()
  } catch {
    return undefined
  }
}

export default defineConfig(({ mode }) => {
  const fileEnv = loadEnv(mode, process.cwd(), "")
  const buildRepoUrl = resolveBuildRepoUrl(
    { ...fileEnv, ...process.env },
    readGitOriginUrl()
  )
  return {
    plugins: [react(), tailwindcss()],
    define: {
      "import.meta.env.VITE_BUILD_REPO_URL": JSON.stringify(buildRepoUrl),
    },
    resolve: {
    dedupe: ["react", "react-dom"],
    alias: [
      { find: "@", replacement: path.resolve(projectDirectory, "./src") },
      {
        find: /^cn$/,
        replacement: path.resolve(projectDirectory, "./src/lib/utils.ts"),
      },
    ],
  },
  optimizeDeps: { exclude: ["monaco-editor"] },
  build: { outDir: "out" },
  server: {
    host: "0.0.0.0",
    allowedHosts: true,
    port: 9890,
    strictPort: true,
    fs: {
      allow: [
        projectDirectory,
        path.resolve(projectDirectory, "../node_modules"),
      ],
    },
    proxy: {
      "/api": {
        target: fileEnv.VITE_MASTER_URL || "http://127.0.0.1:9881",
        // 保留浏览器请求的 Host，供后端校验 WebSocket 的同源 Origin。
        changeOrigin: false,
        ws: true,
      },
    },
  },
}
})
