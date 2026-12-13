import argparse
import os
import sys
from typing import NoReturn, Optional, Sequence, Type

from clay.core import BlockWrapper
from clay.inputs import InputError
from clay.runners.runner import JobRunner

INPUT_ERROR_EXIT_CODE = 2


class _ArgumentParser(argparse.ArgumentParser):
    def parse_args(self, args=None, namespace=None):  # type: ignore[override]
        parsed, extras = self.parse_known_args(args, namespace)
        if extras:
            first = extras[0]
            if first.startswith("-"):
                self.error(f"unknown flag {first.split('=', 1)[0]}")
            self.error(f"unexpected argument {first!r}")
        return parsed

    def error(self, message: str) -> NoReturn:
        self.print_usage(sys.stderr)
        self.exit(INPUT_ERROR_EXIT_CODE, f"error: {message}\n")


def _parse_input_args(argv: Optional[Sequence[str]] = None) -> argparse.Namespace:
    """Parse the block's command line. `--help` prints the usage and exits; an unknown flag exits with code 2."""
    parser = _ArgumentParser(
        allow_abbrev=False,
        description="Run the block one time with the given inputs.",
        epilog="An input that is given as \"\", or left out when preprocess() takes it, gets the default from clay.yaml.",
    )
    parser.add_argument("--input", dest="input_json", default=None, metavar="JSON", help="the input list as JSON")
    parser.add_argument(
        "--input-uri", dest="input_uri", default=None, metavar="URI",
        help="read the input list from a URI such as s3://bucket/in.json",
    )
    return parser.parse_args(argv)


def Run(block: Type[BlockWrapper], name: str, cfg_path: str,
        input_json: Optional[str] = None, input_uri: Optional[str] = None,
        argv: Optional[Sequence[str]] = None) -> None:
    """The general method to execute a block. In most cases, users and programs alike
    should be using this method to run the block. The function looks at a bunch of internal
    environment variables and infers which runner *or execution mode* to use.
    This ensures that the execution mode of the block is abstracted away from the user.

    Args:
        block (Type[BlockWrapper]):
            The user defined block that subclasses `BlockWrapper`.
        name (str):
            Name of the block to be run. This is used as an identifier in the in-built logger.
        cfg_path (str): Path to the configuration that is meant to be used.
        input_json (Optional[str]):
            JSON input array string. Overridden by either CLI flag, and takes precedence
            over the env vars.
        input_uri (Optional[str]):
            URI to input JSON (e.g. s3://...). Overridden by either CLI flag, and takes
            precedence over the env vars.
        argv (Optional[Sequence[str]]):
            The arguments to read the flags from. `None` reads `sys.argv[1:]`. An
            `entry.py` that reads its own flags passes the arguments it did not use;
            a Jupyter kernel or a test runner passes `[]`.

    Resolution order, first one set wins:
        `--input-uri` → `--input` → `input_uri` → `input_json` → `INPUT_JSON_URI`
        → `INPUT_JSON` → `[{}]`. Passing either CLI flag discards both function
        arguments, so a CLI flag can never be outranked by a programmatic one.

    An input that is given as `""`, or left out when `preprocess()` takes it, gets its
    `default:` from clay.yaml.

    Exits with code 2 and one `error:` line for each problem when the flags or the
    inputs do not match clay.yaml. The block's `setup()` does not run in that case.

    Raises:
        FileNotFoundError:
            Raised when `cfg_path` does not exist.
    """
    if not os.path.exists(cfg_path):
        raise FileNotFoundError(cfg_path)

    cli_args = _parse_input_args(argv)
    if cli_args.input_json is not None or cli_args.input_uri is not None:
        input_json, input_uri = cli_args.input_json, cli_args.input_uri

    try:
        runner = JobRunner(
            block_name=name,
            block_class=block,
            block_args={"config": cfg_path},
            cfg_path=cfg_path,
            input_json=input_json,
            input_uri=input_uri,
        )
        return runner.start()
    except InputError as exc:
        for line in exc.errors:
            print(f"error: {line}", file=sys.stderr)
        sys.exit(INPUT_ERROR_EXIT_CODE)

