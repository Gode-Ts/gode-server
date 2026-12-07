import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()

app.get("/hello/:name", async (req: Request, res: Response) => {
  res.send(`Hola ${req.params.name}!`)
})

app.get("/users/:userId/notes/:noteId", async (req: Request, res: Response) => {
  res.json({ path: `${req.params.userId}/${req.params.noteId}` })
})

export default app
