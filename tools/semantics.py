"""Original field notes and error conditions for the Syrve Cloud reference."""

import re
from html import unescape

# Descriptions shared by fields with the same wire meaning. Contextual overrides
# below take priority where Syrve uses the same JSON name in different ways.
FIELDS = {
    "accountingCategoryId": "ID of the accounting category.",
    "address": "Address of the record. The linked model defines its components.",
    "amount": "Quantity in the item's unit of measure, or a monetary amount for a payment.",
    "amountFactor": "Conversion factor for the quantity.",
    "amountIndependentOfParentAmount": "Whether component quantity is independent of the main item's quantity.",
    "amountUnit": "Unit used to measure the product quantity.",
    "amountUnitId": "ID of the product's unit of measure.",
    "apiKey": "Key from Integrations → API Keys in Syrve App. It determines which organizations the application can access.",
    "apiLogin": "API login for the deprecated v1 exchange. Use v2 credentials for new applications.",
    "appId": "UUID of the application registered in the Syrve developer portal.",
    "article": "Product reference used for lookup and matching with external catalogs.",
    "asyncMode": "Selects asynchronous processing. Check the returned command status where applicable.",
    "barcodes": "Barcodes assigned to the product.",
    "buttonImageUrl": "Image URL for the product button in the POS interface.",
    "canBuyFromCashdesk": "Whether the item can be sold at the POS.",
    "canSetOpenPrice": "Whether staff can enter the price at the point of sale.",
    "chequePrintable": "Whether the item is printed on the receipt.",
    "clientSecret": "Secret of the registered application, used in the token exchange.",
    "code": "Code for the record in its catalog. See the error model for codes returned in errors.",
    "combos": "Combos associated with the record.",
    "comment": "Free-form note for the record or operation.",
    "conception": "Restaurant concept assigned to the record.",
    "containerId": "ID of the packaging or container.",
    "correlationId": "Request identifier for tracing and support.",
    "counteragent": "Counterparty involved in the operation.",
    "createdAt": "When the record was created.",
    "date": "Date associated with the record or operation.",
    "dateCreated": "When the record was created.",
    "dateFrom": "Start of the requested date range.",
    "dateModified": "When the record was last modified.",
    "dateTo": "End of the requested date range.",
    "defaultSalePrice": "Default selling price of the product.",
    "defaultStore": "Storage location used by default.",
    "deleted": "Whether the record is marked as deleted.",
    "description": "Description of the record.",
    "details": "Additional information about the result or error.",
    "discountSum": "Monetary value of the discount.",
    "documentId": "Document ID. Use the ID returned by the read operation for this document type when updating a record.",
    "documentNumber": "Document number used for display and lookup.",
    "dueDate": "Due date for fulfillment or payment, depending on the document type.",
    "email": "Email address associated with the record.",
    "error": "Error code or a nested object describing the error.",
    "errorCode": "Machine-readable error code.",
    "errorDescription": "Explanation of the error supplied by Syrve.",
    "errorInfo": "Details of the processing error.",
    "errorReason": "Reason command processing failed.",
    "eventType": "Event type that selects the webhook payload model.",
    "expenseAccount": "Account to which the expense is posted.",
    "externalData": "Data attached by an integration.",
    "externalMenuId": "ID of the external menu.",
    "filters": "Conditions that select records.",
    "httpStatusCode": "HTTP status repeated in the error body.",
    "id": "Syrve Cloud ID of this record.",
    "includeDisabled": "Whether to include disabled records.",
    "includeDeleted": "Whether to include deleted records.",
    "isAutomatic": "Whether the record or action is generated automatically.",
    "isDeleted": "Whether the record is marked as deleted.",
    "isEditable": "Whether the record can be edited.",
    "isHidden": "Whether the record is hidden.",
    "isIntegrationError": "Whether Syrve attributes the error to the integration.",
    "items": "Entries in the collection. See the linked model for each entry.",
    "labels": "Labels assigned to the record.",
    "language": "Language requested for localized data.",
    "limit": "Maximum number of records on a page.",
    "message": "Syrve's explanation of the operation result.",
    "middleName": "Middle name or patronymic.",
    "modifiedAt": "When the record was last modified.",
    "name": "Display name of the record.",
    "num": "Number assigned to the record.",
    "number": "Number assigned to the record or document.",
    "offset": "Number of records to skip from the start. Zero starts at the first record.",
    "op": "Comparison operator for the filter.",
    "order": "Order details. The nested model defines items, payments, and related fields.",
    "orderId": "Syrve Cloud ID of the order.",
    "orderInfo": "Order details, including processing state when this model provides it.",
    "organizationId": "ID of the organization that owns the record or receives the request.",
    "organizationIds": "IDs of the organizations to query.",
    "organizations": "Organizations selected by the request and visible to the API key.",
    "parentId": "ID of the parent record in the hierarchy.",
    "payments": "Payments associated with the order or document.",
    "phone": "Phone number associated with the record.",
    "price": "Price of the item in this document or catalog.",
    "priceCategoryId": "ID of the price category.",
    "processed": "Whether the record or operation has been processed.",
    "product": "Product associated with the line item.",
    "productArticle": "Product reference used for lookup and matching.",
    "productId": "ID of the catalog product.",
    "productSize": "Size of the product on this line.",
    "productSizeId": "ID of the product size.",
    "returnAdditionalInfo": "Whether to include organization details such as the RMS version and address.",
    "returnExternalData": "Keys of the external data to include in the response.",
    "revenueAccount": "Account to which revenue is posted.",
    "revision": "Record revision used for incremental synchronization.",
    "sizeId": "ID of the item's size.",
    "sku": "Stock-keeping unit used to identify the catalog item.",
    "splittable": "Whether the item can be split.",
    "startRevision": "Starting revision for the requested changes.",
    "status": "Current state of the record or operation.",
    "storageFrom": "Storage location stock moves from.",
    "storageTo": "Storage location stock moves to.",
    "store": "Storage location associated with the record.",
    "storeFrom": "Source storage location.",
    "storeTo": "Destination storage location.",
    "sum": "Monetary total for the record or line item.",
    "sumWithoutVat": "Monetary total excluding VAT.",
    "tags": "Tags assigned to the record.",
    "terminalGroupId": "ID of the POS terminal group.",
    "terminalGroupIds": "IDs of the POS terminal groups.",
    "token": "Session token to send as an Authorization Bearer credential.",
    "totalCount": "Total number of matching records across all pages.",
    "type": "Type of record or operation. See the model for supported values.",
    "uiMessage": "Message intended for display to the operator.",
    "userCreated": "User who created the record.",
    "userModified": "User who last modified the record.",
    "value": "Value stored or returned for this field.",
    "values": "Values supplied for the field or filter.",
    "vatPercent": "VAT rate as a percentage.",
    "version": "Version of the record, API payload, or response schema.",
    "appearance": "Visual presentation settings.",
    "assignedStores": "Storage locations assigned to the record.",
    "cardTrack": "Card track data used by this operation.",
    "childModifiersHaveMinMaxRestrictions": "Whether child modifiers have minimum and maximum quantity limits.",
    "children": "Child records under this entry.",
    "color": "Color associated with the record.",
    "completeBefore": "Requested completion deadline.",
    "coordinates": "Geographic coordinates associated with the address or location.",
    "count": "Number of items or records.",
    "coupon": "Coupon associated with the operation.",
    "customCategories": "Categories defined for this catalog or menu.",
    "discounts": "Discounts applied to or available for the record.",
    "doorphone": "Door entry or intercom code for the address.",
    "endAt": "When the interval ends.",
    "entrance": "Building entrance for the address.",
    "entities": "Entities returned or affected by the operation.",
    "flat": "Apartment or unit number.",
    "fontColor": "Text color for the visual presentation.",
    "gln": "Global Location Number for the party or location.",
    "groups": "Groups linked to or returned by the operation.",
    "guests": "Guests associated with the order or booking.",
    "height": "Height of the visual element.",
    "house": "Building number or house identifier.",
    "intervals": "Time intervals used to define availability or scheduling.",
    "isMarked": "Whether the product is subject to marking.",
    "isProcessedExternally": "Whether an external system processed the record.",
    "itemsFirstStep": "Items associated with the first step of the operation.",
    "modifiers": "Modifiers associated with the item or group.",
    "nutritions": "Nutritional values associated with the item.",
    "organoleptic": "Sensory characteristics of the product.",
    "picture": "Image associated with the record.",
    "prices": "Prices associated with the relevant items or price categories.",
    "priority": "Priority that affects processing or display order.",
    "products": "Products returned or supplied by the operation.",
    "required": "Whether the related choice or value is required.",
    "restrictions": "Rules that limit availability or permitted actions.",
    "schedules": "Schedules that govern availability or operation.",
    "series": "Series to which the record belongs, such as a coupon series.",
    "sizes": "Sizes available for or associated with the item.",
    "statuses": "States included in the operation or filter.",
    "surname": "Family name.",
    "tips": "Tips associated with the payment or order.",
    "transactions": "Transactions linked to the operation.",
    "width": "Width of the visual element.",
}

