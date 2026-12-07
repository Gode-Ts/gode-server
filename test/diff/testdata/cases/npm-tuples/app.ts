import gopress from "gopress"
import { partition, toPairs, fromPairs, bounds } from "splitkit"

interface Book {
  title: string
  year: number
}

const app = gopress()
const books: Book[] = [
  { title: "Ficciones", year: 1944 },
  { title: "Rayuela", year: 1963 },
  { title: "Aleph", year: 1949 },
]

function decade(year: number): [string, number] {
  return [Math.floor(year / 10) * 10 + "s", year % 10]
}

app.get("/split", (req, res) => {
  const [old, recent] = partition(books, (b) => b.year < 1950)
  const [lo, hi] = bounds(books.map((b) => b.year))
  res.json({ old: old.map((b) => b.title), recent: recent.map((b) => b.title), span: hi - lo, pair: bounds([3, 1, 2]) })
})

app.get("/pairs", (req, res) => {
  const counts: Record<string, number> = { b: 2, a: 1 }
  const lines: string[] = []
  for (const [k, v] of toPairs(counts)) {
    lines.push(k + v)
  }
  const [label, digit] = decade(1963)
  res.json({ lines, back: fromPairs([["x", 1], ["y", 2]]), label, digit })
})

export default app
