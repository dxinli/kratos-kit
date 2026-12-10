# Q27: Component Configuration Proto Layout

## Decision (2026-12-10)

B was chosen in ADR-0003. Fork contributors need per-component config files, and kratos-kit can absorb the import, `go_package`, and field-number management that B requires. The research below still records the A-vs-B evidence; its A recommendation assumed independent component authorship would be rare.

## Question

For component configuration (postgres, redis, future contrib), which proto layout is better?

- **A. Single `internal/conf/conf.proto` per app.** Components insert messages and fields at comment markers (`// kratos-kit:conf-fields`, `// kratos-kit:conf-messages`); fixed field numbers declared by each component manifest.
- **B. One `internal/conf/conf_<component>.proto` per component, owned by that component.** The shared `conf.proto` keeps `Bootstrap`/`Data` and gets field lines plus `import` lines managed by kratos-kit at markers.

## Findings

1. **A `.proto` must import another file to reference its messages, even when both declare the same package.** The Protobuf language guide states importing is the mechanism for accessing definitions across files, and the compiler resolves type names by parsing imported files; sharing a `package` only affects how names resolve once imported. So B always requires a managed `import` line in the shared `conf.proto`; A never needs one.
   Source: https://protobuf.dev/programming-guides/proto3/ (imports and packages sections).

2. **Multiple `.proto` files in one package and directory is normal Protobuf, and protoc-gen-go emits one `.pb.go` per input file into one Go package.** The style guide notes that "siblings include enums defined in other files that set the same package," i.e. files sharing a package is an expected shape. The layout's own artifact confirms the shape: `conf.pb.go` is `package conf` with `source: service/fulfillment/internal/conf/conf.proto`.
   Sources: https://protobuf.dev/programming-guides/style/ ; local: `/home/sakura/code/project/xianke/layout/app/service/fulfillment/internal/conf/conf.pb.go` (header lines 1-13).

3. **With `buf.yaml` module root `app`, import paths are relative to the module root.** For `app/service/fulfillment/internal/conf/conf.proto` the import path is `service/fulfillment/internal/conf/conf.proto` — exactly the `source:` string in the generated file. So B requires kratos-kit to write `import "service/<name>/internal/conf/conf_<component>.proto";` into the shared file. `buf generate --path <dir>` restricts generation by directory and includes any `.proto` under it, newly added ones included; `make gen` runs `buf generate --template buf.gen.config.yaml` on the whole `app` module with no path filter, so a new component proto is picked up by both.
   Sources: https://buf.build/docs/reference/protobuf-files-and-packages/ ("With buf, paths are implicit: the path is relative to the module root"); https://buf.build/docs/generate/usage/ (`--path` restricts to listed files or directories); local: `/home/sakura/code/project/xianke/layout/script/make-rules/gen.mk` (lines 21-22).

4. **Lint/breaking: the layout's STANDARD set already excepts the only rule that punishes the directory shape.** `buf.yaml` (app module) excepts `PACKAGE_DIRECTORY_MATCH`; `PACKAGE_SAME_DIRECTORY` (all files with one package in one directory) is satisfied by both A and B since all files stay in `internal/conf/` with package `<svc>.conf.v1`. One real constraint for B: `PACKAGE_SAME_GO_PACKAGE` is in STANDARD and is not excepted — every component proto must carry the identical `go_package` as the shared file, so kratos-kit must derive it, not let the component set it freely. On breaking: the layout uses `FILE`, under which `FILE_NO_DELETE` treats deleting a file as breaking; a mid-life A→B or B→A migration is a breaking event under `FILE` but harmless under `PACKAGE`.
   Sources: https://buf.build/docs/lint/rules/ (PACKAGE_DIRECTORY_MATCH, PACKAGE_SAME_DIRECTORY, PACKAGE_SAME_GO_PACKAGE categories); https://buf.build/docs/breaking/rules/ (FILE_NO_DELETE, FILE_SAME_*); local: `/home/sakura/code/project/xianke/layout/buf.yaml` (lines 7-10, 21-24).

5. **Kratos v3 config loading is insensitive to which file defines a message.** `config.Scan` calls `unmarshalJSON`, which dispatches on `proto.Message` and uses `protojson.UnmarshalOptions{DiscardUnknown: true}`; protojson resolves types from the global descriptor registry, so message placement across files changes nothing at runtime — provided every descriptor is linked into the binary, which same-package `.pb.go` files guarantee. `Bootstrap.Validate()` calls `protovalidate.Validate`, which reads rules from the descriptor, also file-agnostic. Residual risk either way: `DiscardUnknown: true` silently drops YAML keys whose proto fields are missing from a stale `conf.pb.go`, so a component field added in proto but not regenerated is ignored rather than erroring.
   Sources: `/home/sakura/go/pkg/mod/github.com/go-kratos/kratos/v3@v3.0.0/config/reader.go` (`unmarshalJSON`, lines 167-173), `config/config.go` (`Scan`, line 131-136); local: `/home/sakura/code/project/kratos-kit/internal/app/templates/app/base/internal/conf/validate.go.tmpl`.

