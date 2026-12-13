# type: ignore
import contextlib
import io
import json
from typing import Any, Dict
from unittest import mock

import datatypes as T
import pytest
import yaml

from clay import BlockWrapper
from clay.inputs import InputError, accepted_inputs, required_inputs, resolve_inputs
from clay.run import Run

DECLARED = {
    "text": {"name": "text", "format": "string", "type": "str"},
    "scale": {"name": "scale", "format": "number", "type": "int", "default": 1},
    "image": {"name": "image", "format": "raster", "type": "url", "is_artifact": True},
}

OLD_FORMAT = [
    {"name": "text", "format": "string", "type": "str", "value": "I love it"},
    {"name": "scale", "format": "number", "type": "int", "value": 1},
]


def _by_name(inputs):
    return {i["name"]: i for i in inputs}


def test_name_value_flags_give_the_same_inputs_as_the_old_json_list() -> None:
    from_flags = resolve_inputs(None, ["text=I love it", "scale=1"], DECLARED)

    assert _by_name(from_flags) == _by_name(resolve_inputs(OLD_FORMAT, [], DECLARED))


def test_the_spec_type_decides_how_a_value_is_read() -> None:
    declared = {**DECLARED, "id": {"name": "id", "format": "string", "type": "str"}}

    inputs = _by_name(resolve_inputs(None, ["id=123", "scale=7", "text=[1]"], declared))

    assert inputs["id"]["value"] == "123"
    assert inputs["scale"]["value"] == 7
    assert inputs["text"]["value"] == "[1]"


def test_name_dot_value_is_read_as_name_is() -> None:
    declared = {**DECLARED, "id": {"name": "id", "format": "string", "type": "str"}}

    inputs = _by_name(resolve_inputs(None, ["id.value=123", "scale.value=7"], declared))

    assert inputs["id"]["value"] == "123"
    assert inputs["scale"]["value"] == 7


def test_dotted_paths_set_nested_fields() -> None:
    inputs = _by_name(
        resolve_inputs(
            None,
            [
                "text=x",
                "image=s3://bucket/scene.tif",
                'image.properties.bands=["B4","B3","B2"]',
                "image.properties.dtype=uint16",
            ],
            DECLARED,
        )
    )

    assert inputs["image"]["value"] == "s3://bucket/scene.tif"
    assert inputs["image"]["properties"] == {"bands": ["B4", "B3", "B2"], "dtype": "uint16"}
    assert inputs["image"]["format"] == "raster"
    assert inputs["image"]["is_artifact"] is True


def test_at_file_loads_the_whole_input_object(tmp_path) -> None:
    image = tmp_path / "image.json"
    image.write_text(json.dumps({"value": "s3://bucket/scene.tif", "properties": {"bands": ["B4"]}}))

    inputs = _by_name(resolve_inputs(None, ["text=x", f"image=@{image}"], DECLARED))

    assert inputs["image"] == {
        "name": "image",
        "value": "s3://bucket/scene.tif",
        "properties": {"bands": ["B4"]},
        "format": "raster",
        "type": "url",
        "is_artifact": True,
    }


AOI = {"type": "FeatureCollection", "features": []}
VECTOR = {"aoi": {"name": "aoi", "format": "vector", "type": "url", "default": "s3://b/aoi.geojson"}}


def test_an_object_without_a_value_key_is_the_value_itself(tmp_path) -> None:
    geojson = tmp_path / "aoi.geojson"
    geojson.write_text(json.dumps(AOI))

    from_document = resolve_inputs({"aoi": AOI}, [], VECTOR)
    from_file = resolve_inputs(None, [f"aoi=@{geojson}"], VECTOR)

    assert from_document[0]["value"] == from_file[0]["value"] == json.dumps(AOI)
    assert from_document[0]["type"] == "url"


def test_an_input_left_out_gets_its_default_only_if_preprocess_takes_it() -> None:
    inputs = resolve_inputs({"text": "x"}, [], DECLARED, accepted={"self", "text"})

    assert [i["name"] for i in inputs] == ["text"]


def test_accepted_inputs_are_the_preprocess_arguments() -> None:
    class Named(BlockWrapper):
        async def preprocess(self, text, scale=1):
            return {}

    class Open(BlockWrapper):
        async def preprocess(self, text, **inputs):
            return {}

    assert accepted_inputs(Named.preprocess) == {"self", "text", "scale"}
    assert accepted_inputs(Open.preprocess) is None


