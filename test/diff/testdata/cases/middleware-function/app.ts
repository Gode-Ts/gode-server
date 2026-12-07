import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()

function auth(req: Request, res: Response, next: NextFunction) {
  if (req.headers.authorization !== "secret") {
    return res.status(401).send("no")
  }
  next()
}

app.get("/me", auth, async (req: Request, res: Response) => {
  res.json({ ok: true })
})

export default app
