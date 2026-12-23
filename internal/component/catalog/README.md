# Component catalog

Each component lives in its own directory, e.g. `postgres/`, holding its
`component.toml` manifest, templates, the component's `conf_<component>.proto`
message body and its assembly-seam fragments. `component.Catalog` serves these
directories; v1 ships with nine: `postgres`, `sqlc`, `redis`, `rocketmq`,
`grpc-client`, `client-contract`, `logging`, `tracing`, `auth`.

`component.toml` declares (see REQUIREMENTS §4.1):

- `schema`, `name` (must match the directory), `category`
  (`data` / `codegen` / `client` / `contrib`), `layers`, `requires`,
  `description`; optional `generator` (`data`).
- `modules` (path / default / min, optional `tools` package paths inside the
  module added to go.mod as `tool` directives); `tools` for non-Go mise tools
  (`name` / `manager = "mise"` / backend-qualified `spec` / default / min).
- `files`: `src -> dst`, dst app-relative, escape-checked.
- `proto_files`: the component-owned `conf_<component>.proto`.
- `proto_fields`: fields for `Data` / `Bootstrap` with fixed numbers; `Bootstrap`
  1 and 2 are reserved, numbers must not collide within one message.
- `seams`: target file, `kratos-kit` marker name, insert template; optional
  `layers` narrows the seam to some of the component's layers (service /
  admin gRPC and interface HTTP server files differ, so a dual-layer
  middleware component declares one seam per target).
- `dev`: optional project-level local development contribution (`compose` /
  `env` / `script`), installed under `deploy/compose/dev/<component>.*`.
- `gen`: optional `script` (`script/gen.d/<component>.sh`) and project-root
  `files` (`src -> dst`) consumed by the generic `gen.components` phase.
- `setup`: optional `script` (`script/setup.d/<component>.sh`) run by the
  generic `tools.install.components` phase.

Manifests are parsed and validated by `component.LoadCatalog`; one invalid
manifest rejects the whole catalog.
