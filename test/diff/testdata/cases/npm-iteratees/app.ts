import gopress from "gopress"
import { sortOn, sumOn } from "listkit"

interface Item {
  name: string
  price: number
}

const app = gopress()
const items: Item[] = [
  { name: "pen", price: 3 },
  { name: "lamp", price: 25 },
  { name: "mug", price: 8 },
]

function cost(it: Item): number {
  return it.price * 2
}

app.get("/sort/:by", (req, res) => {
  const by = req.params.by
  if (by === "fn") {
    res.json({ items: sortOn(items, (it) => -it.price) })
    return
  }
  res.json({ items: sortOn(items, by) })
})

app.get("/sum", (req, res) => {
  res.json({ byKey: sumOn(items, "price"), byFn: sumOn(items, (it) => it.price + 1), byName: sumOn(items, cost) })
})

export default app
