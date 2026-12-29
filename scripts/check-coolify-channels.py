#!/usr/bin/env python3
"""Watch Coolify release channels for pre-stable and stable signals.

Coolify does not always use classic RC tags. For v4.2 the early "almost
stable" signal was the nightly channel version (CDN versions.json), with
GitHub prereleases as a later freeze signal. For v4.3 the CDN version
stayed at 4.2.0 until the day of stable release, so version numbers alone
were too late.

This script compares:
  - stable:  a stable or v4 channel's coolify.version anywhere in
    CDN versions.json (stable.coolify.version, or coolify.v4.version)
  - nightly: a nightly channel's coolify.version anywhere in that file
    (nightly.coolify.version, or coolify.nightly.version)
  - pin:     version from testdata/contracts/coolify-v4.json
  - prereleases: GitHub releases with prerelease=true (optional)
  - latest_release: newest non-draft GitHub release tag (stable or pre)
  - tip_version: stable.coolify from Coolify source release.json on the
    default branch (earliest "next line" signal). Older trees that still
    embed the version in config/constants.php remain a fallback.
  - tip_contract: optional extracted contract from tip vs pin (API field,
    column-default, route, and response-shape drift)
  - preview: CDN preview.coolify.version. Nightly Acc boots the preview
    image. Its API lives on the next branch, which can move while main's
    stable.coolify stays put. Pass --preview-contract from that extract.

It prints a machine-readable decision and can create/update a GitHub
issue when the pin lags any of those signals.

The issue body leads with an API support section. That section says
whether this check added drift lines, and which added routes are
missing from API_COVERAGE.md. A nightly date stamp with the same
drift lines is not a new API.

Usage:
  # Decision only (no network if inputs provided)
  python3 scripts/check-coolify-channels.py \\
    --versions-json /tmp/versions.json \\
    --pinned-version v4.1.2 \\
    --prerelease-tags v4.2.0

  # Fetch CDN + local pin, print decision
  python3 scripts/check-coolify-channels.py --fetch

  # Create/update GitHub issue when action is needed
  python3 scripts/check-coolify-channels.py --fetch --apply

  # Proactive: also compare tip contract extract to pin
  python3 scripts/check-coolify-channels.py --fetch \\
    --tip-contract testdata/contracts/coolify-v4-latest.json \\
    --apply

Environment (for --apply / GitHub fetches):
  GH_TOKEN or GITHUB_TOKEN, GITHUB_REPOSITORY (owner/repo)
"""

from __future__ import annotations

import argparse
import hashlib
import importlib.util
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request
from dataclasses import asdict, dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Optional

CDN_VERSIONS_URL = "https://cdn.coollabs.io/coolify/versions.json"
COOLIFY_REPO = "coollabsio/coolify"
RELEASE_JSON_RAW_URL = (
    "https://raw.githubusercontent.com/coollabsio/coolify/main/release.json"
)
CONSTANTS_RAW_URL = (
    "https://raw.githubusercontent.com/coollabsio/coolify/main/config/constants.php"
)
STATE_MARKER_PREFIX = "<!-- coolify-channel-state:"
STATE_MARKER_RE = re.compile(
    r"<!-- coolify-channel-state:\s*(.*?)\s*-->",
    re.DOTALL,
)
ISSUE_LABEL = "coolify-channel"
LABELS = ["coolify-channel", "ready"]
FRESHNESS_LABEL = "contract-drift"
# Early-signal label when tip/API drifts before stable CDN moves.
PRIORITY_LABEL = "coolify-channel-early"
# Matches: 'version' => env('COOLIFY_VERSION') ?: '4.3.0',
VERSION_IN_CONSTANTS_RE = re.compile(
    r"'version'\s*=>\s*env\('COOLIFY_VERSION'\)\s*\?:\s*'([^']+)'"
)


@dataclass
class ChannelSnapshot:
    stable: str
    nightly: str
    pin: str
    prereleases: list[str] = field(default_factory=list)
    latest_release: str = ""
    tip_version: str = ""
    tip_contract_diff_count: int = 0
    tip_contract_summary: str = ""
    preview: str = ""
    preview_contract_diff_count: int = 0
    preview_contract_summary: str = ""


@dataclass
class Decision:
    action: str  # none | open | update | replace
    reasons: list[str]
    snapshot: ChannelSnapshot
    title: str
    body: str
    pin_behind_nightly: bool
    pin_behind_stable: bool
    pin_behind_prerelease: bool
    pin_behind_latest_release: bool
    pin_behind_tip_version: bool
    pin_behind_tip_api: bool
    pin_behind_preview: bool
    pin_behind_preview_api: bool
    nightly_ahead_of_stable: bool


def normalize_version(v: str) -> str:
    """Strip leading v and whitespace."""
    return (v or "").strip().lstrip("vV")


def parse_semver(v: str) -> tuple[int, ...]:
    """Parse a Coolify-ish version into a comparable tuple.

    Supports 4.2.0, v4.2.0, 4.0.0-beta.474 (beta suffix sorts below release).
    """
    raw = normalize_version(v)
    if not raw:
        return (0,)
    main, _, pre = raw.partition("-")
    parts: list[int] = []
    for p in main.split("."):
        if p.isdigit():
            parts.append(int(p))
        else:
            m = re.match(r"(\d+)", p)
            parts.append(int(m.group(1)) if m else 0)
    if not parts:
        return (0,)
    if not pre:
        return tuple(parts + [999999])
    pre_nums = [int(x) for x in re.findall(r"\d+", pre)]
    return tuple(parts + [0] + pre_nums)


def version_lt(a: str, b: str) -> bool:
    return parse_semver(a) < parse_semver(b)


def version_eq(a: str, b: str) -> bool:
    return normalize_version(a) == normalize_version(b)


# Nightly alphas look like 4.7.0-alpha.0.20261106.1. The date build
# changes every CDN publish. The issue title uses the line, not that stamp,
# so a later publish updates the open issue instead of replacing it.
_DATED_PRERELEASE = re.compile(r"^(?P<base>.+-.*)\.\d{8}\.\d+$")


def title_version(v: str) -> str:
    raw = normalize_version(v)
    match = _DATED_PRERELEASE.match(raw)
    if match:
        return match.group("base")
    return raw


class _VersionHit:
    """One Coolify version found while walking versions.json."""

    def __init__(self, version: str, rank: int) -> None:
        self.version = version
        self.rank = rank


def _consider_version(
    found: dict[str, _VersionHit], label: str, value: Any, rank: int
) -> None:
    if not isinstance(value, str) or not value.strip():
        return
    previous = found.get(label)
    # Rank 0 is a channel object (stable.coolify.version). Rank 1 is the
    # older coolify.v4 / coolify.nightly nesting. A later old key must
    # not replace a channel object that was already seen.
    if previous is None or rank < previous.rank:
        found[label] = _VersionHit(value.strip(), rank)


def _collect_channel_versions(node: Any, path: tuple[str, ...] = ()) -> dict[str, _VersionHit]:
    """Find coolify.version strings anywhere in the CDN document.

    Coolify has published two shapes, and has wrapped channels once.
    Walking the tree keeps the next wrapper from becoming an uncaught
    ValueError. preview is recorded but is not used as nightly.
    """
    found: dict[str, _VersionHit] = {}

    def walk(current: Any, trail: tuple[str, ...]) -> None:
        if not isinstance(current, dict):
            return
        coolify = current.get("coolify")
        if isinstance(coolify, dict):
            if trail:
                _consider_version(found, trail[-1], coolify.get("version"), 0)
            for name, child in coolify.items():
                if isinstance(child, dict):
                    _consider_version(found, str(name), child.get("version"), 1)
        for key, child in current.items():
            if key == "coolify":
                continue
            walk(child, trail + (str(key),))

    walk(node, path)
    return found


def load_versions_json(data: dict[str, Any]) -> tuple[str, str]:
    """Read stable and nightly Coolify versions from CDN versions.json.

    Accepts stable.coolify.version and nightly.coolify.version at any
    depth, and the older coolify.v4.version / coolify.nightly.version
    keys. When both shapes are present, the channel object wins.
    """
    found = _collect_channel_versions(data)
    stable_hit = found.get("stable") or found.get("v4")
    nightly_hit = found.get("nightly")
    stable = stable_hit.version if stable_hit else ""
    nightly = nightly_hit.version if nightly_hit else ""
    if not stable or not nightly:
        labels = ", ".join(sorted(found)) or "(none)"
        raise ValueError(
            "versions.json has no stable or nightly Coolify version. "
            f"Found channel labels: {labels}. "
            "Expected a stable or v4 channel and a nightly channel, "
            "each with coolify.version."
        )
    return normalize_version(stable), normalize_version(nightly)