# Suffixes are exact model names as published by Syrve, with the namespace
# omitted where it does not affect the meaning.
MODEL_FIELDS = {
    ("GetAccessTokenResponse", "token"): "Session key returned by the deprecated API login exchange.",
    ("GetOrganizationsRequest", "organizationIds"): "Limits the response to the selected organizations. Omit the list to read the organizations visible to the API key.",
    ("OrganizationsSettingsRequest", "organizationIds"): "Organizations whose settings are requested. Omit the list to use the organizations visible to the API key.",
    ("OrganizationsSettingsRequest", "parameters"): "Settings groups to include in the response.",
    ("OrganizationsSettingsResponse", "organizations"): "Settings for the organizations selected by the API key and request filters.",
    ("CreateTableOrderRequest", "terminalGroupId"): "Syrve POS terminal group that receives the order.",
    ("CreateTableOrderRequest", "createOrderSettings"): "Controls order creation. See the nested model for available settings.",
    ("GetCommandStatusRequest", "organizationId"): "Organization that received the command.",
    ("GetCommandStatusRequest", "correlationId"): "Use the correlation ID returned by the command whose status you need.",
    ("GetCommandStatusResponse", "state"): "Command processing state. InProgress means it is still running. Success and Error are terminal states.",
    ("MenuRequest", "version"): "Version of the external menu response format.",
    ("MenuRequest", "priceCategoryId"): "Price category for the requested menu.",
    ("NomenclatureProductListRequest", "filters"): "Catalog filters. A record must satisfy every supplied condition.",
    ("NomenclatureProductListResponse", "items"): "Product records returned for this page.",
    ("NomenclatureProductCreateRequest", "code"): "Required POS shortcut code. The schema allows zero to eight digits.",
    ("NomenclatureProductUpdateRequest", "code"): "Required POS shortcut code. The schema allows zero to eight digits.",
    ("NomenclatureProductCreateResponse", "productId"): "ID of the new product. Use it to retrieve or update the record.",
    ("NomenclatureProductCreateResponse", "productArticle"): "Product reference assigned to the new product.",
    ("NomenclatureProductCreateResponse", "message"): "Syrve's confirmation that the product was created.",
}

