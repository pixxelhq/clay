"""Helpers for testing blocks."""

import asyncio
import copy
import inspect
import os
from pathlib import Path
from typing import Any, Dict, List, Mapping, Optional, Type, Union
from unittest import mock

import yaml

import datatypes
from clay.core import BlockWrapper

SPEC_FILE_NAME = "clay.yaml"


def run_block(
    block_cls: Type[BlockWrapper],
    inputs: Optional[Mapping[str, Any]] = None,
    params: Optional[Mapping[str, Any]] = None,
    spec: Union[str, Path, Dict[str, Any], None] = None,
) -> Dict[str, Any]:
    """Run a block in the current process and return its outputs.

    The block runs its `setup`, `preprocess`, `inference` and `postprocess`
    methods as it does in a job, but without the job runner: no environment
    variables, callback server, storage or network access are needed.

    Example:
        ```python
        from clay.testing import run_block

        from my_block.block import MyBlock


        def test_scales_input2() -> None:
            out = run_block(MyBlock, inputs={"input1": "a", "input2": 5}, params={"weight": 2})
            assert out["output1"] == 10
        ```

    Args:
        block_cls: The block class, a subclass of `BlockWrapper`.
        inputs: Input values by input name, for example `{"text": "hello"}`. The
            format and type of each input come from `clay.yaml`. An input that is
            not given gets the `default` from `clay.yaml`, if it has one. Artifact
            inputs, such as rasters, are passed to the block as given, so use
            local paths.
        params: Parameter values by name. They replace the `default` of those
            parameters in `clay.yaml`, and are converted to the parameter's `type`.
        spec: The block specification: a path to a `clay.yaml`, or the
            specification as a dict. By default, `run_block` uses the first
            `clay.yaml` found in the folder of the block's source file or one of
            its parent folders.

    Returns:
        The value of each output, by output name, converted to the output's
        `type`: `int` and `float` outputs give numbers, `bool` outputs give
        `True` or `False`, and other outputs give text. An artifact output gives
        the path that the block returned.

    Raises:
        FileNotFoundError: No `spec` was given and no `clay.yaml` was found.
        ValueError: `inputs` or `params` name something that `clay.yaml` does
            not declare, an input in `clay.yaml` has no `format`, or the block
            returns an output that `clay.yaml` does not declare.
    """
    block_spec = _load_spec(block_cls, spec)
    _override_param_defaults(block_spec, params or {})
    block_inputs = _build_inputs(block_spec, inputs or {})

    with mock.patch.dict(os.environ):
        block = block_cls(config=block_spec)
        loop = asyncio.new_event_loop()
        try:
            ctx = loop.run_until_complete(block.infer(inputs=block_inputs))
        finally:
            loop.close()

    return _plain_outputs(block_spec, ctx._outputs_buffer)


def _load_spec(block_cls: Type[BlockWrapper], spec: Union[str, Path, Dict[str, Any], None]) -> Dict[str, Any]:
    if isinstance(spec, dict):
        return copy.deepcopy(spec)
    if spec is None:
        spec = _find_spec_file(block_cls)
    with open(spec) as f:
        loaded = yaml.safe_load(f)
    if not isinstance(loaded, dict):
        raise ValueError(f"{spec} must be a mapping")
    return loaded


def _find_spec_file(block_cls: Type[BlockWrapper]) -> Path:
    block_dir = Path(inspect.getfile(block_cls)).resolve().parent
    for folder in [block_dir, *block_dir.parents]:
        candidate = folder / SPEC_FILE_NAME
        if candidate.is_file():
            return candidate
    raise FileNotFoundError(
        f"no {SPEC_FILE_NAME} in {block_dir} or its parent folders; pass spec= with a path or a dict"
    )


def _declared(spec: Dict[str, Any], key: str) -> Dict[str, Dict[str, Any]]:
    return {entry["name"]: entry for entry in spec.get(key) or [] if entry}


def _check_names(given: Mapping[str, Any], declared: Dict[str, Dict[str, Any]], kind: str) -> None:
    unknown = sorted(set(given) - set(declared))
    if unknown:
        raise ValueError(
            f"{SPEC_FILE_NAME} declares no {kind} {', '.join(map(repr, unknown))}; "
            f"declared: {', '.join(declared) or 'none'}"
        )


def _override_param_defaults(spec: Dict[str, Any], params: Mapping[str, Any]) -> None:
    declared = _declared(spec, "parameters")
    _check_names(params, declared, "parameter")
    for name, value in params.items():
        declared[name]["default"] = value


def _build_inputs(spec: Dict[str, Any], inputs: Mapping[str, Any]) -> Dict[str, datatypes.DataWrapper]:
    declared = _declared(spec, "inputs")
    _check_names(inputs, declared, "input")

    built: Dict[str, datatypes.DataWrapper] = {}
    for name, declaration in declared.items():
        if name in inputs:
            value = inputs[name]
        elif "default" in declaration:
            value = declaration["default"]
        else:
            continue
        if "format" not in declaration:
            raise ValueError(f"{SPEC_FILE_NAME}: input {name!r} has no format")

        fields = {"name": name, "format": declaration["format"], "type": declaration.get("type", ""), "value": value}
        if "is_artifact" in declaration:
            fields["is_artifact"] = declaration["is_artifact"]
        built[name] = datatypes.FromDict(fields, wrap=True)  # type: ignore[assignment]
    return built


def _plain_outputs(spec: Dict[str, Any], outputs: List[datatypes.Data]) -> Dict[str, Any]:
    declared = _declared(spec, "outputs")
    values: Dict[str, Any] = {}
    for output in outputs:
        if output.name not in declared:
            raise ValueError(
                f"the block returned output {output.name!r}, which {SPEC_FILE_NAME} does not declare; "
                f"declared: {', '.join(declared) or 'none'}"
            )
        output_type = output.type or declared[output.name].get("type")
        values[output.name] = datatypes.cast_typed_value(output.value, output_type)
    return values
