#!/usr/bin/env python3
"""Extract API contract from Coolify Laravel source code.

Reads models, controllers, and migrations to produce a machine-readable
contract JSON. This is the single source of truth for the Terraform
provider's client structs, schema attributes, validators, and defaults.

Usage:
    python3 scripts/extract-contract.py /path/to/coolify [--version v4.0.1]
"""

import argparse
import json
import re
import sys
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Optional


def extract_fillable(content: str) -> list[str]:
    """Extract $fillable array from a Laravel model."""
    m = re.search(r"protected\s+\$fillable\s*=\s*\[(.*?)\];", content, re.DOTALL)
    if not m:
        return []
    return re.findall(r"'([^']+)'", m.group(1))


def extract_guarded(content: str) -> list[str]:
    """Extract $guarded array from a Laravel model."""
    m = re.search(r"protected\s+\$guarded\s*=\s*\[(.*?)\];", content, re.DOTALL)
    if not m:
        return []
    return re.findall(r"'([^']+)'", m.group(1))


def extract_casts(content: str) -> dict[str, str]:
    """Extract $casts array or casts() method from a Laravel model."""
    casts = {}
    # Method style: protected function casts(): array { return [...]; }
    m = re.search(
        r"protected\s+function\s+casts\(\).*?return\s*\[(.*?)\];",
        content,
        re.DOTALL,
    )
    if m:
        for key, val in re.findall(r"'([^']+)'\s*=>\s*'([^']+)'", m.group(1)):
            casts[key] = val
        return casts
    # Property style: protected $casts = [...];
    m = re.search(r"protected\s+\$casts\s*=\s*\[(.*?)\];", content, re.DOTALL)
    if m:
        for key, val in re.findall(r"'([^']+)'\s*=>\s*'([^']+)'", m.group(1)):
            casts[key] = val
    return casts


def extract_hidden(content: str) -> list[str]:
    """Extract $hidden array from a Laravel model."""
    m = re.search(r"protected\s+\$hidden\s*=\s*\[(.*?)\];", content, re.DOTALL)
    if not m:
        return []
    return re.findall(r"'([^']+)'", m.group(1))


def extract_appends(content: str) -> list[str]:
    """Extract $appends array from a Laravel model."""
    m = re.search(r"protected\s+\$appends\s*=\s*\[(.*?)\];", content, re.DOTALL)
    if not m:
        return []
    return re.findall(r"'([^']+)'", m.group(1))


def extract_model_attributes(content: str) -> dict:
    """Extract $attributes array (model defaults) from a Laravel model."""
    attrs = {}
    m = re.search(
        r"protected\s+\$attributes\s*=\s*\[(.*?)\];", content, re.DOTALL
    )
    if not m:
        return attrs
    block = m.group(1)
    for key, val in re.findall(r"'([^']+)'\s*=>\s*(.+?)(?:,\s*$|\s*$)", block, re.MULTILINE):
        attrs[key] = _parse_php_value(val.strip().rstrip(","))
    return attrs


def _parse_php_value(val: str):
    """Parse a PHP literal value to a Python value."""
    val = val.strip()
    if val in ("true", "True"):
        return True
    if val in ("false", "False"):
        return False
    if val in ("null", "NULL"):
        return None
    if val.startswith("'") and val.endswith("'"):
        return val[1:-1]
    if val.startswith('"') and val.endswith('"'):
        return val[1:-1]
    try:
        return int(val)
    except ValueError:
        pass
    try:
        return float(val)
    except ValueError:
        pass
    return val


def _extract_up_method(content: str) -> str:
    """Extract only the up() method body from a migration.

    Laravel migrations have up() and down() methods. The down() method
    reverses the change and must not be processed, or its values overwrite
    the up() values (e.g., default(null) in up, default('0') in down).
    """
    m = re.search(
        r"public\s+function\s+up\s*\(\s*\)\s*(?::\s*void\s*)?\{(.*)",
        content,
        re.DOTALL,
    )
    if not m:
        return content  # fallback: use entire file
    body = m.group(1)
    depth = 1
    for i, ch in enumerate(body):
        if ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0:
                return body[:i]
    return body


def parse_migration_columns(migration_dir: Path, table_name: str) -> dict:
    """Parse all migrations for a table and build the final column schema."""
    columns = {}
    migration_files = sorted(migration_dir.glob("*.php"))

    for mig_file in migration_files:
        content = mig_file.read_text(errors="replace")
        if table_name not in content:
            continue
        # Skip if it's about a different table with a similar name
        # e.g. 'application_settings' when looking for 'applications'
        if table_name == "applications" and "application_settings" in mig_file.name:
            continue

        up_content = _extract_up_method(content)
        _parse_create_table(up_content, table_name, columns)
        _parse_alter_table(up_content, table_name, columns)

    return columns


def _parse_create_table(content: str, table_name: str, columns: dict):
    """Parse Schema::create() for a table."""
    pattern = (
        r"Schema::create\(\s*'" + re.escape(table_name) + r"'"
        r".*?function\s*\(.*?\)\s*\{(.*?)\}\s*\)"
    )
    m = re.search(pattern, content, re.DOTALL)
    if not m:
        return
    _extract_column_defs(m.group(1), columns)


def _parse_alter_table(content: str, table_name: str, columns: dict):
    """Parse Schema::table() for ALTER operations."""
    pattern = (
        r"Schema::table\(\s*'" + re.escape(table_name) + r"'"
        r".*?function\s*\(.*?\)\s*\{(.*?)\}\s*\)"
    )
    for m in re.finditer(pattern, content, re.DOTALL):
        block = m.group(1)
        _extract_column_defs(block, columns)
        # Handle dropColumn
        for drop_match in re.finditer(
            r"\$table->dropColumn\(\s*'([^']+)'\s*\)", block
        ):
            columns.pop(drop_match.group(1), None)
        # Handle dropColumn with array
        for drop_match in re.finditer(
            r"\$table->dropColumn\(\s*\[(.*?)\]\s*\)", block, re.DOTALL
        ):
            for col in re.findall(r"'([^']+)'", drop_match.group(1)):
                columns.pop(col, None)


