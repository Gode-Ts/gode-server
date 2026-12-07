import gopress from "gopress"
import { slugify, isEmail, parseTags, lookup, ids } from "textkit"

const app = gopress()

app.get("/slug/:text", (req, res) => {
  const sep = req.query.sep ?? "-"
  res.json({ slug: slugify(req.params.text, { separator: sep }), plain: slugify(req.params.text) })
})

app.get("/email/:addr", (req, res) => {
  res.json({ addr: req.params.addr, valid: isEmail(req.params.addr) })
})

app.get("/tags", (req, res) => {
  try {
    const tags = parseTags(req.query.list ?? "")
    let total = 0
    for (const t of tags) {
      total += t.length
    }
    res.json({ tags: tags, total: total })
  } catch (err) {
    res.status(400).json({ error: err.message })
  }
})

app.get("/id", (req, res) => {
  res.send(ids.take("item"))
})

app.get("/define/:word", async (req, res) => {
  const entry = await lookup(req.params.word)
  if (entry === null) {
    res.status(404).json({ error: "unknown word" })
    return
  }
  res.json(entry)
})

export default app
