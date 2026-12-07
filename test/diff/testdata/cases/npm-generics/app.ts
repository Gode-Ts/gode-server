import gopress from "gopress"
import { groupBy, sumBy, mapTo, head } from "collkit"

interface Order { id: number; customer: string; total: number }

const app = gopress()
const orders: Order[] = [
  { id: 1, customer: "ana", total: 30 },
  { id: 2, customer: "bo", total: 12.5 },
  { id: 3, customer: "ana", total: 7 },
]

app.get("/report", (req, res) => {
  const byCustomer = groupBy(orders, (o) => o.customer)
  const rows = mapTo(Object.keys(byCustomer), (name) => ({ name: name, spent: sumBy(byCustomer[name], (o) => o.total) }))
  const top = head(rows)
  res.json({ rows: rows, first: top !== undefined ? top.name : "", ids: mapTo(orders, (o) => "#" + o.id) })
})

app.get("/customer/:name", (req, res) => {
  const mine = groupBy(orders, (o) => o.customer)[req.params.name]
  if (mine === undefined) {
    res.status(404).json({ error: "no orders" })
    return
  }
  res.json({ count: mine.length, total: sumBy(mine, (o) => o.total) })
})

export default app
