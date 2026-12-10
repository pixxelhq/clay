# type: ignore
import asyncio
import os
import socket
import sys
import types
from typing import Any, Dict

import datatypes as T
import pytest
import yaml

from clay import BlockWrapper
from clay.testing import run_block

SPEC = {
    "parameters": [{"name": "weight", "type": "int", "default": 5}],
    "inputs": [
        {"name": "label", "format": "string", "type": "str", "default": "none"},
        {"name": "amount", "format": "number", "type": "float"},
    ],
    "outputs": [
        {"name": "scaled", "format": "number", "type": "float"},
        {"name": "label", "format": "string", "type": "str"},
    ],
    "env": {"SCALER_MODE": "fast"},
}


class Scaler(BlockWrapper):
    def setup(self, weight: int) -> None:
        self.weight = weight
        self.mode = os.environ["SCALER_MODE"]

    async def preprocess(self, label: T.String, amount: T.Number) -> Dict[str, Any]:
        return {"label": label.value, "amount": amount.value}

    async def inference(self, label: str, amount: float) -> Dict[str, Any]:
        return {"label": f"{label}-{self.mode}", "scaled": amount * self.weight}

    async def postprocess(self, label: str, scaled: float) -> Dict[str, T.Data]:
        return {
            "scaled": T.Number(name="scaled", value=str(scaled)),
            "label": T.String(name="label", value=label),
        }


def test_uses_clay_yaml_defaults_and_returns_plain_values() -> None:
    assert run_block(Scaler, inputs={"amount": 2, "label": ""}, spec=SPEC) == {"scaled": 10.0, "label": "none-fast"}


def test_input_left_out_gets_the_clay_yaml_default_as_in_a_job() -> None:
    assert run_block(Scaler, inputs={"amount": 2}, spec=SPEC) == {"scaled": 10.0, "label": "none-fast"}


def test_inputs_that_do_not_match_clay_yaml_are_reported_together() -> None:
    with pytest.raises(ValueError, match=r'missing required input "amount"') as raised:
        run_block(Scaler, inputs={"label": "x", "amout": "abc"}, spec=SPEC)

    assert raised.value.errors == [
        'unknown input "amout" (declared: label, amount)',
        'missing required input "amount"',
    ]


def test_input_of_the_wrong_type_is_an_error() -> None:
    with pytest.raises(ValueError, match=r'input "amount" must be a number, got "abc"'):
        run_block(Scaler, inputs={"amount": "abc"}, spec=SPEC)


def test_path_input_is_passed_as_text(tmp_path) -> None:
    image = tmp_path / "in.tif"

    assert run_block(Scaler, inputs={"amount": 2, "label": image}, spec=SPEC)["label"] == f"{image}-fast"


def test_progress_starts_at_zero_and_follows_the_job_rules() -> None:
    class ProgressScaler(Scaler):
        async def inference(self, label: str, amount: float) -> Dict[str, Any]:
            self.set_progress(self.get_progress() + 10)
            self.add_progress(5)
            self.set_progress(12)
            self.set_progress(101)
            self.add_progress(90)
            self.add_progress(-1)
            self.add_asset("out.tif", "scaled", is_input=False)
            return {"label": label, "scaled": self.get_progress()}

    assert run_block(ProgressScaler, inputs={"amount": 2, "label": "x"}, spec=SPEC)["scaled"] == 15.0


def test_inside_a_running_event_loop_is_a_clear_error() -> None:
    async def call_from_async_test() -> None:
        run_block(Scaler, inputs={"amount": 2, "label": "x"}, spec=SPEC)

    loop = asyncio.new_event_loop()
    try:
        with pytest.raises(RuntimeError, match="call it from a regular `def` test"):
            loop.run_until_complete(call_from_async_test())
    finally:
        loop.close()


def test_inputs_and_params_replace_the_defaults() -> None:
    out = run_block(Scaler, inputs={"amount": 2, "label": "x"}, params={"weight": 3}, spec=SPEC)

    assert out == {"scaled": 6.0, "label": "x-fast"}


def test_needs_no_network_and_removes_clay_yaml_env_afterwards(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("SCALER_MODE", raising=False)
    monkeypatch.setattr(socket.socket, "connect", lambda *args: pytest.fail("run_block opened a connection"))

    run_block(Scaler, inputs={"amount": 2, "label": "x"}, spec=SPEC)

    assert "SCALER_MODE" not in os.environ


def test_reads_clay_yaml_above_the_block_file(tmp_path, monkeypatch: pytest.MonkeyPatch) -> None:
    (tmp_path / "clay.yaml").write_text(yaml.safe_dump(SPEC))
    module = types.ModuleType("scaler_project.block")
    module.__file__ = str(tmp_path / "scaler_project" / "block.py")
    monkeypatch.setitem(sys.modules, module.__name__, module)
    project_block = type("ProjectScaler", (Scaler,), {"__module__": module.__name__})

    assert run_block(project_block, inputs={"amount": 2, "label": "x"}) == {"scaled": 10.0, "label": "x-fast"}


def test_names_not_in_clay_yaml_are_errors() -> None:
    with pytest.raises(ValueError, match=r'unknown input "amout" \(declared: label, amount\)'):
        run_block(Scaler, inputs={"amout": 2}, spec=SPEC)
    with pytest.raises(ValueError, match=r"declares no parameter 'wieght'; declared: weight"):
        run_block(Scaler, inputs={"amount": 2, "label": "x"}, params={"wieght": 3}, spec=SPEC)


def test_output_not_in_clay_yaml_is_an_error() -> None:
    spec = {**SPEC, "outputs": [{"name": "scaled", "format": "number", "type": "float"}]}

    with pytest.raises(ValueError, match=r"returned output 'label', which clay.yaml does not declare"):
        run_block(Scaler, inputs={"amount": 2, "label": "x"}, spec=spec)
