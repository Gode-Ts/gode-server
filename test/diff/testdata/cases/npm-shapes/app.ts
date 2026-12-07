import gopress from "gopress"
import { where, patch, box } from "shapekit"

interface Book {
  title: string
  year: number
  tags: string[]
}

const app = gopress()
const books: Book[] = [
  { title: "Ficciones", year: 1944, tags: ["cuentos"] },
  { title: "Rayuela", year: 1963, tags: ["novela"] },
  { title: "Aleph", year: 1949, tags: ["cuentos"] },
]

app.get("/where", (req, res) => {
  res.json({
    byYear: where(books, { year: 1963 }).map((b) => b.title),
    byTitle: where(books, { title: "Aleph" }).length,
    byFn: where(books, (b) => b.year < 1950).map((b) => b.title),
  })
})

app.get("/patch", (req, res) => {
  const b = patch(books[0], { year: 1956 })
  res.json({ title: b.title, year: b.year, original: books[0].year, amount: box(3).amount + 1, label: box("x").label })
})

export default app
