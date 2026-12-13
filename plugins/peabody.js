// peabody nudge: once per day, when a review is due, add one line to the
// prompt so the agent can offer the review before anything else.
import { execFileSync } from "node:child_process"
import { existsSync } from "node:fs"
import { homedir } from "node:os"
import { join } from "node:path"

const binary = () => {
  if (process.env.PEABODY_BIN) return process.env.PEABODY_BIN
  const installed = join(homedir(), ".local", "bin", "peabody")
  return existsSync(installed) ? installed : "peabody"
}

const due = () => {
  try {
    return execFileSync(binary(), ["nudge"], {
      encoding: "utf8",
      timeout: 2000,
      stdio: ["ignore", "pipe", "ignore"],
    }).trim()
  } catch {
    return ""
  }
}

let nudged = ""

export default {
  id: "peabody.nudge",
  async setup(ctx) {
    await ctx.session.hook("prompt", (event) => {
      const text = event.prompt.text ?? ""
      if (text.includes("[peabody]")) return
      const day = new Date().toLocaleDateString("en-CA")
      if (day === nudged) return
      nudged = day
      const line = due()
      if (!line) return
      event.prompt.text = `${text}

[peabody] ${line} If the user did not ask for something else, offer to review it now.`
    })
  },
}
