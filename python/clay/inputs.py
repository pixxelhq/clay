"""Read the inputs of a run, fill them in from clay.yaml and check them before the block starts."""

import inspect
import json
import sys
from typing import Any, Callable, Dict, Iterable, List, Optional, Sequence, Set

import datatypes

EXPECTED_VALUE = {"int": "an integer", "float": "a number", "bool": "true or false", "boolean": "true or false"}
FORMATS = {f.value for f in datatypes.FormatTypes}
_UNREADABLE = object()


class InputError(ValueError):
    """One or more inputs do not match clay.yaml. `errors` has one line for each problem."""

    def __init__(self, errors: Sequence[str]) -> None:
        super().__init__("; ".join(errors))
        self.errors = list(errors)


def read_input_file(source: str, download: Callable[[str], str]) -> str:
    """Return the text of an input file: a local path, `-` for stdin, or a URI such as `s3://`."""
    if source == "-":
        return sys.stdin.read()
    if "://" in source:
        try:
            return download(source)
        except Exception as e:
            raise InputError([f"cannot read input file {source}: {e}"]) from None
    try:
        with open(source) as f:
            return f.read()
    except OSError as e:
        raise InputError([f"cannot read input file {source}: {e.strerror}"]) from None


def parse_input_document(text: str) -> Any:
    try:
        return json.loads(text)
    except json.JSONDecodeError as e:
        raise InputError([f"input JSON is not valid: {e}"]) from None


def required_inputs(preprocess: Callable[..., Any], declared: Dict[str, Dict[str, Any]]) -> Set[str]:
    """The declared inputs without a `default:` that `preprocess` cannot be called without."""
    named = (inspect.Parameter.POSITIONAL_OR_KEYWORD, inspect.Parameter.KEYWORD_ONLY)
    return {
        p.name
        for p in inspect.signature(preprocess).parameters.values()
        if p.name in declared and p.kind in named and p.default is p.empty and "default" not in declared[p.name]
    }


def accepted_inputs(preprocess: Callable[..., Any]) -> Optional[Set[str]]:
    """The argument names of `preprocess`, or None when it takes `**kwargs`."""
    parameters = inspect.signature(preprocess).parameters.values()
    if any(p.kind is inspect.Parameter.VAR_KEYWORD for p in parameters):
        return None
    return {p.name for p in parameters}


def resolve_inputs(
    document: Any,
    assignments: Iterable[str],
    declared: Dict[str, Dict[str, Any]],
    required: Iterable[str] = (),
    accepted: Optional[Iterable[str]] = None,
) -> List[Dict[str, Any]]:
    """Return the input list for the job runner.

    `document` is the parsed input JSON: the list of input objects, or an object with one key
    for each input name. `assignments` are `--input name=value` flags; they override the
    document. Inputs that are empty get the `default:` from clay.yaml, and so do inputs that
    are left out when they are in `accepted` (all inputs when `accepted` is None).

    Raises:
        InputError: with all problems found, not only the first.
    """
    errors: List[str] = []
    given = _inputs_from_document(document, errors)
    for assignment in assignments:
        _assign(assignment, given, declared, errors)
    _fill_from_spec(given, declared, None if accepted is None else set(accepted))
    errors += _check(given, declared, required)
    if errors:
        raise InputError(errors)
    return [_with_text_value(entry) for entry in given.values()]


def _inputs_from_document(document: Any, errors: List[str]) -> Dict[str, Dict[str, Any]]:
    given: Dict[str, Dict[str, Any]] = {}
    if document is None:
        return given
    if isinstance(document, dict):
        for name, value in document.items():
            given[name] = {**value, "name": name} if _is_input_object(value) else {"name": name, "value": value}
        return given
    if not isinstance(document, list):
        errors.append("input JSON must be a list of inputs or an object with one key for each input")
        return given
    for position, entry in enumerate(document):
        if not isinstance(entry, dict):
            errors.append(f"input {position} must be an object, got {json.dumps(entry)}")
        elif entry:
            if entry.get("name"):
                given[entry["name"]] = dict(entry)
            else:
                errors.append(f"input {position} has no name")
    return given


