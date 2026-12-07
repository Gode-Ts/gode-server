import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()

app.get("/calc", async (req: Request, res: Response) => {
  res.json({ half: 7 / 2, grouped: (1 + 2) * 3, mixed: 10 / 4 + 1 })
})

export default app
