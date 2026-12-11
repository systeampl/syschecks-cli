# Changelog

## Unreleased (v0.4.0)

### Breaking Changes
- Single-resource commands (`<resource> get`, `create`, `update`, `incident get/acknowledge/resolve`, `agent token`, `probe http/tls`, `version`, `auth whoami`, `config current-context`, `verify`) now output a single JSON/YAML object (`{...}`) instead of a 1-element array (`[{...}]`) when `-o json` or `-o yaml` is used. Update scripts that indexed `jq '.[0]'` to read the object directly. `list` commands continue to return arrays.
- `<resource> get -o json|yaml` now includes `"kind": "<resource>"`, and `check get` / `org get` now emit the full API object (instead of only display columns) so `syschecks <resource> get <id> -o yaml | syschecks apply -f -` works directly without edits.

### Enhancements
- `apply -f` accepts both single-object documents and legacy 1-element array documents for backwards compatibility.
- `incident get` in default table mode renders a vertical `FIELD / VALUE` detail view instead of a wide horizontal table.
