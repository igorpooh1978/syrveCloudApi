# Maintaining the SDK

The [Syrve Cloud EU OpenAPI document](https://api-eu.syrve.live/api-docs/docs) is the upstream contract. Use the [Syrve API reference](https://api-eu.syrve.live/docs) to review it by operation.

| File | Purpose |
| --- | --- |
| `client.go`, `errors.go`, `logging.go`, `organizations.go` | HTTP sessions, tokens, API errors, log events, and organization helpers |
| `api.gen.go` | Generated wire client, request and response types, and webhook models |
| `methods.gen.go`, `models.gen.go` | Typed Connection methods and short names for generated types |
| `docs/operations.md`, `docs/reference/`, `docs/contract.json` | Operation index, model and operation reference, and contract fingerprints |
| `tools/openapi.py`, `tools/reference.py`, `tools/semantics.py`, `tools/type_names.py`, `tools/codegen.yaml` | Generation, English field notes and error conditions, naming, and reference output |
| `test/contract` | Route, authentication, error, and documentation checks |

## Comparing and generating

~~~bash
python tools/openapi.py check
python tools/openapi.py generate
go vet ./...
go test -race -shuffle=on ./...
~~~

`check` reports additions (+), changes (~), newly deprecated operations (!), and removals (-). It exits 0 for an unchanged contract, 1 for drift, or 2 for a fetch or processing error. Use `--spec /path/to/openapi.json` with either command to use a saved snapshot. `generate` updates the Go files, fingerprints, and English reference together.

Review required and nullable fields, success and error schemas, operation tags, and supported auth headers. Make the same changes to examples and cross-links. Keep deprecated operations while they remain in OpenAPI. The SDK session supplies the Authorization header for protected operations.

The check also tracks recognized `limit` and `offset` constraints from OpenAPI descriptions. Changes appear under `pagination`. Verify the limits of each method and handle request-rate limits separately from page size.

The pagination reference and `pagination.gen.go` are generated from OpenAPI by `tools/pagination.py`. When adding a paginated route, verify its page size, continuation fields, record array, and count semantics. Preserve auxiliary arrays and cursors in the full-page iterator.

## Daily check

The Codex schedule compares the Syrve Cloud EU contract daily. Before changing files, fetch the remote default branch and check relevant issues, pull requests, and task branches. Record the active issue, owner, branch, environment, and baseline SHA. Keep all generated code, reference, examples, and release notes in one pull request per issue.

An unchanged contract requires no edits. A fetch or processing error requires a report and leaves the previous contract in place. Verify the final SHA, run checks, and follow the repository merge policy.

## Naming

Use short public names such as `V1CitiesRequest` and `ContractsAddressCity`. Preserve the API version and domain where they distinguish the type. The generator preserves existing public aliases and model anchors.

## Release notes

Add the next version to the [changelog](../CHANGELOG.md) with Added, Changed, Deprecated, and Removed sections. Use `- None.` when a section is empty. Validate the text with `python tools/release_notes.py v0.1.0` using the intended tag. GitHub Actions displays the validated text for tagged builds. Use the same text in the GitHub release.
