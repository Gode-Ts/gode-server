# Gode in a monorepo

A pnpm workspace (`pnpm-workspace.yaml`) or an npm/yarn one (`"workspaces"`
in the root package.json) needs no Gode manifest. Each app keeps its
`gode.json` and its package.json, and imports the workspace's packages by
name, as Node does:

```ts
import { createItem } from "@acme/domain"        // packages/domain
import type { ItemResponse } from "@acme/contracts"
```

godec compiles those packages with the app, as its own TypeScript, found
through the links pnpm makes in `node_modules`. So it does with packages of
another checkout the app links (`"@zentra-os/core":
"link:../zentra/packages/core"`, or `file:`): whatever `node_modules` links
to outside a `node_modules` is source at hand. npm packages installed into
`node_modules` stay JavaScript, bundled from the node_modules of the
package that imports them.

`gode dev` at the workspace root runs every app that has a `gode.json`, each
on its own port, their output prefixed with the app's directory:

```
$ gode dev --host 0.0.0.0
gode dev: apps/api
gode dev: apps/web
[apps/api] gode dev serving 0.0.0.0:8081 via http://127.0.0.1:45199
[apps/web] gode dev serving 0.0.0.0:8080 via http://127.0.0.1:38303
```

`--host` applies to every app; ports come from each `gode.json`. In an app,
`gode dev` watches its sources, its `gode.json` and package.json, and the
packages it compiles with it, of the workspace or linked from another
checkout, directly or through one another, so a change in
`packages/domain` or in a linked `@zentra-os/core` rebuilds every app that
uses it. A build that
fails prints the problems as `file:line:column CODE severity: message` in
the package's own file and keeps serving the last version that built.
Each app runs in its own directory, as under pnpm or turbo: `public/` and
relative paths (a SQLite file, `process.cwd()`) are the app's.
Ctrl+C stops every app and its worker.

# Building a local Gode workspace with a manifest

Declare packages in `gode.workspace.json` at the workspace root. Paths in
`dir` are relative to the manifest. Paths in `config` and `entry` are
relative to the package directory. Declare local dependencies in `dependsOn`.

```json
{
  "packages": [
    {"name": "contracts", "dir": "packages/contracts", "entry": "src"},
    {"name": "api", "dir": "apps/api", "config": "gode.json", "dependsOn": ["contracts"]},
    {"name": "ui", "dir": "apps/ui", "config": "gode.json", "dependsOn": ["contracts"]}
  ]
}
```

`gode workspace build` validates the complete graph, then runs the packages
in dependency order. With `config`, it invokes the ordinary Gode application
builder. With `entry`, it invokes `godec compile` and emits Go into
`.gode/lib`. With just `dir`, the node records inputs consumed by its
dependents, such as a JavaScript package installed with pnpm. The workspace mounts declared native source
dependencies in the consumer's compilation tree at `@/workspace/<name>`.
For example, an API using the library above imports an export from
`@/workspace/contracts` (for an index.ts entry) or its module subpath. The
compiler processes those sources as part of the consumer. npm dependencies
continue to use the application's package resolution and lockfile. A successful
workspace build disposes of its temporary application wrapper.

Use `--plan` to inspect the order. To rebuild a changed package and every
consumer, use `--changed NAME` or `--changed-file PATH` for a changed or
deleted file relative to the manifest. Both flags are repeatable. An input
outside all package directories, such as the root lockfile, selects a full
build. With no change filter every package is selected. Use an unfiltered
build for a new checkout. Pin the compiler with `--compiler /path/to/godec`.

Missing dependencies and cycles fail before compilation. The ordering and
selection operate on the dependency edges declared in the manifest.
