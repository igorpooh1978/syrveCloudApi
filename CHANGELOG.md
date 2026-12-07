# Changelog

## Unreleased

### Added

- `IterNomenclatureProductsV2` and `ListAllNomenclatureProductsV2` paginate the catalog and retry the current page on HTTP 429 using Retry-After.
- Typed page iterators for operations with pagination limits, including loyalty routes. Single-array responses also have `ListAll…` methods where appropriate.
- Per-route limits reference with links to requests, responses, examples, and stopping conditions.

### Changed

- The reference and OpenAPI check include recognized pagination limits from field descriptions.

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
