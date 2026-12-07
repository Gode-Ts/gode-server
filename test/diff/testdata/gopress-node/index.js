// Reference implementation of the gopress API (gopress/types/gopress.d.ts) on
// Node's http module. The differential tests run the same app.ts here and as a
// Go binary built by gode, then compare the responses. Where gopress documents
// a choice (default content types, 404 and 500 bodies) this file mirrors it, so
// every remaining difference comes from how the TypeScript itself was compiled.
import http from "node:http"
import fs from "node:fs"
import path from "node:path"

// Runtime placeholders: apps import these names, which are types only.
export const Request = undefined
export const Response = undefined
export const NextFunction = undefined

const NEXT_ROUTE = Symbol("next route")

const MIME = {
  json: "application/json",
  html: "text/html; charset=utf-8",
  txt: "text/plain; charset=utf-8",
  text: "text/plain; charset=utf-8",
  css: "text/css; charset=utf-8",
  js: "text/javascript; charset=utf-8",
}

function compilePattern(pattern) {
  return pattern.split("/").filter(Boolean)
}

function matchPattern(segments, pathname, prefix) {
  const parts = pathname.split("/").filter(Boolean)
  if (prefix) {
    if (parts.length < segments.length) return null
  } else if (parts.length !== segments.length) {
    return null
  }
  const params = {}
  for (let i = 0; i < segments.length; i++) {
    const seg = segments[i]
    if (seg.startsWith(":")) {
      params[seg.slice(1)] = decodeURIComponent(parts[i])
    } else if (seg !== parts[i]) {
      return null
    }
  }
  return { params, rest: "/" + parts.slice(segments.length).join("/") }
}

function isErrorHandler(fn) {
  return typeof fn === "function" && fn.length === 4
}

class RouterImpl {
  constructor() {
    this.layers = []
  }

  use(...args) {
    let prefix = "/"
    if (typeof args[0] === "string") prefix = args.shift()
    for (const handler of args) {
      this.layers.push({ kind: "use", segments: compilePattern(prefix), handler })
    }
    return this
  }

  route(pattern) {
    const chain = {}
    for (const method of ["all", "get", "post", "put", "patch", "delete", "options", "head"]) {
      chain[method] = (...handlers) => {
        this[method](pattern, ...handlers)
        return chain
      }
    }
    return chain
  }

  async dispatch(req, res, pathname, err) {
    for (const layer of this.layers) {
      if (res.writableEnded) return { handled: true }
      if (layer.kind === "use") {
        const match = matchPattern(layer.segments, pathname, true)
        if (!match) continue
        if (layer.handler instanceof RouterImpl) {
          const result = await layer.handler.dispatch(req, res, match.rest, err)
          err = result.err
          if (result.handled) return result
          continue
        }
        if (err !== undefined) {
          if (!isErrorHandler(layer.handler)) continue
          err = await runHandler(layer.handler, [err, req, res], err)
        } else {
          if (isErrorHandler(layer.handler)) continue
          err = await runHandler(layer.handler, [req, res])
        }
        if (err === NEXT_ROUTE) err = undefined
        if (res.writableEnded) return { handled: true }
        continue
      }
      if (err !== undefined) continue
      if (layer.method !== "ALL" && layer.method !== req.method) continue
      const match = matchPattern(layer.segments, pathname, false)
      if (!match) continue
      req.params = match.params
      for (const handler of layer.handlers) {
        const result = await runHandler(handler, [req, res])
        if (result === NEXT_ROUTE) break
        if (result !== undefined) {
          err = result
          break
        }
        if (res.writableEnded) return { handled: true }
        if (!res.calledNext) return { handled: true }
      }
    }
    return { handled: res.writableEnded, err }
  }
}

for (const method of ["all", "get", "post", "put", "patch", "delete", "options", "head"]) {
  RouterImpl.prototype[method] = function (pattern, ...handlers) {
    this.layers.push({ kind: "route", method: method.toUpperCase(), segments: compilePattern(pattern), handlers })
    return this
  }
}

