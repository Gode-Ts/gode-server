# Building a local Gode workspace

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
