import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()
const api = Router()

api.get("/ping", async (req: Request, res: Response) => {
  res.json({ pong: true })
})

api.get("/items/:id", async (req: Request, res: Response) => {
  res.json({ id: req.params.id })
})

app.use("/api", api)

export default app
