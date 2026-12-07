import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()

app.use(gopress.json())

app.post("/echo", async (req: Request, res: Response) => {
  res.status(201).json({ got: req.body.text })
})

export default app
