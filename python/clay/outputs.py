from typing import Any, Dict, Iterable, Mapping

import datatypes


def plain_outputs(outputs: Iterable[datatypes.Data], declared: Mapping[str, Mapping[str, Any]]) -> Dict[str, Any]:
    """The value of each output by name, with int, float and bool outputs as JSON numbers and booleans.

    Raises:
        ValueError: An output is not declared in clay.yaml, or its value does not match its type.
    """
    values: Dict[str, Any] = {}
    for output in outputs:
        if output.name not in declared:
            raise ValueError(
                f"the block returned output {output.name!r}, which clay.yaml does not declare; "
                f"declared: {', '.join(declared) or 'none'}"
            )
        output_type = output.type or declared[output.name].get("type")
        try:
            values[output.name] = datatypes.cast_typed_value(output.value, output_type)
        except ValueError:
            raise ValueError(
                f"output {output.name!r} has value {output.value!r}, which is not of type {output_type}"
            ) from None
    return values