ROUTE_FIELDS = {
    ("POST /api/1/access_token", "token"): "Session key issued for the API login. Send it as a Bearer credential.",
    ("POST /api/1/order/create", "correlationId"): "Order creation command ID. Use it to check the command outcome.",
    ("POST /api/1/deliveries/create", "correlationId"): "Delivery creation command ID. Use it to check the command outcome.",
}

FIELD_ROUTES = {
    "organizationId": ("POST /api/1/organizations",),
    "organizationIds": ("POST /api/1/organizations",),
    "terminalGroupId": ("POST /api/1/terminal_groups",),
    "terminalGroupIds": ("POST /api/1/terminal_groups",),
    "externalMenuId": ("POST /api/2/menu",),
    "priceCategoryId": ("POST /api/2/menu",),
    "productId": ("POST /api/nomenclature/v2/product/list",),
    "amountUnitId": ("POST /api/nomenclature/v1/amount-unit/list",),
    "allergenGroupIds": ("POST /api/nomenclature/v1/allergen-group/list",),
    "token": ("POST /api/v2/access_token",),
}

# Entity and attribute terms for compound field names. They describe the
# field's role without inventing validation, units, or catalog routes.
TERMS = {
    "account": "account",
    "accounting": "accounting",
    "active": "active",
    "additional": "additional",
    "address": "address",
    "alcohol": "alcohol",
    "allergen": "allergen",
    "amount": "amount",
    "applied": "applied",
    "approved": "approved",
    "archived": "archived",
    "area": "area",
    "article": "article",
    "assembly": "assembly",
    "balance": "balance",
    "bank": "bank",
    "barcode": "barcode",
    "base": "base",
    "basis": "basis",
    "bonus": "bonus",
    "building": "building",
    "cancel": "cancel",
    "cash": "cash",
    "cashbox": "cash register",
    "cashier": "cashier",
    "category": "category",
    "certificate": "certificate",
    "change": "change",
    "charge": "charge",
    "check": "check",
    "city": "city",
    "client": "client",
    "close": "close",
    "code": "code",
    "combo": "combo",
    "comment": "comment",
    "company": "company",
    "completed": "completed",
    "component": "component",
    "conception": "conception",
    "confirmed": "confirmed",
    "contact": "contact",
    "container": "container",
    "cost": "cost",
    "costing": "costing",
    "counteragent": "counterparty",
    "course": "course",
    "courier": "courier",
    "created": "created",
    "creation": "creation",
    "currency": "currency",
    "customer": "customer",
    "data": "data",
    "date": "date",
    "day": "day",
    "default": "default",
    "deleted": "deleted",
    "delivery": "delivery",
    "department": "department",
    "description": "description",
    "discount": "discount",
    "dish": "dish",
    "document": "document",
    "duration": "duration",
    "employee": "employee",
    "enabled": "enabled",
    "error": "error",
    "event": "event",
    "excluded": "excluded",
    "expense": "expense",
    "expiration": "expiration",
    "external": "external",
    "field": "field",
    "filter": "filter",
    "finish": "finish",
    "fiscal": "fiscal",
    "floor": "floor",
    "from": "from",
    "group": "group",
    "guest": "guest",
    "hidden": "hidden",
    "hour": "hour",
    "image": "image",
    "income": "income",
    "index": "index",
    "info": "info",
    "ingredient": "ingredient",
    "invoice": "invoice",
    "item": "item",
    "key": "key",
    "kitchen": "kitchen",
    "label": "label",
    "language": "language",
    "latitude": "latitude",
    "license": "license",
    "limit": "limit",
    "link": "link",
    "longitude": "longitude",
    "lost": "lost",
    "loss": "loss",
    "loyalty": "loyalty",
    "manual": "manual",
    "maximum": "maximum",
    "menu": "menu",
    "message": "message",
    "method": "method",
    "minimum": "minimum",
    "modifier": "modifier",
    "modified": "modified",
    "module": "module",
    "name": "name",
    "note": "note",
    "number": "number",
    "nutrition": "nutrition",
    "offset": "offset",
    "open": "open",
    "operation": "operation",
    "order": "order",
    "organization": "organization",
    "outgoing": "outgoing",
    "owner": "owner",
    "paid": "paid",
    "parent": "parent",
    "payment": "payment",
    "percent": "percent",
    "period": "period",
    "phone": "phone",
    "point": "point",
    "position": "position",
    "postal": "postal",
    "premium": "premium",
    "preset": "preset",
    "price": "price",
    "priceList": "price list",
    "printed": "printed",
    "product": "product",
    "production": "production",
    "quantity": "quantity",
    "reason": "reason",
    "region": "region",
    "report": "report",
    "reserve": "reserve",
    "restaurant": "restaurant",
    "result": "result",
    "return": "return",
    "revenue": "revenue",
    "revision": "revision",
    "role": "role",
    "rounding": "rounding",
    "salary": "salary",
    "sale": "sale",
    "schedule": "schedule",
    "section": "section",
    "selected": "selected",
    "session": "session",
    "settings": "settings",
    "shift": "shift",
    "size": "size",
    "sort": "sort",
    "source": "source",
    "start": "start",
    "state": "state",
    "status": "status",
    "stock": "stock",
    "storage": "storage",
    "store": "store",
    "strategy": "strategy",
    "street": "street",
    "sum": "sum",
    "supplier": "supplier",
    "table": "table",
    "tag": "tag",
    "tax": "tax",
    "terminal": "terminal",
    "text": "text",
    "time": "time",
    "timeout": "timeout",
    "to": "to",
    "total": "total",
    "transaction": "transaction",
    "transfer": "transfer",
    "type": "type",
    "unit": "unit",
    "updated": "updated",
    "user": "user",
    "value": "value",
    "vat": "vat",
    "version": "version",
    "volume": "volume",
    "weight": "weight",
    "writeoff": "write-off",
    "zone": "zone",
}

