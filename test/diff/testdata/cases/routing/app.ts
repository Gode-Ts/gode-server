import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()
const admin = Router()

function requireKey(req: Request, res: Response, next: NextFunction) {
  const key = req.headers["x-api-key"]
  if (key === undefined) {
    res.status(401).send("missing key")
    return
  }
  next()
}

admin.get("/stats", requireKey, (req: Request, res: Response) => {
  res.set("X-Admin", "yes").type("text/csv").send("a,b\n1,2")
})

app.get("/user/:id", (req: Request, res: Response, next: NextFunction) => {
  if (req.params.id === "me") {
    next("route")
    return
  }
  res.send(`user ${req.params.id} (${req.params.id.length} chars)`)
})

app.get("/user/:id", (req: Request, res: Response) => {
  res.send("it's you")
})

app.route("/thing")
  .get((req: Request, res: Response) => {
    res.json({ method: req.method, path: req.path })
  })
  .post((req: Request, res: Response) => {
    res.sendStatus(204)
  })

app.use("/admin", admin)

export default app
