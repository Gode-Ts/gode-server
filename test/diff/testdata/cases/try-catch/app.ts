import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()

app.get("/parse", async (req: Request, res: Response) => {
  try {
    res.json({ n: parseInt(req.query.n ?? "") })
  } catch (e) {
    res.status(400).send("bad")
  }
})

export default app
