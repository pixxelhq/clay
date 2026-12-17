---
title: Testing a Block
order: 13
---

# Testing a Block

`clay.testing.run_block` runs a block in your test process and returns its
outputs. It calls `setup`, `preprocess`, `inference` and `postprocess` as a job
does, but without the job runner, so a test needs no environment variables, no
callback server, no storage and no network access.

```python
from clay.testing import run_block

from my_block.block import MyBlock


def test_weight_scales_input2() -> None:
    out = run_block(MyBlock, inputs={"input1": "a", "input2": 5}, params={"weight": 2})

    assert out["output1"] == 10
```

This test is for the block that `clay new my-block` creates: `output1` is
`input2` times the `weight` parameter. Without `params`, `weight` is its
`default` in `clay.yaml`, `5`, and `output1` is `25`.

Call `run_block` from a regular `def` test function, not an `async def` one:
it starts its own event loop to run the block. Called while an event loop is
running, it raises `RuntimeError`.

## clay.yaml

`run_block` reads the first `clay.yaml` it finds in the folder of the block's
source file or one of its parent folders. In a project made by `clay new`, that
is the project's `clay.yaml`. To use another specification, pass `spec=`, either
a path or a dict:

```python
out = run_block(MyBlock, inputs={"input1": "a", "input2": 5}, spec="tests/clay-small.yaml")
```

## Inputs and parameters

- `inputs` gives the value of each input by name. The `format` and `type` of
  each input come from `clay.yaml`. As in a job, an input that you give as `""`,
  or leave out when `preprocess()` takes it, gets its `default` from `clay.yaml`.
- `params` gives parameter values by name. They replace the `default` of those
  parameters and are converted to the parameter's `type`, as in a job.
- The [validation rules](spec.md#validation-rules) of the inputs in `clay.yaml`
  apply, as in a job.
- The inputs are checked as in a job (see
  [Passing input](env-requirements.md#2-passing-input-input-and-input-file)):
  an unknown or missing input, a value of the wrong type, or an input without a
  `format` raises `clay.inputs.InputError`, a `ValueError` that lists all
  problems.
- A name in `params` that `clay.yaml` does not declare raises `ValueError`,
  which lists the declared names.

Files are not downloaded: `run_block` passes an artifact input, such as a
raster or a vector, to the block as you give it. Use local paths, as text or as
`pathlib.Path`, such as pytest's `tmp_path`.

## Outputs

`run_block` returns a dict with the value of each output by output name,
converted to the output's `type`, or to its `type` in `clay.yaml` if the block
does not set one:

| `type` | Returned value |
|---|---|
| `int` | `int` |
| `float` | `float` |
| `bool`, `boolean` | `True` or `False` |
| others, such as `str` and `url` | the text the block returned |

An artifact output gives the path that the block returned. Files are not
uploaded, and the `properties` of an output in `clay.yaml` are not merged into
the output.

If the block returns an output that `clay.yaml` does not declare, `run_block`
raises `ValueError`. A job fails in this case too.

## Environment variables

The variables in the `env` section of `clay.yaml` are set while the block runs,
unless they are already set, and are removed afterwards. A variable that the
block itself sets is also removed, so tests do not affect each other.

## Progress and assets

`get_progress` starts at `0`, and `set_progress` and `add_progress` change it, so
a block that reads its progress works as in a job. As in a job, a progress
outside `0` to `100`, or lower than the current progress, is ignored. Nothing is
reported to a callback server. `add_asset` does nothing: no file is uploaded.