def test_an_object_document_is_short_for_the_old_list() -> None:
    document = {"text": "I love it", "scale": {"value": 1}}

    assert _by_name(resolve_inputs(document, [], DECLARED)) == _by_name(resolve_inputs(OLD_FORMAT, [], DECLARED))


def test_flags_override_the_document() -> None:
    inputs = _by_name(resolve_inputs({"text": "from file", "scale": 2}, ["text=from flag"], DECLARED))

    assert inputs["text"]["value"] == "from flag"
    assert inputs["scale"]["value"] == 2


def test_an_input_left_out_or_empty_gets_the_clay_yaml_default() -> None:
    assert _by_name(resolve_inputs({"text": "x"}, [], DECLARED))["scale"]["value"] == 1
    assert _by_name(resolve_inputs({"text": "x", "scale": ""}, [], DECLARED))["scale"]["value"] == 1


def test_the_old_empty_default_input_list_is_no_input() -> None:
    assert resolve_inputs([{}], [], DECLARED) == [
        {"name": "scale", "value": 1, "format": "number", "type": "int"},
    ]


def test_the_old_format_keeps_the_format_and_type_it_was_sent_with() -> None:
    sent = [{"name": "scale", "format": "number", "type": "float", "value": 1.5}]

    assert resolve_inputs(sent, [], DECLARED)[0]["type"] == "float"


@pytest.mark.parametrize(
    "document, flags, required, error",
    [
        ({"txt": "x"}, [], [], 'unknown input "txt" (declared: text, scale, image)'),
        (None, [], ["text"], 'missing required input "text"'),
        ({"scale": "abc"}, [], [], 'input "scale" must be an integer, got "abc"'),
        ({"scale": 1.5}, [], [], 'input "scale" must be an integer, got 1.5'),
        (None, ["text"], [], '--input "text" must be name=value or name.field=value'),
        ("text", [], [], "input JSON must be a list of inputs or an object with one key for each input"),
        ([{"value": 1}], [], [], "input 0 has no name"),
    ],
)
def test_each_problem_gives_one_line(document, flags, required, error) -> None:
    with pytest.raises(InputError) as raised:
        resolve_inputs(document, flags, DECLARED, required)

    assert raised.value.errors == [error]


def test_all_problems_are_reported_together() -> None:
    with pytest.raises(InputError) as raised:
        resolve_inputs({"txt": "x", "scale": "abc"}, [], DECLARED, ["text"])

    assert raised.value.errors == [
        'unknown input "txt" (declared: text, scale, image)',
        'missing required input "text"',
        'input "scale" must be an integer, got "abc"',
    ]


def test_an_empty_value_without_a_default_is_passed_as_before() -> None:
    declared = {"scale": {"name": "scale", "format": "number", "type": "int"}}

    assert resolve_inputs({"scale": ""}, [], declared)[0]["value"] == ""


def test_an_input_without_a_format_is_an_error() -> None:
    with pytest.raises(InputError, match='input "text" has no format in clay.yaml'):
        resolve_inputs({"text": "x"}, [], {"text": {"name": "text"}})


def test_required_inputs_are_the_preprocess_arguments_without_a_default() -> None:
    class B(BlockWrapper):
        async def preprocess(self, text, scale, image=None, **kwargs):
            return {}

    assert required_inputs(B.preprocess, DECLARED) == {"text"}


# --- a whole run through clay.Run, as `python entry.py ...` does in the image ---

SPEC = {
    "name": "sentiment",
    "inputs": [
        {"name": "text", "format": "string", "type": "str"},
        {"name": "scale", "format": "number", "type": "int", "default": 2},
    ],
    "outputs": [{"name": "score", "format": "number", "type": "int"}],
}


class Sentiment(BlockWrapper):
    setup_calls = 0

    def setup(self) -> None:
        Sentiment.setup_calls += 1

    async def preprocess(self, text: T.String, scale: T.Number) -> Dict[str, Any]:
        return {"length": len(text.value) * scale.value}

    async def inference(self, length: int) -> Dict[str, Any]:
        return {"length": length}

    async def postprocess(self, length: int) -> Dict[str, T.Data]:
        return {"score": T.Number(name="score", type="int", value=str(length))}


