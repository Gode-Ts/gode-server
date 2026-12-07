import gopress from "gopress"
import { paginate, Ring } from "stackkit"
import type { Page } from "stackkit"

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
const recent = new Ring<string>(2)

app.get("/books", (req, res) => {
  const page: Page<Book> = paginate(books, 2, 0)
  const rest = paginate(books, 2, 1)
  res.json({ titles: page.items.map((b) => b.title), total: page.total, next: page.next ?? -1, last: rest.items[0].year, more: rest.next === undefined })
})

app.get("/visit", (req, res) => {
  recent.add("a").add("b").add("c")
  const years = new Ring<number>(3)
  years.add(1944).add(1963)
  const latest = recent.latest()
  res.json({ recent: recent.toArray(), size: recent.size, latest: latest ?? "", lengths: recent.map((s) => s.length * 10).toArray(), decades: years.map((y) => Math.floor(y / 10) * 10).toArray() })
})

export default app