def _extract_column_defs(block: str, columns: dict):
    """Extract column definitions from a migration block."""
    # Match: $table->type('name')...;
    col_pattern = re.compile(
        r"\$table->(\w+)\(\s*'([^']+)'(?:\s*,\s*(?:(\d+)|(\[[^\]]*\])))?\s*\)(.*?);",
        re.DOTALL,
    )
    for match in col_pattern.finditer(block):
        col_type = match.group(1)
        col_name = match.group(2)
        col_length = match.group(3)  # numeric arg (e.g., string length)
        col_array = match.group(4)   # array arg (e.g., enum values)
        chain = match.group(5)

        # Skip non-column methods
        if col_type in (
            "dropColumn", "renameColumn", "unique", "index",
            "foreign", "dropForeign", "dropUnique", "dropIndex",
            "primary", "dropPrimary",
        ):
            continue

        type_map = {
            "string": "string",
            "text": "text",
            "longText": "longText",
            "boolean": "boolean",
            "integer": "integer",
            "unsignedInteger": "integer",
            "bigInteger": "bigInteger",
            "unsignedBigInteger": "bigInteger",
            "timestamp": "timestamp",
            "enum": "enum",
            "json": "json",
            "float": "float",
            "decimal": "decimal",
            "smallInteger": "smallInteger",
            "tinyInteger": "tinyInteger",
            "foreignId": "bigInteger",
            "id": "bigInteger",
        }

        mapped_type = type_map.get(col_type, col_type)
        if mapped_type == col_type and col_type not in type_map:
            # Skip morphs, timestamps, softDeletes handled separately
            if col_type in ("morphs", "nullableMorphs", "timestamps", "softDeletes"):
                _handle_special_column(col_type, col_name, columns)
                continue
            continue

        nullable = "->nullable()" in chain or "->nullable(true)" in chain
        default = None
        default_match = re.search(r"->default\(\s*(.+?)\s*\)", chain)
        if default_match:
            default = _parse_php_value(default_match.group(1))

        col_info = {
            "type": mapped_type,
            "nullable": nullable,
            "default": default,
        }
        if col_length:
            col_info["max_length"] = int(col_length)
        elif mapped_type == "string":
            col_info["max_length"] = 255

        # Detect enum values from the captured array argument
        if col_type == "enum" and col_array:
            col_info["enum_values"] = re.findall(r"'([^']+)'", col_array)

        # If this is a ->change() migration and the column already exists,
        # merge only the explicitly-set properties instead of replacing
        # the entire entry. This preserves max_length, enum_values, etc.
        # from the original Schema::create() definition.
        is_change = "->change()" in chain
        if is_change and col_name in columns:
            existing = columns[col_name]
            existing["type"] = mapped_type
            if default_match:
                existing["default"] = default
            if "->nullable()" in chain or "->nullable(true)" in chain:
                existing["nullable"] = nullable
            if col_length:
                existing["max_length"] = int(col_length)
        else:
            columns[col_name] = col_info

    # Handle timestamps()
    if "$table->timestamps()" in block:
        for ts in ("created_at", "updated_at"):
            columns[ts] = {"type": "timestamp", "nullable": True, "default": None}

    # Handle softDeletes()
    if "$table->softDeletes()" in block:
        columns["deleted_at"] = {"type": "timestamp", "nullable": True, "default": None}


def _handle_special_column(col_type: str, col_name: str, columns: dict):
    """Handle morphs, timestamps, softDeletes."""
    if col_type in ("morphs", "nullableMorphs"):
        nullable = col_type == "nullableMorphs"
        columns[f"{col_name}_type"] = {
            "type": "string", "nullable": nullable, "default": None
        }
        columns[f"{col_name}_id"] = {
            "type": "bigInteger", "nullable": nullable, "default": None
        }


def extract_validation_rules(content: str) -> dict[str, dict]:
    """Extract validation rules from a controller file.

    Returns: {method_name: {field: rule_string}}
    """
    rules = {}
    # Match $request->validate([...]) blocks
    validate_pattern = re.compile(
        r"(?:function\s+(\w+)\s*\(.*?\).*?)?"
        r"\$request->validate\(\s*\[(.*?)\]\s*\)",
        re.DOTALL,
    )
    for match in validate_pattern.finditer(content):
        method = match.group(1) or "unknown"
        block = match.group(2)
        field_rules = {}
        for field, rule_array, rule_single, rule_double in re.findall(
            r"'([^']+)'\s*=>\s*(?:\[([^\]]*)\]|'([^']*)'|\"([^\"]*)\")",
            block,
        ):
            rule = rule_array or rule_single or rule_double
            field_rules[field] = _clean_rule(rule)
        if field_rules:
            rules[method] = field_rules
    return rules


def _clean_rule(rule: str) -> str:
    """Clean a Laravel validation rule string."""
    # Remove PHP expressions, keep string literals
    parts = []
    for part in re.findall(r"'([^']*)'", rule):
        parts.append(part)
    return "|".join(parts) if parts else rule.strip()


def extract_php_string_list_constants(content: str) -> dict[str, list[str]]:
    """Extract class const string-array definitions from a PHP file.

    Matches ``private/public/protected const NAME = ['a', 'b', ...];``.
    Used to expand ``...self::NAME`` / ``...static::NAME`` spreads in allow
    lists (e.g. ApplicationsController::APPLICATION_SETTING_FIELDS).
    """
    result: dict[str, list[str]] = {}
    pattern = re.compile(
        r"(?:private|public|protected)\s+const\s+([A-Z][A-Z0-9_]*)\s*=\s*\[(.*?)\];",
        re.DOTALL,
    )
    for match in pattern.finditer(content):
        name = match.group(1)
        fields = re.findall(r"'([^']+)'", match.group(2))
        if fields:
            result[name] = fields
    return result


_CONNECTION_SPREAD_RE = re.compile(
    r"\.\.\.\$(?:this->connectionFields\s*\(|connectionFields\b)"
)


def _connection_field_names(content: str) -> list[str]:
    """Union of string literals in ``connectionFields()``.

    Coolify 4.7 S3 storage builds the write list as
    ``[...$this->connectionFields($type)]``. Each match arm is one storage
    type. The contract records the union, which is every field the endpoint
    can accept.
    """
    body = _php_named_method_bodies(content).get("connectionFields")
    if not body:
        return []
    names: list[str] = []
    seen: set[str] = set()
    start = 0
    while True:
        bracket = body.find("[", start)
        if bracket < 0:
            break
        close = _bracket_end(body, bracket)
        if close is None:
            break
        for name in re.findall(r"'([^']+)'", body[bracket + 1 : close]):
            if not _FIELD_IDENT_RE.match(name) or name in seen:
                continue
            seen.add(name)
            names.append(name)
        start = close + 1
    return names


