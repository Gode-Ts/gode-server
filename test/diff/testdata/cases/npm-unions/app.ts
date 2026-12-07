import gopress from "gopress"
import { render, scan, clean } from "cellkit"

const app = gopress()
const rows: Record<string, string>[] = [
  { city: "Rosario", name: "ana" },
  { city: "Montevideo", name: "bo" },
]

app.get("/render/:style", (req, res) => {
  if (req.params.style === "plain") {
    res.json({ text: render(rows) })
    return
  }
  const text = render(rows, {
    cell: (c) => {
      if (c.column === "city") {
        return false
      }
      return c.value.toUpperCase()
    },
  })
  res.json({ text: text })
})

app.get("/scan", (req, res) => {
  const words = ["uno", "dos", "tres", "cuatro", "cinco"]
  const out = scan(words, (x, i) => {
    if (i === 0) {
      return "skip"
    }
    if (x === "cuatro") {
      return "stop"
    }
    return x === "dos" ? 2 : undefined
  })
  res.json({ words: out })
})

app.get("/clean", (req, res) => {
  const obj: Record<string, string> = { a: "1", b: "2", c: "3" }
  const text = clean(obj, (key, value) => {
    if (key === "a") {
      return null
    }
    return key === "b" ? undefined : value
  })
  res.json({ text: text })
})

export default app
