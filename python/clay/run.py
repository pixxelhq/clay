import argparse
import contextlib
import ctypes
import json
import os
import sys
from typing import Iterator, List, NoReturn, Optional, Sequence, Tuple, Type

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
    parser.add_argument(
        "--input", dest="inputs", action="append", default=[], metavar="NAME=VALUE",
        help="set an input: name=value, name.field=value or name=@file.json; can be repeated. "
             "Input JSON, a list or an object, is also accepted",
    )
    parser.add_argument(
        "--input-file", dest="input_file", default=None, metavar="PATH|URI|-",
        help="read inputs from a JSON file: a local path, a URI such as s3://bucket/in.json, or - for stdin",
    )
    parser.add_argument("--input-uri", dest="input_uri", default=None, metavar="URI", help="the same as --input-file")
    return parser.parse_args(argv)


@contextlib.contextmanager
def _stdout_to_stderr() -> Iterator[None]:
    """Send what the block writes to stdout to stderr: from Python, and from subprocesses and C
    libraries, which write to file descriptor 1 directly."""
    sys.stdout.flush()
    saved_stdout = os.dup(1)
    os.dup2(2, 1)
    try:
        with contextlib.redirect_stdout(sys.stderr):
            yield
    finally:
        if os.name == "posix":
            ctypes.CDLL(None).fflush(None)
        os.dup2(saved_stdout, 1)
        os.close(saved_stdout)


def _split_inputs(values: List[str]) -> Tuple[Optional[str], List[str]]:
    """Separate the input JSON, a list or an object, from name=value assignments. Empty values are skipped."""
    documents = [v for v in values if v.lstrip().startswith(("[", "{"))]
    assignments = [v for v in values if v and v not in documents]
    if not documents:
        return None, assignments
    if len(documents) + len(assignments) > 1:
        raise InputError(["--input with input JSON cannot be combined with other --input flags"])
    return documents[0], []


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
            JSON input array string. Overridden by `--input <JSON>`, an empty `--input`
            and `--input-uri`, and takes precedence over the env vars.
        input_uri (Optional[str]):
            URI to input JSON (e.g. s3://...). Overridden by `--input <JSON>`, an empty
            `--input` and `--input-uri`, and takes precedence over the env vars.
        argv (Optional[Sequence[str]]):
            The arguments to read the flags from. `None` reads `sys.argv[1:]`. An
            `entry.py` that reads its own flags passes the arguments it did not use;
            a Jupyter kernel or a test runner passes `[]`.

    Resolution order of the input document, first one set wins:
        `--input-file` / `--input-uri` → `--input <JSON>` → `input_uri` → `input_json`
        → `INPUT_JSON_URI` → `INPUT_JSON` → `[{}]`. `--input-file`, `--input-uri`, `--input <JSON>`
        or an empty `--input` discards both function arguments, so they can never outrank a CLI flag.
        `--input name=value` flags are applied on top of the document.

    An input that is given as `""`, or left out when `preprocess()` takes it, gets its
    `default:` from clay.yaml.

    Exits with code 2 and one `error:` line for each problem when the flags or the
    inputs do not match clay.yaml. The block's `setup()` does not run in that case.

    stdout carries only the outputs, as one JSON object by output name. Logs, and
    anything the block prints, go to stderr.

    Raises:
        FileNotFoundError:
            Raised when `cfg_path` does not exist.
    """
    if not os.path.exists(cfg_path):
        raise FileNotFoundError(cfg_path)

    cli_args = _parse_input_args(argv)
    try:
        if cli_args.input_file and cli_args.input_uri:
            raise InputError(["--input-file and --input-uri cannot be combined"])
        document, assignments = _split_inputs(cli_args.inputs)
        input_file = None
        replaces_document = (
            len(assignments) < len(cli_args.inputs)
            or cli_args.input_file is not None
            or cli_args.input_uri is not None
        )
        if replaces_document:
            input_json, input_uri, input_file = document, cli_args.input_uri, cli_args.input_file

        runner = JobRunner(
            block_name=name,
            block_class=block,
            block_args={"config": cfg_path},
            cfg_path=cfg_path,
            input_json=input_json,
            input_uri=input_uri,
            input_file=input_file,
            input_assignments=assignments,
        )
        with _stdout_to_stderr():
            outputs = runner.start()
    except InputError as exc:
        for line in exc.errors:
            print(f"error: {line}", file=sys.stderr)
        sys.exit(INPUT_ERROR_EXIT_CODE)
    print(json.dumps(outputs))