def expand_allowed_field_list(
    array_body: str,
    constants: dict[str, list[str]],
    connection_fields: list[str] | None = None,
) -> list[str]:
    """Expand string literals and PHP spreads inside an allow-list array body.

    Supports ``...self::CONST``, ``...static::CONST``, and
    ``...$this->connectionFields(...)``. Unknown constants are skipped (no
    phantom fields). Order is literals, then constant spreads, then connection
    fields, with duplicates removed while preserving first-seen order.
    """
    fields: list[str] = []
    seen: set[str] = set()

    def add(name: str) -> None:
        if name not in seen:
            seen.add(name)
            fields.append(name)

    for lit in re.findall(r"'([^']+)'", array_body):
        add(lit)
    for match in re.finditer(
        r"\.\.\.(?:self|static)::([A-Z][A-Z0-9_]*)", array_body
    ):
        const_name = match.group(1)
        for name in constants.get(const_name, []):
            add(name)
    if connection_fields and _CONNECTION_SPREAD_RE.search(array_body):
        for name in connection_fields:
            add(name)
    return fields


# Fields Coolify checks in the same request as a boolean gate. A gate is not a
# stored column: the controller reads it, then drops it before save. The write
# body that sends one of these fields must also send the gate.
_REQUEST_GATE_COMPANIONS = ("domains", "docker_compose_domains", "urls")
_NAMED_METHOD_RE = re.compile(
    r"function\s+([A-Za-z_][A-Za-z0-9_]*)\s*\("
)
_REQUEST_BOOLEAN_RE = re.compile(
    r"\$request->boolean\(\s*'([A-Za-z_][A-Za-z0-9_]*)'\s*\)"
)


def _php_named_method_bodies(content: str) -> dict[str, str]:
    """Return {method_name: body} for named functions, ignoring closures."""
    bodies: dict[str, str] = {}
    for match in _NAMED_METHOD_RE.finditer(content):
        brace = content.find("{", match.end())
        if brace < 0:
            continue
        body = _php_bracket_slice(content, brace)
        if body is None:
            continue
        # First definition wins. Closures have no name, so they never match.
        bodies.setdefault(match.group(1), body)
    return bodies


def _request_reads(body: str, field: str) -> bool:
    """True when body reads field from the current request."""
    return re.search(
        rf"\$request(?:->{re.escape(field)}\b|->has\(\s*'{re.escape(field)}'\s*\))",
        body,
    ) is not None


def _local_request_gates(body: str) -> list[tuple[str, list[str]]]:
    """Gates whose 409 message and $request->boolean() call are both in body."""
    found: list[tuple[str, list[str]]] = []
    seen: set[str] = set()
    for flag in _REQUEST_BOOLEAN_RE.findall(body):
        if flag in seen:
            continue
        if f"Use {flag}=true" not in body:
            continue
        companions = [name for name in _REQUEST_GATE_COMPANIONS if _request_reads(body, name)]
        if not companions:
            continue
        seen.add(flag)
        found.append((flag, companions))
    return found


def extract_request_gates(content: str, allowed: dict[str, list[str]]) -> list[dict]:
    """Find request-only boolean gates on methods that own an allow-list.

    A gate qualifies when the method (or a method it calls) both reads
    ``$request->boolean('flag')`` and tells the client ``Use flag=true`` on
    the 409 path. ``same_request_fields`` are the companion allow-list fields
    read on that path (``domains``, ``docker_compose_domains``, ``urls``).
    The flag must itself be on the caller's allow-list. Private validators
    such as ``validateDataApplications`` are folded into their callers.
    """
    bodies = _php_named_method_bodies(content)
    local = {name: _local_request_gates(body) for name, body in bodies.items()}
    gates: list[dict] = []
    for method, allow in allowed.items():
        body = bodies.get(method)
        if body is None:
            continue
        allow_set = set(allow)
        merged: dict[str, list[str]] = {}

        def add(flag: str, companions: list[str]) -> None:
            if flag not in allow_set:
                return
            kept = [name for name in companions if name in allow_set]
            if not kept:
                return
            existing = merged.setdefault(flag, [])
            for name in kept:
                if name not in existing:
                    existing.append(name)
            existing.sort()

        for flag, companions in local.get(method, []):
            add(flag, companions)
        for callee in re.findall(r"\$this->([A-Za-z_][A-Za-z0-9_]*)\s*\(", body):
            for flag, companions in local.get(callee, []):
                add(flag, companions)
        for flag, companions in merged.items():
            gates.append({
                "method": method,
                "flag": flag,
                "same_request_fields": companions,
            })
    gates.sort(key=lambda g: (g["method"], g["flag"]))
    return gates


def _bracket_end(content: str, open_idx: int) -> int | None:
    """Index of the ] that matches content[open_idx], which must be '['.

    Quoted strings are skipped so a ] inside a message cannot close the array.
    """
    if open_idx >= len(content) or content[open_idx] != "[":
        return None
    depth = 0
    i = open_idx
    quote = ""
    while i < len(content):
        c = content[i]
        if quote:
            if c == "\\" and i + 1 < len(content):
                i += 2
                continue
            if c == quote:
                quote = ""
            i += 1
            continue
        if c in ("'", '"'):
            quote = c
            i += 1
            continue
        if c == "[":
            depth += 1
        elif c == "]":
            depth -= 1
            if depth == 0:
                return i
        i += 1
    return None


_ALLOWED_ASSIGN_RE = re.compile(
    r"\$(?:allowedFields|allowed|backupConfigFields)\s*=\s*\["
)
_FIELD_IDENT_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
# Public write actions only. validate* helpers and channelConfig() are not
# endpoints, and a validate() list must not replace an $allowedFields list.
_WRITE_METHOD_RE = re.compile(
    r"(?:^|_)(?:create|update|store|delete|destroy|upsert|run)(?:_|$)"
)


def _require_field_identifiers(method: str, fields: list[str]) -> None:
    """Reject validation sentences that a loose regex once stored as fields."""
    bad = [field for field in fields if not _FIELD_IDENT_RE.match(field)]
    if bad:
        raise ValueError(
            f"{method} allow-list has non-identifier fields: {bad}"
        )


def _is_public_write_method(method: str) -> bool:
    if not method or method == "unknown" or method.lower().startswith("validate"):
        return False
    return _WRITE_METHOD_RE.search(method) is not None


