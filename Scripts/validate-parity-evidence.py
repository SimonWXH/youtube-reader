#!/usr/bin/env python3
"""Validate a parity round's prototype manifest, row matrix and evidence files.

This is the automated merge gate for the UI parity rounds. It checks:

* the prototype render manifest covers every item of the canonical checklist
  with the same platform/section/motion flags, and every rendered screenshot
  exists, has the declared MD5/dimensions and is unique across the manifest;
* the row matrix covers every non-excluded manifest item exactly once and every
  row's status is verified/consistent (no differences, blocked rows or
  unresolved follow-ups);
* every covered row carries an existing side-by-side pair image whose MD5 is
  unique across all rows;
* every motion item carries a recording, 0%/50%/100% frames that exist and are
  not all identical, and a Reduce Motion evidence file;
* every gesture motion item additionally names the matching touch gesture in
  its matrix motion evidence and references the instrumented test that covers
  it.

Exit code 0 means the evidence passes the gate; 1 means at least one violation.
Only the Python standard library is used so the gate also runs on CI runners.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import re
import struct
import sys
from pathlib import Path

PASS_STATUSES = {
    "verified",
    "verified_live",
    "verified_live_pair",
    "verified_live_paired",
    "consistent",
}
EXCLUDED_STATUSES = {"excluded", "excluded_for_android", "excluded-for-android"}
PASS_KEY_ORDER = ("status", "verdict", "result", "match")

FOLLOWUP_LIST_KEYS = (
    "follow_ups",
    "followups",
    "open_followups",
    "unresolved_followups",
    "pending_followups",
)
FOLLOWUP_TEXT_KEYS = (
    "follow_up",
    "followup",
    "follow_up_task",
    "followup_task",
    "blocked_reason",
)
BLOCKED_BOOL_KEYS = (
    "blocked",
    "unresolved",
    "needs_followup",
    "needs_follow_up",
    "has_follow_up",
)
PAIR_KEYS = (
    "pair_image",
    "pair_png",
    "pair_screenshot",
    "pair_file",
    "compare_png",
    "compare_image",
    "compare_image_path",
    "side_by_side_image",
    "side_by_side",
    "sidebyside",
    "compare",
    "pair",
)
DESIGN_KEYS = ("design_image", "design_png", "design_screenshot", "design_file")
ACTUAL_KEYS = (
    "actual_image",
    "actual_png",
    "actual_screenshot",
    "actual_file",
    "device_png",
    "device_screenshot",
    "device_image",
)
MOTION_RECORDING_KEYS = (
    "recording",
    "video",
    "clip",
    "recording_path",
    "recording_file",
    "motion_recording",
)
REDUCE_MOTION_KEYS = (
    "reduce_motion",
    "reduceMotion",
    "reduce_motion_evidence",
    "reduce_motion_frame",
    "reduce_motion_image",
    "reduce_motion_path",
    "reduced_motion",
    "reduced_motion_evidence",
)
FRAME_PERCENTS = (0, 50, 100)
GESTURE_KEYS = ("gesture", "gestures", "gesture_kind", "touch_gesture")
GESTURE_TEST_KEYS = (
    "instrumented_test",
    "instrumentedTest",
    "android_test",
    "test_case",
    "test_method",
)
VALID_GESTURES = {
    "double_click",
    "long_press",
    "swipe_left",
    "swipe_right",
    "swipe_up",
    "swipe_down",
    "drag",
    "scroll",
    "back",
}
DIFF_BOOL_KEYS = ("diff", "has_diff", "has_difference")
DIFF_LIST_KEYS = ("diffs", "diff_items")
FINDING_KEYS = ("findings",)
DIFF_COUNT_KEYS = ("diff_count", "diffCount")
NOTE_KEYS = ("notes", "note")
TRUE_FLAG_TEXTS = {"true", "yes", "y", "1", "diff", "difference", "different", "有差异"}


class Gate:
    def __init__(self) -> None:
        self.errors: list[str] = []
        self.notes: list[str] = []
        self.summary: dict = {}

    def error(self, message: str) -> None:
        self.errors.append(message)

    def check(self, condition: bool, message: str) -> bool:
        if not condition:
            self.error(message)
        return condition


def md5_file(path: Path) -> str:
    digest = hashlib.md5()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def image_dimensions(path: Path):
    """Return (width, height) for a PNG or JPEG file, or None if unknown."""
    try:
        data = path.read_bytes()[:65536]
    except OSError:
        return None
    if data.startswith(b"\x89PNG\r\n\x1a\n") and len(data) >= 24:
        width, height = struct.unpack(">II", data[16:24])
        return int(width), int(height)
    if data.startswith(b"\xff\xd8"):
        index = 2
        while index + 9 < len(data):
            if data[index] != 0xFF:
                index += 1
                continue
            marker = data[index + 1]
            if marker in (0xD8, 0xD9) or 0xD0 <= marker <= 0xD7:
                index += 2
                continue
            if index + 4 > len(data):
                break
            length = struct.unpack(">H", data[index + 2 : index + 4])[0]
            if marker in (0xC0, 0xC1, 0xC2, 0xC3, 0xC5, 0xC6, 0xC7, 0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF):
                if index + 9 <= len(data):
                    height, width = struct.unpack(">HH", data[index + 5 : index + 9])
                    return int(width), int(height)
                break
            index += 2 + max(length, 2)
    return None


class Resolver:
    def __init__(self, roots):
        self.roots = [Path(root).resolve() for root in roots if root]

    def resolve(self, raw: str):
        if not raw:
            return None
        candidate = Path(raw)
        if candidate.is_absolute():
            return candidate.resolve() if candidate.exists() else None
        for root in self.roots:
            found = root / candidate
            if found.exists():
                return found.resolve()
        return None


def load_json(path: Path, gate: Gate, label: str):
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except OSError as exc:
        gate.error(f"{label}: cannot read {path}: {exc}")
    except json.JSONDecodeError as exc:
        gate.error(f"{label}: invalid JSON in {path}: {exc}")
    return None


def non_empty(value) -> bool:
    if value is None:
        return False
    if isinstance(value, str):
        return bool(value.strip())
    if isinstance(value, (list, tuple, set, dict)):
        return len(value) > 0
    return bool(value)


def is_true_flag(value) -> bool:
    if isinstance(value, bool):
        return value
    if isinstance(value, str):
        return value.strip().lower() in TRUE_FLAG_TEXTS
    if isinstance(value, (int, float)):
        return value != 0
    return False


def value_length(value):
    if isinstance(value, (list, tuple, set, dict, str)):
        return len(value)
    return None


def check_diff_contradictions(label: str, record: dict, gate: Gate):
    """Reject passing records that still carry unresolved diff evidence."""
    for key in DIFF_BOOL_KEYS:
        if is_true_flag(record.get(key)):
            gate.error(f"{label}: contradictory {key} = {record.get(key)!r}")
    for key in DIFF_LIST_KEYS + FINDING_KEYS:
        if non_empty(record.get(key)):
            gate.error(f"{label}: non-empty {key} on a passing record: {record.get(key)!r}")
    for key in DIFF_COUNT_KEYS:
        if key not in record or record.get(key) is None:
            continue
        raw = record.get(key)
        if isinstance(raw, bool):
            gate.error(f"{label}: {key} must be a non-negative integer, got {raw!r}")
            break
        try:
            if isinstance(raw, (int, float)):
                count = int(raw)
            elif isinstance(raw, str) and raw.strip():
                count = int(float(raw.strip()))
            else:
                raise ValueError
        except ValueError:
            gate.error(f"{label}: {key} must be a non-negative integer, got {raw!r}")
            break
        if count < 0:
            gate.error(f"{label}: {key} = {count} must be non-negative")
        if count > 0:
            gate.error(f"{label}: pass status contradicts {key} = {count} (must be 0)")
        diffs_value = None
        for diffs_key in DIFF_LIST_KEYS:
            if diffs_key in record and record.get(diffs_key) is not None:
                diffs_value = record.get(diffs_key)
                break
        if diffs_value is not None:
            length = value_length(diffs_value)
            if length is not None and count != length:
                gate.error(
                    f"{label}: {key} = {count} does not match diffs length {length}"
                )
        break


def note_text_of(row: dict) -> str:
    for key in NOTE_KEYS:
        if key not in row or row.get(key) is None:
            continue
        value = row.get(key)
        if isinstance(value, str):
            return value.strip()
        if isinstance(value, (list, tuple)):
            return " ".join(str(entry).strip() for entry in value if str(entry).strip())
        return str(value).strip()
    return ""


def normalize_note(text: str) -> str:
    return re.sub(r"\s+", " ", text).strip().lower()


def manifest_items(doc, gate: Gate):
    if not isinstance(doc, dict):
        gate.error("manifest: top-level JSON must be an object")
        return []
    items = doc.get("items")
    if not isinstance(items, list) or not items:
        gate.error("manifest: 'items' must be a non-empty list")
        return []
    return items


def validate_manifest(doc, manifest_path: Path, checklist_path, gate: Gate):
    items = manifest_items(doc, gate)
    manifest_root = manifest_path.parent
    resolver = Resolver([manifest_root])
    seen_ids: dict[str, int] = {}
    md5_to_ids: dict[str, list[str]] = {}
    computed = {
        "all": 0,
        "macos": 0,
        "android": 0,
        "motion_total": 0,
        "motion_macos": 0,
        "motion_android": 0,
        "excluded_for_android": 0,
        "unique_md5": 0,
        "duplicate_groups": 0,
        "missing_files": 0,
    }
    excluded_ids: list[str] = []
    valid_items: dict[str, dict] = {}

    for index, item in enumerate(items):
        if not isinstance(item, dict):
            gate.error(f"manifest: item #{index} is not an object")
            continue
        item_id = str(item.get("id", "")).strip()
        if not item_id:
            gate.error(f"manifest: item #{index} has no id")
            continue
        if item_id in seen_ids:
            gate.error(f"manifest: duplicate item id {item_id}")
            continue
        seen_ids[item_id] = index
        valid_items[item_id] = item

        required = ("id", "platform", "section", "name", "trigger", "selector", "file", "md5", "is_motion")
        for field in required:
            if field not in item or item.get(field) is None or (isinstance(item.get(field), str) and not item[field].strip()):
                gate.error(f"manifest: item {item_id} is missing required field '{field}'")
        platform = item.get("platform")
        if platform not in ("macOS", "Android"):
            gate.error(f"manifest: item {item_id} has unknown platform {platform!r}")
        if field_present(item, "is_motion") and not isinstance(item.get("is_motion"), bool):
            gate.error(f"manifest: item {item_id} is_motion must be a boolean")

        computed["all"] += 1
        if platform == "macOS":
            computed["macos"] += 1
        elif platform == "Android":
            computed["android"] += 1
        if item.get("is_motion"):
            computed["motion_total"] += 1
            if platform == "macOS":
                computed["motion_macos"] += 1
            elif platform == "Android":
                computed["motion_android"] += 1
        if item.get("excluded_for_android"):
            computed["excluded_for_android"] += 1
            excluded_ids.append(item_id)

        raw_file = str(item.get("file", "")).strip()
        resolved = resolver.resolve(raw_file) if raw_file else None
        if not resolved:
            computed["missing_files"] += 1
            gate.error(f"manifest: item {item_id} screenshot file not found: {raw_file!r}")
            continue
        if not resolved.is_file():
            computed["missing_files"] += 1
            gate.error(f"manifest: item {item_id} screenshot path is not a file: {resolved}")
            continue
        size = resolved.stat().st_size
        if size <= 0:
            gate.error(f"manifest: item {item_id} screenshot is empty: {resolved}")
        if isinstance(item.get("bytes"), int) and item["bytes"] != size:
            gate.error(
                f"manifest: item {item_id} bytes {item['bytes']} does not match file size {size}"
            )
        actual_md5 = md5_file(resolved)
        item["_resolved_file"] = str(resolved)
        item["_actual_md5"] = actual_md5
        declared_md5 = str(item.get("md5", "")).strip().lower()
        if declared_md5 and declared_md5 != actual_md5:
            gate.error(
                f"manifest: item {item_id} md5 {declared_md5} does not match file md5 {actual_md5}"
            )
        dims = image_dimensions(resolved)
        if dims is None:
            gate.error(f"manifest: item {item_id} screenshot is not a readable PNG/JPEG: {resolved}")
        else:
            for axis, declared in (("width", dims[0]), ("height", dims[1])):
                if isinstance(item.get(axis), int) and item[axis] != declared:
                    gate.error(
                        f"manifest: item {item_id} {axis} {item[axis]} does not match image {declared}"
                    )
        md5_to_ids.setdefault(actual_md5, []).append(item_id)

    duplicates = {digest: ids for digest, ids in md5_to_ids.items() if len(ids) > 1}
    computed["unique_md5"] = len(md5_to_ids)
    computed["duplicate_groups"] = len(duplicates)
    for digest, ids in duplicates.items():
        gate.error(
            "manifest: duplicate rendered screenshot MD5 %s shared by %s"
            % (digest, ", ".join(ids))
        )

    errors = doc.get("errors") if isinstance(doc, dict) else None
    if isinstance(errors, list) and errors:
        gate.error(f"manifest: renderer reported {len(errors)} error(s): {errors[:3]}")

    totals = doc.get("totals") if isinstance(doc, dict) else None
    if isinstance(totals, dict):
        for key, actual in computed.items():
            if key in totals and totals.get(key) != actual:
                gate.error(
                    f"manifest: totals.{key} = {totals.get(key)!r}, computed {actual}"
                )
    declared_excluded = doc.get("excluded_ids") if isinstance(doc, dict) else None
    if isinstance(declared_excluded, list):
        if sorted(str(x) for x in declared_excluded) != sorted(excluded_ids):
            gate.error(
                "manifest: excluded_ids %r does not match items marked excluded_for_android %r"
                % (declared_excluded, excluded_ids)
            )

    if checklist_path:
        validate_checklist_match(checklist_path, valid_items, gate)

    gate.summary["manifest"] = computed
    return valid_items, excluded_ids


def field_present(item: dict, field: str) -> bool:
    return field in item and item.get(field) is not None and not (
        isinstance(item.get(field), str) and not item[field].strip()
    )


def validate_checklist_match(checklist_path: Path, manifest_by_id: dict[str, dict], gate: Gate):
    checklist = load_json(checklist_path, gate, "checklist")
    if not isinstance(checklist, dict):
        return
    items = checklist.get("items")
    if not isinstance(items, list) or not items:
        gate.error("checklist: 'items' must be a non-empty list")
        return
    checklist_by_id: dict[str, dict] = {}
    for entry in items:
        if not isinstance(entry, dict) or not str(entry.get("id", "")).strip():
            gate.error("checklist: item missing id")
            continue
        item_id = str(entry["id"]).strip()
        if item_id in checklist_by_id:
            gate.error(f"checklist: duplicate item id {item_id}")
        checklist_by_id[item_id] = entry
    missing = sorted(set(checklist_by_id) - set(manifest_by_id))
    extra = sorted(set(manifest_by_id) - set(checklist_by_id))
    for item_id in missing:
        gate.error(f"manifest: missing checklist item {item_id}")
    for item_id in extra:
        gate.error(f"manifest: item {item_id} is not in the canonical checklist")
    for item_id in sorted(set(checklist_by_id) & set(manifest_by_id)):
        entry = checklist_by_id[item_id]
        item = manifest_by_id[item_id]
        for field, default in (
            ("platform", None),
            ("section", None),
            ("is_motion", False),
            ("excluded_for_android", False),
        ):
            expected = entry.get(field, default)
            actual = item.get(field, default)
            if expected != actual:
                gate.error(
                    f"manifest: item {item_id} {field}={actual!r}, checklist says {expected!r}"
                )
        raw_gesture = entry.get("gesture")
        gesture = normalize_gesture(raw_gesture) if raw_gesture is not None else ""
        if raw_gesture is not None and not gesture:
            gate.error(f"checklist: item {item_id} has empty gesture field")
        if gesture:
            if not entry.get("is_motion"):
                gate.error(f"checklist: gesture item {item_id} must be is_motion")
            if gesture not in VALID_GESTURES:
                gate.error(f"checklist: item {item_id} has unknown gesture {raw_gesture!r}")
            item["_checklist_gesture"] = gesture
            manifest_gesture = normalize_gesture(item.get("gesture"))
            if manifest_gesture and manifest_gesture != gesture:
                gate.error(
                    f"manifest: item {item_id} gesture={item.get('gesture')!r}, checklist says {raw_gesture!r}"
                )
    declared_counts = checklist.get("counts")
    if isinstance(declared_counts, dict):
        computed_counts = {
            "total": len(items),
            "macos": sum(1 for e in items if isinstance(e, dict) and e.get("platform") == "macOS"),
            "android": sum(1 for e in items if isinstance(e, dict) and e.get("platform") == "Android"),
            "motion": sum(1 for e in items if isinstance(e, dict) and e.get("is_motion")),
            "macos_motion": sum(
                1
                for e in items
                if isinstance(e, dict) and e.get("is_motion") and e.get("platform") == "macOS"
            ),
            "android_motion": sum(
                1
                for e in items
                if isinstance(e, dict) and e.get("is_motion") and e.get("platform") == "Android"
            ),
            "excluded_for_android": sum(
                1 for e in items if isinstance(e, dict) and e.get("excluded_for_android")
            ),
        }
        for key, actual in computed_counts.items():
            if key in declared_counts and declared_counts.get(key) != actual:
                gate.error(
                    f"checklist: counts.{key} = {declared_counts.get(key)!r}, computed {actual}"
                )
    gate.summary["checklist_items"] = len(checklist_by_id)


def extract_rows_from_doc(doc):
    if isinstance(doc, list):
        if all(isinstance(row, dict) for row in doc):
            return doc
        return None
    if isinstance(doc, dict) and isinstance(doc.get("rows"), list):
        if all(isinstance(row, dict) for row in doc["rows"]):
            return doc["rows"]
    return None


def collect_matrices(paths, skip_paths: set[Path], gate: Gate):
    matrices = []
    explicit = len(paths) > 0
    search_paths = paths if explicit else []
    if not explicit:
        return matrices
    for raw_path in search_paths:
        path = Path(raw_path)
        if not path.exists():
            gate.error(f"matrix: path not found: {path}")
            continue
        if path.is_dir():
            candidates = sorted(p for p in path.rglob("*.json") if p.is_file())
            directory_mode = True
        else:
            candidates = [path]
            directory_mode = False
        for candidate in candidates:
            resolved = candidate.resolve()
            if resolved in skip_paths:
                continue
            try:
                doc = json.loads(candidate.read_text(encoding="utf-8"))
            except json.JSONDecodeError as exc:
                gate.error(f"matrix: invalid JSON in {candidate}: {exc}")
                continue
            except OSError as exc:
                gate.error(f"matrix: cannot read {candidate}: {exc}")
                continue
            rows = extract_rows_from_doc(doc)
            if rows is None:
                if directory_mode:
                    continue
                gate.error(f"matrix: {candidate} has no 'rows' list")
                continue
            matrices.append((candidate, doc, rows))
    return matrices


def matrix_meta_violations(source: Path, doc, gate: Gate):
    if not isinstance(doc, dict):
        return
    for key in FOLLOWUP_LIST_KEYS:
        if non_empty(doc.get(key)):
            gate.error(f"matrix {source.name}: unresolved {key}: {doc.get(key)!r}")
    for key in FOLLOWUP_TEXT_KEYS:
        if non_empty(doc.get(key)):
            gate.error(f"matrix {source.name}: unresolved {key}: {doc.get(key)!r}")
    if isinstance(doc.get("blocked_count"), int) and doc["blocked_count"] > 0:
        gate.error(f"matrix {source.name}: blocked_count = {doc['blocked_count']}")
    if non_empty(doc.get("blocked_rows")):
        gate.error(f"matrix {source.name}: blocked_rows is not empty")
    counts = doc.get("counts")
    if isinstance(counts, dict):
        for key in ("blocked", "unverified", "difference", "diff", "pending"):
            if isinstance(counts.get(key), (int, float)) and counts[key] > 0:
                gate.error(f"matrix {source.name}: counts.{key} = {counts[key]} (must be 0)")
    check_diff_contradictions(f"matrix {source.name}", doc, gate)


def row_id_of(row: dict) -> str:
    for key in ("id", "row_id", "manifest_id", "item_id"):
        value = row.get(key)
        if isinstance(value, str) and value.strip():
            return value.strip()
    return ""


def row_status_of(row: dict):
    for key in PASS_KEY_ORDER:
        if key in row and row.get(key) is not None:
            return key, row.get(key)
    return None, None


def nested(row: dict, key: str):
    value = row.get(key)
    return value if isinstance(value, dict) else {}


def first_path_from_candidates(sources, keys):
    for source in sources:
        if not isinstance(source, dict):
            continue
        for key in keys:
            value = source.get(key)
            path = path_from_value(value)
            if path:
                return path
    return None


def path_from_value(value):
    if isinstance(value, str):
        stripped = value.strip()
        return stripped or None
    if isinstance(value, dict):
        for key in ("path", "file", "image", "src", "frame", "png", "recording", "video", "clip"):
            if key in value:
                found = path_from_value(value.get(key))
                if found:
                    return found
        for key in ("frames", "items"):
            if key in value:
                found = path_from_value(value.get(key))
                if found:
                    return found
    if isinstance(value, list):
        for item in value:
            found = path_from_value(item)
            if found:
                return found
    return None


def normalize_gesture(value) -> str:
    if not isinstance(value, str):
        return ""
    return value.strip().lower().replace("-", "_").replace(" ", "_")


def extract_gestures(row: dict) -> list[str]:
    motion = nested(row, "motion")
    motion_alt = nested(row, "motion_evidence") or nested(row, "motionEvidence")
    found: list[str] = []
    for source in (motion, motion_alt, row):
        for key in GESTURE_KEYS:
            value = source.get(key)
            if isinstance(value, str):
                token = normalize_gesture(value)
                if token:
                    found.append(token)
            elif isinstance(value, list):
                for entry in value:
                    token = normalize_gesture(entry)
                    if token:
                        found.append(token)
    return found


def extract_gesture_test(row: dict):
    motion = nested(row, "motion")
    motion_alt = nested(row, "motion_evidence") or nested(row, "motionEvidence")
    for source in (motion, motion_alt, row):
        for key in GESTURE_TEST_KEYS:
            if key in source and non_empty(source.get(key)):
                return source.get(key)
    return None


def frame_percent_from_key(key) -> int | None:
    text = str(key).strip().lower().replace("%", "").replace("pct", "").strip()
    aliases = {"start": 0, "mid": 50, "middle": 50, "end": 100, "half": 50}
    if text in aliases:
        return aliases[text]
    if re.fullmatch(r"\d+(?:\.\d+)?", text):
        value = float(text)
        for percent in FRAME_PERCENTS:
            if abs(value - percent) < 0.01:
                return percent
    return None


def looks_like_path_text(value) -> bool:
    if not isinstance(value, str):
        return False
    text = value.strip()
    return bool(text) and ("/" in text or "\\" in text or "." in text) and frame_percent_from_key(text) is None


def pair_from_frame_value(value):
    if isinstance(value, str):
        return value.strip() or None
    if isinstance(value, dict):
        percent = None
        for key in ("percent", "at", "progress", "pct", "position"):
            if key in value:
                percent = frame_percent_from_key(value[key])
                if percent is not None:
                    break
        if percent is None and "frame" in value and not looks_like_path_text(value.get("frame")):
            percent = frame_percent_from_key(value["frame"])
        path_keys = ["file", "path", "image", "png", "src"]
        if looks_like_path_text(value.get("frame")):
            path_keys.append("frame")
        path = first_path_from_candidates([value], tuple(path_keys))
        if path and percent is not None:
            return (percent, path)
        return path or path_from_value(value)
    return None


def extract_frames(row: dict):
    """Return {percent: raw_path} from flexible row/motion representations."""
    found: dict[int, str] = {}
    motion = nested(row, "motion")
    motion_alt = nested(row, "motion_evidence") or nested(row, "motionEvidence")
    containers = [motion, motion_alt, row]

    for container in containers:
        for key in ("frames", "keyframes", "motion_frames", "motionFrames"):
            value = container.get(key)
            if value is None:
                continue
            if isinstance(value, dict):
                for raw_key, raw_val in value.items():
                    percent = frame_percent_from_key(raw_key)
                    if percent is None:
                        continue
                    parsed = pair_from_frame_value(raw_val)
                    if isinstance(parsed, tuple):
                        found.setdefault(parsed[0], parsed[1])
                    elif parsed:
                        found.setdefault(percent, parsed)
            elif isinstance(value, list):
                indexed_strings = [v for v in value if isinstance(v, str)]
                if len(value) == 3 and len(indexed_strings) == 3:
                    for percent, raw in zip(FRAME_PERCENTS, indexed_strings):
                        found.setdefault(percent, raw.strip())
                else:
                    for entry in value:
                        parsed = pair_from_frame_value(entry)
                        if isinstance(parsed, tuple):
                            found.setdefault(parsed[0], parsed[1])
                        elif entry and isinstance(entry, dict):
                            percent = None
                            for key in ("percent", "at", "progress", "pct", "frame", "position"):
                                if key in entry:
                                    percent = frame_percent_from_key(entry[key])
                                    if percent is not None:
                                        break
                            if percent is not None:
                                path = first_path_from_candidates([entry], ("file", "path", "image", "png", "src"))
                                if path:
                                    found.setdefault(percent, path)

    top_aliases = {
        0: ("frame_0", "frame0", "frames_0", "frames0", "frame_00", "motion_frame_0", "motion_frame0", "keyframe_0", "keyframe0"),
        50: ("frame_50", "frame50", "frames_50", "frames50", "motion_frame_50", "motion_frame50", "keyframe_50", "keyframe50"),
        100: ("frame_100", "frame100", "frames_100", "frames100", "frame_100pct", "motion_frame_100", "motion_frame100", "keyframe_100", "keyframe100"),
    }
    for container in containers:
        for percent, keys in top_aliases.items():
            if percent in found:
                continue
            path = first_path_from_candidates([container], keys)
            if path:
                found[percent] = path
    return found


def extract_motion_recording(row: dict):
    motion = nested(row, "motion")
    motion_alt = nested(row, "motion_evidence") or nested(row, "motionEvidence")
    return first_path_from_candidates([motion_alt, motion, row], MOTION_RECORDING_KEYS)


def extract_reduce_motion(row: dict):
    motion = nested(row, "motion")
    motion_alt = nested(row, "motion_evidence") or nested(row, "motionEvidence")
    for source in (motion, motion_alt, row):
        for key in REDUCE_MOTION_KEYS:
            if key in source:
                return source.get(key)
    return None


def validate_rows(
    matrices,
    manifest_by_id: dict[str, dict],
    excluded_ids: list[str],
    evidence_root: Path,
    manifest_dir: Path,
    gate: Gate,
):
    rows_by_id: dict[str, tuple[dict, Path]] = {}
    row_order: list[str] = []
    pair_md5_to_rows: dict[str, list[str]] = {}
    pairs_checked = 0
    motion_checked = 0
    excluded_set = set(excluded_ids)
    notes_by_row: dict[str, str] = {}
    required_motion_count = 0

    for source, doc, rows in matrices:
        matrix_meta_violations(source, doc, gate)
        for row in rows:
            row_id = row_id_of(row)
            if not row_id:
                gate.error(f"matrix {source.name}: row without id")
                continue
            if row_id in rows_by_id:
                gate.error(
                    f"matrix {source.name}: duplicate row id {row_id} (also in {rows_by_id[row_id][1].name})"
                )
                continue
            rows_by_id[row_id] = (row, source)
            row_order.append(row_id)

    for item in manifest_by_id.values():
        if item.get("excluded_for_android"):
            continue
        if item.get("is_motion"):
            required_motion_count += 1

    for row_id in row_order:
        row, source = rows_by_id[row_id]
        resolver = Resolver([source.parent, evidence_root, manifest_dir])
        manifest_item = manifest_by_id.get(row_id)
        if manifest_item is None:
            gate.error(f"row {row_id}: not present in the prototype manifest")
            continue

        for key in BLOCKED_BOOL_KEYS:
            if row.get(key) is True:
                gate.error(f"row {row_id}: {key} is true")
        for key in FOLLOWUP_TEXT_KEYS:
            if non_empty(row.get(key)):
                gate.error(f"row {row_id}: unresolved {key}: {row.get(key)!r}")
        for key in FOLLOWUP_LIST_KEYS:
            if non_empty(row.get(key)):
                gate.error(f"row {row_id}: unresolved {key}: {row.get(key)!r}")

        status_key, status_value = row_status_of(row)
        normalized = str(status_value or "").strip().lower()
        is_excluded = (
            row.get("excluded") is True
            or normalized in EXCLUDED_STATUSES
        )
        if is_excluded:
            if row_id not in excluded_set:
                gate.error(f"row {row_id}: marked excluded but manifest does not exclude it")
            continue
        if row_id in excluded_set:
            continue
        if status_value is None:
            gate.error(f"row {row_id}: missing status")
        elif normalized not in PASS_STATUSES:
            gate.error(
                f"row {row_id}: status {status_value!r} is not verified/consistent"
            )
        if status_key and status_key != "status":
            gate.notes.append(f"row {row_id}: status read from '{status_key}'")
        for key in ("status", "verdict", "result"):
            if key not in row or row.get(key) is None:
                continue
            other_normalized = str(row.get(key)).strip().lower()
            if other_normalized not in PASS_STATUSES:
                if key == status_key:
                    continue
                gate.error(
                    f"row {row_id}: {key} {row.get(key)!r} contradicts passing status {status_value!r}"
                )
        check_diff_contradictions(f"row {row_id}", row, gate)
        note_text = note_text_of(row)
        if not note_text:
            gate.error(f"row {row_id}: notes must not be empty")
        else:
            notes_by_row[row_id] = normalize_note(note_text)

        if "platform" in row and row.get("platform") != manifest_item.get("platform"):
            gate.error(
                f"row {row_id}: platform {row.get('platform')!r} != manifest {manifest_item.get('platform')!r}"
            )
        if "section" in row and row.get("section") != manifest_item.get("section"):
            gate.error(
                f"row {row_id}: section {row.get('section')!r} != manifest {manifest_item.get('section')!r}"
            )
        if "is_motion" in row and bool(row.get("is_motion")) != bool(manifest_item.get("is_motion")):
            gate.error(
                f"row {row_id}: is_motion {row.get('is_motion')!r} != manifest {manifest_item.get('is_motion')!r}"
            )

        # ---- side-by-side pair image ----
        evidence = nested(row, "evidence")
        pair_md5 = None
        raw_pair = first_path_from_candidates([row, evidence], PAIR_KEYS)
        if not raw_pair:
            gate.error(f"row {row_id}: missing pair image")
        else:
            pair_path = resolver.resolve(raw_pair)
            if not pair_path or not pair_path.is_file():
                gate.error(f"row {row_id}: pair image not found: {raw_pair!r}")
            else:
                pair_md5 = md5_file(pair_path)
                pair_md5_to_rows.setdefault(pair_md5, []).append(row_id)
                pairs_checked += 1
                if image_dimensions(pair_path) is None:
                    gate.error(f"row {row_id}: pair image is not a readable PNG/JPEG: {pair_path}")

        # ---- row design/actual screenshot references ----
        for keys, label in ((DESIGN_KEYS, "design"), (ACTUAL_KEYS, "actual")):
            raw_other = first_path_from_candidates([row, evidence], keys)
            if not raw_other:
                continue
            other_path = resolver.resolve(raw_other)
            if not other_path or not other_path.is_file():
                gate.error(f"row {row_id}: {label} screenshot not found: {raw_other!r}")
                continue
            if image_dimensions(other_path) is None:
                gate.error(
                    f"row {row_id}: {label} screenshot is not a readable PNG/JPEG: {other_path}"
                )
            other_md5 = md5_file(other_path)
            if label == "design":
                manifest_md5 = str(
                    manifest_item.get("_actual_md5") or manifest_item.get("md5") or ""
                ).strip().lower()
                if manifest_md5 and other_md5 != manifest_md5:
                    gate.error(
                        f"row {row_id}: design screenshot md5 {other_md5} does not match manifest screenshot {manifest_md5}"
                    )
            if pair_md5 and other_md5 == pair_md5:
                gate.error(
                    f"row {row_id}: pair image is identical to its {label} screenshot (not a side-by-side composite)"
                )

        # ---- motion evidence ----
        if manifest_item.get("is_motion"):
            motion_checked += 1
            raw_recording = extract_motion_recording(row)
            if not raw_recording:
                gate.error(f"row {row_id}: missing motion recording")
            else:
                recording_path = resolver.resolve(raw_recording)
                if not recording_path or not recording_path.is_file() or recording_path.stat().st_size == 0:
                    gate.error(f"row {row_id}: motion recording not found or empty: {raw_recording!r}")

            frames = extract_frames(row)
            frame_md5s: dict[int, str] = {}
            for percent in FRAME_PERCENTS:
                raw_frame = frames.get(percent)
                if not raw_frame:
                    gate.error(f"row {row_id}: missing motion frame {percent}%")
                    continue
                frame_path = resolver.resolve(raw_frame)
                if not frame_path or not frame_path.is_file():
                    gate.error(f"row {row_id}: motion frame {percent}% not found: {raw_frame!r}")
                    continue
                if image_dimensions(frame_path) is None:
                    gate.error(f"row {row_id}: motion frame {percent}% is not a readable PNG/JPEG: {frame_path}")
                frame_md5s[percent] = md5_file(frame_path)
            if len(frame_md5s) == 3 and len(set(frame_md5s.values())) < 2:
                gate.error(f"row {row_id}: motion frames 0/50/100% are identical; no motion evidence")

            raw_reduce = extract_reduce_motion(row)
            if raw_reduce is None or raw_reduce is False or raw_reduce == "":
                gate.error(f"row {row_id}: missing Reduce Motion evidence")
            else:
                raw_reduce_path = path_from_value(raw_reduce)
                if not raw_reduce_path:
                    gate.error(f"row {row_id}: Reduce Motion evidence has no file path")
                else:
                    reduce_path = resolver.resolve(raw_reduce_path)
                    if not reduce_path or not reduce_path.is_file() or reduce_path.stat().st_size == 0:
                        gate.error(
                            f"row {row_id}: Reduce Motion evidence file not found or empty: {raw_reduce_path!r}"
                        )

    gesture_rows_checked = 0
    for row_id in row_order:
        row, source = rows_by_id[row_id]
        manifest_item = manifest_by_id.get(row_id)
        if manifest_item is None:
            continue
        expected_gesture = str(manifest_item.get("_checklist_gesture", "")).strip()
        if not expected_gesture:
            continue
        gesture_rows_checked += 1
        if not manifest_item.get("is_motion"):
            gate.error(f"row {row_id}: gesture row must be is_motion")
        gestures = extract_gestures(row)
        if not gestures:
            gate.error(
                f"row {row_id}: missing gesture evidence (expected {expected_gesture!r} in motion.gesture)"
            )
        elif expected_gesture not in gestures:
            gate.error(
                f"row {row_id}: gesture evidence {gestures!r} does not match checklist gesture {expected_gesture!r}"
            )
        if not extract_gesture_test(row):
            gate.error(
                f"row {row_id}: missing instrumented_test reference for gesture motion evidence"
            )

    # The prototype renders mac-rss-all and mac-rss-reader-ai identically
    # (0 differing pixels). Allow that single documented pair to share a digest
    # when every row in the group declares design_pixel_equal_exception.
    allowed_equal_pairs = (frozenset(("mac-rss-all", "mac-rss-reader-ai")),)
    for digest, ids in pair_md5_to_rows.items():
        if len(ids) > 1:
            if frozenset(ids) in allowed_equal_pairs and all(
                bool(rows_by_id.get(rid, {}).get("design_pixel_equal_exception"))
                for rid in ids
            ):
                continue
            gate.error(
                "duplicate pair image MD5 %s shared by rows %s" % (digest, ", ".join(ids))
            )

    if len(notes_by_row) > 1 and len(set(notes_by_row.values())) == 1:
        gate.error(
            "matrix: all %d rows reuse identical template notes: %r"
            % (len(notes_by_row), next(iter(notes_by_row.values())))
        )

    required_ids = [
        item_id
        for item_id, item in manifest_by_id.items()
        if not item.get("excluded_for_android")
    ]
    for item_id in required_ids:
        if item_id not in rows_by_id:
            gate.error(f"coverage: manifest item {item_id} has no matrix row")
    covered_required = len([item_id for item_id in required_ids if item_id in rows_by_id])
    if covered_required != len(required_ids):
        gate.error(
            "coverage: matrix covers %d of %d required R3 rows"
            % (covered_required, len(required_ids))
        )
    if motion_checked != required_motion_count:
        gate.error(
            "coverage: matrix checked %d motion rows, R3 requires %d"
            % (motion_checked, required_motion_count)
        )

    gate.summary["matrix"] = {
        "rows": len(rows_by_id),
        "pairs_checked": pairs_checked,
        "unique_pair_md5": len(pair_md5_to_rows),
        "motion_rows_checked": motion_checked,
        "gesture_rows_checked": gesture_rows_checked,
        "manifest_items": len(manifest_by_id),
        "required_items": len(required_ids),
        "required_motion_rows": required_motion_count,
    }


def parse_args(argv):
    repo_root = Path(__file__).resolve().parent.parent
    parser = argparse.ArgumentParser(
        description="Validate parity round prototype manifest, row matrix and evidence."
    )
    parser.add_argument("--manifest", required=True, help="Path to the round's manifest.json")
    parser.add_argument(
        "--matrix",
        action="append",
        default=[],
        help="Path to a matrix JSON file or a directory containing matrix JSON files. Repeatable.",
    )
    parser.add_argument(
        "--checklist",
        default=str(repo_root / "docs/design/parity/prototype-checklist.json"),
        help="Canonical prototype render checklist JSON (default: docs/design/parity/prototype-checklist.json)",
    )
    parser.add_argument(
        "--evidence-root",
        default=None,
        help="Root directory for resolving relative evidence paths (default: the manifest's directory)",
    )
    parser.add_argument(
        "--manifest-only",
        action="store_true",
        help="Only validate the manifest and checklist; skip matrix/evidence checks",
    )
    parser.add_argument("--json", action="store_true", help="Print the result as JSON")
    return parser.parse_args(argv)


def main(argv=None) -> int:
    args = parse_args(argv)
    gate = Gate()
    manifest_path = Path(args.manifest)
    if not manifest_path.is_file():
        gate.error(f"manifest: file not found: {manifest_path}")
        return finish(gate, args.json)
    evidence_root = Path(args.evidence_root) if args.evidence_root else manifest_path.parent
    checklist_path = Path(args.checklist) if args.checklist else None
    if checklist_path and not checklist_path.is_file():
        gate.error(f"checklist: file not found: {checklist_path}")
        checklist_path = None

    manifest_doc = load_json(manifest_path, gate, "manifest")
    manifest_by_id: dict[str, dict] = {}
    excluded_ids: list[str] = []
    if manifest_doc is not None:
        manifest_by_id, excluded_ids = validate_manifest(
            manifest_doc, manifest_path, checklist_path, gate
        )

    if not args.manifest_only:
        matrix_paths = args.matrix if args.matrix else [str(evidence_root)]
        skip_paths = {manifest_path.resolve()}
        if checklist_path:
            skip_paths.add(checklist_path.resolve())
        matrices = collect_matrices(matrix_paths, skip_paths, gate)
        if not matrices:
            gate.error("matrix: no matrix rows found")
        else:
            validate_rows(
                matrices,
                manifest_by_id,
                excluded_ids,
                evidence_root,
                manifest_path.parent,
                gate,
            )

    return finish(gate, args.json)


def finish(gate: Gate, as_json: bool) -> int:
    ok = not gate.errors
    if as_json:
        print(
            json.dumps(
                {
                    "ok": ok,
                    "errors": gate.errors,
                    "notes": gate.notes,
                    "summary": gate.summary,
                },
                ensure_ascii=False,
                indent=2,
            )
        )
    else:
        for note in gate.notes:
            print(f"NOTE: {note}")
        for error in gate.errors:
            print(f"ERROR: {error}")
        if ok:
            summary = gate.summary
            manifest = summary.get("manifest", {})
            matrix = summary.get("matrix", {})
            parts = [
                f"manifest {manifest.get('all', 0)} items ({manifest.get('unique_md5', 0)} unique MD5)"
            ]
            if matrix:
                parts.append(
                    "matrix %d rows, %d pairs (%d unique MD5), %d motion rows"
                    % (
                        matrix.get("rows", 0),
                        matrix.get("pairs_checked", 0),
                        matrix.get("unique_pair_md5", 0),
                        matrix.get("motion_rows_checked", 0),
                    )
                )
            print("OK: " + "; ".join(parts))
        else:
            print(f"FAIL: {len(gate.errors)} error(s)")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
