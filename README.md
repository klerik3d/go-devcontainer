# go-devcontainer

A lossless Go parser for `devcontainer.json` files, as defined by the
[Dev Container specification](https://containers.dev).

This library models the **file format only**. It does not talk to Docker and
has no opinion on how containers are created — that is the consuming tool's
job.

## Features

- **JSONC**: comments and trailing commas are accepted, as the spec permits.
- **Lossless round trip**: properties the library does not know are preserved
  in `Extra` and re-emitted on marshaling. Polymorphic values (string vs
  array commands, `host:port` strings, `--mount` strings) keep their
  original form.
- **Honest support reporting**: `Findings()` lists every property in a parsed
  file the library does not fully model, so tools can warn users instead of
  silently dropping behavior.
- **Variable substitution**: `${localWorkspaceFolder}`, `${localEnv:VAR:default}`,
  `${containerEnv:VAR}`, `${devcontainerId}`, and friends — resolvable in
  stages, with unresolvable variables left untouched.
- **Zero-surprise dependencies**: only `tailscale/hujson` for JSONC.

## Usage

```go
import devcontainer "github.com/klerik3d/go-devcontainer"

d, err := devcontainer.ParseFile(".devcontainer/devcontainer.json")
if err != nil { ... }

// Warn about anything this library (and likely your tool) can't handle.
for _, f := range d.Findings() {
    log.Printf("devcontainer.json: %s: %s support (%s)", f.Property, f.Level, f.Note)
}

err = d.Substitute(devcontainer.Substitution{
    LocalWorkspaceFolder:     "/home/me/project",
    ContainerWorkspaceFolder: "/workspaces/project",
    DevContainerID:           myStableID,
})

switch d.Orchestration() {
case devcontainer.OrchestrationImage:      // use d.Image
case devcontainer.OrchestrationDockerfile: // use d.Build / d.DockerFile
case devcontainer.OrchestrationCompose:    // use d.DockerComposeFile, d.Service
}
```

## Spec coverage

Every top-level property of the spec schema is typed on the `DevContainer`
struct. Two properties are deliberately **opaque** (recognized, preserved as
raw JSON, not interpreted): `features` (options vary per feature; resolution
and installation are out of scope for now) and `customizations`
(tool-specific by definition). `additionalProperties` is a spec-sanctioned
free-form bag and is also kept raw. Everything else is fully modeled.

Not in scope (yet): feature resolution/installation, image metadata
(`devcontainer.metadata` label) merging, lockfiles, templates.

## Tracking the spec

- `schema/devContainer.base.schema.json` is a vendored copy of the upstream
  schema; `schema/UPSTREAM` records the revision.
- A weekly CI job diffs the vendored schema against upstream and fails on
  divergence.
- `TestRegistryCoversSchema` requires every schema property to appear in the
  internal support registry, so re-vendoring a schema with new properties
  fails tests until each property is explicitly handled (or explicitly
  registered as opaque).

## License

MIT
