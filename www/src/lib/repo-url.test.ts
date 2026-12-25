import assert from "node:assert/strict"
import { test } from "node:test"
import {
  formatRepoSlug,
  normalizeRepoUrl,
  resolveBuildRepoUrl,
} from "./repo-url"

test("normalizeRepoUrl normalizes HTTPS, credentialed HTTPS, SCP SSH, and ssh:// URLs", () => {
  assert.equal(
    normalizeRepoUrl("https://github.com/moyefu/frp-panel.git"),
    "https://github.com/moyefu/frp-panel"
  )
  assert.equal(
    normalizeRepoUrl("https://user:token@github.com/VaalaCat/frp-panel.git?foo=1#bar"),
    "https://github.com/VaalaCat/frp-panel"
  )
  assert.equal(
    normalizeRepoUrl("git@github.com:moyefu/frp-panel.git"),
    "https://github.com/moyefu/frp-panel"
  )
  assert.equal(
    normalizeRepoUrl("ssh://git@github.com:22/moyefu/frp-panel.git"),
    "https://github.com/moyefu/frp-panel"
  )
  assert.equal(
    normalizeRepoUrl("ssh://git@git.example.com:2222/team/repo.git"),
    "https://git.example.com:2222/team/repo"
  )
  assert.equal(normalizeRepoUrl(""), "")
  assert.equal(normalizeRepoUrl("not a url"), "")
  assert.equal(normalizeRepoUrl("file:///tmp/repo"), "")
})

test("resolveBuildRepoUrl follows priority order without hardcoding a repo", () => {
  assert.equal(
    resolveBuildRepoUrl(
      {
        VITE_GITHUB_REPO_URL: "https://github.com/custom/override.git",
        GITHUB_REPOSITORY: "actions/repo",
      },
      "https://github.com/origin/repo.git"
    ),
    "https://github.com/custom/override"
  )

  assert.equal(
    resolveBuildRepoUrl(
      {
        GITHUB_REPO_URL: "https://github.com/env/repo/",
        GITHUB_REPOSITORY: "actions/repo",
      },
      "https://github.com/origin/repo.git"
    ),
    "https://github.com/env/repo"
  )

  assert.equal(
    resolveBuildRepoUrl(
      {
        GITHUB_REPOSITORY: "my-org/my-fork",
      },
      "https://github.com/origin/repo.git"
    ),
    "https://github.com/my-org/my-fork"
  )

  assert.equal(
    resolveBuildRepoUrl({
      GITHUB_SERVER_URL: "https://ghe.example.com/",
      GITHUB_REPOSITORY: "my-org/my-fork",
    }),
    "https://ghe.example.com/my-org/my-fork"
  )

  assert.equal(
    resolveBuildRepoUrl({}, "git@github.com:forker/frp-panel.git"),
    "https://github.com/forker/frp-panel"
  )

  assert.equal(resolveBuildRepoUrl({}), "")
})

test("formatRepoSlug extracts owner/repo from normalized URL", () => {
  assert.equal(formatRepoSlug("https://github.com/moyefu/frp-panel"), "moyefu/frp-panel")
  assert.equal(formatRepoSlug(""), "")
  assert.equal(formatRepoSlug("invalid"), "invalid")
})
