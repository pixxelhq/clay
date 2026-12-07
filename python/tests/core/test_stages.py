# type: ignore
import asyncio
from typing import Any

import datatypes

from clay import BlockWrapper

from ..fixtures.blocks.dummy_block import DUMMY_BLOCK_CONFIG


def _run(block: BlockWrapper, x: float) -> datatypes.Data:
    inputs = {"x": datatypes.FromDict({"name": "x", "format": "number", "type": "float", "value": x}, wrap=True)}
    ctx = asyncio.run(block.infer(inputs=inputs))
    [output] = ctx._outputs_buffer
    return output


class LinearBlock(BlockWrapper):
    def setup(self, slope: float, intercept: float) -> None:
        self.slope = slope
        self.intercept = intercept


def test_plain_def_stages() -> None:
    class SyncBlock(LinearBlock):
        def preprocess(self, x: Any) -> dict:
            return {"x": x.value}

        def inference(self, x: float) -> dict:
            return {"y": self.slope * x + self.intercept}

        def postprocess(self, y: float) -> dict:
            return {"y": datatypes.Number(name="y_coordinate", value=str(y))}

    output = _run(SyncBlock(config=DUMMY_BLOCK_CONFIG), 3.0)

    assert output.name == "y_coordinate"
    assert float(output.value) == 3.0


def test_mixed_def_and_async_def_stages() -> None:
    class MixedBlock(LinearBlock):
        async def preprocess(self, x: Any) -> dict:
            return {"x": x.value}

        def inference(self, x: float) -> dict:
            return {"y": self.slope * x + self.intercept + 1}

        async def postprocess(self, y: float) -> dict:
            return {"y": datatypes.Number(name="y_coordinate", value=str(y))}

    output = _run(MixedBlock(config=DUMMY_BLOCK_CONFIG), 3.0)

    assert float(output.value) == 4.0
