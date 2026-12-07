import gopress from "gopress"
import { prop, column, pick, format, walk } from "fieldkit"

interface Item {
  name: string
  price: number
  stock: number
}

const app = gopress()
const items: Item[] = [
  { name: "pen", price: 3, stock: 10 },
  { name: "lamp", price: 25, stock: 0 },
]

app.get("/item/:i", (req, res) => {
  const it = items[Number(req.params.i)]
  const card = pick(it, "name", "price")
  res.json({ name: prop(it, "name"), total: prop(it, "price") * prop(it, "stock"), card: card })
})

app.get("/names", (req, res) => {
  const names: string[] = column(items, "name")
  res.json({ plain: format(names), dashed: format(names, " - "), loud: format(names, { sep: "+", upper: true }), prices: column(items, "price") })
})

app.get("/walk", (req, res) => {
  const row: Record<string, unknown> = { a: "x", b: 2, c: true }
  const out = walk(row, (key, value) => {
    if (typeof value === "string") {
      return key + ":" + value.toUpperCase()
    }
    if (typeof value === "number") {
      return key + ":" + (value + 1)
    }
    return key + (value === true ? ":yes" : ":no")
  })
  res.json({ out: out })
})

export default app
