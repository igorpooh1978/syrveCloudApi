#!/usr/bin/env python3
"""Generate the SDK or compare its baseline against the public Syrve Cloud contract."""
import argparse
import hashlib
import json
import re
import subprocess
import sys
import tempfile
import urllib.request
from pathlib import Path

from pagination import describe_pagination, doc_section, generate_index, generate_pagination
from reference import connection_name, describe_operations, generate_methods, generate_reference, tag_slug, write_reference
from semantics import pagination_limits
from type_names import generate_aliases, package_symbols, public_aliases

ROOT = Path(__file__).resolve().parents[1]
UPSTREAM = "https://api-eu.syrve.live/api-docs/docs"
GENERATOR = "github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0"
BASELINE = ROOT / "docs" / "contract.json"
METHODS = {"get", "put", "post", "delete", "options", "head", "patch", "trace"}
PROSE = {"description", "summary", "example", "examples", "externalDocs", "title", "x-logo"}
MEMBER_MAPS = {"properties", "schemas", "paths", "responses", "x-webhooks", "mapping"}


def contract_node(value, member_map=False):
    """Keep the wire contract and omit Syrve's prose and sample values."""
    if isinstance(value, dict):
        return {
            key: contract_node(item, not member_map and key in MEMBER_MAPS)
            for key, item in value.items()
            if member_map or key not in PROSE
        }
    if isinstance(value, list):
        return [contract_node(item) for item in value]
    return value


def fingerprint(value):
    canonical = json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(canonical.encode()).hexdigest()


def load_contract(source):
    if source:
        spec = json.loads(source.read_text(encoding="utf-8-sig"))
    else:
        with urllib.request.urlopen(UPSTREAM, timeout=60) as response:
            spec = json.load(response)
    if not spec["openapi"].startswith("3.0.") or not spec["paths"] or not spec["components"]["schemas"]:
        raise ValueError("unexpected Syrve Cloud OpenAPI format")
    return spec


def operation_name(path, method, operations):
    parts = re.findall(r"[a-zA-Z0-9]+", path.removeprefix("/api/"))
    if parts[0].isdigit():
        parts[0] = "v" + parts[0]
    name = "".join(part[:1].upper() + part[1:] for part in parts)
    if method != "post" and "post" in operations:
        name += method.title()
    return name


def pagination_snapshot(node, path=()):
    if isinstance(node, dict):
        for field, info in node.get("properties", {}).items():
            limits = pagination_limits(field, info)
            if limits:
                yield "/".join((*path, "properties", field)), limits
        for key, value in node.items():
            if key not in PROSE:
                yield from pagination_snapshot(value, (*path, key))
    elif isinstance(node, list):
        for index, value in enumerate(node):
            yield from pagination_snapshot(value, (*path, str(index)))


def snapshot(spec):
    operations = {}
    seen = set()
    connection_names = set()
    for path, path_item in sorted(spec["paths"].items()):
        for method, operation in sorted(path_item.items()):
            if method not in METHODS:
                continue
            name = operation_name(path, method, path_item)
            if name in seen:
                raise ValueError("duplicate Go operation name: " + name)
            seen.add(name)
            route = method.upper() + " " + path
            conn_name = connection_name(route)
            if conn_name in connection_names:
                raise ValueError("duplicate Connection method: " + conn_name)
            connection_names.add(conn_name)
            wire_contract = contract_node(operation)
            wire_contract.pop("deprecated", None)
            operations[route] = {
                "go": name,
                "connection": conn_name,
                "tags": operation.get("tags", []),
                "deprecated": operation.get("deprecated", False),
                "responses": sorted(operation["responses"]),
                "sha256": fingerprint({
                    "pathParameters": contract_node(path_item.get("parameters", [])),
                    "operation": wire_contract,
                }),
            }
    schemas = spec["components"]["schemas"]
    return {
        "source": UPSTREAM,
        "openapi": spec["openapi"],
        "operations": operations,
        "pagination": dict(pagination_snapshot({"schemas": schemas, "paths": spec["paths"]})),
        "schemas": {name: fingerprint(contract_node(schema)) for name, schema in schemas.items()},
        "webhooks": {
            name: fingerprint(contract_node(schema))
            for name, schema in spec.get("x-webhooks", {}).items()
        },
    }


