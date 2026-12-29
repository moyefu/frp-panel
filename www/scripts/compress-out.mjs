import { readdirSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"
import { gzipSync } from "node:zlib"

const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const outDir = path.resolve(scriptDir, "../out")

function walk(dir) {
  const entries = readdirSync(dir, { withFileTypes: true })
  const files = []
  for (const entry of entries) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      files.push(...walk(full))
    } else if (entry.isFile()) {
      files.push(full)
    }
  }
  return files
}

let rawTotal = 0
let finalTotal = 0
let compressedCount = 0

for (const file of walk(outDir)) {
  if (file.endsWith(".gz")) {
    finalTotal += statSync(file).size
    continue
  }
  const raw = readFileSync(file)
  rawTotal += raw.length
  const gz = gzipSync(raw, { level: 9 })
  if (gz.length < raw.length) {
    writeFileSync(`${file}.gz`, gz)
    rmSync(file)
    finalTotal += gz.length
    compressedCount++
  } else {
    finalTotal += raw.length
  }
}

const toMB = (bytes) => (bytes / (1024 * 1024)).toFixed(2)
console.log(
  `Compressed ${compressedCount} files in www/out: ${toMB(rawTotal)} MB -> ${toMB(finalTotal)} MB (saved ${toMB(rawTotal - finalTotal)} MB)`
)
