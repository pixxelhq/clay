# Changelog

All notable changes to the Clay SDK and CLI are recorded here. Both artifacts ship under a single version — each entry covers changes across both.

The format is loosely based on [Keep a Changelog](https://keepachangelog.com/). Versions follow [PEP 440](https://peps.python.org/pep-0440/) so the same string works for PyPI and for GitHub tags (`v1.9.0`, `v1.9.0rc1`).

## Unreleased
### Upgrading
- The block sends callbacks only when `CALLBACK_ENDPOINT` is set to a URL.
  The default was `http://localhost:3000/callback`, so a run without an
  orchestrator logged `Error sending callback` lines and waited about a second
  for each callback. If something listens on that URL without
  `CALLBACK_ENDPOINT` being set, set `CALLBACK_ENDPOINT=http://localhost:3000/callback`.
  The `sending callback for success` log line is removed.

### New Features
- `clay push --docker-registry <host>` (or `CLAY_DOCKER_REGISTRY`) tags
  `<name>:<version>` from `clay.yaml` as `<host>/<name>:<version>` and pushes
  it, as `clay publish` does. `clay push <image>` with a full image name no
  longer needs `clay.yaml`.
- `clay run` without an image runs `<name>:<version>` from `clay.yaml`, the
  image that `clay build` makes.
- `clay completion bash|zsh|fish|powershell` prints a shell completion script.
- `clay.testing.run_block(MyBlock, inputs={...}, params={...})` runs a block in
  a test and returns its outputs as plain values, such as `25` instead of
  `"25"`. It reads `clay.yaml` and its defaults, and needs no environment
  variables, callback server, storage or network. `BlockWrapper(config=...)`
  also accepts the specification as a dict.
- `clay block list` and `clay block describe` fall back to `CLAY_REGISTRY_HOST`
  when `--clay-registry` is omitted or empty (with the flag taking precedence),
  and their `--help` text and docs match.
- `clay run --input text="I love it" --input scale=1` sets inputs by name;
  `format` and `type` come from `clay.yaml` in the image. `name.field=value`
  sets a nested field, such as `input1.properties.bands=["B4","B3","B2"]`,
  and `name=@input1.json` reads the input from a file: an object with a
  `value` key is the whole input, and any other JSON, such as GeoJSON, is its
  value. Input JSON, a list or an object, still works.
- `clay run --input-file` reads inputs from a local path, a URI such as
  `s3://bucket/in.json`, or `-` for stdin. The file is the JSON list, or an
  object with one key for each input. `--input name=value` flags override
  it, and it takes precedence over input JSON given with `--input`.
  `--input-uri` is another name for `--input-file`, so the two cannot be
  combined. `INPUT_JSON` and `INPUT_JSON_URI` work as before. A file that
  cannot be read, locally or at a URI, gives a one-line error and exit
  code 2.
- `clay run` mounts local files named in `--input` and `--input-file`
  read-only into the container.
- The block checks its inputs against `clay.yaml` before `setup()` runs. An
  unknown name, a missing required input, a value of the wrong type or
  malformed JSON gives one `error:` line each, all at once, a `bad_request`
  failure callback and exit code 2. Empty inputs get their `clay.yaml`
  default, and so do inputs that are left out when `preprocess()` takes
  them. `clay.testing.run_block` runs the same checks.
- An input that is left out now gets its `clay.yaml` default, even when
  `preprocess()` has its own Python default for it. Put defaults in
  `clay.yaml`.
- An input whose run JSON has no `is_artifact` now takes it from `clay.yaml`.
  Before, it got the datatype default (`true` for `raster`, `vector` and
  `tabular`), so `is_artifact: false` in `clay.yaml` now turns off the
  download for such an input.
- The block rejects unknown flags with exit code 2, and `--help` prints its
  usage without running the block: `clay run <image> -- --help`. An
  `entry.py` that reads its own flags passes the rest with
  `clay.Run(..., argv=rest)`; a Jupyter kernel or a test runner passes
  `argv=[]`.
- `--input name=value` and `--input-file` need an image built with this
  release. An image with an older `pixxel-clay` reads only input JSON in
  `--input` and `--input-uri`; rebuild it with `clay build` to use the new
  forms.
- `clay run` prints the outputs on stdout as one JSON object by output name,
  with numbers as JSON numbers, so `clay run ... | jq -r .label` works. Logs,
  and anything the block prints while it runs, go to stderr.
  `clay run --output-dir ./out` copies the output files and writes
  `outputs.json`. Both need an image built with this release; with an older
  image, `--output-dir` fails and says to rebuild it with `clay build`.
  In a project made before this release, `entry.py`
  prints `Using configuration located at: ...` on stdout before the block
  starts; add `file=sys.stderr` to that `print` to keep stdout to the JSON.
- `clay run --local` runs the block without Docker: it runs `entry.py` in the
  block's package folder with the `python3` on `PATH`, as the image does, and
  sends no callbacks. It takes the same `--input`, `--input-file`, `--env`
  and `--output-dir` flags as an image run. Parameters come from `clay.yaml` in the project, so a change there
  applies to the next run without a build. A module that fails to import
  gives a hint with the install command.
- In a terminal, the block logs text lines, such as
  `07:48:22 INFO MyBlock: Running inference`, instead of JSON lines.
  `clay run` and `clay run --local` turn this on when their own stderr is a
  terminal. Other runs, such as in an orchestrator, still log JSON lines.
  `CLAY_LOG_FORMAT=text` or `json` chooses the format; `clay run` passes it
  from your shell to the block. JSON lines keep emoji
  and other non-ASCII text as is, instead of `\ud83c\udfac` escapes.

### Bug Fixes
- `clay block describe` with a block that is not in the registry exits with
  `error: block "nope" not found` instead of printing `[]`, and a missing
  version gives `error: version 9.9.9 of block "myblock" not found`.
  `clay block list -n` with an unknown name still prints `[]`. The registry
  now returns 404 for an unknown block, as it already did for an unknown
  version; that part takes effect when you redeploy the registry.
- `clay block describe -v`, `clay block list -v` and the `clay publish` check
  for an already published version find a version written with a leading `v`
  or in short form: `v0.0.1` finds `0.0.1`, and `0.1` finds `0.1.0`. Before,
  `clay publish` with `version: v0.0.1` built and pushed the image before the
  registry rejected it. A `version` that is not a semantic version now stops
  `clay publish` before the build.
- A local Clay registry URL without a scheme, such as `localhost:8089` or
  `127.0.0.1:8089` in `--clay-registry` or `CLAY_REGISTRY_HOST`, gets
  `http://` instead of failing. Any other URL still needs `http://` or
  `https://`, and a URL without a host, such as `http:/localhost:8089`, gets
  that error instead of "cannot reach". A value of only spaces counts as
  unset.
- An input with a numeric `default:` in `clay.yaml` no longer crashes the
  block, and a run with no input gives "missing required input" instead of
  `KeyError: 'format'`.
- `clay run` and `clay push` check that the image exists with
  `docker image inspect` instead of piping `docker images` into `grep`, so
  they work on Windows, which has no `grep`.
- `clay block list --version` and `clay block describe --version` now return
  `json.MarshalIndent` errors instead of printing and ignoring them.
- The README, docs, `CLAUDE.md` and `clay build --help` describe only commands
  and features that exist: the job runner (there is no HTTP runner), the
  GoReleaser download names, and `clay block list` instead of
  `clay list block`. MinIO works through `AWS_ENDPOINT_URL`; `clay block
  assets` accepts AWS S3 URLs only.
- The README Quickstart ends with `clay run`, and CI runs the Quickstart on
  each pull request.
- The CLI reference and getting-started guide list `clay run --input` and
  `--input-uri`, `clay publish --catalog-url`, and which publish flags are
  required, and describe `clay block assets upload-catalog` as it works: it
  uploads to `<url>/<key>/<filename>` and leaves your `catalog.yaml` unchanged.
- `pixxel-clay` requires `boto3>=1.28.0`, the first version that reads
  `AWS_ENDPOINT_URL`.
- The code samples in the progress, logging, I/O, tutorial and FAQ pages run
  against the current SDK, and the YAML samples in the spec page parse.
- The reference pages no longer describe features Clay does not have: API
  generation, block chaining, raster and vector area checks, setting
  parameters per run, and `CLAY_DEBUG`. They give the real defaults of the
  runtime environment variables and the real registry setup steps.
- The NDVI tutorial works as written: it starts with `clay new ndvi`, so the
  class matches the one that `entry.py` imports.
- The docs describe what the code checks and when: a new table in the spec
  page lists the checks of the CLI, the registry and the runtime. Outputs are
  matched by the `name` of the returned datatype, not the dict key (the
  `block.py` that `clay new` writes now says so too); an input
  `default` must be text; vector inputs take an `s3://` URI or GeoJSON text,
  not a local path; a block with no inputs needs `--input '[]'`; and errors in
  `setup` or the input download send no callback.
- The docs say that the registry stores versions in full `MAJOR.MINOR.PATCH`
  form without a leading `v` (`1.2` becomes `1.2.0`), and how that affects
  the publish check and `clay block describe -v`. They no longer mention
  planned features.
- `clay push` no longer sends an image without a registry, such as the
  default `<name>:<version>`, to `docker.io/library`, where the push always
  failed. It now stops with an error that says how to name the registry.
- A trailing `/` in `--docker-registry` or `CLAY_DOCKER_REGISTRY` is ignored,
  so `clay push` and `clay publish` no longer fail with "invalid reference
  format".
- A trailing `/` in `--clay-registry` or `CLAY_REGISTRY_HOST` is ignored, so
  `clay publish`, `clay block list`, and `clay block describe` no longer send
  double slashes such as `//v1/blocks`.
- Errors print once, as `error:` followed by a `hint:` line when Clay can
  tell what to do next. Docker output is still shown in full. A failed Docker
  command names the command and its exit code, for example
  `error: docker build failed (exit 1)`, instead of only `Error: exit status 1`.
- Clearer errors, each with a hint, for: a `clay.yaml` value of the wrong type
  (for example an unquoted `python-version: 3.10`), a missing argument, a
  failed image lookup (now with Docker's message), a Clay registry that cannot
  be reached or a URL that is not a Clay registry, a missing publish flag, an
  already published version, and a failed `clay block assets` command, which
  now points at the storage credentials and `--url`.
- A `--clay-registry` URL without `http://` or `https://` is reported as
  such, instead of as a registry that cannot be reached. A registry response
  that Clay cannot read names its HTTP status, so a proxy's `502` page is
  not mistaken for a wrong URL.
- Fixed typos in `clay push` errors ("Serching", "does not exists").

## v1.5.0 - 2026-11-19
### Upgrading
- `clay new` no longer has `--force`, and it stops if the target directory
  already holds files. To make an existing directory a block project, run
  `clay init` in it; `clay init --force` replaces `clay new <dir> --force`.
- `clay new <path> <name>` is deprecated. Use `clay new <path>/<name>`, or
  `clay new <path> --name <name>`; the warning prints the exact command.

### New Features
- `clay new <path>` creates the project in `<path>` and takes the block name
  from the last part of the path, so `clay new my-block` creates `./my-block`.
  The older form `clay new <path> <name>` still works and prints a deprecation
  warning; it will be removed in a future release.
- `clay init` makes the current directory a block project, named after the
  directory. The directory may already hold files: files with the same name as
  a template file are kept and reported as `Skipped:`. It stops if the
  directory already has a `clay.yaml`; `--force` overwrites the template files
  in that case and keeps all other files. It refuses to run in the filesystem
  root, the home directory, and `~/Desktop`, `~/Documents` and `~/Downloads`.
- `clay new` and `clay init` take `--name` to set the block name when the
  directory name is not a valid block name or should not be used.
- `clay new` splits dependencies into `requirements.txt` (runtime only,
  installed in the image) and `requirements-dev.txt` (`-r requirements.txt`
  plus ruff, pyright and pytest; never installed in the image).
  `requirements.txt` lists `pixxel-clay` without a version, so the image gets
  the version of the CLI that builds it and a project still builds after a CLI
  upgrade. It also writes a `.dockerignore` that keeps
  `.venv`, `__pycache__`, `tests` and `.git` out of the image.
- `clay new` and `clay init` create a minimal project by default: `clay.yaml`,
  the requirements files, the block package, `tests/`, `README.md`,
  `pyproject.toml`, `.gitignore` and `.dockerignore`. The generated README
  explains how to set up, test, build and run the block. Add optional files
  with `--with catalog`, `--with conda` (also sets `clay.yaml` to build with
  conda) and `--with pre-commit`.
- `clay dockerfile` prints the Dockerfile that `clay build` generates from
  `clay.yaml`. To customize it, run `clay dockerfile > Dockerfile` and build
  with `clay build -f Dockerfile`.
- `clay publish` accepts `-f, --file` to build with your own Dockerfile, like
  `clay build`.
- `clay build` and `clay publish` print the image tag before the build starts.
- `clay build --help` and `clay publish --help` say that `build` only makes a
  local image and `publish` also pushes it and registers the block.
- With `conda: true` in `clay.yaml`, the conda environment is created with
  `python=<python-version>` (default `"3.10"`), and with `gdal` if
  `gdal: true`. A Python version in the conda file must match
  `python-version`. Packages in `apt-get` are now installed in the conda
  image too; previously they were ignored.
- The conda base image is `mambaorg/micromamba:1.5.9` (Debian 12), without
  CUDA. Previously it was the CUDA 11.3 image. Blocks that need CUDA install
  it from conda (for example `pytorch-cuda`); `gpu: true` runs the block with
  GPUs.

### Bug Fixes
- `clay build` supports `python-version` `"3.10"`, `"3.11"` and `"3.12"`, and
  packages and the entrypoint use that Python. Previously the image was
  Ubuntu 22.04: `"3.12"` failed, and `"3.11"` installed packages for Python
  3.10. Other versions now stop with an error before the build starts. If
  `python-version` is not set, Clay uses `"3.10"`.
- The base image follows `clay.yaml`. With `gdal: false` it is the official
  `python:<version>-slim` image. With `gdal: true` it is the OSGeo GDAL image,
  which has GDAL and its Python bindings (`osgeo`): GDAL 3.8.5 for `"3.10"`
  and GDAL 3.12.4 for `"3.12"`. There is no OSGeo image with Python 3.11, so
  `gdal: true` with `"3.11"` stops with an error before the build;
  set `conda: true` to get GDAL from conda with Python 3.11. Previously `gdal` was
  ignored and every image used GDAL 3.6.3. Blocks that import `osgeo` must
  now set `gdal: true`. The `rasterio` and `fiona` wheels include their own
  GDAL; on a `python:<version>-slim` image they need `libexpat1` in
  `apt-get`. In the OSGeo images, `osgeo.gdal_array` (`ReadAsArray`,
  `WriteArray`) needs `numpy<2` in `requirements`.
- The `python:*-slim` and OSGeo images have no C compiler. If a package in
  `requirements` must be compiled, add `build-essential` to `apt-get`.
- The block runs as a non-root user (UID `10001`, or `mambauser` with
  `conda: true`). It owns `/app`, so it can write there, in `/tmp` and in
  its home directory.
- The image sets `PYTHONUNBUFFERED=1`, so log lines appear immediately.
  Previously it set the misspelled `PYTHONBUFFERED`.
- All base images and the `uv` image have pinned versions.
- `apt-get` packages are installed without recommended packages, and the apt
  package lists are removed in the same layer.
- `clay run` with `gpu: true` uses only `--gpus all`. Previously it also passed
  `--runtime nvidia`, which fails on hosts that have only the current NVIDIA
  Container Toolkit.
- `clay build` and `clay publish` generate the Dockerfile from `clay.yaml` on
  each build, in a temporary folder. Previously the first build wrote a
  `Dockerfile` into the project and later builds reused it, so changes to
  `build:` (for example the Python version or `apt-get` packages) did not
  reach the image. A project that already has a `Dockerfile`, for example
  from an older Clay version, still builds with it; delete it to use the
  generated one.
- `clay build` writes values from `clay.yaml` into the Dockerfile as they are.
  Previously characters such as `+` and `&` were HTML-escaped, so
  `apt-get: [g++]` gave `g&#43;&#43;` and the build failed.
- A new project passes `ruff check`, `ruff format --check` and `pyright` with
  the settings in its `pyproject.toml`, and `pytest` runs
  `tests/test_block.py`. Previously the generated `entry.py` and
  `test_block.py` had lint and format errors, and `pytest` found no tests.

### Breaking Changes
- New projects no longer get a `Makefile`, `catalog.yaml`, `conda.yaml` or
  `.pre-commit-config.yaml` unless you ask for them with `--with`. `clay new`
  no longer suggests `curl | sh` or `make setup`, and the optional pre-commit
  config no longer installs a commit message hook.
- If your project has a `Makefile` from an older `clay new`, delete it. Its
  `make setup` runs `pre-commit install`, and `pre-commit` is no longer in the
  requirements files. `clay init --force` keeps it, as it is not a template
  file.

## v1.4.0 - 2026-11-05
### Upgrading
- If you ran `sudo clay build` with an earlier version, `~/.docker` may contain
  files owned by root. Give them back to your user:
  `sudo chown -R "$(id -u):$(id -g)" ~/.docker`.
- `clay new` stops if the target directory exists and is not empty. Pass
  `--force` to write the template into it.
- `clay new` derives the `clay.yaml` name, image, project folder, Python package
  and class from one name. See the `clay new` entry under Bug Fixes.
- The registry fix below takes effect when you redeploy the registry. This
  release does not publish a registry image.

### New Features
- `clay new --force` writes the template over an existing, non-empty directory
  and keeps files that are not part of the template.

### Bug Fixes
- `clay new` no longer deletes an existing project directory. If the directory
  exists and is not empty, it stops with an error and a hint about the new
  `--force` flag.
- `clay new` now writes the project to the requested directory when its path
  contains `src` (for example `~/src/projects`). Only the template's own `src/`
  folder is renamed to the block name; the output path is no longer searched.
  Previously it failed.
- `clay build` no longer runs `sudo docker build`. It runs `docker` as the
  current user, like `clay push` and `clay run`, so it works in CI and other
  non-interactive shells and no longer leaves root-owned files in `~/.docker`.
- `clay build`, `clay publish`, `clay push` and `clay run` check that the
  Docker daemon is reachable first. If it is not, they show Docker's error and
  a hint (install Docker, start it, or on Linux join the `docker` group)
  instead of `exit status 1`.
- The Clay registry no longer logs the database connection string, which
  included the user name and password, when it cannot reach Postgres on
  startup. The error now shows only the database name and host. A missing or
  wrong `DB_MIGRATION_PATH` is reported as a migrations error instead.
- `clay new` accepts block names with `-`, `_` and digits, so the
  `clay new --help` example runs. Names are derived from the given name:
  `my-block`, `my_block` and `MyBlock` all give `my-block` for the `clay.yaml`
  name, the image and the project folder, `my_block` for the Python package,
  and `MyBlock` for the class.
  The generated `tests/test_block.py` now imports the right module; it failed
  with `ModuleNotFoundError` for names such as `MyBlock`.
- `clay build` no longer depends on the name of the project folder. When it
  generates a Dockerfile, it uses the folder that holds `entry.py`, named after
  the `clay.yaml` name or, for older projects, after the project folder. A
  project cloned into a folder with another name builds. If neither folder
  exists, it stops with a clear error before Docker runs.
- `clay publish` checks the Clay registry before it builds and pushes. If the
  version in `clay.yaml` is already published, it stops with an error and a
  hint to bump `version`, instead of overwriting the published image tag and
  then being rejected by the registry.

## v1.3.0 - 2026-10-16
### New Features
- `DateValidation` is no longer an empty placeholder: it carries `min_date`,
  `max_date`, and `date_format` (`date_only` or `date_time`), so blocks can bound
  date inputs the way number and string inputs already are. Enforced by the Go
  validator (`ValidateDate`) and the Python `validate_input` datatypes helper.
  Design and rationale: pixxelhq/clay#11.
- `pixxel-datatypes` bumped to 1.1.0 with the regenerated bindings.

## v1.1.0 - 2026-08-18
### New Features
- `INPUT_JSON_URI` lets the runner fetch its input JSON from remote storage
  instead of reading it inline from `INPUT_JSON`. The URI is resolved through the
  clay storage provider abstraction, so any supported backend works and the
  scheme selects the provider. When `INPUT_JSON_URI` is unset, the existing
  `INPUT_JSON` behaviour is unchanged.

## v1.0.0 - 2026-07-22
### New Features
- Clay is now released as open source under the Apache License 2.0.
- Added `LICENSE`, `SECURITY.md`, and GitHub issue / pull-request templates.
- Rewrote top-level `README.md`, `CONTRIBUTING.md`, and `mkdocs` documentation
  for external users; removed internal deployment guide.
- Cleaned `setup.py` package metadata (license, description) and dropped stale
  Python 3.8 / 3.9 classifiers.
### Fixes
- Removed dead `clay-docs.Dockerfile` and unused `build-docs-docker-image`
  Makefile target.
- Removed internal contact metadata from the Clay Registry Swagger
  specification.

## v1.3.1a2 - 2025-05-02
### New Features
- Introduced `stac_url` in `Raster` datatype.
- Added `add_asset` function to upload an input/output asset explicitly from a block.
- Added `set_disclaimer` function to send block disclaimers.
- Removed Orchestrator-related references from Clay.
- Released clay python SDK version 1.3.1a2.
### Fixes
- Correct sorting when listing blocks.
- Removed environment-specific flag from clay CLI.

## v0.6.1 - 2025-02-05
### New Features
- Deprecation notice for `Types` in Clay.
### Fixes
- Return `kind` and `type` in all `get block` APIs.
- Updated Clay registry host in GitHub publish pipeline.

## v0.6.0 - 2024-09-18
### New Features
- Input assets are now pushed to S3 for `job_runner_v2`.
### Fixes
- Minor refactor of `job_runner_v2`.

## v0.5.0 - 2024-09-11
### New Features
- Added `group` support to data spec — @pranjaldatta. [043af0d](https://github.com/pixxelhq/clay/commit/043af0d7b7d2ef6067fa0fbbe7effb4c7a6b7016)
### Fixes
- Input vector files now get uploaded to S3 for both inferences and workflows — @sanafirdaus. [eb435f0](https://github.com/pixxelhq/clay/commit/eb435f0082ae8be1e261b5b1c743484f082f2b3f)

## v0.4.11 - 2024-08-14
### New Features
- Orchestrator callback URL is now configurable and injected at runtime — @pranjaldatta. [4107ed6](https://github.com/pixxelhq/clay/commit/4107ed6e546772a5bf14ecabe8b04bbb70d994e5)

## v0.4.10 - 2024-07-23
### New Features
- Support for stac URLs in `RasterProperties` — @pranjaldatta. [4f0031e](https://github.com/pixxelhq/clay/commit/4f0031e229c5d516a9e79c080eac6a13b9862761)

## v0.4.6 - 2024-06-28
### New Features
- Added `date` to `RasterProperties` — @sanafirdaus. [6e50abd](https://github.com/pixxelhq/clay/commit/6e50abd875d95b5e886af307a1e8f26cd44ec078)
- Added time metrics to inference callback — @pranjaldatta. [c3c192b](https://github.com/pixxelhq/clay/commit/c3c192b16f3863453c0580bf8b83c767143f97b0)
### Fixes
- Improved time calculation for total block runtime and inference runtime — @pranjaldatta. [d2c7510](https://github.com/pixxelhq/clay/commit/d2c751086cc6fe8deea73f266804a315bf3ed9f0)