// runHandler calls a handler and resolves to undefined when it finished or
// called next(), NEXT_ROUTE for next("route"), or the error it raised.
async function runHandler(handler, args, previousErr) {
  const res = args[args.length - 1]
  res.calledNext = false
  let nextValue
  const next = (value) => {
    res.calledNext = true
    nextValue = value === "route" ? NEXT_ROUTE : value
  }
  try {
    await handler(...args, next)
  } catch (error) {
    return error
  }
  if (previousErr !== undefined && !res.calledNext) return undefined
  return nextValue
}

class AppImpl extends RouterImpl {
  listen(port, host = "127.0.0.1") {
    const server = http.createServer(async (nodeReq, nodeRes) => {
      const url = new URL(nodeReq.url, "http://localhost")
      const req = await buildRequest(nodeReq, url)
      const res = buildResponse(nodeRes)
      const result = await this.dispatch(req, res, url.pathname, undefined)
      if (res.writableEnded) return
      if (result.err !== undefined) {
        const message = result.err instanceof Error ? result.err.message : String(result.err)
        nodeRes.writeHead(500, { "Content-Type": "text/plain; charset=utf-8", "X-Content-Type-Options": "nosniff" })
        nodeRes.end(message + "\n")
        return
      }
      if (result.handled) {
        // A handler returned without responding: net/http sends an empty 200.
        nodeRes.end()
        return
      }
      nodeRes.writeHead(404, { "Content-Type": "text/plain; charset=utf-8", "X-Content-Type-Options": "nosniff" })
      nodeRes.end("404 page not found\n")
    })
    return new Promise((resolve) => server.listen(port, host, () => resolve(server)))
  }
}

async function buildRequest(nodeReq, url) {
  const query = {}
  for (const [key, value] of url.searchParams) {
    if (!(key in query)) query[key] = value
  }
  const headers = {}
  for (const [key, value] of Object.entries(nodeReq.headers)) {
    headers[key.toLowerCase()] = Array.isArray(value) ? value[0] : value
  }
  const cookies = {}
  for (const part of (headers.cookie || "").split(";")) {
    const idx = part.indexOf("=")
    if (idx > 0) cookies[part.slice(0, idx).trim()] = part.slice(idx + 1).trim()
  }
  const chunks = []
  for await (const chunk of nodeReq) chunks.push(chunk)
  return {
    params: {},
    query,
    headers,
    cookies,
    body: {},
    rawBody: Buffer.concat(chunks).toString("utf8"),
    method: nodeReq.method,
    path: url.pathname,
  }
}

function buildResponse(nodeRes) {
  let status = 200
  let contentType = ""
  const res = {
    calledNext: false,
    get writableEnded() {
      return nodeRes.writableEnded
    },
    status(code) {
      status = code
      return res
    },
    type(value) {
      contentType = value.includes("/") ? value : MIME[value] || value
      return res
    },
    set(name, value) {
      nodeRes.setHeader(name, value)
      return res
    },
    cookie(name, value) {
      nodeRes.appendHeader("Set-Cookie", `${name}=${value}; Path=/`)
      return res
    },
    send(body) {
      if (!contentType) contentType = "text/plain"
      nodeRes.writeHead(status, { "Content-Type": contentType })
      nodeRes.end(String(body))
    },
    json(value) {
      if (!contentType) contentType = "application/json"
      nodeRes.writeHead(status, { "Content-Type": contentType })
      nodeRes.end(JSON.stringify(value))
    },
    redirect(a, b) {
      const code = typeof a === "number" ? a : 302
      const location = typeof a === "number" ? b : a
      nodeRes.setHeader("Location", location)
      res.status(code).send(http.STATUS_CODES[code] || String(code))
    },
    sendStatus(code) {
      res.status(code).send(http.STATUS_CODES[code] || String(code))
    },
  }
  return res
}

function gopress() {
  return new AppImpl()
}

gopress.json = () =>
  function jsonBody(req, res, next) {
    if ((req.headers["content-type"] || "").includes("application/json") && req.rawBody.trim() !== "") {
      req.body = JSON.parse(req.rawBody)
    }
    next()
  }

gopress.static = (root) =>
  function serveStatic(req, res, next) {
    const file = path.join(root, path.basename(req.path))
    if (!fs.existsSync(file) || fs.statSync(file).isDirectory()) return next()
    const ext = path.extname(file).slice(1)
    res.type(MIME[ext] || "application/octet-stream").send(fs.readFileSync(file))
  }

export function Router() {
  return new RouterImpl()
}

export default gopress