def _assign(
    assignment: str, given: Dict[str, Dict[str, Any]], declared: Dict[str, Dict[str, Any]], errors: List[str]
) -> None:
    path, sep, raw = assignment.partition("=")
    name, *keys = path.split(".")
    if not sep or not name or not all(keys):
        errors.append(f'--input "{assignment}" must be name=value or name.field=value')
        return

    if raw.startswith("@"):
        value = _load_json_file(raw[1:], assignment, errors)
        if value is _UNREADABLE:
            return
        if not keys and _is_input_object(value):
            given[name] = {**value, "name": name}
            return
    elif (keys and keys != ["value"]) or _expects_json(declared.get(name)):
        value = _json_or_text(raw)
    else:
        value = raw

    target = given.setdefault(name, {"name": name})
    for key in (keys or ["value"])[:-1]:
        target = target.setdefault(key, {})
        if not isinstance(target, dict):
            errors.append(f'--input "{assignment}": {path} is inside a field that is not an object')
            return
    target[(keys or ["value"])[-1]] = value


def _is_input_object(value: Any) -> bool:
    """An object with a "value" key holds the fields of an input; any other JSON is the value itself."""
    return isinstance(value, dict) and "value" in value


def _with_text_value(entry: Dict[str, Any]) -> Dict[str, Any]:
    """A JSON object or list given as a value, such as inline GeoJSON, is passed on as JSON text."""
    if isinstance(entry.get("value"), (dict, list)):
        return {**entry, "value": json.dumps(entry["value"])}
    return entry


def _expects_json(declaration: Optional[Dict[str, Any]]) -> bool:
    return bool(declaration) and str(declaration.get("type") or "").lower() in EXPECTED_VALUE


def _json_or_text(raw: str) -> Any:
    try:
        return json.loads(raw)
    except json.JSONDecodeError:
        return raw


def _load_json_file(path: str, assignment: str, errors: List[str]) -> Any:
    try:
        with open(path) as f:
            return json.load(f)
    except OSError as e:
        errors.append(f'--input "{assignment}": cannot read {path}: {e.strerror}')
    except json.JSONDecodeError as e:
        errors.append(f'--input "{assignment}": {path} is not valid JSON: {e}')
    return _UNREADABLE


def _fill_from_spec(
    given: Dict[str, Dict[str, Any]], declared: Dict[str, Dict[str, Any]], accepted: Optional[Set[str]]
) -> None:
    for name, declaration in declared.items():
        entry = given.get(name)
        left_out_but_accepted = entry is None and (accepted is None or name in accepted)
        if "default" in declaration and (left_out_but_accepted or (entry is not None and _is_empty(entry))):
            entry = given.setdefault(name, {"name": name})
            entry["value"] = declaration["default"]
        if entry is not None:
            for key in ("format", "type", "is_artifact"):
                if key in declaration:
                    entry.setdefault(key, declaration[key])


def _is_empty(entry: Dict[str, Any]) -> bool:
    """An input carries its data in `value` or, for a raster, in `stac_url`."""
    return entry.get("value", "") == "" and not entry.get("stac_url")


def _check(given: Dict[str, Dict[str, Any]], declared: Dict[str, Dict[str, Any]], required: Iterable[str]) -> List[str]:
    errors: List[str] = []
    for name in given:
        if name not in declared:
            errors.append(f'unknown input "{name}" (declared: {", ".join(declared) or "none"})')
    for name in declared:
        entry = given.get(name, {})
        if name in required and "value" not in entry and not entry.get("stac_url"):
            errors.append(f'missing required input "{name}"')
    for name, entry in given.items():
        if name in declared:
            errors += _check_entry(name, entry)
    return errors


def _check_entry(name: str, entry: Dict[str, Any]) -> List[str]:
    fmt = entry.get("format")
    if not fmt:
        return [f'input "{name}" has no format in clay.yaml']
    if fmt not in FORMATS:
        return [f'input "{name}" has unknown format "{fmt}" (known: {", ".join(sorted(FORMATS))})']

    expected = EXPECTED_VALUE.get(str(entry.get("type") or "").lower())
    value = entry.get("value")
    if expected is None or value is None or value == "":
        return []
    try:
        datatypes.cast_typed_value(_as_text(value), entry["type"])
    except (TypeError, ValueError):
        return [f'input "{name}" must be {expected}, got {json.dumps(value)}']
    return []


def _as_text(value: Any) -> str:
    if isinstance(value, bool):
        return str(value).lower()
    if isinstance(value, (int, float, str)):
        return str(value)
    raise TypeError(type(value).__name__)
