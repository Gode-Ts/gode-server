import gopress from "gopress"
import { sortBy, countBy, every } from "listkit"
import type { Product } from "listkit"

const app = gopress()
const products: Product[] = [
  { name: "pen", price: 3, tag: "office" },
  { name: "lamp", price: 25, tag: "home" },
  { name: "mug", price: 8, tag: "home" },
]
let checks = 0

app.get("/sorted", (req, res) => {
  const desc = req.query.desc !== undefined
  const sorted = sortBy(products, (p) => desc ? -p.price : p.price)
  res.json({ names: sorted.map((p) => p.name), tags: countBy(products, (p) => p.tag) })
})

app.get("/check/:max", (req, res) => {
  const max = Number(req.params.max)
  try {
    const n = every(products, (p, i) => {
      checks++
      if (p.price > max) {
        throw new Error(p.name + " at " + i + " costs more than " + max)
      }
    })
    res.json({ ok: n, checks: checks })
  } catch (err) {
    res.status(422).json({ error: err.message, checks: checks })
  }
})

export default app