PREFIXES = {
    "allow": "Allows",
    "can": "Allows",
    "has": "Has",
    "include": "Includes",
    "is": "Indicates",
    "return": "Returns",
    "should": "Controls",
    "use": "Uses",
}

SUFFIXES = {
    "code": "Code for",
    "count": "Count of",
    "date": "Date for",
    "id": "ID of",
    "ids": "IDs of",
    "info": "Details for",
    "name": "Name of",
    "number": "Number for",
    "percent": "Percentage for",
    "price": "Price of",
    "quantity": "Quantity of",
    "revision": "Revision of",
    "status": "Status of",
    "sum": "Total for",
    "time": "Time for",
    "type": "Type of",
    "url": "URL of",
    "value": "Value for",
}

STATUS_NOTES = {
    "400": "Syrve rejected the request format, parameters, or data.",
    "401": "The token is missing, invalid, or expired, or the API key no longer has access.",
    "402": "Access is restricted. Check the error code, API key, and license.",
    "403": "The API key or organization cannot perform this operation.",
    "404": "A resource was not found. Check the error body for the resource involved.",
    "405": "This route does not accept the HTTP method used.",
    "408": "The server ran out of time while processing the request.",
    "409": "The request conflicts with existing data or the current state of the resource.",
    "410": "The resource is no longer available.",
    "422": "Syrve could not process the supplied data. For example, the requested result set may be too large.",
    "423": "The resource or API key is locked.",
    "429": "The request exceeded a rate limit.",
    "500": "Syrve Cloud encountered an internal error. See the error details for the reported cause.",
    "502": "The gateway encountered an upstream error.",
    "503": "The service is temporarily unavailable.",
    "504": "The gateway timed out waiting for an upstream service.",
}

