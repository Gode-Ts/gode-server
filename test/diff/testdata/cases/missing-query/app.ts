import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()

app.get("/search", async (req: Request, res: Response) => {
  const q = req.query.q
  if (q === "") {
    return res.status(400).json({ error: "missing q" })
  }
  res.json({ q })
})

app.get("/gone", async (req: Request, res: Response) => {
  res.sendStatus(410)
})

app.get("/old", async (req: Request, res: Response) => {
  res.redirect(301, "/new")
})

export default app