def load_preview_version(data: dict[str, Any]) -> str:
    """Read preview.coolify.version from CDN versions.json.

    Nightly Acc boots coollabsio/coolify:preview. That channel is not
    nightly and is not main's stable.coolify. An empty string means this
    document has no preview channel.
    """
    hit = _collect_channel_versions(data).get("preview")
    if hit is None:
        return ""
    return normalize_version(hit.version)


def load_pinned_version(contract_path: Path) -> str:
    with contract_path.open() as f:
        contract = json.load(f)
    ver = contract.get("version") or ""
    return normalize_version(ver)


def newest_prerelease(tags: list[str]) -> Optional[str]:
    if not tags:
        return None
    return max(tags, key=parse_semver)


def extract_contract_module():
    """Load scripts/extract-contract.py (hyphenated name, not an import)."""
    cached = getattr(extract_contract_module, "_mod", None)
    if cached is not None:
        return cached
    path = Path(__file__).resolve().parent / "extract-contract.py"
    spec = importlib.util.spec_from_file_location("extract_contract_surface", path)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"cannot load {path}")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    setattr(extract_contract_module, "_mod", mod)
    return mod


def contract_field_signature(contract: dict[str, Any]) -> dict[str, Any]:
    """Build a stable signature of model fields, column defaults, and allow-lists.

    allowed_fields diffs miss a migration that only changes ->default().
    Column defaults are part of the signature so that change is counted.
    """
    models: dict[str, list[str]] = {}
    defaults: dict[str, dict[str, Any]] = {}
    for name, model in (contract.get("models") or {}).items():
        fields = model.get("fields") or {}
        if isinstance(fields, dict):
            models[name] = sorted(fields.keys())
            defaults[name] = {
                fname: spec.get("default")
                for fname, spec in fields.items()
                if isinstance(spec, dict)
            }
        else:
            models[name] = sorted(model.get("fillable") or [])
            defaults[name] = {}
    endpoints: dict[str, list[str]] = {}
    for name, ep in (contract.get("endpoints") or {}).items():
        endpoints[name] = sorted(ep.get("allowed_fields") or [])
    return {"models": models, "defaults": defaults, "endpoints": endpoints}


def diff_contract_signatures(
    pin: dict[str, Any], tip: dict[str, Any]
) -> tuple[int, str]:
    """Return (change_count, short summary) of tip vs pin API surface."""
    a = contract_field_signature(pin)
    b = contract_field_signature(tip)
    lines: list[str] = []
    changes = 0

    for name in sorted(set(a["models"]) | set(b["models"])):
        old = set(a["models"].get(name, []))
        new = set(b["models"].get(name, []))
        added = sorted(new - old)
        removed = sorted(old - new)
        if added:
            changes += len(added)
            lines.append(f"+ {name} fields: {', '.join(added[:12])}" + ("…" if len(added) > 12 else ""))
        if removed:
            changes += len(removed)
            lines.append(f"- {name} fields: {', '.join(removed[:12])}" + ("…" if len(removed) > 12 else ""))

    for name in sorted(set(a["endpoints"]) | set(b["endpoints"])):
        old = set(a["endpoints"].get(name, []))
        new = set(b["endpoints"].get(name, []))
        added = sorted(new - old)
        removed = sorted(old - new)
        if name not in a["endpoints"]:
            changes += 1
            lines.append(f"+ endpoint {name}")
            continue
        if name not in b["endpoints"]:
            changes += 1
            lines.append(f"- endpoint {name}")
            continue
        if added or removed:
            changes += len(added) + len(removed)
            detail = []
            if added:
                detail.append(f"+{len(added)} allow fields")
            if removed:
                detail.append(f"-{len(removed)} allow fields")
            sample = (added or removed)[:6]
            lines.append(f"~ {name}: {', '.join(detail)} ({', '.join(sample)})")

    pin_defaults = a.get("defaults") or {}
    tip_defaults = b.get("defaults") or {}
    for name in sorted(set(pin_defaults) | set(tip_defaults)):
        old_d = pin_defaults.get(name) or {}
        new_d = tip_defaults.get(name) or {}
        for fname in sorted(set(old_d) & set(new_d)):
            if old_d[fname] != new_d[fname]:
                changes += 1
                lines.append(
                    f"~ {name}.{fname} default: {old_d[fname]!r} -> {new_d[fname]!r}"
                )

    surface_changes, surface_lines = extract_contract_module().diff_api_surface(pin, tip)
    changes += surface_changes
    # Routes and response shapes are the lines a field diff cannot see.
    # Keep every one of them. Cap only the field and default lines.
    shown_fields = lines[:40]
    summary_lines = [f"  {ln}" for ln in surface_lines + shown_fields]
    omitted = len(lines) - len(shown_fields)
    if omitted:
        summary_lines.append(f"  … and {omitted} more field lines")
    return changes, "\n".join(summary_lines)


_ROUTE_LINE_RE = re.compile(
    r"^\+ route (?P<method>GET|POST|PUT|PATCH|DELETE) (?P<path>/\S+) \("
)
_COVERAGE_ROW_RE = re.compile(
    r"^\| `(?P<method>GET|POST|PUT|PATCH|DELETE) (?P<path>/[^`]+)` \| "
    r"(?P<status>covered|skipped|planned) \| `(?P<resource>[^`]*)` \|"
)
# Prose between the heading and the fence may contain inline backticks
# (`next`, image names). Only a real fence starts the drift text.
_DRIFT_FENCE_RE = re.compile(
    r"### (?:Tip API drift vs pin|Preview line API drift vs main\b).*?```\n(?P<body>.*?)```",
    re.DOTALL,
)
_FIELD_LINE_RE = re.compile(r"^\+ \S+ fields: ")
_ALLOW_LINE_RE = re.compile(r"^~ \S+: .*allow fields")
_RESPONSE_LINE_RE = re.compile(r"^[+~-] response ")
_DEFAULT_LINE_RE = re.compile(r"^~ \S+\.\S+ default:")


def drift_lines_from_text(text: str) -> list[str]:
    lines: list[str] = []
    for raw in (text or "").splitlines():
        line = raw.strip()
        if not line or line.startswith("…") or line.startswith("..."):
            continue
        lines.append(line)
    return lines


def current_drift_lines(snap: ChannelSnapshot) -> list[str]:
    return drift_lines_from_text(snap.tip_contract_summary) + drift_lines_from_text(
        snap.preview_contract_summary
    )


def api_fingerprint(lines: list[str]) -> str:
    payload = "\n".join(sorted(set(lines)))
    return hashlib.sha256(payload.encode()).hexdigest()[:12]


def previous_drift_lines(body: str) -> Optional[list[str]]:
    """Return drift lines from an older issue body, or None when it has no fences."""
    if not body:
        return None
    blocks = [match.group("body") for match in _DRIFT_FENCE_RE.finditer(body)]
    if not blocks:
        return None
    lines: list[str] = []
    for block in blocks:
        lines.extend(drift_lines_from_text(block))
    return lines


def drift_line_delta(
    old: Optional[list[str]], new: list[str]
) -> Optional[tuple[list[str], list[str]]]:
    if old is None:
        return None
    old_set = set(old)
    new_set = set(new)
    return sorted(new_set - old_set), sorted(old_set - new_set)


def parse_coverage_index(markdown: str) -> dict[str, tuple[str, str]]:
    """Map `METHOD /path` to (status, resource) from the API_COVERAGE appendix."""
    index: dict[str, tuple[str, str]] = {}
    for raw in (markdown or "").splitlines():
        match = _COVERAGE_ROW_RE.match(raw.strip())
        if not match:
            continue
        key = f"{match.group('method')} {match.group('path')}"
        index[key] = (match.group("status"), match.group("resource"))
    return index


