import assert from "node:assert/strict"
import { test } from "node:test"
import {
  DEFAULT_WORKERD_DARWIN_AMD64_URL,
  DEFAULT_WORKERD_DARWIN_ARM64_URL,
  DEFAULT_WORKERD_LINUX_AMD64_URL,
  DEFAULT_WORKERD_LINUX_ARM64_URL,
  DEFAULT_WORKERD_WINDOWS_AMD64_URL,
  defaultWorkerdUrlForPlatform,
  detectWorkerdArch,
  detectWorkerdOS,
  isDirectGithubUrl,
  resolveWorkerdInstallUrl,
} from "./workerd-install"

test("detectWorkerdOS normalizes runtime OS and platform strings", () => {
  assert.equal(detectWorkerdOS("linux"), "linux")
  assert.equal(detectWorkerdOS("Windows"), "windows")
  assert.equal(detectWorkerdOS("darwin"), "darwin")
  assert.equal(detectWorkerdOS("macOS"), "darwin")
  assert.equal(detectWorkerdOS(undefined, "windows/amd64"), "windows")
  assert.equal(detectWorkerdOS(undefined, "darwin/arm64"), "darwin")
  assert.equal(detectWorkerdOS("freebsd", "freebsd/amd64"), undefined)
})

test("detectWorkerdArch normalizes runtime arch and platform strings", () => {
  assert.equal(detectWorkerdArch("amd64"), "amd64")
  assert.equal(detectWorkerdArch("x86_64"), "amd64")
  assert.equal(detectWorkerdArch("arm64"), "arm64")
  assert.equal(detectWorkerdArch("aarch64"), "arm64")
  assert.equal(detectWorkerdArch(undefined, "linux/amd64"), "amd64")
  assert.equal(detectWorkerdArch(undefined, "windows/amd64"), "amd64")
  assert.equal(detectWorkerdArch(undefined, "linux/arm64"), "arm64")
  assert.equal(detectWorkerdArch("mips", "linux/mips"), undefined)
})

test("defaultWorkerdUrlForPlatform returns official URLs or undefined", () => {
  assert.equal(
    defaultWorkerdUrlForPlatform("linux", "amd64"),
    DEFAULT_WORKERD_LINUX_AMD64_URL
  )
  assert.equal(
    defaultWorkerdUrlForPlatform("linux", "arm64"),
    DEFAULT_WORKERD_LINUX_ARM64_URL
  )
  assert.equal(
    defaultWorkerdUrlForPlatform("windows", "amd64"),
    DEFAULT_WORKERD_WINDOWS_AMD64_URL
  )
  assert.equal(defaultWorkerdUrlForPlatform("windows", "arm64"), undefined)
  assert.equal(
    defaultWorkerdUrlForPlatform("darwin", "amd64"),
    DEFAULT_WORKERD_DARWIN_AMD64_URL
  )
  assert.equal(
    defaultWorkerdUrlForPlatform("darwin", "arm64"),
    DEFAULT_WORKERD_DARWIN_ARM64_URL
  )
  assert.equal(defaultWorkerdUrlForPlatform(undefined, "amd64"), undefined)
})

test("isDirectGithubUrl recognizes only direct GitHub hosts", () => {
  assert.equal(isDirectGithubUrl(DEFAULT_WORKERD_LINUX_AMD64_URL), true)
  assert.equal(isDirectGithubUrl(DEFAULT_WORKERD_WINDOWS_AMD64_URL), true)
  assert.equal(
    isDirectGithubUrl("https://raw.githubusercontent.com/org/repo/main/f"),
    true
  )
  assert.equal(
    isDirectGithubUrl(
      `https://githubdown.moyefu.cn/${DEFAULT_WORKERD_LINUX_AMD64_URL}`
    ),
    false
  )
  assert.equal(isDirectGithubUrl("https://mirror.example.com/workerd.gz"), false)
  assert.equal(isDirectGithubUrl("not-a-url"), false)
})

test("resolveWorkerdInstallUrl handles empty URL with proxy, os, and arch", () => {
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "",
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn",
      os: "linux",
      arch: "amd64",
    }),
    `https://githubdown.moyefu.cn/${DEFAULT_WORKERD_LINUX_AMD64_URL}`
  )
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "",
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn/",
      os: "windows",
      arch: "amd64",
    }),
    `https://githubdown.moyefu.cn/${DEFAULT_WORKERD_WINDOWS_AMD64_URL}`
  )
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "",
      useGithubProxy: false,
      githubProxy: "https://githubdown.moyefu.cn/",
      os: "windows",
      arch: "amd64",
    }),
    DEFAULT_WORKERD_WINDOWS_AMD64_URL
  )
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "   ",
      useGithubProxy: true,
      githubProxy: "https://gh-proxy.com/",
      os: "linux",
      arch: "arm64",
    }),
    `https://gh-proxy.com/${DEFAULT_WORKERD_LINUX_ARM64_URL}`
  )
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "",
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn/",
      os: "darwin",
      arch: "arm64",
    }),
    `https://githubdown.moyefu.cn/${DEFAULT_WORKERD_DARWIN_ARM64_URL}`
  )
  // Unsupported pair / missing OS must not fall back to Linux.
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "",
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn/",
      os: "windows",
      arch: "arm64",
    }),
    ""
  )
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "",
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn/",
      os: undefined,
      arch: "amd64",
    }),
    ""
  )
})

test("resolveWorkerdInstallUrl wraps raw GitHub URL and avoids double-proxying", () => {
  const customRaw =
    "https://github.com/cloudflare/workerd/releases/download/v1.20260101.0/workerd-windows-64.gz"
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: `  ${customRaw}  `,
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn/",
      os: "windows",
      arch: "amd64",
    }),
    `https://githubdown.moyefu.cn/${customRaw}`
  )
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: customRaw,
      useGithubProxy: false,
      githubProxy: "https://githubdown.moyefu.cn/",
      os: "windows",
      arch: "amd64",
    }),
    customRaw
  )

  const alreadyProxied = `https://githubdown.moyefu.cn/${customRaw}`
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: alreadyProxied,
      useGithubProxy: true,
      githubProxy: "https://gh-proxy.com/",
      os: "windows",
      arch: "amd64",
    }),
    alreadyProxied
  )

  const privateMirror = "https://mirror.example.com/workerd-windows-64.gz"
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: privateMirror,
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn/",
      os: "windows",
      arch: "amd64",
    }),
    privateMirror
  )
})
