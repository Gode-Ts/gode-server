import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()

app.get("/float", async (req: Request, res: Response) => {
  const total = 0.1 + 0.2
  res.json({ total })
})

export default app
