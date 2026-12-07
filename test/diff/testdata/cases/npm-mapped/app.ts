import gopress from "gopress"
import { table } from "rowkit"

const app = gopress()
const rows: Record<string, string>[] = [
  { age: "31", city: "Rosario", name: "ana" },
  { age: "27", city: "Montevideo", name: "bo" },
]

app.get("/table/:style", (req, res) => {
  if (req.params.style === "plain") {
    res.json({ text: table(rows) })
    return
  }
  if (req.params.style === "sorted") {
    res.json({ text: table(rows, { sortColumns: true }) })
    return
  }
  const text = table(rows, {
    sortColumns: (a, b) => (a < b ? 1 : -1),
    format: {
      header: (info) => "# " + info.count + ": " + info.names.join(", "),
      row: (cells, i) => i + 1 + ". " + cells.join(" / "),
    },
  })
  res.json({ text: text })
})

export default app