def _validate_rule_keys(content: str) -> dict[str, list[str]]:
    """Field names from $request->validate and customApiValidator rule arrays.

    Coolify v4.3 controllers usually call customApiValidator($request->all(), [...])
    rather than $request->validate. Keys only, not rule strings. The caller
    skips methods that already own $allowedFields.
    """
    found: dict[str, list[str]] = {}
    needles = ("$request->validate(", "customApiValidator(")
    start = 0
    while True:
        positions = [(content.find(needle, start), needle) for needle in needles]
        positions = [(idx, needle) for idx, needle in positions if idx >= 0]
        if not positions:
            break
        idx, needle = min(positions, key=lambda item: item[0])
        bracket = content.find("[", idx + len(needle))
        if bracket < 0:
            break
        close = _bracket_end(content, bracket)
        if close is None:
            break
        preceding = content[:idx]
        methods = re.findall(r"function\s+(\w+)\s*\(", preceding)
        method = methods[-1] if methods else "unknown"
        keys: list[str] = []
        seen: set[str] = set()
        for key in re.findall(r"'([^']+)'\s*=>", content[bracket + 1 : close]):
            if key not in seen:
                seen.add(key)
                keys.append(key)
        if keys:
            existing = found.setdefault(method, [])
            for key in keys:
                if key not in existing:
                    existing.append(key)
        start = close + 1
    return found


def extract_allowed_fields(content: str) -> dict[str, list[str]]:
    """Extract $allowedFields / $allowed / $backupConfigFields arrays.

    Coolify mostly uses ``$allowedFields = [...]``. DestinationsController
    (v4.2) uses the shorter ``$allowed = [...]`` for the same purpose.
    DatabasesController ``create_backup`` / ``update_backup`` own the
    scheduled-backup write list in ``$backupConfigFields`` and never
    assign ``$allowedFields`` (#847).

    PHP spreads such as ``...self::APPLICATION_SETTING_FIELDS`` are expanded
    from class constants in the same file (#661).
    """
    constants = extract_php_string_list_constants(content)
    connection_fields = _connection_field_names(content)
    result: dict[str, list[str]] = {}
    # Find the enclosing method for context. The closing bracket is balanced,
    # not "the next ];". A default parameter `= ['name'])` has no semicolon,
    # and a non-greedy scan through `];` swallows later validation strings.
    for match in _ALLOWED_ASSIGN_RE.finditer(content):
        open_idx = match.end() - 1
        close_idx = _bracket_end(content, open_idx)
        if close_idx is None:
            continue
        rest = content[close_idx + 1 :].lstrip()
        if not rest.startswith(";") and not rest.startswith(")"):
            continue
        fields = expand_allowed_field_list(
            content[open_idx + 1 : close_idx], constants, connection_fields
        )
        # Try to find the method name above this position
        preceding = content[:match.start()]
        method_matches = re.findall(r"function\s+(\w+)\s*\(", preceding)
        method = method_matches[-1] if method_matches else "unknown"
        # Union every assignment in the same method. DatabasesController
        # update_by_uuid starts with a combined list, then replaces
        # $allowedFields per engine. Last-write-wins dropped postgres_*
        # when a later mysql/health assignment ran.
        if method in result:
            existing = result[method]
            for f in fields:
                if f not in existing:
                    existing.append(f)
        else:
            result[method] = fields

    # Second pass: pick up array_merge($allowedFields, [...]) calls that
    # append additional fields within the same method.
    merge_pattern = re.compile(
        r"\$allowedFields\s*=\s*array_merge\s*\(\s*\$allowedFields\s*,\s*\[(.*?)\]\s*\)\s*;",
        re.DOTALL,
    )
    for match in merge_pattern.finditer(content):
        extra = expand_allowed_field_list(match.group(1), constants, connection_fields)
        preceding = content[:match.start()]
        method_matches = re.findall(r"function\s+(\w+)\s*\(", preceding)
        method = method_matches[-1] if method_matches else "unknown"
        if method in result:
            existing = result[method]
            for f in extra:
                if f not in existing:
                    existing.append(f)
        else:
            result[method] = extra

    # Coolify 4.7 storage store() passes the allow list as the second
    # argument of validateBody() instead of assigning $allowedFields.
    # update() still assigns $allowedFields, so this only fills callers
    # that do not already have a list.
    inline_body = re.compile(r"\$this->validateBody\s*\(\s*\$\w+\s*,\s*\[")
    for match in inline_body.finditer(content):
        open_idx = match.end() - 1
        close_idx = _bracket_end(content, open_idx)
        if close_idx is None:
            continue
        array_body = content[open_idx + 1 : close_idx]
        # Rule maps (`'hostname' => ['required', ...]`) are not allow lists.
        if "=>" in array_body:
            continue
        fields = expand_allowed_field_list(array_body, constants, connection_fields)
        if not fields:
            continue
        preceding = content[: match.start()]
        methods = re.findall(r"function\s+(\w+)\s*\(", preceding)
        caller = methods[-1] if methods else None
        if not caller or caller in result:
            continue
        result[caller] = fields

    # $request->validate / customApiValidator rule keys fill methods that
    # never assign $allowedFields. Keep validate* helpers so the alias below
    # can copy them onto public callers. Never replace an existing list.
    for method, keys in _validate_rule_keys(content).items():
        if method in result:
            continue
        if method.lower().startswith("validate") or _is_public_write_method(method):
            result[method] = list(keys)

    # Alias private validate* helpers onto public methods that call them.
    # VolumeBackupsController::upsert calls validateUpsertRequest which owns
    # $allowedFields; without this, tip extracts lose the public write surface
    # and weekly freshness reports false "removed" upsert fields.
    for helper, fields in list(result.items()):
        if not helper.lower().startswith("validate"):
            continue
        call_pat = re.compile(rf"\$this->{re.escape(helper)}\s*\(")
        for call in call_pat.finditer(content):
            preceding = content[: call.start()]
            methods = re.findall(r"function\s+(\w+)\s*\(", preceding)
            caller = methods[-1] if methods else None
            if not caller or caller == helper:
                continue
            existing = result.setdefault(caller, [])
            for f in fields:
                if f not in existing:
                    existing.append(f)

    # Shared env public routes call createEnv/updateEnv, which call
    # validateEnvPayload. Copy that list one hop out. Do not copy
    # create_application onto the typed create_*_application wrappers.
    for helper in ("createEnv", "updateEnv"):
        fields = result.get(helper)
        if not fields:
            continue
        call_pat = re.compile(rf"\$this->{helper}\s*\(")
        for call in call_pat.finditer(content):
            preceding = content[: call.start()]
            methods = re.findall(r"function\s+(\w+)\s*\(", preceding)
            caller = methods[-1] if methods else None
            if not caller or caller == helper or caller in result:
                continue
            if _is_public_write_method(caller):
                result[caller] = list(fields)

    # NotificationsController (v4.3+) owns write fields in channelConfig()'s
    # match arms (rules arrays), not $allowedFields. Map each channel to
    # update_{channel} so endpoints get a public write surface for coverage.
    for channel, fields in extract_channel_config_rules(content).items():
        method = f"update_{channel}"
        existing = result.setdefault(method, [])
        for f in fields:
            if f not in existing:
                existing.append(f)

    # InstanceEmailSettingsController (v4.3.10+) has no $allowedFields.
    # The public write/read list is private const FIELDS, used via Arr::only
    # in serialize() and filled from customApiValidator() on update().
    if "FIELDS" in constants and "self::FIELDS" in content:
        for method in ("update", "show"):
            if re.search(rf"function\s+{method}\s*\(", content):
                existing = result.setdefault(method, [])
                for f in constants["FIELDS"]:
                    if f not in existing:
                        existing.append(f)

    # TeamController exposes only GET routes (teams, members). It has no
    # request body and no allow-list. Do not invent write fields for it.
    #
    # ServerCloudflareTunnelController::enable and ::disable are path
    # actions with no JSON body. ServerDockerCleanupController::run is a
    # write: customApiValidator allows delete_unused_volumes and
    # delete_unused_networks, and run is a public write method above.

    for method, fields in result.items():
        _require_field_identifiers(method, fields)
    return result


