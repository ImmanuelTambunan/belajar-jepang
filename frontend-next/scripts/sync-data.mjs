// Copies the curriculum datasets from backend-go/data (the single source of truth)
// into src/data so the frontend can bundle them for offline mode.
// Runs automatically on `npm install`, `npm run dev` and `npm run build`.
// src/data is git-ignored: edit the JSON files in backend-go/data only.
import { copyFileSync, existsSync, mkdirSync, readdirSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const source = path.resolve(here, '../../backend-go/data')
const target = path.resolve(here, '../src/data')

if (!existsSync(source)) {
  if (existsSync(target)) {
    console.warn(`[sync-data] ${source} tidak ditemukan; memakai salinan yang sudah ada di src/data.`)
    process.exit(0)
  }
  console.error(`[sync-data] Dataset tidak ditemukan di ${source}.`)
  process.exit(1)
}

mkdirSync(target, { recursive: true })
const files = readdirSync(source).filter((f) => f.endsWith('.json'))
for (const file of files) {
  copyFileSync(path.join(source, file), path.join(target, file))
}
console.log(`[sync-data] ${files.length} dataset disalin dari backend-go/data ke src/data.`)
