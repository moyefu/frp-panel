import assert from "node:assert/strict"
import { test } from "node:test"
import { AgentInfo } from "./pb/types_agent"
import { sortAgentsOnlineFirst } from "./agent-connection"

function makeAgent(
  id: string,
  opts: { online?: boolean; lastSeenAtMs?: bigint; hasConnection?: boolean } = {}
): AgentInfo {
  const hasConnection = opts.hasConnection ?? true
  return AgentInfo.create({
    agentId: id,
    name: id,
    lastSeenAtMs: opts.lastSeenAtMs ?? 0n,
    connection: hasConnection
      ? {
          online: !!opts.online,
        }
      : undefined,
  })
}

test("sortAgentsOnlineFirst places online first, offline next, waiting last stably", () => {
  const input = [
    makeAgent("waiting-1", { online: false, lastSeenAtMs: 0n }),
    makeAgent("offline-1", { online: false, lastSeenAtMs: 100n }),
    makeAgent("online-1", { online: true, lastSeenAtMs: 200n }),
    makeAgent("unknown-1", { hasConnection: false }),
    makeAgent("offline-2", { online: false, lastSeenAtMs: 300n }),
    makeAgent("online-2", { online: true, lastSeenAtMs: 50n }),
    makeAgent("waiting-2", { online: false, lastSeenAtMs: 0n }),
  ]
  const sorted = sortAgentsOnlineFirst(input)
  assert.deepEqual(
    sorted.map((a) => a.agentId),
    [
      "online-1",
      "online-2",
      "offline-1",
      "offline-2",
      "waiting-1",
      "unknown-1",
      "waiting-2",
    ]
  )
  // Does not mutate input order.
  assert.equal(input[0].agentId, "waiting-1")
})
