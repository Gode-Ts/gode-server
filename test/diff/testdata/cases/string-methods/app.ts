import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()

app.get("/shout/:name", async (req: Request, res: Response) => {
  const name = req.params.name
  res.json({ upper: name.toUpperCase(), length: name.length })
})

export default app