NOT_FOUND = {
    "accounting category": "accounting category",
    "conception": "conception",
    "counteragent": "counterparty",
    "counterparty": "counterparty",
    "document": "document",
    "employee position": "employee position",
    "measure unit": "unit of measure",
    "payment type": "payment type",
    "preset": "report preset",
    "price list": "price list",
}

ASYNC_CREATES = {"POST /api/1/order/create", "POST /api/1/deliveries/create"}


def field_words(name):
    return [word.lower() for word in re.findall(
        r"[A-Z]+(?=[A-Z][a-z]|[0-9]|$)|[A-Z]?[a-z]+|[0-9]+", name,
    )]


def term_list(words):
    known = sum(word in TERMS or word.isdecimal() for word in words)
    if known == 0:
        return ""
    return " / ".join(TERMS.get(word, f"`{word}`" if not word.isdecimal() else word) for word in words)


def structural_meaning(field, schema):
    words = field_words(field)
    if not words:
        return ""
    prefix, suffix = words[0], words[-1]
    if prefix in PREFIXES and len(words) > 1:
        qualifier = term_list(words[1:])
        if qualifier:
            return f"{PREFIXES[prefix]} {qualifier}."
    if suffix in SUFFIXES and len(words) > 1:
        qualifier = term_list(words[:-1]) or f"`{''.join(words[:-1])}`"
        return f"{SUFFIXES[suffix]} {qualifier}."
    shape = "List of" if schema.get("type") == "array" else "Data for"
    if schema.get("type") in ("boolean", "bool"):
        shape = "Flag for"
    if schema.get("format") == "uuid" or schema.get("type") == "uuid":
        shape = "ID of"
    qualifier = term_list(words)
    return f"{shape} {qualifier}." if qualifier else ""