def lookup_coverage(
    index: dict[str, tuple[str, str]], method: str, path: str
) -> Optional[tuple[str, str]]:
    key = f"{method} {path}"
    if key in index:
        return index[key]
    # Contract paths sometimes include the /v1 prefix the coverage doc omits.
    if path.startswith("/v1/"):
        return index.get(f"{method} {path[3:]}")
    return None


def collect_routes(snap: ChannelSnapshot) -> list[tuple[str, str, str]]:
    found: dict[tuple[str, str], set[str]] = {}
    for source, summary in (
        ("tip", snap.tip_contract_summary),
        ("preview", snap.preview_contract_summary),
    ):
        for line in drift_lines_from_text(summary):
            match = _ROUTE_LINE_RE.match(line)
            if not match:
                continue
            key = (match.group("method"), match.group("path"))
            found.setdefault(key, set()).add(source)
    rows: list[tuple[str, str, str]] = []
    for method, path in sorted(found, key=lambda item: (item[1], item[0])):
        seen = ", ".join(sorted(found[(method, path)]))
        rows.append((method, path, seen))
    return rows


_TFSDK_RE = re.compile(r'tfsdk:"([A-Za-z0-9_]+)"')
_MODEL_FIELDS_RE = re.compile(r"^\+ (?P<model>[A-Za-z0-9_]+) fields: (?P<names>.+)$")


def parse_added_fields(lines: list[str]) -> tuple[list[tuple[str, str]], bool]:
    """Return (model, field) pairs from `+ Model fields:` lines.

    The second value is true when a line was cut off with an ellipsis.
    """
    found: list[tuple[str, str]] = []
    seen: set[tuple[str, str]] = set()
    truncated = False
    for line in lines:
        match = _MODEL_FIELDS_RE.match(line)
        if not match:
            continue
        raw = match.group("names").strip()
        if raw.endswith("…") or raw.endswith("..."):
            truncated = True
            raw = raw[:-1].rstrip(".").rstrip()
        for part in raw.split(","):
            name = part.strip().strip("…")
            if not re.fullmatch(r"[A-Za-z0-9_]+", name):
                continue
            key = (match.group("model"), name)
            if key not in seen:
                seen.add(key)
                found.append(key)
    return found, truncated


def load_schema_fields(root: Path) -> set[str]:
    """Terraform attribute names from tfsdk tags under internal/service."""
    names: set[str] = set()
    service = root / "internal" / "service"
    if not service.is_dir():
        return names
    for path in service.rglob("*.go"):
        if path.name.endswith("_test.go"):
            continue
        try:
            text = path.read_text(encoding="utf-8", errors="replace")
        except OSError:
            continue
        names.update(_TFSDK_RE.findall(text))
    return names


def count_other_drift(lines: list[str]) -> tuple[int, int, int]:
    attributes = 0
    responses = 0
    defaults = 0
    for line in lines:
        if _ROUTE_LINE_RE.match(line):
            continue
        if _RESPONSE_LINE_RE.match(line):
            responses += 1
        elif _DEFAULT_LINE_RE.match(line):
            defaults += 1
        elif (
            _FIELD_LINE_RE.match(line)
            or _ALLOW_LINE_RE.match(line)
            or line.startswith("+ endpoint ")
            or line.startswith("- endpoint ")
        ):
            attributes += 1
    return attributes, responses, defaults


def is_change_reason(reason: str) -> bool:
    return " changed:" in reason or reason.endswith("fingerprint changed.")


def split_reasons(reasons: list[str]) -> tuple[list[str], list[str]]:
    changes: list[str] = []
    standing: list[str] = []
    for reason in reasons:
        if is_change_reason(reason):
            changes.append(reason)
        else:
            standing.append(reason)
    return changes, standing


def is_nightly_stamp_only(
    change_reasons: list[str],
    previous: Optional[dict[str, Any]],
    snap: ChannelSnapshot,
) -> bool:
    if previous is None or len(change_reasons) != 1:
        return False
    if not change_reasons[0].startswith("Nightly CDN changed:"):
        return False
    old = normalize_version(str(previous.get("nightly") or ""))
    new = normalize_version(snap.nightly)
    return bool(old) and old != new and title_version(old) == title_version(new)


def _route_word(count: int) -> str:
    return "route" if count == 1 else "routes"


def _fenced_lines(lines: list[str], limit: int = 40) -> str:
    shown = lines[:limit]
    body = "\n".join(shown)
    extra = len(lines) - len(shown)
    if extra:
        body = f"{body}\n… and {extra} more lines"
    return body


def _support_verdict(
    snap: ChannelSnapshot,
    previous: Optional[dict[str, Any]],
    change_reasons: list[str],
    delta: Optional[tuple[list[str], list[str]]],
) -> str:
    if delta is not None and (delta[0] or delta[1]):
        return (
            "API lines changed since the last snapshot: "
            f"{len(delta[0])} added, {len(delta[1])} removed."
        )
    if is_nightly_stamp_only(change_reasons, previous, snap):
        old = normalize_version(str((previous or {}).get("nightly") or ""))
        new = normalize_version(snap.nightly)
        sentence = (
            "No new API this check. Nightly date stamp moved from "
            f"`{old}` to `{new}` (same `{title_version(new)}` line)."
        )
        if snap.latest_release:
            sentence += (
                " GitHub latest release is still "
                f"`{normalize_version(snap.latest_release)}`."
            )
        if snap.stable:
            sentence += f" Stable CDN is still `{normalize_version(snap.stable)}`."
        return sentence
    if change_reasons:
        if delta == ([], []):
            return "Channel versions changed. API drift lines match the last snapshot."
        return (
            "Channel versions changed. No previous drift fences were found, "
            "so this check cannot name added API lines."
        )
    if previous is not None and delta == ([], []):
        return (
            "No new API this check. Channel versions and API drift lines "
            "match the last snapshot."
        )
    if previous is not None:
        return (
            "No earlier drift fences were found, so this check cannot name "
            "added API lines."
        )
    return (
        "No earlier snapshot was compared. The route list is the full "
        "standing gap, not a change from the last hour."
    )


def _route_support_lines(
    snap: ChannelSnapshot, coverage: Optional[dict[str, tuple[str, str]]]
) -> list[str]:
    rows = collect_routes(snap)
    if not rows:
        if coverage is None:
            return [
                "**Route check:** API_COVERAGE.md was not loaded, so this report "
                "cannot say which drift routes the provider already wraps."
            ]
        return ["**Not wrapped:** none. This drift has no added HTTP routes."]
    if coverage is None:
        return [
            "**Route check:** API_COVERAGE.md was not loaded, so this report "
            "cannot say which drift routes the provider already wraps.",
            f"Drift contains {len(rows)} added {_route_word(len(rows))}.",
        ]
    not_wrapped, wrapped, skipped = _classify_routes(rows, coverage)
    lines: list[str] = []
    if not_wrapped:
        lines.append(
            f"**Not wrapped:** {len(not_wrapped)} {_route_word(len(not_wrapped))}. "
            "These HTTP APIs are in the standing drift and are not in "
            "API_COVERAGE.md. Look at this list before adding a resource "
            "or a data source."
        )
        lines.append("")
        lines.append("| Route | Seen on |")
        lines.append("|-------|---------|")
        shown = not_wrapped[:50]
        for label, seen in shown:
            lines.append(f"| {label} | {seen} |")
        extra = len(not_wrapped) - len(shown)
        if extra:
            lines.append("")
            lines.append(f"And {extra} more unwrapped routes are in the fenced blocks below.")
    else:
        lines.append(
            "**Not wrapped:** none. No HTTP route in this drift is missing "
            "from API_COVERAGE.md."
        )
    lines.append("")
    lines.append(
        f"**Already wrapped:** {wrapped} {_route_word(wrapped)}. "
        "API_COVERAGE.md already names a resource for them."
    )
    if skipped:
        kinds = sorted({kind for _, kind, _ in skipped})
        shown_kinds = ", ".join(f"`{kind}`" for kind in kinds[:8])
        more = ""
        if len(kinds) > 8:
            more = f" and {len(kinds) - 8} more classes"
        lines.append(
            f"**Skipped on purpose:** {len(skipped)} {_route_word(len(skipped))} "
            f"({shown_kinds}{more}). API_COVERAGE.md lists those under what "
            "Terraform does not wrap."
        )
    else:
        lines.append("**Skipped on purpose:** none.")
    return lines


