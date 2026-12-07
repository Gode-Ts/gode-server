import gopress from "gopress"
import { Cart, cart } from "cartkit"

const app = gopress()
const shared = new Cart("EUR")

app.get("/quote/:sku", (req, res) => {
  const qty = Number(req.query.qty ?? "1")
  try {
    const c = cart(req.query.currency).add(req.params.sku, qty, 9.99).add("ship", 1, 4.5)
    const off = req.query.off
    if (off !== undefined) {
      c.discount(Number(off))
    }
    res.json(c.summary())
  } catch (err) {
    res.status(400).json({ error: err.message })
  }
})

app.post("/shared/:sku", (req, res) => {
  shared.add(req.params.sku, 2, 3)
  res.json({ count: shared.count, total: shared.total(), currency: shared.currency })
})

export default app
