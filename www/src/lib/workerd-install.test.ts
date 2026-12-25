import assert from "node:assert/strict"
import { test } from "node:test"
import {
  DEFAULT_WORKERD_LINUX_AMD64_URL,
  DEFAULT_WORKERD_LINUX_ARM64_URL,
  detectWorkerdArch,
  isDirectGithubUrl,
  resolveWorkerdInstallUrl,
} from "./workerd-install"

test("detectWorkerdArch normalizes runtime arch and platform strings", () => {
  assert.equal(detectWorkerdArch("amd64"), "amd64")
  assert.equal(detectWorkerdArch("x86_64"), "amd64")
  assert.equal(detectWorkerdArch("arm64"), "arm64")
  assert.equal(detectWorkerdArch("aarch64"), "arm64")
  assert.equal(detectWorkerdArch(undefined, "linux/amd64"), "amd64")
  assert.equal(detectWorkerdArch(undefined, "linux/arm64"), "arm64")
  assert.equal(detectWorkerdArch("mips", "linux/mips"), undefined)
})

test("isDirectGithubUrl recognizes only direct GitHub hosts", () => {
  assert.equal(isDirectGithubUrl(DEFAULT_WORKERD_LINUX_AMD64_URL), true)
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

test("resolveWorkerdInstallUrl handles empty URL with proxy and arch", () => {
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "",
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn",
      arch: "amd64",
    }),
    `https://githubdown.moyefu.cn/${DEFAULT_WORKERD_LINUX_AMD64_URL}`
  )
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "   ",
      useGithubProxy: true,
      githubProxy: "https://ghfast.top/",
      arch: "arm64",
    }),
    `https://ghfast.top/${DEFAULT_WORKERD_LINUX_ARM64_URL}`
  )
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "",
      useGithubProxy: false,
      githubProxy: "https://githubdown.moyefu.cn/",
      arch: "amd64",
    }),
    DEFAULT_WORKERD_LINUX_AMD64_URL
  )
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: "",
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn/",
      arch: undefined,
    }),
    ""
  )
})

test("resolveWorkerdInstallUrl wraps raw GitHub URL and avoids double-proxying", () => {
  const customRaw =
    "https://github.com/cloudflare/workerd/releases/download/v1.20260101.0/workerd-linux-64.gz"
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: `  ${customRaw}  `,
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn/",
      arch: "amd64",
    }),
    `https://githubdown.moyefu.cn/${customRaw}`
  )
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: customRaw,
      useGithubProxy: false,
      githubProxy: "https://githubdown.moyefu.cn/",
      arch: "amd64",
    }),
    customRaw
  )

  const alreadyProxied = `https://githubdown.moyefu.cn/${customRaw}`
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: alreadyProxied,
      useGithubProxy: true,
      githubProxy: "https://ghfast.top/",
      arch: "amd64",
    }),
    alreadyProxied
  )

  const privateMirror = "https://mirror.example.com/workerd-linux-64.gz"
  assert.equal(
    resolveWorkerdInstallUrl({
      customUrl: privateMirror,
      useGithubProxy: true,
      githubProxy: "https://githubdown.moyefu.cn/",
      arch: "amd64",
    }),
    privateMirror
  )
})
