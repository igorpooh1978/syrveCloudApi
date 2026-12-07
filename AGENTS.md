# Working with syrveCloudApi

- Start with the [README](README.md), [operation index](docs/operations.md), and [Syrve Cloud SDK skill](.agents/skills/syrve-cloud-sdk/SKILL.md). Use the operation page to verify the SDK signature, fields, examples, and HTTP responses.
- Verify methods, paths, required fields, status codes, and deprecations against the [Syrve Cloud EU OpenAPI source](https://api-eu.syrve.live/api-docs/docs).
- Use one `Connection` per API key. For tokens that must survive a restart, use the [Redis or Memcached example](docs/token-store.md). Use the full `TokenScope` and return a zero token on a cache miss. The SDK refreshes and retries typed requests once after a 401. Keep secrets out of logs, fixtures, and examples.
- Find the route in the [pagination limits reference](docs/pagination-methods.md). Use its typed page iterator or `ListAll…` method and check the page size, cursor, and stopping condition. See [examples and HTTP 429](docs/pagination.md).
- Regenerate `api.gen.go`, `methods.gen.go`, `models.gen.go`, and the reference with `python tools/openapi.py generate`. Follow the [maintenance guide](docs/maintenance.md). Use local TLS fixtures in `test/contract`. Confirm the organization and allowed operations before using a live Syrve environment.
- Write documentation, issues, pull requests, maintenance reports, and release notes in English.

## GitHub issues and pull requests

- Fetch the remote default branch and record its SHA. Check open and closed issues, draft and merged pull requests, and remote task branches before changing anything.
- Record ownership, working branch, environment, and baseline SHA in the [issue](https://github.com/igorpooh1978/syrveCloudApi/issues). Use `status:planned` for pending work and `status:active` for work in progress.
- Link the pull request to the issue. Run the required checks and merge into `main` once they pass and branch rules allow it. Verify the merge and issue closure, then remove `status:active`.

## Daily OpenAPI check

- Check Syrve Cloud EU with `python tools/openapi.py check`. Follow the [daily check procedure](docs/maintenance.md#daily-check) when the contract changes.
- Update the SDK, examples, model fields, HTTP responses, links, and changelog in the same pull request.

## Names and release notes

- Use short public Go names such as `V1CitiesRequest` and `ContractsAddressCity`. Keep the route version and domain where they distinguish a type. Preserve published aliases and documentation anchors when regenerating.
- Include Added, Changed, Deprecated, and Removed in the [changelog](CHANGELOG.md) for each tagged release. The tag workflow validates these sections. Use the same text in the GitHub release.