def schema_comment(schema):
    """Annotate inline properties while leaving reference objects intact."""
    if not isinstance(schema, dict) or "$ref" in schema:
        return
    # The upstream document contains a few human-readable spellings in type.
    shorthand = {
        "bool": {"type": "boolean"},
        "int": {"type": "integer"},
        "float": {"type": "number", "format": "float"},
        "uuid": {"type": "string", "format": "uuid"},
        "enum": {"type": "string"},
        "Array of strings <uuid>": {"type": "array", "items": {"type": "string", "format": "uuid"}},
        "integer <int32>": {"type": "integer", "format": "int32"},
        "integer <int64>": {"type": "integer", "format": "int64"},
    }
    value_type = schema.get("type", "")
    if value_type in shorthand:
        schema.update(shorthand[value_type])
    elif value_type.startswith("constant string '") and value_type.endswith("'"):
        schema.update(type="string", enum=[value_type.removeprefix("constant string '")[:-1]])
    required = set(schema.get("required", []))
    for name, field in schema.get("properties", {}).items():
        if "$ref" not in field:
            presence = "Required" if name in required else "Optional"
            nullability = " Accepts null." if field.get("nullable", False) else ""
            field["description"] = f"{presence} JSON field {name}.{nullability}"
        schema_comment(field)
    for name in ("items", "additionalProperties"):
        schema_comment(schema.get(name))
    for name in ("allOf", "anyOf", "oneOf"):
        for member in schema.get(name, []):
            schema_comment(member)


def prepare(spec, state):
    clean = contract_node(spec)
    clean["info"]["title"] = "Syrve Cloud API"
    for schema in clean["components"]["schemas"].values():
        schema_comment(schema)
    # Omitted and empty codes have the same meaning for Syrve product writes.
    # Preserve the published Go string while omitting its zero value on the wire.
    for name in ("NomenclatureProductCreateRequest", "NomenclatureProductUpdateRequest"):
        schema = clean["components"]["schemas"].get(name, {})
        code = schema.get("properties", {}).get("code", {})
        if code.get("type") == "string" and "code" not in schema.get("required", ()):
            code["x-go-type-skip-optional-pointer"] = True
    for route, entry in state["operations"].items():
        method, path = route.split(" ", 1)
        operation = clean["paths"][path][method.lower()]
        operation["operationId"] = entry["go"]
        operation["summary"] = route
        operation["parameters"] = [
            param for param in operation.get("parameters", [])
            if (param.get("in"), param.get("name", "").lower()) != ("header", "authorization")
        ]
        for param in operation["parameters"]:
            if param.get("name") == "Timeout" and param.get("in") == "header":
                param["description"] = "Optional Syrve Cloud request timeout in seconds."
        for media in operation.get("requestBody", {}).get("content", {}).values():
            schema_comment(media.get("schema"))
        for response in operation["responses"].values():
            if "$ref" not in response:
                response["description"] = "HTTP response."
            for media in response.get("content", {}).values():
                schema_comment(media.get("schema"))
    return clean


