import gopress from "gopress"
import { isText, isNil, only, payload, first } from "checkkit"

interface Book {
  title: string
  year: number
}

const app = gopress()
const inbox: unknown[] = ["hola", 3, "chau", null, false]

function describe(v: unknown): string {
  if (isText(v)) {
    return "text " + v.toUpperCase()
  }
  return isNil(v) ? "nothing" : "other"
}

app.get("/inbox", (req, res) => {
  const lines: string[] = []
  for (const v of inbox) {
    lines.push(describe(v))
  }
  const texts = only(inbox, (v): v is string => isText(v))
  res.json({ lines, texts: texts.map((t) => t.length), count: texts.length })
})

app.get("/payload", (req, res) => {
  const books: Book[] = [{ title: "Rayuela", year: 1963 }]
  const body = payload({ data: books })
  const top = first(books)
  res.json({ title: body[0].title, year: top.year + 1, plain: payload("x").length, n: first(7) * 2 })
})

export default app