def _classify_routes(
    rows: list[tuple[str, str, str]],
    coverage: dict[str, tuple[str, str]],
) -> tuple[list[tuple[str, str]], int, list[tuple[str, str, str]]]:
    not_wrapped: list[tuple[str, str]] = []
    wrapped = 0
    skipped: list[tuple[str, str, str]] = []
    for method, path, seen in rows:
        hit = lookup_coverage(coverage, method, path)
        label = f"`{method} {path}`"
        if hit is None or hit[0] == "planned":
            not_wrapped.append((label, seen))
        elif hit[0] == "covered":
            wrapped += 1
        else:
            skipped.append((label, hit[1], seen))
    return not_wrapped, wrapped, skipped


def _missing_attribute_lines(
    current: list[str], schema_fields: Optional[set[str]]
) -> list[str]:
    attribute_count, responses, defaults = count_other_drift(sorted(set(current)))
    if schema_fields is None:
        return [
            f"**Other drift lines:** {attribute_count} attribute or allow-list, "
            f"{responses} response shape, {defaults} column default. "
            "An attribute line can be a new argument on a resource that already "
            "exists. This report does not compare those names to the Terraform "
            "schema. The fenced blocks below are the full standing gap."
        ]
    added, truncated = parse_added_fields(sorted(set(current)))
    missing = [(model, name) for model, name in added if name not in schema_fields]
    lines = [
        f"**Attributes with no Terraform schema tag:** {len(missing)}. "
        "These names are on a `+ Model fields` line and do not appear as "
        '`tfsdk:"name"` under `internal/service`. A name that already exists '
        "on another resource is left out."
    ]
    if missing:
        lines.extend(["", "| Model | Field |", "|-------|-------|"])
        for model, name in missing[:40]:
            lines.append(f"| `{model}` | `{name}` |")
        extra = len(missing) - 40
        if extra > 0:
            lines.append("")
            lines.append(f"And {extra} more field names are in the fenced blocks below.")
    if truncated:
        lines.append("")
        lines.append("At least one field line was cut off, so this list can miss names.")
    lines.append("")
    lines.append(
        f"**Other drift lines:** {responses} response shape, {defaults} column "
        "default. A response-shape line can break a client that already calls "
        "that route. The fenced blocks below are the full standing gap."
    )
    return lines


def render_api_support(
    snap: ChannelSnapshot,
    reasons: list[str],
    coverage: Optional[dict[str, tuple[str, str]]] = None,
    schema_fields: Optional[set[str]] = None,
    previous: Optional[dict[str, Any]] = None,
    previous_body: str = "",
) -> str:
    """Lead paragraph: new API this check, then routes we could still wrap."""
    change_reasons, _standing = split_reasons(reasons)
    current = current_drift_lines(snap)
    delta = drift_line_delta(
        previous_drift_lines(previous_body) if previous_body else None,
        current,
    )
    lines = ["### API support", "", _support_verdict(snap, previous, change_reasons, delta), ""]
    if delta is not None and delta[0]:
        lines.extend(
            [
                "#### Added since the last snapshot",
                "",
                "```",
                _fenced_lines(delta[0]),
                "```",
                "",
            ]
        )
    if delta is not None and delta[1]:
        lines.extend(
            [
                "#### Removed since the last snapshot",
                "",
                "```",
                _fenced_lines(delta[1]),
                "```",
                "",
            ]
        )
    lines.append("Standing gap (the full drift, not only lines added this check):")
    lines.append("")
    lines.extend(_route_support_lines(snap, coverage))
    lines.append("")
    lines.extend(_missing_attribute_lines(current, schema_fields))
    return "\n".join(lines)


def encode_state(snap: ChannelSnapshot, checked_at: str = "") -> str:
    payload = {
        "stable": snap.stable,
        "nightly": snap.nightly,
        "pin": snap.pin,
        "prereleases": snap.prereleases,
        "latest_release": snap.latest_release,
        "tip_version": snap.tip_version,
        "tip_contract_diff_count": snap.tip_contract_diff_count,
        "preview": snap.preview,
        "preview_contract_diff_count": snap.preview_contract_diff_count,
        "api_line_fingerprint": api_fingerprint(current_drift_lines(snap)),
    }
    if checked_at:
        payload["checked_at"] = checked_at
    return f"{STATE_MARKER_PREFIX} {json.dumps(payload, separators=(',', ':'))} -->"


def decode_state(body: str) -> Optional[dict[str, Any]]:
    m = STATE_MARKER_RE.search(body or "")
    if not m:
        return None
    try:
        return json.loads(m.group(1))
    except json.JSONDecodeError:
        return None


def build_body(
    snap: ChannelSnapshot,
    reasons: list[str],
    checked_at: str = "",
    coverage: Optional[dict[str, tuple[str, str]]] = None,
    schema_fields: Optional[set[str]] = None,
    previous: Optional[dict[str, Any]] = None,
    previous_body: str = "",
) -> str:
    pin_v = snap.pin or "(unknown)"
    stable_v = snap.stable
    nightly_v = snap.nightly
    pre = newest_prerelease(snap.prereleases)
    pre_line = f"`{pre}`" if pre else "_none_"
    latest = snap.latest_release or "_none_"
    tip_v = snap.tip_version or "_none_"
    tip_diff = snap.tip_contract_diff_count
    preview_v = snap.preview or "_none_"
    preview_diff = snap.preview_contract_diff_count

    extract_nightly = f"make contract-extract VERSION=v{nightly_v}"
    extract_stable = f"make contract-extract VERSION=v{stable_v}"
    extract_tip = "make contract-extract VERSION=latest"
    extract_pre = ""
    if pre:
        tag = pre if pre.startswith("v") else f"v{pre}"
        extract_pre = f"make contract-extract VERSION={tag}"

    change_reasons, standing_reasons = split_reasons(reasons)
    if change_reasons:
        changed_md = "\n".join(f"- {reason}" for reason in change_reasons)
    elif previous is None:
        changed_md = "- No earlier snapshot was compared."
    else:
        changed_md = (
            "- Nothing. Channel versions and the API drift counts match "
            "the last snapshot."
        )
    standing_md = (
        "\n".join(f"- {reason}" for reason in standing_reasons)
        if standing_reasons
        else "- (no lag)"
    )
    if not checked_at:
        checked_at = datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M UTC")

    status_line = (
        f"**Last checked:** {checked_at}. The table is the latest status."
    )
    replace_note = (
        "A change in a channel version, a GitHub release, an API drift "
        "count, or the API drift lines closes this issue and opens a new "
        "one. That new issue is the fresh status. An unchanged snapshot "
        "only rewrites **Last checked**. Do not add status comments."
    )
    api_section = render_api_support(
        snap,
        reasons,
        coverage=coverage,
        schema_fields=schema_fields,
        previous=previous,
        previous_body=previous_body,
    )

    tip_block = ""
    if tip_diff > 0 and snap.tip_contract_summary:
        tip_block = f"""
### Tip API drift vs pin ({tip_diff} change(s))

Full standing gap versus the pinned contract. Lines added or removed this check are under API support above.

```
{snap.tip_contract_summary}
```
"""
    preview_block = ""
    if preview_diff > 0 and snap.preview_contract_summary:
        preview_block = f"""
### Preview line API drift vs main ({preview_diff} change(s))

Full standing gap of `next` versus main. Nightly Acc boots `coollabsio/coolify:preview`. Response lines are wrapper-to-list breaks. Route lines are new or removed APIs. Lines added or removed this check are under API support above.

```
{snap.preview_contract_summary}
```
"""

    steps = [
        f"1. Extract tip (default branch): `{extract_tip}` and diff against pin",
        f"2. Extract preview line: `make contract-extract VERSION=next` (and nightly `{extract_nightly}`, stable `{extract_stable}`)",
        "3. Diff: `scripts/diff-contracts.sh testdata/contracts/coolify-v4.json testdata/contracts/coolify-v"
        + nightly_v
        + ".json`",
        "4. Run `make contract-check` and implement provider changes for new fields/routes",
        "5. Promote pin (`testdata/contracts/coolify-v4.json`) when support is ready; do not wait for stable CDN if nightly/tip already expose the API",
        "6. When stable, nightly, preview, tip version, and pin align (and tip and preview API drift are zero), the channel job closes this issue automatically",
    ]
    if extract_pre:
        steps.insert(2, f"2b. Prerelease extract: `{extract_pre}`")

    return f"""{encode_state(snap, checked_at)}

## Coolify channel watch

{status_line}

{api_section}

Automated check of Coolify CDN channels, GitHub releases, **source tip version**,
and optional **tip contract API drift**. Goal: start provider work *before*
stable ships.

{replace_note}

| Channel | Version |
|---------|---------|
| **Pinned contract** (`testdata/contracts/coolify-v4.json`) | `{pin_v}` |
| **Stable CDN** (`coolify.v4`) | `{stable_v}` |
| **Nightly CDN** (`coolify.nightly`) | `{nightly_v}` |
| **Preview CDN** (`coolify.preview`, Nightly Acc image) | `{preview_v}` |
| **GitHub latest release** (any non-draft) | `{latest}` |
| **GitHub prerelease (newest)** | {pre_line} |
| **Source tip version** (`release.json` `stable.coolify` on main) | `{tip_v}` |
| **Tip contract API drift vs pin** | `{tip_diff}` change(s) |
| **Preview contract API drift vs main** | `{preview_diff}` change(s) |

### What changed this check

{changed_md}

### Still behind the pin

These gaps are why the issue stays open. They do not mean the official release moved this check, and they do not mean a new route appeared this hour.

{standing_md}

### What this means

Early signals (in rough order of lead time):

1. **Preview CDN** and the `next` branch contract (the image Nightly Acc boots; response shape and new routes included)
2. **Source tip version** and **tip contract extract** (API fields on default branch)
3. **Nightly CDN** version bump
4. **GitHub prerelease / latest release** tags
5. **Stable CDN** promotion (users on default installs)

Do not wait for stable CDN to start `contract-extract` and provider work.
v4.3.0 taught us that CDN nightly can stay on the previous line until release day
while tip already carries the next-line API.
Main's `stable.coolify` can stay on the released line while `next` and the
preview image already return a different JSON body for an existing route.
{preview_block}{tip_block}
### Next commands

```bash
# Earliest: tip of default branch
{extract_tip}

# Next-line / stable tags
{extract_nightly}
{extract_stable}
```

{chr(10).join(steps)}

### Sources

- CDN: {CDN_VERSIONS_URL}
- Nightly install CDN: `https://cdn.coollabs.io/coolify-nightly`
- Source tip version: `{RELEASE_JSON_RAW_URL}` (`stable.coolify`)
- Coolify default branch for tip extract: `main`
"""


