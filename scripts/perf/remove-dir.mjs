import fs from 'node:fs'
import { setTimeout as sleep } from 'node:timers/promises'

// Removes a folder a program may still write to for a moment after it ended
// (WebView2, Chrome). It never throws: true once the folder is gone.
export async function removeDir(dir, tries = 15, waitMs = 1000) {
  for (let i = 0; i < tries && fs.existsSync(dir); i++) {
    if (i) await sleep(waitMs)
    try {
      fs.rmSync(dir, { recursive: true, force: true })
    } catch {}
  }
  return !fs.existsSync(dir)
}
