# Component catalog

Each component lives in its own directory, e.g. `postgres/`, holding its
`component.toml` manifest, templates, the component's `conf_<component>.proto`
message body and its assembly-seam fragments. `component.Catalog` serves these
directories; v1 components ship with the kit (#23 adds the first ones).