def _php_bracket_slice(s: str, open_idx: int) -> Optional[str]:
    """Return the interior of a [...] or {...} starting at open_idx, or None."""
    if open_idx < 0 or open_idx >= len(s) or s[open_idx] not in "[{":
        return None
    open_ch = s[open_idx]
    close_ch = "]" if open_ch == "[" else "}"
    depth = 0
    i = open_idx
    in_str = False
    str_ch = ""
    escape = False
    while i < len(s):
        ch = s[i]
        if in_str:
            if escape:
                escape = False
            elif ch == "\\":
                escape = True
            elif ch == str_ch:
                in_str = False
            i += 1
            continue
        if ch in ("'", '"'):
            in_str = True
            str_ch = ch
            i += 1
            continue
        if ch == open_ch:
            depth += 1
        elif ch == close_ch:
            depth -= 1
            if depth == 0:
                return s[open_idx + 1 : i]
        i += 1
    return None


def extract_channel_config_rules(content: str) -> dict[str, list[str]]:
    """Extract per-channel validation rule keys from channelConfig() match arms.

    Coolify NotificationsController defines writeable fields as:
      private function channelConfig(string $channel): array {
          return match ($channel) {
              'email' => [ 'model' => ..., 'rules' => [ 'smtp_enabled' => '...', ... ] ],
              ...
          };
      }
    Returns {channel: [field, ...]} preserving declaration order.

    Nested rule values (e.g. ``'discord_webhook_url' => ['sometimes', ...]``)
    are handled via bracket-depth scanning so they do not truncate the arm.
    """
    fn = re.search(r"function\s+channelConfig\s*\(", content)
    if not fn:
        return {}
    # Find the match ($channel) { ... } body via bracket scan on '{'.
    match_kw = re.search(r"return\s+match\s*\(\s*\$channel\s*\)\s*\{", content[fn.start() :])
    if not match_kw:
        return {}
    brace_idx = fn.start() + match_kw.end() - 1  # points at '{'
    body = _php_bracket_slice(content, brace_idx)
    if body is None:
        return {}

    out: dict[str, list[str]] = {}
    # Channel arms: 'email' => [
    for ch_m in re.finditer(r"'([a-z][a-z0-9_]*)'\s*=>\s*\[", body):
        channel = ch_m.group(1)
        if channel in ("model", "rules"):
            continue
        arm_open = ch_m.end() - 1
        arm_body = _php_bracket_slice(body, arm_open)
        if arm_body is None:
            continue
        rules_m = re.search(r"'rules'\s*=>\s*\[", arm_body)
        if not rules_m:
            continue
        rules_open = rules_m.end() - 1
        rules_body = _php_bracket_slice(arm_body, rules_open)
        if rules_body is None:
            continue
        fields: list[str] = []
        for fm in re.finditer(r"'([a-z][a-z0-9_]*)'\s*=>", rules_body):
            name = fm.group(1)
            if name not in fields:
                fields.append(name)
        if fields:
            out[channel] = fields
    return out


def extract_shared_validation(helpers_dir: Path) -> dict[str, str]:
    """Extract shared validation rules from bootstrap/helpers/api.php."""
    api_file = helpers_dir / "api.php"
    if not api_file.exists():
        return {}
    content = api_file.read_text(errors="replace")
    rules = {}
    # Look for sharedDataApplications, sharedDataDatabases, etc.
    pattern = re.compile(
        r"function\s+(\w+)\(\).*?return\s*\[(.*?)\];", re.DOTALL
    )
    for match in pattern.finditer(content):
        block = match.group(2)
        for field, rule_parts in re.findall(
            r"'([^']+)'\s*=>\s*\[([^\]]*)\]", block
        ):
            rule_str = _clean_rule(rule_parts)
            if rule_str:
                rules[field] = rule_str
    return rules


def extract_enums(app_dir: Path) -> dict[str, list[str]]:
    """Extract enum classes from app/Enums/."""
    enums_dir = app_dir / "Enums"
    result = {}
    if not enums_dir.exists():
        return result
    for enum_file in enums_dir.glob("*.php"):
        content = enum_file.read_text(errors="replace")
        # Get enum name
        name_match = re.search(r"enum\s+(\w+)", content)
        if not name_match:
            continue
        name = name_match.group(1)
        # Get case values
        cases = re.findall(r"case\s+\w+\s*=\s*'([^']+)'", content)
        if cases:
            result[name] = cases
    return result


def extract_validation_patterns(app_dir: Path) -> dict[str, str]:
    """Extract validation patterns from app/Support/ValidationPatterns.php."""
    vp_file = app_dir / "Support" / "ValidationPatterns.php"
    if not vp_file.exists():
        return {}
    content = vp_file.read_text(errors="replace")
    patterns = {}
    # Match: const PATTERN_NAME = '/regex/';
    for name, regex in re.findall(
        r"const\s+(\w+_PATTERN)\s*=\s*['\"](.+?)['\"]", content
    ):
        patterns[name] = regex
    # One capture group: findall returns strings, not (name, regex) pairs.
    for regex in re.findall(r"'regex:(/[^']+/)'", content):
        patterns[f"inline_{len(patterns)}"] = regex
    return patterns


