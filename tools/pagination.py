"""Generate typed page helpers and a limits index for supported OpenAPI paging shapes."""

from dataclasses import dataclass
import re
import subprocess

from reference import schema_properties, source_type
from semantics import pagination_limits
from type_names import preferred_type

PACKAGE = "syrvecloud"
RUSSIAN = False


class GoFields:
    def __init__(self, source, aliases):
        self.structs = dict(re.findall(r"^type (\w+) struct {\n(.*?)^}", source, re.M | re.S))
        self.aliases = {public: wire for wire, public in aliases.items()}
        self.aliases.update(re.findall(r"^type (\w+) = (\w+)$", source, re.M))

    def resolve(self, name):
        name = name.lstrip("*")
        while name in self.aliases:
            name = self.aliases[name]
        return {
            wire: (go, kind)
            for go, kind, wire in re.findall(
                r'^\s*(\w+)[ \t]+(\S+)[ \t]+\x60json:"([^",]+)',
                self.structs[name], re.M,
            )
        }


@dataclass
class Pagination:
    op: object
    shape: str
    limit: str
    position: str
    records: str
    count: str
    extra: tuple
    limits: dict
    request_fields: dict
    response_fields: dict
    item_type: str
    default_size: int
    retry_seconds: int

    @property
    def subject(self):
        return re.sub(r"^(Get|List)", "", self.op.name)

    @property
    def page_method(self):
        return "Iter" + self.subject + "Pages"

    @property
    def collect_method(self):
        if self.shape == "cursor" or self.extra:
            return ""
        return "ListAll" + self.subject

    @property
    def call_suffix(self):
        if self.op.uses_timeout:
            return ", timeoutSeconds"
        if self.op.has_params:
            return ", params"
        return ""

    def row_expression(self):
        field, kind = self.response_fields[self.records]
        access = f"page.{field}"
        return f"pageItems({access})" if kind.startswith("*") else access


def describe_pagination(spec, operations, source, aliases):
    go = GoFields(source, aliases)
    schemas = spec["components"]["schemas"]
    result = {}
    for op in operations:
        _, request = schema_properties(source_type(op.spec.get("requestBody", {})), schemas)
        if {"limit", "offset"} <= request.keys():
            shape, limit, position = "offset", "limit", "offset"
        elif {"pageSize", "pageNumber"} <= request.keys():
            shape, limit, position = "number", "pageSize", "pageNumber"
        elif {"pageSize", "page"} <= request.keys():
            shape, limit, position = "number", "pageSize", "page"
        elif {"pageSize", "revision", "lastTransactionId"} <= request.keys():
            shape, limit, position = "cursor", "pageSize", "revision"
        else:
            continue
        _, response = schema_properties(source_type(op.spec["responses"]["200"]), schemas)
        response_fields = go.resolve(op.response_type)
        arrays = [name for name in response if response_fields.get(name, ("", ""))[1].lstrip("*").startswith("[]")]
        records = "items" if "items" in arrays else arrays[0] if len(arrays) == 1 else ""
        if not records:
            raise ValueError(f"{op.route}: identify the paginated response array")
        extra = tuple(sorted(set(arrays) - {records}))
        if extra and (op.route != "POST /api/nomenclature/v3/assembly-chart/list" or
                      extra != ("deletedAssemblyChartIds", "preparedCharts")):
            raise ValueError(f"{op.route}: review companion pagination arrays {extra}")
        count = "totalCount" if "totalCount" in response else ""
        if op.route == "POST /api/nomenclature/v3/assembly-chart/list":
            count = "count"
        limits = pagination_limits(limit, request[limit]) | request[limit]
        item_type = preferred_type(response_fields[records][1].lstrip("*").removeprefix("[]"), aliases)
        if shape == "offset":
            default_size = limits.get("default", max(limits.get("minimum", 1), min(100, limits.get("maximum", 100))))
        else:
            default_size = 0
        retry_seconds = 60 if op.route == "POST /api/1/loyalty/iiko/coupons/by_series" else 1
        result[op.route] = Pagination(op, shape, limit, position, records, count, extra, limits,
                                      go.resolve(op.request_type), response_fields, item_type, default_size, retry_seconds)
    names = [name for page in result.values() for name in (page.page_method, page.collect_method) if name]
    if len(set(names)) != len(names):
        raise ValueError("duplicate pagination method")
    return result


def argument_pointer(field, actual, default_zero=False):
    if actual == "*int":
        return f"body.{field}"
    if actual == "int":
        return f"defaultPageValue(body.{field})" if default_zero else f"&body.{field}"
    if actual == "*int32":
        return f"int32PageValue(body.{field})"
    if actual == "int32":
        return f"new(int(body.{field}))"
    if actual == "nullable.Nullable[int32]":
        return f"nullablePageValue(body.{field})"
    raise ValueError(f"unsupported pagination field {field} {actual}")