def decide(
    snap: ChannelSnapshot,
    previous: Optional[dict[str, Any]] = None,
    existing_title: str = "",
    previous_body: str = "",
    coverage: Optional[dict[str, tuple[str, str]]] = None,
    schema_fields: Optional[set[str]] = None,
) -> Decision:
    reasons: list[str] = []
    pin = snap.pin
    stable = snap.stable
    nightly = snap.nightly
    pre = newest_prerelease(snap.prereleases)
    latest = snap.latest_release
    tip_v = snap.tip_version

    pin_behind_nightly = bool(pin and nightly and version_lt(pin, nightly))
    pin_behind_stable = bool(pin and stable and version_lt(pin, stable))
    pin_behind_prerelease = bool(pin and pre and version_lt(pin, pre))
    pin_behind_latest = bool(pin and latest and version_lt(pin, latest))
    pin_behind_tip_ver = bool(pin and tip_v and version_lt(pin, tip_v))
    pin_behind_tip_api = snap.tip_contract_diff_count > 0
    preview_v = snap.preview
    pin_behind_preview = bool(pin and preview_v and version_lt(pin, preview_v))
    pin_behind_preview_api = snap.preview_contract_diff_count > 0
    nightly_ahead = bool(stable and nightly and version_lt(stable, nightly))

    if pin_behind_stable:
        reasons.append(
            f"Pinned contract `{pin}` is behind **stable** CDN `{stable}` "
            "(users on stable may already have this; upgrade pin promptly)."
        )
    if pin_behind_nightly:
        reasons.append(
            f"Pinned contract `{pin}` is behind **nightly** CDN `{nightly}` "
            "(start supporting this line; historically an almost-stable signal)."
        )
    if pin_behind_prerelease and pre:
        reasons.append(
            f"Pinned contract `{pin}` is behind GitHub **prerelease** `{pre}` "
            "(freeze candidate; harden support against this tag)."
        )
    if pin_behind_latest and latest:
        reasons.append(
            f"Pinned contract `{pin}` is behind GitHub **latest release** `{latest}` "
            "(full or pre; do not wait for CDN alone)."
        )
    if pin_behind_tip_ver and tip_v:
        reasons.append(
            f"Pinned contract `{pin}` is behind **source tip version** `{tip_v}` "
            "(release.json stable.coolify on main; earliest next-line version signal)."
        )
    if pin_behind_tip_api:
        reasons.append(
            f"**Tip contract API drift**: {snap.tip_contract_diff_count} field, default, route, "
            "or response-shape change(s) vs pin even when CDN version strings match. Extract tip and implement "
            "before stable ships."
        )
    if pin_behind_preview and preview_v:
        reasons.append(
            f"Pinned contract `{pin}` is behind **preview** CDN `{preview_v}` "
            "(Nightly Acc boots coollabsio/coolify:preview; this is not main)."
        )
    if pin_behind_preview_api:
        reasons.append(
            f"**Preview line API drift**: {snap.preview_contract_diff_count} route, "
            "response-shape, or field change(s) on `next` versus main. "
            "A response change breaks clients that still decode the old wrapper."
        )
    if nightly_ahead and not (
        pin_behind_nightly
        or pin_behind_stable
        or pin_behind_tip_ver
        or pin_behind_tip_api
        or pin_behind_latest
        or pin_behind_preview
        or pin_behind_preview_api
    ):
        reasons.append(
            f"Nightly `{nightly}` is ahead of stable `{stable}`; pin `{pin}` "
            "already tracks the next line. Keep this issue for stable promotion watch."
        )

    channels_changed = False
    if previous:
        for key, label in (
            ("stable", "Stable CDN"),
            ("nightly", "Nightly CDN"),
            ("latest_release", "GitHub latest release"),
            ("tip_version", "Source tip version"),
            ("preview", "Preview CDN"),
        ):
            prev_v = normalize_version(str(previous.get(key, "") or ""))
            cur_v = normalize_version(str(getattr(snap, key, "") or ""))
            if prev_v != cur_v and (prev_v or cur_v):
                channels_changed = True
                reasons.append(f"{label} changed: `{previous.get(key)}` → `{cur_v or getattr(snap, key)}`.")
        prev_pre = previous.get("prereleases") or []
        if sorted(map(normalize_version, prev_pre)) != sorted(
            map(normalize_version, snap.prereleases)
        ):
            channels_changed = True
            reasons.append(
                f"GitHub prerelease set changed: {prev_pre} → {snap.prereleases}."
            )
        prev_diff = int(previous.get("tip_contract_diff_count") or 0)
        if prev_diff != snap.tip_contract_diff_count:
            channels_changed = True
            reasons.append(
                f"Tip API drift count changed: {prev_diff} → {snap.tip_contract_diff_count}."
            )
        prev_preview_diff = int(previous.get("preview_contract_diff_count") or 0)
        if prev_preview_diff != snap.preview_contract_diff_count:
            channels_changed = True
            reasons.append(
                "Preview API drift count changed: "
                f"{prev_preview_diff} → {snap.preview_contract_diff_count}."
            )
        current_lines = current_drift_lines(snap)
        delta = drift_line_delta(
            previous_drift_lines(previous_body) if previous_body else None,
            current_lines,
        )
        prev_fp = str(previous.get("api_line_fingerprint") or "")
        cur_fp = api_fingerprint(current_lines)
        if delta is not None and (delta[0] or delta[1]):
            channels_changed = True
            reasons.append(
                "API drift lines changed: "
                f"{len(delta[0])} added, {len(delta[1])} removed."
            )
        elif prev_fp and prev_fp != cur_fp:
            channels_changed = True
            reasons.append("API drift line fingerprint changed.")

    needs_support_work = (
        pin_behind_nightly
        or pin_behind_stable
        or pin_behind_prerelease
        or pin_behind_latest
        or pin_behind_tip_ver
        or pin_behind_tip_api
        or pin_behind_preview
        or pin_behind_preview_api
    )
    watch_next_line = nightly_ahead

    # Title prefers the highest-urgency target version. A dated
    # prerelease stamp is not part of the title, so two nightly
    # publishes of the same alpha line do not replace the issue.
    target = title_version(pin)
    for cand in (preview_v, tip_v, nightly, latest, stable, pre or ""):
        shown = title_version(cand)
        if shown and (not target or version_lt(target, shown)):
            target = shown

    # Every title uses the alpha line, not the dated CDN stamp.
    # A later publish of the same line must update the open issue.
    nightly_shown = title_version(nightly)
    stable_shown = title_version(stable)
    if needs_support_work:
        title = f"coolify-channel: support Coolify {target} (pin is {pin})"
        action = "open"
    elif watch_next_line:
        title = (
            f"coolify-channel: nightly {nightly_shown} ahead of stable "
            f"{stable_shown} (pin {pin})"
        )
        action = "open"
    elif channels_changed:
        title = (
            f"coolify-channel: channels updated "
            f"(stable {stable_shown}, nightly {nightly_shown})"
        )
        action = "update"
    else:
        title = (
            f"coolify-channel: stable {stable_shown}, "
            f"nightly {nightly_shown}, pin {pin}"
        )
        action = "none"

    if existing_title and action != "none":
        # Same title used to keep one issue forever (#1089). A dated
        # nightly publish does not change the title, and the body then
        # stayed stale until the next edit. Close and open so the new
        # issue is the snapshot. An unchanged hour still updates in place.
        if existing_title.strip() != title.strip() or channels_changed:
            action = "replace"
        elif action == "open":
            action = "update"

    seen: set[str] = set()
    uniq_reasons: list[str] = []
    for r in reasons:
        if r not in seen:
            seen.add(r)
            uniq_reasons.append(r)

    body = build_body(
        snap,
        uniq_reasons,
        coverage=coverage,
        schema_fields=schema_fields,
        previous=previous,
        previous_body=previous_body,
    )
    return Decision(
        action=action,
        reasons=uniq_reasons,
        snapshot=snap,
        title=title,
        body=body,
        pin_behind_nightly=pin_behind_nightly,
        pin_behind_stable=pin_behind_stable,
        pin_behind_prerelease=pin_behind_prerelease,
        pin_behind_latest_release=pin_behind_latest,
        pin_behind_tip_version=pin_behind_tip_ver,
        pin_behind_tip_api=pin_behind_tip_api,
        pin_behind_preview=pin_behind_preview,
        pin_behind_preview_api=pin_behind_preview_api,
        nightly_ahead_of_stable=nightly_ahead,
    )