def reference_targets(field, description, route):
    targets = list(FIELD_ROUTES.get(field, ()))
    for match in re.finditer(r"(?<![\w/])/?api/[a-zA-Z0-9/_-]+", description):
        targets.append("POST /" + match[0].lstrip("/").rstrip("/"))
    if field == "correlationId":
        if route in ASYNC_CREATES:
            targets.append("POST /api/1/commands/status")
        elif route == "POST /api/1/commands/status":
            targets.extend(sorted(ASYNC_CREATES))
    return dict.fromkeys(target for target in targets if target != route)


def pagination_limits(field, schema):
    """Extract numeric and explicit zero-value pagination rules from OpenAPI prose."""
    if field.lower() not in {"limit", "offset", "pagesize", "perpage"}:
        return {}
    description = unescape(schema.get("description", "") or "").lower().replace("\x60", "")
    values = {}
    bounds = re.search(r"\b(?:from\s+|allowed values:\s*)(\d+)\s+to\s+(\d+)\b"
                       r"|\b(\d+)\s*(?:\.\.|[-–])\s*(\d+)\b", description)
    if bounds:
        low, high = (group for group in bounds.groups() if group is not None)
        values.update(minimum=int(low), maximum=int(high))
    else:
        ceiling = re.search(r"\bmax(?:imum)?\s*:?\s*(\d+)\b", description)
        if ceiling:
            values["maximum"] = int(ceiling[1])
    default = re.search(r"\bdefault(?:s to| value)?\s*:?\s*(\d+)\b|\b(\d+)\s+by default\b", description)
    if default:
        values["default"] = int(default[1] or default[2])
    if field.lower() == "offset" and re.search(r"\b(?:0-based|non-negative)\b", description):
        values["minimum"] = 0
    if "no limit" in description:
        if re.search(r"(?:<=|≤)\s*0\b", description):
            values["unlimited"] = "<=0"
        elif re.search(r"\b0\s*=\s*no limit\b", description):
            values["unlimited"] = "0"
        if "not set" in description:
            values["omittedUnlimited"] = True
    if re.search(r"\b0 returns only totalcount\b", description):
        values["countOnly"] = 0
    return {key: value for key, value in values.items() if key not in schema}