def argument_setter(actual, value):
    if actual == "*int":
        return f"&{value}"
    if actual == "int":
        return value
    if actual == "*int32":
        return f"new(int32({value}))"
    if actual == "int32":
        return f"int32({value})"
    if actual == "nullable.Nullable[int32]":
        return f"nullable.NewNullableWithValue(int32({value}))"
    raise ValueError(f"unsupported pagination value {actual}")


def numbered_source(page, request):
    size, size_type = page.request_fields[page.limit]
    position, position_type = page.request_fields[page.position]
    limits = page.limits
    maximum = limits.get("maximum", 0)
    if "int32" in size_type and not maximum:
        maximum = "math.MaxInt32"
    unlimited = limits.get("unlimited")
    single_zero = bool(unlimited or "countOnly" in limits)
    single_negative = unlimited == "<=0"
    total = f"page.{page.response_fields[page.count][0]}" if page.count else "nil"
    return [
        "return numberedPages(ctx, numberedPageConfig{",
        f"limit: {argument_pointer(size, size_type, not single_zero)},",
        f"position: {argument_pointer(position, position_type)},",
        f"defaultLimit: {page.default_size},",
        *([f"minLimit: {limits['minimum']},"] if limits.get("minimum", 0) > 1 else []),
        *([f"maxLimit: {maximum},"] if maximum else []),
        *(["maxPosition: math.MaxInt32,"] if "int32" in position_type else []),
        *(["singlePageAtZero: true,"] if single_zero else []),
        *(["singlePageAtNegative: true,"] if single_negative else []),
        *(["requirePosition: true,"] if page.position == "page" else []),
        *(["byPageNumber: true,"] if page.shape == "number" else []),
        *([f"retryBase: {page.retry_seconds} * time.Second,"] if page.retry_seconds != 1 else []),
        f"}}, func(limit, position int) ({page.op.response_type}, error) {{",
        "body := body",
        f"body.{size} = {argument_setter(size_type, 'limit')}",
        f"body.{position} = {argument_setter(position_type, 'position')}",
        f"return c.{page.op.name}(ctx, {request}{page.call_suffix})",
        f"}}, func(page {page.op.response_type}) (int, *int) {{",
        f"return len({page.row_expression()}), {total}",
        "})",
    ]


def cursor_source(page, request):
    return [
        "return transactionPages(ctx, int(body.PageSize), transactionCursor{revision: body.Revision, id: body.LastTransactionId},",
        f"func(cursor transactionCursor) ({page.op.response_type}, error) {{",
        "body := body",
        "body.Revision = cursor.revision",
        "body.LastTransactionId = cursor.id",
        f"return c.{page.op.name}(ctx, {request}{page.call_suffix})",
        "},",
        f"func(page {page.op.response_type}) (int, transactionCursor) {{",
        f"return len({page.row_expression()}), transactionCursor{{revision: page.LastRevision, id: page.LastTransactionId}}",
        "})",
    ]


def method_source(page):
    op = page.op
    doc = [f"// {page.page_method} reads complete pages from {op.name} and retries HTTP 429."]
    doc.append("// Pass a context deadline to bound the traversal and retry waits.")
    if op.deprecated:
        doc.extend(["//", f"// Deprecated: {op.name} is deprecated by the API provider."])
    signature = f"func (c *Connection) {page.page_method}({op.go_params()}) iter.Seq2[{op.response_type}, error] {{"
    if op.request_type.startswith("*"):
        init = [f"var body {op.request_type[1:]}", "if request != nil { body = *request }"]
        request = "&body"
    else:
        init = ["body := request"]
        request = "body"
    src = cursor_source(page, request) if page.shape == "cursor" else numbered_source(page, request)
    return [*doc, signature, *init, *src, "}", ""]


def collector_source(page):
    name = page.collect_method
    if not name or name == "ListAllNomenclatureProductsV2":
        return []
    doc = [
        f"// {name} collects the records from {page.page_method}.",
        "// If any page fails, it returns a nil slice and the error.",
    ]
    if page.op.deprecated:
        doc.extend(["//", f"// Deprecated: {page.op.name} is deprecated by the API provider."])
    return [
        *doc,
        f"func (c *Connection) {name}({page.op.go_params()}) ([]{page.item_type}, error) {{",
        f"return collectPageItems(ctx, c.{page.page_method}(ctx, request{page.call_suffix}),",
        f"func(page {page.op.response_type}) []{page.item_type} {{ return {page.row_expression()} }})",
        "}", "",
    ]