def build_model_contract(
    model_path: Path,
    migration_dir: Path,
    table_name: str,
    casts_override: Optional[dict] = None,
    controller_hidden: Optional[set[str]] = None,
) -> dict:
    """Build a complete model contract from model file + migrations."""
    content = model_path.read_text(errors="replace")

    fillable = extract_fillable(content)
    guarded = extract_guarded(content)
    casts = casts_override or extract_casts(content)
    hidden = extract_hidden(content)
    appends = extract_appends(content)
    model_defaults = extract_model_attributes(content)

    # Get column schema from migrations
    columns = parse_migration_columns(migration_dir, table_name)

    # Build field map: merge migration schema with model metadata
    fields = {}
    all_field_names = set(fillable) | set(columns.keys())
    # Exclude internal-only fields from the contract
    internal_fields = {
        "id", "created_at", "updated_at", "deleted_at",
        "team_id",
    }

    for fname in sorted(all_field_names - internal_fields):
        col = columns.get(fname, {})
        is_nullable = col.get("nullable", False)
        default_val = model_defaults.get(fname, col.get("default"))
        is_sensitive = casts.get(fname) == "encrypted"
        is_hidden = fname in hidden
        is_api_hidden = fname in (controller_hidden or set())
        field_info = {
            "type": col.get("type", "string"),
            "nullable": is_nullable,
            "default": default_val,
            "cast": casts.get(fname),
            "sensitive": is_sensitive,
            "fillable": fname in fillable,
            # Flatten helper recommendation based on DB schema:
            # - "unconditional": NOT NULL with default, API always returns value
            # - "or_clear": NULLABLE without default, must detect external clearing
            # - "if_configured": sensitive/hidden field, empty is ambiguous
            "flatten_hint": (
                "if_configured" if (is_sensitive or is_hidden or is_api_hidden) else
                "or_clear" if is_nullable else
                "unconditional"
            ),
        }
        if "max_length" in col:
            field_info["max_length"] = col["max_length"]
        if "enum_values" in col:
            field_info["enum_values"] = col["enum_values"]
        fields[fname] = field_info

    return {
        "table": table_name,
        "fillable": fillable,
        "guarded": guarded,
        "hidden": hidden,
        "appends": appends,
        "fields": fields,
    }


def _match_closer(src: str, open_at: int, open_ch: str, close_ch: str) -> int:
    """Return the index of the closer matching src[open_at], or -1."""
    depth = 0
    quote = ""
    i = open_at
    while i < len(src):
        c = src[i]
        if quote:
            if c == "\\" and i + 1 < len(src):
                i += 2
                continue
            if c == quote:
                quote = ""
            i += 1
            continue
        if c in ("'", '"'):
            quote = c
        elif c == open_ch:
            depth += 1
        elif c == close_ch:
            depth -= 1
            if depth == 0:
                return i
        i += 1
    return -1


def _split_top_args(src: str) -> list[str]:
    """Split a PHP argument list on commas that are not nested."""
    args: list[str] = []
    buf: list[str] = []
    depth = 0
    quote = ""
    i = 0
    while i < len(src):
        c = src[i]
        if quote:
            buf.append(c)
            if c == "\\" and i + 1 < len(src):
                buf.append(src[i + 1])
                i += 2
                continue
            if c == quote:
                quote = ""
            i += 1
            continue
        if c in ("'", '"'):
            quote = c
            buf.append(c)
        elif c in "([{":
            depth += 1
            buf.append(c)
        elif c in ")]}":
            depth = max(0, depth - 1)
            buf.append(c)
        elif c == "," and depth == 0:
            args.append("".join(buf).strip())
            buf = []
        else:
            buf.append(c)
        i += 1
    tail = "".join(buf).strip()
    if tail:
        args.append(tail)
    return args


def _php_array_keys(src: str) -> list[str]:
    """String keys of a PHP array literal, ignoring nested arrays."""
    keys: list[str] = []
    depth = 0
    quote = ""
    i = 0
    while i < len(src):
        c = src[i]
        if quote:
            if c == "\\" and i + 1 < len(src):
                i += 2
                continue
            if c == quote:
                quote = ""
            i += 1
            continue
        if c in ("'", '"') and depth == 1:
            q = c
            j = i + 1
            buf: list[str] = []
            while j < len(src) and src[j] != q:
                if src[j] == "\\" and j + 1 < len(src):
                    buf.append(src[j + 1])
                    j += 2
                    continue
                buf.append(src[j])
                j += 1
            key = "".join(buf)
            k = j + 1
            while k < len(src) and src[k].isspace():
                k += 1
            if src.startswith("=>", k):
                keys.append(key)
            i = j + 1
            continue
        if c in ("'", '"'):
            quote = c
        elif c in "([{":
            depth += 1
        elif c in ")]}":
            depth -= 1
        i += 1
    return sorted(set(keys))


def _value_is_list(name: str, body: str) -> bool:
    """True when $name is a collection encoded as a JSON array.

    A semicolon inside a closure must not hide ->get() or ->map() later in
    the same assignment. Those calls still mean the value is a list.
    """
    if "apiPaginate" in body and re.search(rf"\${re.escape(name)}\b", body):
        return True
    # $request->get('skip') is not a collection fetch. Query-builder
    # ->get() has an empty argument list.
    if re.search(rf"\${re.escape(name)}\s*=", body) and re.search(
        r"->(?:values|map|forPage|all)\s*\(|->get\(\s*\)",
        body,
    ):
        return True
    return False


def _classify_json_expr(expr: str, body: str) -> dict[str, Any]:
    """Classify the first argument of response()->json."""
    expr = expr.strip()
    if expr.startswith("["):
        keys = _php_array_keys(expr)
        spread = "..." in expr
        if keys or "=>" in expr or spread:
            shape: dict[str, Any] = {"kind": "object", "keys": keys}
            if spread:
                shape["spread"] = True
            return shape
        return {"kind": "array", "keys": []}
    if expr.startswith("Arr::"):
        return {"kind": "object", "keys": []}
    match = re.match(r"\$([A-Za-z_][A-Za-z0-9_]*)", expr)
    if match and _value_is_list(match.group(1), body):
        return {"kind": "array", "keys": []}
    if expr.startswith("$"):
        return {"kind": "bare", "keys": []}
    return {"kind": "unknown", "keys": []}