def field_description(field, schema, model, route, operation_links=None, link_prefix=""):
    description = unescape(schema.get("description", "") or "")
    meaning = ROUTE_FIELDS.get((route, field))
    meaning = meaning or MODEL_FIELDS.get((model.rsplit(".", 1)[-1], field))
    meaning = meaning or FIELDS.get(field) or structural_meaning(field, schema)
    if not meaning:
        meaning = "See the OpenAPI schema description for details." if description.strip() else "Syrve does not describe this field in OpenAPI."
    # Extract factual notes from the vendor text while keeping the wording here
    # original and retaining the exact values, units, and integration links.
    allowed_range = re.search(r"allowed values:\s*(\d+)\s+to\s+(\d+)", description, re.I)
    if allowed_range and not pagination_limits(field, schema):
        meaning += f" Allowed range: {allowed_range[1]} to {allowed_range[2]}."
    if field in {"width", "height"} and re.search(r"\bin px\b|\bin pixels\b", description, re.I):
        meaning += " Measured in pixels."
    if schema.get("format") in {"date", "date-time", "yyyy-MM-dd HH:mm:ss.fff"}:
        if re.search(r"\bUTC\b", description):
            meaning += " OpenAPI specifies UTC."
        elif re.search(r"\blocal time\b", description, re.I):
            meaning += " OpenAPI specifies local time."
    if operation_links:
        links = [f"[{operation_links[target][0]}]({link_prefix}{operation_links[target][1]})"
                 for target in reference_targets(field, description, route) if target in operation_links]
        if links:
            meaning += " See " + ", ".join(links) + "."
    return meaning


def response_condition(route, status, description):
    source = (description or "").strip().lower()
    if status.startswith("2"):
        if route in ASYNC_CREATES:
            return "Syrve accepted the command. Check its processing status separately."
        if route == "POST /api/1/commands/status":
            return "The command status is available. The response body can report Error."
        if status == "201":
            return "Syrve reports that the resource was created."
        return "The request completed. See the response format below."
    if status == "400":
        if "already paid" in source:
            return "Validation failed, the JSON body is missing or invalid, or the bill has already been paid."
        if "invoice not paid" in source:
            return "Validation failed, the JSON could not be parsed, or the bill is unpaid."
        if "document not found" in source:
            return "Validation failed, the JSON is missing or invalid, or the document was not found."
        if "empty body" in source:
            return "Validation failed, the body is missing, or the JSON could not be parsed."
        if "price list validation" in source:
            return "Syrve rejected the request data or the contents of the price list."
    if status == "401" and route == "POST /api/1/access_token":
        return "Syrve rejected the v1 exchange. Check the API login and integration access."
    if status == "401" and route == "POST /api/v2/access_token":
        return "Syrve rejected the token exchange. Check the credentials, key restrictions, and license."
    if status == "403":
        if "scope" in source:
            return "The selected organization is outside the API key's scope."
        if "method not allowed" in source:
            return "The OpenAPI description mentions the HTTP method. Check the actual request and Syrve's response."
    if status == "404":
        if "excluded from balances" in source:
            return "The document identified by excludedDocumentId was not found."
        entity = source.removesuffix(" not found")
        if entity in NOT_FOUND:
            return f"Resource not found ({NOT_FOUND[entity]}). Check its ID and organization."
    if status == "409":
        if "no payment transactions found" in source:
            return "No manual payment transactions were found for the invoice, or Syrve could not cancel them."
        if "no transactions found" in source:
            return "The document has no transactions yet. Retry later once it is ready."
        if "draft status" in source:
            return "The document is no longer in NEW status. Editing requires a draft."
        if "counteragent" in source:
            return "A counterparty with matching unique fields already exists. Check the code, GLN, tax ID, and name."
    if status == "410" and route == "POST /api/1/commands/status":
        return "The command ID is unknown or its status is no longer retained."
    if status in {"502", "504"} and "rms" in source:
        if status == "502":
            return "Syrve reports an RMS failure."
        return "Syrve timed out waiting for RMS."
    return STATUS_NOTES.get(status, "OpenAPI lists this status. Check the error body for the cause.")