def fetch_json(url: str, timeout: int = 30) -> dict[str, Any]:
    req = urllib.request.Request(
        url, headers={"User-Agent": "terraform-provider-coolify-channel-watch"}
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read().decode())


def fetch_text(url: str, timeout: int = 30) -> str:
    req = urllib.request.Request(
        url, headers={"User-Agent": "terraform-provider-coolify-channel-watch"}
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return resp.read().decode()


def parse_tip_version_from_constants(php: str) -> str:
    m = VERSION_IN_CONSTANTS_RE.search(php or "")
    if not m:
        return ""
    return normalize_version(m.group(1))


def parse_tip_version_from_release(payload: str) -> str:
    """Read stable.coolify from Coolify release.json.

    constants.php now does env('COOLIFY_VERSION') ?: $release['stable']['coolify'].
    preview.coolify is a different channel and is not the default-branch version.
    """
    try:
        data = json.loads(payload or "")
    except json.JSONDecodeError:
        return ""
    if not isinstance(data, dict):
        return ""
    stable = data.get("stable")
    if not isinstance(stable, dict):
        return ""
    return normalize_version(str(stable.get("coolify") or ""))


def _gh_repo_file(path: str) -> str:
    """Return a file from coollabsio/coolify main via the GitHub contents API."""
    import base64

    out = subprocess.check_output(
        [
            "gh",
            "api",
            f"repos/{COOLIFY_REPO}/contents/{path}?ref=main",
            "--jq",
            ".content",
        ],
        text=True,
        stderr=subprocess.DEVNULL,
    )
    return base64.b64decode(out.strip().replace("\n", "")).decode()


def fetch_tip_version() -> str:
    """Read the Coolify default-branch version from release.json.

    Falls back to the old constants.php literal for trees that still embed it.
    """
    failures: list[str] = []

    def from_release(label: str, text: str) -> str:
        ver = parse_tip_version_from_release(text)
        if ver:
            return ver
        failures.append(f"{label} had no stable.coolify")
        return ""

    try:
        ver = from_release("GitHub API release.json", _gh_repo_file("release.json"))
        if ver:
            return ver
    except (subprocess.CalledProcessError, FileNotFoundError, ValueError, OSError) as exc:
        failures.append(str(exc))
    try:
        ver = from_release("raw release.json", fetch_text(RELEASE_JSON_RAW_URL))
        if ver:
            return ver
    except (urllib.error.URLError, TimeoutError, UnicodeDecodeError) as exc:
        failures.append(str(exc))

    try:
        ver = parse_tip_version_from_constants(_gh_repo_file("config/constants.php"))
        if ver:
            return ver
        failures.append("GitHub API constants.php had no version")
    except (subprocess.CalledProcessError, FileNotFoundError, ValueError, OSError) as exc:
        failures.append(str(exc))
    try:
        ver = parse_tip_version_from_constants(fetch_text(CONSTANTS_RAW_URL))
        if ver:
            return ver
        failures.append("raw constants.php had no version")
    except (urllib.error.URLError, TimeoutError, UnicodeDecodeError) as exc:
        failures.append(str(exc))
    raise RuntimeError(
        "could not fetch tip version from release.json or constants.php: "
        + "; ".join(failures)
    )


def fetch_prerelease_tags(repo: str = COOLIFY_REPO) -> list[str]:
    """Return prerelease tag names via gh if available, else GitHub API."""
    token = os.environ.get("GH_TOKEN") or os.environ.get("GITHUB_TOKEN") or ""
    try:
        out = subprocess.check_output(
            [
                "gh",
                "api",
                f"repos/{repo}/releases",
                "--jq",
                "[.[] | select(.prerelease==true) | .tag_name]",
            ],
            text=True,
            stderr=subprocess.DEVNULL,
        )
        tags = json.loads(out)
        return [normalize_version(t) for t in tags]
    except (subprocess.CalledProcessError, FileNotFoundError, json.JSONDecodeError):
        pass
    url = f"https://api.github.com/repos/{repo}/releases?per_page=30"
    headers = {
        "User-Agent": "terraform-provider-coolify-channel-watch",
        "Accept": "application/vnd.github+json",
    }
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, headers=headers)
    with urllib.request.urlopen(req, timeout=30) as resp:
        releases = json.loads(resp.read().decode())
    return [normalize_version(r["tag_name"]) for r in releases if r.get("prerelease")]


def fetch_latest_release_tag(repo: str = COOLIFY_REPO) -> str:
    """Newest non-draft release tag (prerelease or full)."""
    try:
        out = subprocess.check_output(
            [
                "gh",
                "api",
                f"repos/{repo}/releases",
                "--jq",
                "[.[] | select(.draft==false) | .tag_name] | .[0]",
            ],
            text=True,
            stderr=subprocess.DEVNULL,
        )
        tag = out.strip().strip('"')
        return normalize_version(tag)
    except (subprocess.CalledProcessError, FileNotFoundError):
        pass
    token = os.environ.get("GH_TOKEN") or os.environ.get("GITHUB_TOKEN") or ""
    url = f"https://api.github.com/repos/{repo}/releases?per_page=10"
    headers = {
        "User-Agent": "terraform-provider-coolify-channel-watch",
        "Accept": "application/vnd.github+json",
    }
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, headers=headers)
    with urllib.request.urlopen(req, timeout=30) as resp:
        releases = json.loads(resp.read().decode())
    for r in releases:
        if not r.get("draft"):
            return normalize_version(r.get("tag_name") or "")
    return ""


