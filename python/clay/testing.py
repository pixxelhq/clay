"""Helpers for testing blocks."""

import asyncio
import copy
import inspect
import os
from pathlib import Path
from typing import Any, Dict, List, Mapping, Optional, Type, Union
from unittest import mock

import datatypes
import yaml

from clay.core import BlockWrapper
from clay.inputs import accepted_inputs, required_inputs, resolve_inputs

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
            format and type of each input come from `clay.yaml`. As in a job, an
            input that is given as `""`, or left out when `preprocess` takes it,
            gets the `default` from `clay.yaml`, and the inputs are checked against `clay.yaml` before the
            block starts. Artifact inputs, such
            as rasters, are passed to the block as given, so use local paths;
            `pathlib.Path` values are accepted.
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
        RuntimeError: `run_block` was called while an event loop is running, for
            example from an `async def` test.
        FileNotFoundError: No `spec` was given and no `clay.yaml` was found.
        ValueError: `params` name something that `clay.yaml` does not declare,
            the block returns an output that `clay.yaml` does not declare, or the
            inputs do not match `clay.yaml` (`clay.inputs.InputError`, a `ValueError`
            with all problems: an unknown or missing input, a value of the wrong
            type, or an input without a `format`).
    """
    _check_no_running_loop()
    block_spec = _load_spec(block_cls, spec)
    _override_param_defaults(block_spec, params or {})
    block_inputs = _build_inputs(block_cls, block_spec, inputs or {})

    with mock.patch.dict(os.environ):
        block = block_cls(config=block_spec)
        _bind_runner_hooks(block)
        loop = asyncio.new_event_loop()
        try:
            ctx = loop.run_until_complete(block.infer(inputs=block_inputs))
        finally:
            loop.close()

    return _plain_outputs(block_spec, ctx._outputs_buffer)


def _check_no_running_loop() -> None:
    try:
        asyncio.get_running_loop()
    except RuntimeError:
        return
    raise RuntimeError("run_block cannot run inside a running event loop; call it from a regular `def` test")


class _LocalRunnerHooks:
    def __init__(self) -> None:
        self.progress = 0.0

    def get_progress(self) -> float:
        return self.progress

    def set_progress(self, progress: float) -> None:
        if self.progress <= progress <= 100:
            self.progress = progress

    def add_progress(self, progress_delta: float) -> None:
        if 0 <= progress_delta <= 100:
            self.set_progress(self.progress + progress_delta)

    def add_asset(self, file_path: str, io_name: str, is_input: bool = True) -> None:
        pass


def _bind_runner_hooks(block: BlockWrapper) -> None:
    hooks = _LocalRunnerHooks()
    block.get_progress = hooks.get_progress
    block.set_progress = hooks.set_progress
    block.add_progress = hooks.add_progress
    block.add_asset = hooks.add_asset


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


def _build_inputs(
    block_cls: Type[BlockWrapper], spec: Dict[str, Any], inputs: Mapping[str, Any]
) -> Dict[str, datatypes.DataWrapper]:
    declared = _declared(spec, "inputs")
    given = {
        name: {"value": os.fspath(value) if isinstance(value, os.PathLike) else value} for name, value in inputs.items()
    }

    built: Dict[str, datatypes.DataWrapper] = {}
    required = required_inputs(block_cls.preprocess, declared)
    for fields in resolve_inputs(given, [], declared, required, accepted_inputs(block_cls.preprocess)):
        typed_input: datatypes.DataWrapper = datatypes.FromDict(fields, wrap=True)  # type: ignore[assignment]
        if typed_input.get_format() == datatypes.FormatTypes.RASTER.value:
            typed_input.set_field("stac_url", str(declared[fields["name"]].get("default", "")))
        built[fields["name"]] = typed_input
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