6. **Protobuf has no cross-file field-number mechanism; uniqueness is per-message and enforced by the compiler at build time.** If two insertions land the same number on `Data`, protoc fails the build. Pre-allocation must therefore live in the generator/manifest either way. Note both options keep `Data`'s field *lines* in the shared `conf.proto` (B moves only the component message *bodies*), so field-number ownership is identical in A and B; B does not relax it.
   Source: https://protobuf.dev/programming-guides/proto3/ (field numbers must be unique within a message); inferred from options as stated.

7. **The current contract renders exactly one `conf.proto` per app and its compile artifacts are asserted per-file.** `appPaths.confPath()` is `app/<layer>/<name>/internal/conf`, the runner glob-confirms `conf.pb.go` as one artifact, and the template today has no markers at all; the `kratos-kit:` marker convention (装配缝) exists only for provider/config seams in `data.go`/`wire.go` per GLOSSARY. Component insertion would extend that convention into `conf.proto`.
   Sources: `/home/sakura/code/project/kratos-kit/internal/app/unit.go` (line 29), `runner.go` (lines 106-116, 182), `GLOSSARY.md` (装配缝, 组件, 组件目录).

## Trade-off matrix

| Dimension | A: one file + markers | B: per-component files |
| --- | --- | --- |
| Cross-file imports | None; generator never writes an import line | Mandatory per component; import path must be derived from module root `app` + app dir; a missing or stale import breaks the whole conf package compile |
| Go generation | One `conf.pb.go`; matches today's artifact list and golden tests | One extra `.pb.go` per component, same Go package `conf`; all must share `go_package` (`PACKAGE_SAME_GO_PACKAGE`, in STANDARD, not excepted) |
| Buf lint | Trivially fine | Fine if generator enforces identical `go_package` and consistent naming; two more invariants to uphold |
| Kratos config loading | Identical (`protojson` + descriptor registry) | Identical; no runtime difference |
| Field-number ownership | All `Data` field lines in one file; generator can read existing numbers before insert, collisions surface before `buf generate` | Same — field lines stay in the shared file; no improvement |
| File ownership / diffs | Shared file edited by app new, data, and components; one hunk per component; rollback = removing the marker block | Message bodies owned per component (clean delete-rollback, smaller per-component diff); but shared file still edited for field + import lines — B splits every component edit into two locations |
| Marker count | Two markers (`conf-fields`, `conf-messages`), one insertion engine | Same two markers in shared file plus file-creation logic per component |
| Idempotency / rollback | One marker-scoped engine; delete-insert of sorted lines; atomic per run | Slightly more surface (file existence + import line + field line must agree); deleting a component leaves a dangling import unless the engine also strips it |
| Readability | Whole config schema in one file; one read answers "what config does this app take" | Message definitions scattered across files; agent/human must glob `internal/conf/*.proto` to see the schema |

## Recommendation

**A for v1** (single `conf.proto` with markers), with B kept as the documented upgrade path.

Reasoning, on documented facts: imports are mandatory in B and nothing else in the system benefits from them — Kratos loads config via `protojson` on the descriptor registry (finding 5), lint already tolerates the shape (finding 4), and field-number ownership is unchanged (finding 6). B therefore buys file-level ownership at the price of import-path derivation, a `go_package` invariant, and a dangling-import rollback hazard, while leaving the actual ownership pain (all field lines still in the shared file, edited by data and components alike) unsolved. A's costs are one shared file with serialized inserts — acceptable because all insertions flow through kratos-kit commands, and the generator can detect field collisions before `buf generate` runs.

Inference, not documented fact: that concurrent human edits to the shared `Data` block are rare in practice because the `kratos-kit.toml` metadata registry serializes app/component state through kratos-kit; if independent per-component authorship by humans materializes, B's ownership argument strengthens and the recommendation should be revisited.

## Open questions

- Who regenerates `conf.pb.go` after `gen data` edits `conf.proto`? Today `app new` owns compile artifacts and data owns the proto; both options inherit this gap (a stale `.pb.go` silently drops config keys under `DiscardUnknown`).
- Should `Data` itself ever move to a component file? No — it would fragment the message that owns field numbers; neither option contemplates it.
- Does a future component command need its own buf module or lint profile? Not for v1; the shared `app` module and excepted `PACKAGE_DIRECTORY_MATCH` suffice.
- Is a mid-life A→B migration acceptable under the layout's `FILE` breaking set? It registers as `FILE_NO_DELETE`; a switch would need a `PACKAGE`-based check or an explicit baseline reset.
