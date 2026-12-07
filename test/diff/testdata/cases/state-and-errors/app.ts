import gopress, { Request, Response, NextFunction } from "gopress"

type Item = { id: number, name: string, tags: string[] }

const app = gopress()
const items: Item[] = []
let nextId = 1

async function findItem(id: number): Promise<Item> {
  const item = items.find((it) => it.id === id)
  if (!item) {
    throw new Error("item " + id + " not found")
  }
  return item
}

app.post("/items", async (req: Request, res: Response) => {
  const name = req.query.name ?? "unnamed"
  const item: Item = { id: nextId, name, tags: name.split("-") }
  nextId++
  items.push(item)
  res.status(201).json(item)
})

app.get("/items", async (req: Request, res: Response) => {
  const prefix = req.query.prefix ?? ""
  const found = items.filter((it) => it.name.startsWith(prefix)).map((it) => it.name)
  res.json({ count: found.length, names: found, ratio: found.length / 3 })
})

app.get("/items/:id", async (req: Request, res: Response) => {
  const item = await findItem(Number(req.params.id))
  res.json({ item, upper: item.name.toUpperCase(), size: item.name.length })
})

app.use((err: Error, req: Request, res: Response, next: NextFunction) => {
  res.status(404).json({ error: err.message })
})

export default app
