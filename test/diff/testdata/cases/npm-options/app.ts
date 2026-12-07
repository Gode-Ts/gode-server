import gopress from "gopress"
import { stringify } from "querykit"

const app = gopress()
let filtered = 0

app.get("/link/:name", (req, res) => {
  const params: Record<string, string> = { empty: "", lang: "es", name: req.params.name, page: "2" }
  const plain = stringify(params)
  const tidy = stringify(params, {
    prefix: true,
    sort: (a, b) => (a < b ? 1 : -1),
    filter: (k, v) => {
      filtered++
      return v !== ""
    },
    encode: (s) => s.replace(" ", "+"),
  })
  res.json({ plain: plain, tidy: tidy, semi: stringify(params, { delimiter: ";", sort: null }), filtered: filtered })
})

export default app