def gh_json(args: list[str]) -> Any:
    out = subprocess.check_output(["gh", *args], text=True)
    return json.loads(out) if out.strip() else None


def parse_created_issue_number(output: str) -> str:
    """Parse the issue number from `gh issue create` URL output."""
    m = re.search(r"/issues/(\d+)", (output or "").strip())
    if not m:
        raise ValueError(f"could not parse issue number from {output!r}")
    return m.group(1)


def find_open_channel_issue() -> Optional[dict[str, Any]]:
    issues = gh_json(
        [
            "issue",
            "list",
            "--label",
            ISSUE_LABEL,
            "--state",
            "open",
            "--json",
            "number,title,body,url",
            "--limit",
            "20",
        ]
    )
    if not issues:
        return None
    for issue in issues:
        if STATE_MARKER_PREFIX in (issue.get("body") or ""):
            return issue
    return issues[0]


def find_open_freshness_issues() -> list[dict[str, Any]]:
    """Open weekly contract-freshness issues (label contract-drift)."""
    issues = gh_json(
        [
            "issue",
            "list",
            "--label",
            FRESHNESS_LABEL,
            "--state",
            "open",
            "--json",
            "number,title,url",
            "--limit",
            "20",
        ]
    )
    return issues or []


def close_duplicate_freshness_issues(canonical: str) -> None:
    """Close leftover weekly freshness issues as duplicates of the channel watch.

    Freshness and the channel job both detect tip API drift. The channel
    issue carries the field/allow-list diff; the weekly checklist does not.
    """
    for issue in find_open_freshness_issues():
        number = str(issue.get("number") or "")
        if not number or number == str(canonical):
            continue
        print(f"Closing freshness issue #{number} as duplicate of #{canonical}.")
        subprocess.check_call(
            [
                "gh",
                "issue",
                "close",
                number,
                "--reason",
                "completed",
                "--comment",
                (
                    f"Duplicate of #{canonical}. The weekly contract-freshness "
                    "checklist covers the same tip API drift as the Coolify "
                    "channel watch; keep the channel issue."
                ),
            ]
        )


def ensure_labels() -> None:
    for name, desc, color in (
        (ISSUE_LABEL, "Coolify CDN/GitHub channel watch (stable vs nightly vs pin)", "1d76db"),
        (PRIORITY_LABEL, "Early Coolify tip/API drift before stable CDN", "b60205"),
        ("ready", "Ready to implement", "0e8a16"),
    ):
        subprocess.run(
            [
                "gh",
                "label",
                "create",
                name,
                "--description",
                desc,
                "--color",
                color,
                "--force",
            ],
            check=False,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )


def apply_issue_labels(number: str, early: bool) -> None:
    """Re-apply channel labels. `gh issue create --label` can drop them."""
    labels_to_add = list(LABELS)
    if early:
        labels_to_add.append(PRIORITY_LABEL)
    for lab in labels_to_add:
        subprocess.run(
            ["gh", "issue", "edit", number, "--add-label", lab],
            check=False,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )


def fetch_errors_block_apply(fetch_errors: list[str]) -> bool:
    """True when a failed optional fetch must not mutate the channel issue.

    Empty tip/latest/prerelease after a fetch error is not alignment and is
    not a real channel change. An existing watch that is already open for
    CDN lag would otherwise replace and rewrite the state marker.
    """
    return bool(fetch_errors)


def apply_decision(
    decision: Decision,
    coverage: Optional[dict[str, tuple[str, str]]] = None,
    schema_fields: Optional[set[str]] = None,
) -> int:
    """Create, update, replace, or close the GitHub issue. Returns 0 unless gh fails hard."""
    ensure_labels()
    existing = find_open_channel_issue()
    label_args: list[str] = []
    for lab in LABELS:
        label_args.extend(["--label", lab])
    early = (
        decision.pin_behind_tip_api
        or decision.pin_behind_preview_api
        or decision.pin_behind_tip_version
        or decision.pin_behind_latest_release
    ) and not decision.pin_behind_stable
    if early:
        label_args.extend(["--label", PRIORITY_LABEL])

    if decision.action == "none":
        if existing is not None and STATE_MARKER_PREFIX in (existing.get("body") or ""):
            number = str(existing["number"])
            print(f"Closing issue #{number}: channels aligned (stable/nightly/pin/tip).")
            subprocess.check_call(
                [
                    "gh",
                    "issue",
                    "close",
                    number,
                    "--comment",
                    (
                        "Closing automatically: channels aligned at pin "
                        f"`{decision.snapshot.pin}` "
                        f"(stable=`{decision.snapshot.stable}`, "
                        f"nightly=`{decision.snapshot.nightly}`, "
                        f"tip=`{decision.snapshot.tip_version or 'n/a'}`, "
                        f"tip API drift=`{decision.snapshot.tip_contract_diff_count}`)."
                    ),
                ]
            )
            close_duplicate_freshness_issues(number)
            return 0
        print("No channel action needed.")
        return 0

    if existing is None:
        if decision.action in ("open", "update", "replace"):
            cmd = [
                "gh",
                "issue",
                "create",
                "--title",
                decision.title,
                "--body",
                decision.body,
                *label_args,
            ]
            print("Creating issue:", decision.title)
            created = subprocess.check_output(cmd, text=True)
            new_number = parse_created_issue_number(created)
            apply_issue_labels(new_number, early)
            close_duplicate_freshness_issues(new_number)
            return 0
        return 0

    number = str(existing["number"])
    force_replace = decision.action == "replace"
    old_body = existing.get("body") or ""
    prev = decode_state(old_body)
    decision = decide(
        decision.snapshot,
        previous=prev,
        existing_title=existing.get("title") or "",
        previous_body=old_body,
        coverage=coverage,
        schema_fields=schema_fields,
    )
    if force_replace and decision.action != "none":
        decision.action = "replace"
    if decision.action == "none" and not (
        decision.pin_behind_nightly
        or decision.pin_behind_stable
        or decision.pin_behind_prerelease
        or decision.pin_behind_latest_release
        or decision.pin_behind_tip_version
        or decision.pin_behind_tip_api
        or decision.nightly_ahead_of_stable
    ):
        print(f"Open issue #{number} already current; no update.")
        return 0

    if decision.action == "replace":
        print(f"Replacing issue #{number}: {existing.get('title')} -> {decision.title}")
        created = subprocess.check_output(
            [
                "gh",
                "issue",
                "create",
                "--title",
                decision.title,
                "--body",
                decision.body,
                *label_args,
            ],
            text=True,
        )
        new_number = parse_created_issue_number(created)
        print(f"Opened #{new_number}")
        apply_issue_labels(new_number, early)
        subprocess.check_call(
            [
                "gh",
                "issue",
                "close",
                number,
                "--reason",
                "completed",
                "--comment",
                (
                    f"Superseded by #{new_number}. The channel snapshot changed, "
                    "so this watch is closed and the new issue is the fresh "
                    "status."
                ),
            ]
        )
        close_duplicate_freshness_issues(new_number)
        return 0

    print(f"Updating issue #{number}: {decision.title}")
    subprocess.check_call(
        ["gh", "issue", "edit", number, "--title", decision.title, "--body", decision.body]
    )
    apply_issue_labels(number, early)
    close_duplicate_freshness_issues(number)
    return 0