def _iter_php_functions(content: str):
    """Yield (name, body) for named PHP functions."""
    for match in re.finditer(r"\bfunction\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(", content):
        name = match.group(1)
        paren = content.find("(", match.end() - 1)
        if paren < 0:
            continue
        paren_end = _match_closer(content, paren, "(", ")")
        if paren_end < 0:
            continue
        brace = content.find("{", paren_end)
        if brace < 0:
            continue
        brace_end = _match_closer(content, brace, "{", "}")
        if brace_end < 0:
            continue
        yield name, content[brace + 1 : brace_end]


def _iter_json_calls(body: str):
    """Yield the argument text of each response()->json(...) call."""
    needle = "response()->json"
    start = 0
    while True:
        found = body.find(needle, start)
        if found < 0:
            return
        j = found + len(needle)
        while j < len(body) and body[j].isspace():
            j += 1
        if j >= len(body) or body[j] != "(":
            start = found + len(needle)
            continue
        end = _match_closer(body, j, "(", ")")
        if end < 0:
            return
        yield body[j + 1 : end]
        start = end + 1


def extract_response_shapes(content: str) -> dict[str, dict[str, Any]]:
    """Map each controller method to the JSON body Coolify returns on success.

    kind is object (wrapper keys), array (bare JSON list), bare (one model
    or other value), mixed, or unknown. Error responses (status >= 400) are
    ignored so a 404 message object does not hide the success body.
    """
    shapes: dict[str, dict[str, Any]] = {}
    for name, body in _iter_php_functions(content):
        seen: list[dict[str, Any]] = []
        for raw_args in _iter_json_calls(body):
            args = _split_top_args(raw_args)
            if not args:
                continue
            if len(args) >= 2 and re.fullmatch(r"\d+", args[1].strip()):
                if int(args[1].strip()) >= 400:
                    continue
            seen.append(_classify_json_expr(args[0], body))
        if not seen:
            continue
        kinds = {item["kind"] for item in seen}
        keys: list[str] = sorted({key for item in seen for key in item["keys"]})
        kind = seen[-1]["kind"] if len(kinds) == 1 else "mixed"
        shape: dict[str, Any] = {"kind": kind, "keys": keys}
        if any(item.get("spread") for item in seen):
            shape["spread"] = True
        shapes[name] = shape
    return shapes


def diff_api_surface(
    old: dict[str, Any], new: dict[str, Any]
) -> tuple[int, list[str]]:
    """Diff routes and success response shapes.

    Response shapes are compared only when both contracts recorded them.
    Older extracts have no responses key, and treating that as a removal
    would hide the real shape changes under hundreds of false additions.
    """
    lines: list[str] = []
    changes = 0

    if "routes" in old and "routes" in new:
        def route_map(contract: dict[str, Any]) -> dict[str, str]:
            mapped: dict[str, str] = {}
            for route in contract.get("routes") or []:
                key = f"{route.get('method', '')} {route.get('path', '')}"
                mapped[key] = f"{route.get('controller', '')}::{route.get('action', '')}"
            return mapped

        old_routes = route_map(old)
        new_routes = route_map(new)
        for key in sorted(set(old_routes) | set(new_routes)):
            if key not in old_routes:
                changes += 1
                lines.append(f"+ route {key} ({new_routes[key]})")
            elif key not in new_routes:
                changes += 1
                lines.append(f"- route {key} ({old_routes[key]})")
            elif old_routes[key] != new_routes[key]:
                changes += 1
                lines.append(f"~ route {key}: {old_routes[key]} -> {new_routes[key]}")

    if "responses" in old and "responses" in new:
        old_resp = old.get("responses") or {}
        new_resp = new.get("responses") or {}
        for name in sorted(set(old_resp) | set(new_resp)):
            old_shape = old_resp.get(name)
            new_shape = new_resp.get(name)
            if old_shape == new_shape:
                continue
            changes += 1
            if old_shape is None:
                lines.append(f"+ response {name}: {_format_shape(new_shape)}")
            elif new_shape is None:
                lines.append(f"- response {name}: {_format_shape(old_shape)}")
            else:
                lines.append(
                    f"~ response {name}: {_format_shape(old_shape)} -> {_format_shape(new_shape)}"
                )
    return changes, lines


def _format_shape(shape: Any) -> str:
    if not isinstance(shape, dict):
        return "unknown"
    kind = str(shape.get("kind") or "unknown")
    keys = shape.get("keys") or []
    text = kind
    if keys:
        text = f"{kind} keys [{', '.join(keys)}]"
    if shape.get("spread"):
        text += " + spread"
    return text


def extract_routes(routes_file: Path) -> list[dict]:
    """Extract API route definitions from routes/api.php.

    Parses Laravel Route:: calls and returns a sorted list of
    {method, path, controller, action, middleware} dicts.

    Note: This parser assumes all routes specify their full relative path
    inline (e.g., '/applications/{uuid}/envs'). Coolify's api.php uses a
    single Route::group with prefix 'v1' for middleware, but each route
    inside defines its complete path. If Coolify adds nested Route::prefix()
    groups, this parser would need to track prefix scope.
    """
    if not routes_file.exists():
        return []

    content = routes_file.read_text(errors="replace")
    routes: list[dict] = []

    # Match Route::get, Route::post, Route::patch, Route::delete, Route::put
    single_pattern = re.compile(
        r"Route::(get|post|patch|delete|put)\(\s*'([^']+)'\s*,\s*"
        r"\[(\w+)::class\s*,\s*'([^']+)'\]"
        r"\s*\)(?:->middleware\(\[([^\]]*)\]\))?",
    )
    for m in single_pattern.finditer(content):
        http_method = m.group(1).upper()
        path = m.group(2)
        controller = m.group(3)
        action = m.group(4)
        middleware = _parse_middleware(m.group(5)) if m.group(5) else []
        routes.append({
            "method": http_method,
            "path": path,
            "controller": controller,
            "action": action,
            "middleware": middleware,
        })

    # Match Route::match(['get', 'post'], '/path', [...])
    match_pattern = re.compile(
        r"Route::match\(\s*\[([^\]]+)\]\s*,\s*'([^']+)'\s*,\s*"
        r"\[(\w+)::class\s*,\s*'([^']+)'\]"
        r"\s*\)(?:->middleware\(\[([^\]]*)\]\))?",
    )
    for m in match_pattern.finditer(content):
        methods_raw = m.group(1)
        path = m.group(2)
        controller = m.group(3)
        action = m.group(4)
        middleware = _parse_middleware(m.group(5)) if m.group(5) else []
        for method_str in re.findall(r"'([^']+)'", methods_raw):
            routes.append({
                "method": method_str.upper(),
                "path": path,
                "controller": controller,
                "action": action,
                "middleware": middleware,
            })

    # Sort by path then method for stable output
    routes.sort(key=lambda r: (r["path"], r["method"]))
    return routes