@pytest.fixture
def run(tmp_path, monkeypatch):
    spec_path = tmp_path / "clay.yaml"
    spec_path.write_text(yaml.safe_dump(SPEC))
    for key in ("INPUT_JSON", "INPUT_JSON_URI", "INPUT_JSON_JQ_FILTER"):
        monkeypatch.delenv(key, raising=False)
    monkeypatch.setenv("OUTPUT_JSON_PATH", str(tmp_path / "outputs"))
    monkeypatch.setenv("REMOTE_OUTPUT_PATH", str(tmp_path / "outputs"))
    monkeypatch.setenv("LOCAL_ARTIFACT_DOWNLOAD_PATH", str(tmp_path / "inputs"))
    Sentiment.setup_calls = 0

    def _run(*argv: str):
        stderr = io.StringIO()
        with (
            mock.patch("clay.runners.runner.HTTPCallback.send") as send,
            mock.patch("sys.argv", ["entry.py", *argv]),
            contextlib.redirect_stderr(stderr),
        ):
            try:
                Run(Sentiment, "sentiment", str(spec_path))
                code = 0
            except SystemExit as e:
                code = e.code
        score = tmp_path / "outputs" / "score" / "spec.json"
        outputs = json.loads(score.read_text()) if score.exists() else None
        return code, stderr.getvalue(), send, outputs

    return _run


def test_a_run_with_name_value_flags_uses_the_default_for_the_rest(run) -> None:
    code, _, _, outputs = run("--input", "text=I love it")

    assert code == 0
    assert outputs["value"] == "18"


def test_the_old_json_list_still_runs(run) -> None:
    code, _, _, outputs = run(
        "--input", json.dumps([{"name": "text", "format": "string", "type": "str", "value": "ab"}])
    )

    assert code == 0
    assert outputs["value"] == "4"


def test_bad_inputs_exit_with_code_2_before_setup_and_report_a_bad_request(run) -> None:
    code, stderr, send, outputs = run("--input", "txt=hi", "--input", "scale=abc")

    assert code == 2
    assert Sentiment.setup_calls == 0
    assert outputs is None
    assert 'error: unknown input "txt" (declared: text, scale)\n' in stderr
    assert 'error: missing required input "text"\n' in stderr
    assert 'error: input "scale" must be an integer, got "abc"\n' in stderr
    assert "Traceback" not in stderr
    assert stderr.count("unknown input") == 1
    failure = send.call_args.kwargs
    assert failure["status"].value == "failed"
    assert failure["failure_type"].value == "bad_request"


def test_malformed_input_json_is_a_one_line_error(run) -> None:
    code, stderr, _, _ = run("--input", "[not json")

    assert code == 2
    assert stderr.startswith("error: input JSON is not valid: Expecting value")


def test_no_input_at_all_is_a_missing_input_error(run) -> None:
    code, stderr, _, _ = run()

    assert code == 2
    assert 'error: missing required input "text"' in stderr


@pytest.mark.parametrize("document", [{"text": "ab"}, {"text": "a=b"}])
def test_an_input_json_object_runs(run, document) -> None:
    code, stderr, _, outputs = run("--input", json.dumps(document))

    assert (code, stderr) == (0, "")
    assert outputs["value"] == str(len(document["text"]) * 2)


def test_an_empty_input_reads_as_no_input(run, monkeypatch) -> None:
    monkeypatch.setenv("INPUT_JSON", json.dumps({"text": "ab"}))

    code, stderr, _, outputs = run("--input", "", "--input", "scale=3")

    assert (code, stderr) == (0, "")
    assert outputs["value"] == "6"


def test_the_old_json_list_cannot_be_mixed_with_name_value_flags(run) -> None:
    code, stderr, _, _ = run("--input", "[]", "--input", "text=x")

    assert code == 2
    assert "cannot be combined" in stderr


def test_help_does_not_run_setup(run) -> None:
    with contextlib.redirect_stdout(io.StringIO()) as stdout:
        code, _, _, _ = run("--help")

    assert code == 0
    assert Sentiment.setup_calls == 0
    assert "--input NAME=VALUE" in stdout.getvalue()


def test_an_unknown_flag_does_not_run_setup(run) -> None:
    code, stderr, _, _ = run("--inptu", "text=x")

    assert code == 2
    assert Sentiment.setup_calls == 0
    assert "error: unknown flag --inptu" in stderr
