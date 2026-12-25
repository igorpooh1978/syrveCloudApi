# Changelog

## Unreleased

### Added

- Six Syrve Cloud EU operations for sliding weighted average product costs, department codes, corporate hierarchy, incoming invoice payment cancellation in v1 and v2, and counterparty price categories. The SDK covers 483 operations.
- Page iterators and full-list methods for sliding average costs and price categories. Both support up to 1,000 items per page and retry HTTP 429 at the same offset. [Pagination limits](docs/pagination-methods.md)

### Changed

- `ComboSize.sizeId` and `ComboSizePrice.comboSizeId` are optional and nullable. The Go fields now use `nullable.Nullable[uuid.UUID]` to distinguish a missing field, JSON null, and an ID. For an explicit ID, use `nullable.NewNullableWithValue(id)`.
- Ten RMS response wrappers now reference assembly version 9.9.5.4. Their JSON shapes are the same, and the published Go names and documentation anchors for 9.9.4.2 and 9.9.5.2 still work.
- The wire client accepts `X-Resto-Protocol-Version` for 34 finance operations. Existing convenience methods and iterators still accept a timeout in seconds. [RMS header example](docs/client.md#rms-protocol-version)
- Eight invoice payment operations now document HTTP 409 when transactions are unavailable. The stock balance list supports `excludedDocumentId` and documents HTTP 404 when that document is missing.
- Finance transaction lists accept `returnFullDetails`. Transaction and organization responses include department IDs, and incoming invoice lists expose additional document fields.
- Product codes are optional on create and update. The Go `Code` field remains a string and a zero value is omitted from the request.

### Deprecated

- None.

### Removed

- Syrve removed `defaultContainerId` from the product create, update, and response schemas. The corresponding Go fields were removed. All previously supported routes remain in the contract.

## v0.3.0

### Added

- Typed methods and English references for 65 Syrve Cloud EU operations. These cover business hours and delivery mapping, employee personal and transaction totals reports, employee salaries, and inventory documents. The SDK now covers 477 operations.
- `IterEmployeesSalariesV1Pages` and `ListAllEmployeesSalariesV1` for employee salary lists. The default page size is 50 and the maximum is 1,000. After HTTP 429 the iterator follows `Retry-After` and retries the same offset. [`ListEmployeesSalariesV1`](https://github.com/igorpooh1978/syrveCloudApi/blob/v0.3.0/docs/reference/employees-salary.md#listemployeessalariesv1)

### Changed

- Fifteen inventory update operations now document HTTP 409 when a document is outside draft status. The SDK returns an `*APIError` with that status. Unpost the document before editing where the operation supports that workflow.
- Updated 23 existing OpenAPI schemas, including optional ingredient details for sales documents, delivery and schedule models, and response wrappers. Published Go type aliases and wrapper documentation anchors still resolve.

### Deprecated

- The Go request type aliases for the moved routes below are deprecated. Use the request types documented on the replacement pages. Syrve added no new route deprecations.

### Removed

Syrve removed seven v2 substitution-record routes and moved the v1 price delta route from pricing to inventory. Update calls to the eight former SDK methods using the replacements below.

| Former SDK method | Replacement |
| --- | --- |
| `CreateInventorySubstitutionRecordV2` | [`CreateInventoryTransformationDocumentV2`](https://github.com/igorpooh1978/syrveCloudApi/blob/v0.3.0/docs/reference/inventory-transformationdocument.md#createinventorytransformationdocumentv2) |
| `DeleteInventorySubstitutionRecordV2` | [`DeleteInventoryTransformationDocumentV2`](https://github.com/igorpooh1978/syrveCloudApi/blob/v0.3.0/docs/reference/inventory-transformationdocument.md#deleteinventorytransformationdocumentv2) |
| `GetInventorySubstitutionRecordV2` | [`GetInventoryTransformationDocumentV2`](https://github.com/igorpooh1978/syrveCloudApi/blob/v0.3.0/docs/reference/inventory-transformationdocument.md#getinventorytransformationdocumentv2) |
| `ListInventorySubstitutionRecordsV2` | [`ListInventoryTransformationDocumentsV2`](https://github.com/igorpooh1978/syrveCloudApi/blob/v0.3.0/docs/reference/inventory-transformationdocument.md#listinventorytransformationdocumentsv2) |
| `PostInventorySubstitutionRecordV2` | [`PostInventoryTransformationDocumentV2`](https://github.com/igorpooh1978/syrveCloudApi/blob/v0.3.0/docs/reference/inventory-transformationdocument.md#postinventorytransformationdocumentv2) |
| `UnpostInventorySubstitutionRecordV2` | [`UnpostInventoryTransformationDocumentV2`](https://github.com/igorpooh1978/syrveCloudApi/blob/v0.3.0/docs/reference/inventory-transformationdocument.md#unpostinventorytransformationdocumentv2) |
| `UpdateInventorySubstitutionRecordV2` | [`UpdateInventoryTransformationDocumentV2`](https://github.com/igorpooh1978/syrveCloudApi/blob/v0.3.0/docs/reference/inventory-transformationdocument.md#updateinventorytransformationdocumentv2) |
| `ListPricingPriceListsV1` | [`ListInventoryPriceListsV1`](https://github.com/igorpooh1978/syrveCloudApi/blob/v0.3.0/docs/reference/inventory-pricelist.md#listinventorypricelistsv1) |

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