def main(argv: Optional[list[str]] = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--versions-json",
        type=Path,
        help="Path to CDN versions.json (skips network fetch for that file)",
    )
    parser.add_argument(
        "--pinned-version",
        help="Pinned contract version override (e.g. 4.1.2 or v4.1.2)",
    )
    parser.add_argument(
        "--contract",
        type=Path,
        default=Path("testdata/contracts/coolify-v4.json"),
        help="Pinned contract JSON (default: testdata/contracts/coolify-v4.json)",
    )
    parser.add_argument(
        "--prerelease-tags",
        nargs="*",
        default=None,
        help="Prerelease tags (without fetching). Empty list means none.",
    )
    parser.add_argument(
        "--latest-release",
        default=None,
        help="Latest GitHub release tag override (without fetching)",
    )
    parser.add_argument(
        "--tip-version",
        default=None,
        help="Source tip version override (without fetching release.json)",
    )
    parser.add_argument(
        "--tip-contract",
        type=Path,
        help="Tip contract JSON to diff against --contract for API drift",
    )
    parser.add_argument(
        "--preview-contract",
        type=Path,
        help="next-branch contract JSON. Diffed against --tip-contract (or --contract) for preview API drift",
    )
    parser.add_argument(
        "--fetch",
        action="store_true",
        help="Fetch CDN versions.json from the network",
    )
    parser.add_argument(
        "--fetch-prereleases",
        action="store_true",
        help="Fetch GitHub prerelease tags for coollabsio/coolify",
    )
    parser.add_argument(
        "--fetch-latest-release",
        action="store_true",
        help="Fetch newest non-draft GitHub release tag",
    )
    parser.add_argument(
        "--fetch-tip-version",
        action="store_true",
        help="Fetch source tip version from release.json on main",
    )
    parser.add_argument(
        "--previous-state-json",
        type=Path,
        help="Optional previous state JSON for change detection tests",
    )
    parser.add_argument(
        "--apply",
        action="store_true",
        help="Create/update GitHub issue via gh CLI when action is needed",
    )
    parser.add_argument(
        "--force-replace",
        action="store_true",
        help="Close the open channel issue and open a fresh one for this snapshot",
    )
    parser.add_argument(
        "--json",
        action="store_true",
        help="Print decision as JSON",
    )
    args = parser.parse_args(argv)

    if args.versions_json:
        try:
            data = json.loads(args.versions_json.read_text())
        except json.JSONDecodeError as exc:
            print(f"ERROR: could not parse {args.versions_json}: {exc}", file=sys.stderr)
            return 2
    elif args.fetch:
        try:
            data = fetch_json(CDN_VERSIONS_URL)
        except (urllib.error.URLError, TimeoutError, json.JSONDecodeError) as exc:
            print(f"ERROR: failed to fetch {CDN_VERSIONS_URL}: {exc}", file=sys.stderr)
            return 2
    else:
        print("ERROR: provide --versions-json or --fetch", file=sys.stderr)
        return 2

    try:
        stable, nightly = load_versions_json(data)
        preview = load_preview_version(data)
    except ValueError as exc:
        # A shape change used to raise out of main and skip this message.
        # Exit 2 leaves the open channel issue untouched.
        print(f"ERROR: {exc}", file=sys.stderr)
        print(
            "ERROR: not updating the channel issue from an unreadable versions.json.",
            file=sys.stderr,
        )
        return 2

    if args.pinned_version is not None:
        pin = normalize_version(args.pinned_version)
    elif args.contract.exists():
        pin = load_pinned_version(args.contract)
    else:
        print(f"ERROR: contract not found: {args.contract}", file=sys.stderr)
        return 2

    if not pin:
        print(
            "ERROR: pinned contract version is empty "
            f"(check --pinned-version or {args.contract} 'version' field)",
            file=sys.stderr,
        )
        return 2

    fetch_errors: list[str] = []
    if args.prerelease_tags is not None:
        prereleases = [normalize_version(t) for t in args.prerelease_tags]
    elif args.fetch_prereleases or args.fetch:
        try:
            prereleases = fetch_prerelease_tags()
        except Exception as e:  # noqa: BLE001
            print(f"WARNING: could not fetch prereleases: {e}", file=sys.stderr)
            prereleases = []
            fetch_errors.append("prereleases")
    else:
        prereleases = []

    if args.latest_release is not None:
        latest_release = normalize_version(args.latest_release)
    elif args.fetch_latest_release or args.fetch:
        try:
            latest_release = fetch_latest_release_tag()
        except Exception as e:  # noqa: BLE001
            print(f"WARNING: could not fetch latest release: {e}", file=sys.stderr)
            latest_release = ""
            fetch_errors.append("latest_release")
    else:
        latest_release = ""

    if args.tip_version is not None:
        tip_version = normalize_version(args.tip_version)
    elif args.fetch_tip_version or args.fetch:
        try:
            tip_version = fetch_tip_version()
        except Exception as e:  # noqa: BLE001
            print(f"WARNING: could not fetch tip version: {e}", file=sys.stderr)
            tip_version = ""
            fetch_errors.append("tip_version")
    else:
        tip_version = ""

    tip_diff = 0
    tip_summary = ""
    pin_c: Optional[dict[str, Any]] = None
    tip_c: Optional[dict[str, Any]] = None
    if args.contract.exists():
        try:
            pin_c = json.loads(args.contract.read_text())
        except (OSError, json.JSONDecodeError) as e:
            print(f"WARNING: could not read pin contract: {e}", file=sys.stderr)
    if args.tip_contract and args.tip_contract.exists() and pin_c is not None:
        try:
            tip_c = json.loads(args.tip_contract.read_text())
            tip_diff, tip_summary = diff_contract_signatures(pin_c, tip_c)
        except (OSError, json.JSONDecodeError) as e:
            print(f"WARNING: could not diff tip contract: {e}", file=sys.stderr)

    preview_diff = 0
    preview_summary = ""
    preview_base = tip_c if tip_c is not None else pin_c
    if args.preview_contract and args.preview_contract.exists() and preview_base is not None:
        try:
            preview_c = json.loads(args.preview_contract.read_text())
            preview_diff, preview_summary = diff_contract_signatures(preview_base, preview_c)
        except (OSError, json.JSONDecodeError) as e:
            print(f"WARNING: could not diff preview contract: {e}", file=sys.stderr)

    snap = ChannelSnapshot(
        stable=stable,
        nightly=nightly,
        pin=pin,
        prereleases=prereleases,
        latest_release=latest_release,
        tip_version=tip_version,
        tip_contract_diff_count=tip_diff,
        tip_contract_summary=tip_summary,
        preview=preview,
        preview_contract_diff_count=preview_diff,
        preview_contract_summary=preview_summary,
    )

    previous = None
    if args.previous_state_json and args.previous_state_json.exists():
        previous = json.loads(args.previous_state_json.read_text())

    coverage: Optional[dict[str, tuple[str, str]]] = None
    coverage_path = Path("API_COVERAGE.md")
    if coverage_path.exists():
        try:
            coverage = parse_coverage_index(coverage_path.read_text(encoding="utf-8"))
        except OSError as exc:
            print(f"WARNING: could not read {coverage_path}: {exc}", file=sys.stderr)
    schema_fields = load_schema_fields(Path(".")) or None

    existing_title = ""
    previous_body = ""
    if args.apply:
        try:
            issue = find_open_channel_issue()
            if issue:
                previous_body = issue.get("body") or ""
                if previous is None:
                    previous = decode_state(previous_body)
                existing_title = issue.get("title") or ""
        except (subprocess.CalledProcessError, FileNotFoundError):
            existing_title = ""

    decision = decide(
        snap,
        previous=previous,
        existing_title=existing_title,
        previous_body=previous_body,
        coverage=coverage,
        schema_fields=schema_fields,
    )
    if args.force_replace and existing_title and decision.action != "none":
        decision.action = "replace"

    print(
        f"stable={snap.stable} nightly={snap.nightly} pin={snap.pin} "
        f"latest={snap.latest_release or '-'} tip={snap.tip_version or '-'} "
        f"preview={snap.preview or '-'} "
        f"tip_api_diff={snap.tip_contract_diff_count} "
        f"preview_api_diff={snap.preview_contract_diff_count} "
        f"prereleases={snap.prereleases} action={decision.action}",
        file=sys.stderr,
    )
    for r in decision.reasons:
        print(f"  - {r}", file=sys.stderr)
    if args.json:
        print(json.dumps(asdict(decision), indent=2))
    else:
        print(f"title={decision.title}")

    if fetch_errors_block_apply(fetch_errors):
        print(
            "ERROR: incomplete channel snapshot "
            f"({', '.join(fetch_errors)}); not treating missing "
            "channels as aligned or as a channel change.",
            file=sys.stderr,
        )
        return 2

    if args.apply:
        return apply_decision(decision, coverage=coverage, schema_fields=schema_fields)

    if (
        decision.pin_behind_nightly
        or decision.pin_behind_stable
        or decision.pin_behind_prerelease
        or decision.pin_behind_latest_release
        or decision.pin_behind_tip_version
        or decision.pin_behind_tip_api
        or decision.pin_behind_preview
        or decision.pin_behind_preview_api
    ):
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
