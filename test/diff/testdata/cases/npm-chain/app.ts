import gopress from "gopress"
import { chain } from "chainkit"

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

app.get("/chain", (req, res) => {
  const old = chain(books).filter((b) => b.year < 1950).map("title").value()
  const first = chain(books).first().value()
  const years = chain(books).map((b) => b.year).size().value()
  res.json({ old, first: first !== undefined ? first.title : null, years, fields: chain(books).first().keys().value() })
})

export default app
