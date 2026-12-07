import gopress from "gopress"
import { isText, keep, each, slug, pick } from "checks"

const app = gopress()

function score(s: string): number {
  return s.length * 10
}

function isLong(s: string): boolean {
  return s.length > 3
}

app.get("/names", (req, res) => {
  const raw: unknown[] = ["Ada Lovelace", 7, "Alan Turing", false]
  const names = keep(raw, isText)
  res.json({ slugs: each(names, slug), firsts: each(["xyz", "abc"], pick), scores: names.map(score), long: names.filter(isLong).length })
})

export default app