def generate(spec, state):
    with tempfile.TemporaryDirectory() as work:
        normalized = Path(work) / "openapi.json"
        normalized.write_text(json.dumps(prepare(spec, state), sort_keys=True), encoding="utf-8")
        generated = Path(work) / "api.gen.go"
        subprocess.run(["go", "run", GENERATOR, "-config", "tools/codegen.yaml",
                        "-o", str(generated), str(normalized)], cwd=ROOT, check=True)
        code = generated.read_text(encoding="utf-8")
        methods = set(re.findall(r"^func \(c \*ClientWithResponses\) (\w+)WithResponse\(", code, re.M))
        missing = {entry["go"] for entry in state["operations"].values()} - methods
        if missing:
            raise ValueError("missing generated operations: " + ", ".join(sorted(missing)))
        alias_file = ROOT / "models.gen.go"
        previous = alias_file.read_text(encoding="utf-8") if alias_file.exists() else ""
        hand_written_symbols = set()
        for source in ROOT.glob("*.go"):
            if not source.name.endswith((".gen.go", "_test.go")):
                hand_written_symbols.update(package_symbols(source.read_text(encoding="utf-8")))
        aliases = public_aliases(code, previous, hand_written_symbols)
        alias_code = generate_aliases(aliases)
        operations = describe_operations(spec, state, code, aliases)
        methods_code = generate_methods(operations)
        pages = describe_pagination(spec, operations, code, aliases)
        page_sections = {route: doc_section(page) for route, page in pages.items()}
        pagination_code = generate_pagination(pages)
        index, reference = generate_reference(operations, spec, state, code, alias_code.decode("utf-8"), aliases, page_sections)
        pagination_links = {
            op.route: (op.name, f"{tag_slug(next(iter(op.tags), 'Other'))}.md#{op.name.lower()}")
            for op in operations
        }
        pagination_index = generate_index(pages, pagination_links)
        (ROOT / "api.gen.go").write_bytes(generated.read_bytes())
    alias_file.write_bytes(alias_code)
    (ROOT / "methods.gen.go").write_bytes(methods_code)
    (ROOT / "pagination.gen.go").write_bytes(pagination_code)
    (ROOT / "docs" / "pagination-methods.md").write_text(pagination_index, encoding="utf-8", newline="\n")
    write_reference(index, reference)
    BASELINE.write_text(json.dumps(state, indent=2, sort_keys=True, ensure_ascii=False) + "\n",
                        encoding="utf-8", newline="\n")


def compare(state):
    previous = json.loads(BASELINE.read_text(encoding="utf-8"))
    changed = False
    if previous["openapi"] != state["openapi"]:
        print(f'OpenAPI version: {previous["openapi"]} -> {state["openapi"]}')
        changed = True
    for kind in ("operations", "schemas", "webhooks", "pagination"):
        old, new = previous.get(kind, {}), state[kind]
        for name in sorted(new.keys() - old.keys()):
            note = " (deprecated)" if kind == "operations" and new[name]["deprecated"] else ""
            print(f"+ {kind}: {name}{note}")
            changed = True
        for name in sorted(old.keys() - new.keys()):
            note = " (previously deprecated)" if kind == "operations" and old[name]["deprecated"] else ""
            print(f"- {kind}: {name}{note}")
            changed = True
        for name in sorted(old.keys() & new.keys()):
            before, after = old[name], new[name]
            if kind == "operations":
                was_deprecated = before.get("deprecated", False)
                is_deprecated = after.get("deprecated", False)
                if was_deprecated != is_deprecated:
                    marker = "!" if is_deprecated else "~"
                    change = "deprecated" if is_deprecated else "deprecated flag cleared"
                    print(f"{marker} {kind}: {name} ({change})")
                    changed = True
                before = {key: value for key, value in before.items() if key != "deprecated"}
                after = {key: value for key, value in after.items() if key != "deprecated"}
            if before != after:
                detail = f" ({before} -> {after})" if kind == "pagination" else ""
                print(f"~ {kind}: {name}{detail}")
                changed = True
    if not changed:
        print(f'No contract changes ({len(state["operations"])} operations, '
              f'{len(state["schemas"])} schemas, {len(state["webhooks"])} webhooks).')
    return int(changed)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["generate", "check"])
    parser.add_argument("--spec", type=Path, help="use a local copy of the upstream OpenAPI JSON")
    args = parser.parse_args()
    try:
        spec = load_contract(args.spec)
        state = snapshot(spec)
        if args.command == "check":
            return compare(state)
        generate(spec, state)
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError) as err:
        print(f"cannot {args.command} Syrve Cloud contract: {err}", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