def _parse_middleware(raw: Optional[str]) -> list[str]:
    """Parse middleware string from a Route definition."""
    if not raw:
        return []
    return [m.strip().strip("'\"") for m in raw.split(",") if m.strip()]


def extract_contract(coolify_dir: str, version: str = "unknown") -> dict:
    """Extract the full API contract from a Coolify source directory."""
    root = Path(coolify_dir)
    models_dir = root / "app" / "Models"
    controllers_dir = root / "app" / "Http" / "Controllers" / "Api"
    migration_dir = root / "database" / "migrations"
    app_dir = root / "app"
    helpers_dir = root / "bootstrap" / "helpers"

    if not models_dir.exists():
        print(f"Error: {models_dir} not found", file=sys.stderr)
        sys.exit(1)

    contract = {
        "version": version,
        "extracted_from": f"coollabsio/coolify@{version}",
        "extracted_at": datetime.now(timezone.utc).isoformat(),
        "models": {},
        "endpoints": {},
        "enums": {},
        "validation_patterns": {},
        "shared_validation_rules": {},
        "request_gates": [],
        "responses": {},
    }

    # Model definitions
    model_table_map = {
        "Application": "applications",
        "Server": "servers",
        "ServerSetting": "server_settings",
        "Project": "projects",
        "Environment": "environments",
        "Service": "services",
        "StandalonePostgresql": "standalone_postgresqls",
        "StandaloneMysql": "standalone_mysqls",
        "StandaloneMariadb": "standalone_mariadbs",
        "StandaloneMongodb": "standalone_mongodbs",
        "StandaloneRedis": "standalone_redis",
        "StandaloneClickhouse": "standalone_clickhouses",
        "StandaloneKeydb": "standalone_keydbs",
        "StandaloneDragonfly": "standalone_dragonflies",
        "EnvironmentVariable": "environment_variables",
        "PrivateKey": "private_keys",
        "LocalPersistentVolume": "local_persistent_volumes",
        "ScheduledTask": "scheduled_tasks",
        "GithubApp": "github_apps",
        "S3Storage": "s3_storages",
        "CloudProviderToken": "cloud_provider_tokens",
        "ScheduledDatabaseBackup": "scheduled_database_backups",
        "ScheduledVolumeBackup": "scheduled_volume_backups",
    }

    # Fields hidden by controller removeSensitiveData / ApiSensitiveData
    # middleware. These return empty when the token lacks read:sensitive,
    # so the flatten must use SetStringIfConfigured (not SetStringOrClear).
    # Source: ApplicationsController::removeSensitiveData, ApiSensitiveData.php
    controller_hidden_map: dict[str, set[str]] = {
        "Application": {
            "custom_labels", "dockerfile", "docker_compose", "docker_compose_raw",
            "manual_webhook_secret_bitbucket", "manual_webhook_secret_gitea",
            "manual_webhook_secret_github", "manual_webhook_secret_gitlab",
            "http_basic_auth_password",
        },
        "Service": {"docker_compose_raw", "docker_compose", "value"},
        "Server": {"sentinel_token"},
        "PrivateKey": {"private_key"},
        "GithubApp": {"client_secret", "webhook_secret"},
    }

    for model_name, table_name in model_table_map.items():
        model_file = models_dir / f"{model_name}.php"
        if model_file.exists():
            contract["models"][model_name] = build_model_contract(
                model_file, migration_dir, table_name,
                controller_hidden=controller_hidden_map.get(model_name),
            )

    # Extract ApplicationSetting separately and attach to Application
    app_setting_file = models_dir / "ApplicationSetting.php"
    if app_setting_file.exists():
        settings = build_model_contract(
            app_setting_file, migration_dir, "application_settings"
        )
        if "Application" in contract["models"]:
            contract["models"]["Application"]["settings_fields"] = settings["fields"]

    # Controller endpoints
    for ctrl_file in sorted(controllers_dir.glob("*.php")):
        if ctrl_file.name == "OpenApi.php":
            continue
        content = ctrl_file.read_text(errors="replace")
        allowed = extract_allowed_fields(content)
        for method, fields in allowed.items():
            endpoint_key = f"{ctrl_file.stem}::{method}"
            contract["endpoints"][endpoint_key] = {
                "allowed_fields": fields,
            }
        for method, shape in extract_response_shapes(content).items():
            contract["responses"][f"{ctrl_file.stem}::{method}"] = shape
        for gate in extract_request_gates(content, allowed):
            contract["request_gates"].append({
                "endpoint": f"{ctrl_file.stem}::{gate['method']}",
                "flag": gate["flag"],
                "same_request_fields": gate["same_request_fields"],
            })

    # Enums
    contract["enums"] = extract_enums(app_dir)

    # Validation patterns
    contract["validation_patterns"] = extract_validation_patterns(app_dir)

    # Shared validation rules
    contract["shared_validation_rules"] = extract_shared_validation(helpers_dir)

    # API routes from routes/api.php
    routes_file = root / "routes" / "api.php"
    contract["routes"] = extract_routes(routes_file)

    contract["request_gates"].sort(key=lambda g: (g["endpoint"], g["flag"]))
    contract["responses"] = dict(sorted(contract["responses"].items()))
    return contract


def main():
    parser = argparse.ArgumentParser(
        description="Extract API contract from Coolify source code"
    )
    parser.add_argument(
        "coolify_dir",
        help="Path to Coolify source directory",
    )
    parser.add_argument(
        "--version",
        default="unknown",
        help="Coolify version tag (e.g., v4.0.1)",
    )
    parser.add_argument(
        "--output",
        default=None,
        help="Output file path (default: stdout)",
    )
    args = parser.parse_args()

    contract = extract_contract(args.coolify_dir, args.version)
    output = json.dumps(contract, indent=2, sort_keys=False)

    if args.output:
        Path(args.output).write_text(output + "\n")
        print(f"Contract written to {args.output}", file=sys.stderr)
    else:
        print(output)


if __name__ == "__main__":
    main()