def generate_pagination(pages):
    imports = ['"context"', '"iter"', '"math"']
    if any(page.retry_seconds != 1 for page in pages.values()):
        imports.append('"time"')
    if any("nullable.Nullable[int32]" in {t for _, t in page.request_fields.values()} for page in pages.values()):
        imports.extend(["", '"github.com/oapi-codegen/nullable"'])
    code = ["// Code generated by tools/openapi.py. DO NOT EDIT.", "", f"package {PACKAGE}", "",
            "import (", *imports, ")", ""]
    for page in pages.values():
        code.extend(method_source(page))
        code.extend(collector_source(page))
    return subprocess.run(["gofmt"], input="\n".join(code).encode(), stdout=subprocess.PIPE, check=True).stdout

def wording(english, russian):
    return russian if RUSSIAN else english


def code(value):
    return "\x60" + str(value) + "\x60"


def pagination_limit_text(page):
    s = page.limits
    chunks = []
    if "minimum" in s:
        chunks.append(wording("min", "мин.") + " " + str(s["minimum"]))
    if "maximum" in s:
        chunks.append(wording("max", "макс.") + " " + str(s["maximum"]))
    else:
        chunks.append(wording("max unspecified", "макс. не указан"))
    if "default" in s:
        chunks.append(wording("API default", "по умолчанию в API") + " " + str(s["default"]))
    if s.get("unlimited"):
        chunks.append(code(s["unlimited"]) + wording(" means unlimited", " означает без лимита"))
    if s.get("omittedUnlimited"):
        chunks.append(wording("omitting the field is unlimited", "пропуск поля означает без лимита"))
    if "countOnly" in s:
        chunks.append(code(s["countOnly"]) + wording(" returns the total only", " возвращает только общее количество"))
    if page.default_size:
        chunks.append(wording("SDK starts at", "SDK по умолчанию") + " " + str(page.default_size))
    else:
        chunks.append(wording("supply a positive page size", "укажите положительный размер страницы"))
    return f"{code(page.limit)} · " + ", ".join(chunks)


def strategy_text(page):
    position = code(page.position)
    records = code(page.records)
    if page.shape == "cursor":
        return wording("Cursor using \x60revision\x60 and \x60lastTransactionId\x60", "Курсор по \x60revision\x60 и \x60lastTransactionId\x60")
    if page.position == "page":
        return wording("Page number from an explicit \x60page\x60", "Номер страницы с явно заданного \x60page\x60")
    if page.shape == "number":
        return wording("Zero-based page number", "Номер страницы с нуля")
    return position + wording(f" advances by the number of records in {records}", f" увеличивается на число записей в {records}")


def pagination_notes(page):
    end = wording("The iterator stops on an empty page", "Итератор останавливается на пустой странице")
    if page.count:
        end += wording(f" or when it reaches {code(page.count)}", f" или при достижении {code(page.count)}")
    notes = [strategy_text(page) + ". " + end + "."]
    if page.extra:
        notes.append(wording(
            "Each page retains \x60preparedCharts\x60, \x60deletedAssemblyChartIds\x60, and \x60knownRevision\x60. Keep the starting \x60knownRevision\x60 fixed across the traversal. Save the returned revision for the next sync after processing all pages.",
            "На каждой странице сохраняются \x60preparedCharts\x60, \x60deletedAssemblyChartIds\x60 и \x60knownRevision\x60. Исходная \x60knownRevision\x60 используется на всех страницах. Сохраните полученную ревизию для следующей синхронизации после обработки всех страниц.",
        ))
    if page.op.route in {"POST /api/finance/v1/account/list", "POST /api/finance/v1/cash-flow-category/list"}:
        notes.append(wording(
            "\x60count\x60 is the number of records on the current page.",
            "\x60count\x60 показывает количество записей на текущей странице.",
        ))
    if page.shape == "cursor":
        notes.append(wording(
            "The SDK copies \x60lastRevision\x60 and \x60lastTransactionId\x60 to the next request. A nonempty page without a usable advancing cursor returns an error.",
            "SDK переносит \x60lastRevision\x60 и \x60lastTransactionId\x60 в следующий запрос. Если непустая страница не даёт нового курсора, обход завершается ошибкой.",
        ))
    if page.shape in {"number", "cursor"}:
        notes.append(wording(
            "Supply an explicit positive \x60pageSize\x60. The server may apply a lower page size, so a short page does not finish the traversal.",
            "Укажите положительный \x60pageSize\x60. Сервер может вернуть меньше записей, чем запрошено. Обход продолжается до пустой страницы.",
        ))
    if page.limits.get("unlimited") or "countOnly" in page.limits:
        notes.append(wording(
            "An explicit unlimited or count-only value makes one page request. The SDK's default page size is used when the limit is omitted.",
            "Явное значение «без лимита» или «только подсчёт» выполняет один запрос. При пропуске лимита итератор использует свой размер страницы по умолчанию.",
        ))
    group = re.search(r"Restriction group:\s*\x60([^\x60]+)\x60", page.op.spec.get("description", ""))
    if group:
        notes.append(wording("Rate-limit group", "Группа лимита частоты") + " — " + code(group[1]) + ".")
    if page.retry_seconds != 1:
        notes.append(wording(
            "iiko documents two requests per 60 seconds per API key for this route. Without \x60Retry-After\x60, the first retry waits 60 seconds.",
            "Для этого метода iiko указывает два запроса за 60 секунд на API-ключ. Без \x60Retry-After\x60 первый повтор ждёт 60 секунд.",
        ) + " [iiko rate limits](https://api.iiko.help/docs/en/concepts/rate-limits/#loyalty-server-limits)")
    elif "/loyalty/iiko/customer/transactions/" in page.op.route:
        notes.append(wording(
            "iiko documents up to five requests per second per API key for this route.",
            "Для этого метода iiko указывает до пяти запросов в секунду на API-ключ.",
        ) + " [iiko rate limits](https://api.iiko.help/docs/en/concepts/rate-limits/#loyalty-server-limits)")
    return notes


