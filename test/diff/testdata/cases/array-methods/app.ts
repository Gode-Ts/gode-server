import gopress, { Router, Request, Response, NextFunction } from "gopress"

const app = gopress()

app.get("/evens", async (req: Request, res: Response) => {
  const nums = [1, 2, 3, 4]
  const evens = nums.filter((n) => n % 2 === 0).map((n) => n * 10)
  res.json({ evens })
})

export default app
