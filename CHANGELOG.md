# Changelog

## v0.2.0

### Added

- Typed page iterators for 46 active and 3 deprecated routes. They support offsets, page numbers, and loyalty transaction cursors, and preserve complete responses.
- `IterNomenclatureProductsV2` for processing catalog products one at a time and `ListAllNomenclatureProductsV2` for collecting them into a slice. Other suitable routes also have `ListAll…` methods.
- An English pagination limits reference with per-route request and response fields, stopping conditions, and examples. The README, AGENTS.md, and SDK skill link to it.

### Changed

- Page iterators share an HTTP 429 retry policy. They retry the same page according to `Retry-After`, the retry budget, and the context deadline.
- The reference and scheduled OpenAPI check include recognized pagination limits from field descriptions.

### Deprecated

- Pagination wrappers for `/api/inventory/v1/stores/list`, `/api/nomenclature/v1/group/list`, and `/api/nomenclature/v1/product/list` carry the API provider's deprecation markers. Use the corresponding v2 routes for new integrations.

### Removed

- None.

## v0.1.0

### Added

- 420 typed Syrve Cloud EU operations, including organizations, menus, orders, loyalty, inventory, and finance.
- V2 authentication, refresh after HTTP 401, application logging, and Redis and Memcached TokenStore examples.
- English operation and model references with field descriptions, JSON examples, and links between requests, responses, and errors.
- English instructions for coding agents, an SDK skill, an MIT license, and a daily Syrve OpenAPI check.

### Changed

- None.

### Deprecated

- Syrve has deprecated `POST /api/1/access_token`. New integrations use v2 authentication.

### Removed

- None.