def doc_section(page):
    op = page.op
    call = op.call_args()
    if op.request_type.startswith("*"):
        call = call.replace("ctx, request", "ctx, &request", 1)
    field, kind = page.response_fields[page.records]
    rows = (["    if page."+field+" != nil {", "        fmt.Println(len(*page."+field+"))", "    }"]
            if kind.startswith("*") else ["    fmt.Println(len(page."+field+"))"])
    result = [
        f'<a name="{op.name.lower()}-pagination"></a>',
        "",
        "### " + wording("Pagination", "Пагинация"),
        "",
        f"[{wording('All pagination limits', 'Лимиты всех методов')}](../pagination-methods.md).",
        "",
        pagination_limit_text(page) + ".",
        "",
        *pagination_notes(page),
        "",
        "~~~go",
        f"{page.page_method}({op.go_params()}) iter.Seq2[{op.response_type}, error]",
        "~~~",
        "",
        wording("Use the request described above, retaining its filters and required fields.",
                "Используйте запрос, описанный выше, с его фильтрами и обязательными полями."),
        "",
        "~~~go",
        f"for page, err := range conn.{page.page_method}({call}) {{",
        "    if err != nil {",
        "        return err",
        "    }",
        *rows,
        "}",
        "~~~",
        "",
    ]
    name = page.collect_method
    if name:
        result.extend([
            wording("To collect the records into a single slice, use the same request.",
                    "Чтобы собрать записи в один срез, передайте тот же запрос."),
            "",
            "~~~go",
            f"records, err := conn.{name}({call})",
            "if err != nil {",
            "    return err",
            "}",
            "fmt.Println(len(records))",
            "~~~",
            "",
        ])
    return result


def generate_index(pages, operation_links):
    active = sum(not page.op.deprecated for page in pages.values())
    lead = (f"Действующих маршрутов: {active}. Устаревших: {len(pages) - active}." if RUSSIAN else
            f"{active} active routes and {len(pages) - active} deprecated routes.")
    lines = [
        "<!-- Generated by tools/openapi.py. -->",
        "",
        "# " + wording("Paginated operations and limits", "Методы с пагинацией и их ограничения"),
        "",
        lead,
        "",
        wording("Click a route for the typed iterator, request example, response models, and route-specific notes.",
                "Откройте маршрут, чтобы найти типизированный итератор, пример запроса, модели ответа и особенности метода."),
        "",
        f"[{wording('How to use pagination and HTTP 429 retries', 'Как использовать пагинацию и повторы после HTTP 429')}](pagination.md)",
        "",
        wording("| HTTP | SDK iterator | Limits | Continuation | Response array |",
                "| HTTP | Итератор SDK | Лимиты | Продолжение | Массив ответа |"),
        "| --- | --- | --- | --- | --- |",
    ]
    for route, page in sorted(pages.items()):
        _, link = operation_links[route]
        deprecated = " · deprecated" if page.op.deprecated else ""
        pos = code(page.position)
        if page.count:
            pos += " · " + code(page.count)
        if page.shape == "cursor":
            pos += " · " + code("lastTransactionId")
        lines.append(
            f"| [{code(route)}](reference/{link}){deprecated} | [{code(page.page_method)}](reference/{link}-pagination) | "
            f"{pagination_limit_text(page)} | {pos} | {code(page.records)} |"
        )
    return "\n".join([*lines, ""])
