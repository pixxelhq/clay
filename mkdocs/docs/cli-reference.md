---
title: CLI Reference
order: 11
---

# CLI Reference

The Clay CLI provides commands for creating, building, publishing, and managing ML blocks.

## General Commands

### Version

Display the current version of the Clay CLI.

```shell
clay version
```

### Help

Get help for any command.

```shell
clay <command> --help
```

### Completion

Print a shell completion script for bash, zsh, fish or PowerShell. Run `clay completion <shell> --help` to see how to load it in that shell.

```shell
source <(clay completion zsh)
```

### Errors

When a command fails, Clay prints one `error:` line that says what failed and, when it can tell what might be wrong, a `hint:` line with what to do next:

```console
error: clay.yaml: build.python-version must be text, not a number
hint: put the value in quotes so that YAML reads it as text
```

`clay build`, `clay push`, `clay publish` and `clay run` show the full output of Docker as it runs. If Docker fails, Clay names the command and its exit code, and the cause is in the Docker output above:

```console
error: docker build failed (exit 1)
hint: the docker build output above shows the cause
```

---

## Project Commands

Commands for creating, building, and running blocks.

### New

Scaffold a new block project in the directory `<path>`. `<path>` must not exist or must be empty; to make a directory that already holds files a block project, use [`clay init`](#init).

```shell
clay new <path> [flags]
```

| Argument | Description |
|----------|-------------|
| `path` | Project directory. Its last part is the block name, unless `--name` is given |

| Flag | Description | Default |
|------|-------------|---------|
| `--name` | Block name: letters, digits, `-` and `_` | last part of `path` |
| `--with` | Add optional files: `catalog`, `conda`, `pre-commit`. Repeat the flag or separate values with commas | — |

For example, `clay new my-block` creates `./my-block`, and `clay new .` makes the current directory a project when it is empty. Use `--name` when the directory name is not a valid block name, or to keep capitals that the folder name loses: `clay new resnet.v2 --name resnet-v2`. The older form `clay new <path> <name>` still works: it creates `<path>/<name in kebab-case>` and prints a deprecation warning. It will be removed in a future release.

If the project directory already exists and holds files, `clay new` stops with an error and changes nothing. The error suggests `clay init`. `clay new` never overwrites or deletes anything.

The project contains only the files every block needs: `clay.yaml`, `requirements.txt`, `requirements-dev.txt`, the block package, `tests/`, `README.md`, `pyproject.toml`, `.gitignore` and `.dockerignore`. `clay new` does not run `git init`, install git hooks or download tools. Use `--with` to add more files:

| Option | Adds |
|--------|------|
| `catalog` | `catalog.yaml`, to describe the block in a catalog (see [Block Assets](block-assets.md)) |
| `conda` | `conda.yaml`, and sets `build.conda: true` and `build.requirements: conda.yaml` in `clay.yaml` |
| `pre-commit` | `.pre-commit-config.yaml` with ruff hooks, and `pre-commit` in `requirements-dev.txt`. Run `pre-commit install` to install the hooks |

For example, `clay new my-block --with catalog,conda`.

Clay derives every name from the block name. A name starts with a letter, ends with a letter or digit, and contains letters, digits, `-` and `_`.

Words are separated by `-`, `_` or a capital letter, so `my-block`, `my_block` and `MyBlock` all give the same names:

| Used for | Rule | Result |
|----------|------|--------|
| `clay.yaml` name and image | words joined with `-`, lower case | `my-block` |
| Python package folder | words joined with `_`, lower case | `my_block` |
| Python class | each word starts with a capital | `MyBlock` |

A name with no separator or capital, such as `myblock`, is one word.

`clay build` finds the package folder from the `clay.yaml` name, so the project folder can have any name. If you change `name` after the project is created, keep the project folder name equal to the package folder name, or rename the package folder to match.

### Init

Make the current directory a block project. The directory may already hold files, such as a repository with your model code. The block name is the name of the current directory, unless `--name` is given.

```shell
clay init [flags]
```

| Flag | Description | Default |
|------|-------------|---------|
| `--name` | Block name: letters, digits, `-` and `_` | name of the current directory |
| `--with` | Add optional files: `catalog`, `conda`, `pre-commit`, as with `clay new` | — |
| `-f, --force` | Overwrite existing files with the template | `false` |

`clay init` keeps files that already exist. A file with the same name as a template file, such as `README.md` or `requirements.txt`, is not changed, and `clay init` prints `Skipped:` for it so you can merge it by hand.

If the directory already has a `clay.yaml`, `clay init` stops with an error and changes nothing. With `--force`, it writes the template anyway and overwrites files with the same name as a template file. Other files, such as model weights, are always kept, and `clay init` never deletes anything.

`clay init` refuses to run in the filesystem root, in your home directory, and in the `Desktop`, `Documents` and `Downloads` folders directly in it, even with `--force`. Create a folder for the project instead, for example with `clay new my-block`. Folders inside them, such as `~/Documents/my-model`, work as usual.

The block name follows the same rules as in [`clay new`](#new).

### Build

Build a Docker image locally from `clay.yaml`. The image stays on this machine; to push it and register the block, use [`clay publish`](#publish). Clay generates the Dockerfile from `clay.yaml` on each build, so a change to `build:` changes the next image. The generated file is not written into the project.

```shell
clay build [flags]
```

| Flag | Description | Default |
|------|-------------|---------|
| `-t, --tag` | Build tag (format: `repository:tag`) | `<name>:<version>` from `clay.yaml` |
| `-f, --file` | Dockerfile path. Use your own Dockerfile instead of the generated one | — |
| `--no-cache` | Disable Docker layer caching | `false` |
| `--secret` | Secret to expose to build | — |
| `--build-arg` | Build-time variables | — |
| `--platform` | Target platform for build | — |

If `-f` is not given and the project has a `Dockerfile` (for example from an older Clay version), `clay build` and `clay publish` build with it. Changes to `build:` in `clay.yaml` do not apply to it; delete it to use the generated one.

The base image depends on `build.python-version`, `build.gdal` and `build.conda`; see [Base image](spec.md#base-image). Clay stops with an error if `python-version` is not `"3.10"`, `"3.11"` or `"3.12"`, or if `gdal: true` is used with Python `"3.11"` without `conda: true` (there is no OSGeo GDAL image for it; the error lists the fixes).

### Dockerfile

Print the Dockerfile that `clay build` generates from `clay.yaml`.

```shell
clay dockerfile
```

To customize the Dockerfile, save it and build with `-f`:

```shell
clay dockerfile > Dockerfile
clay build -f Dockerfile
```

### Push

Push a block's Docker image to a Docker registry.

```shell
clay push [IMAGE] [flags]
```

| Argument | Description | Default |
|----------|-------------|---------|
| `IMAGE` | Docker image to push, with its registry, for example `registry.example.com/my-block:v0.0.1` | — |

| Flag | Description | Default |
|------|-------------|---------|
| `--docker-registry` | Registry to push `<name>:<version>` to. Used only without `IMAGE` | `CLAY_DOCKER_REGISTRY` |

Without `IMAGE`, run it in the project folder. `clay push` tags `<name>:<version>` from `clay.yaml`, the image that `clay build` makes, as `<registry>/<name>:<version>` and pushes it. The registry comes from `--docker-registry` or `CLAY_DOCKER_REGISTRY`, as in [`clay publish`](#publish):

```shell
clay push --docker-registry registry.example.com
```

With `IMAGE`, `clay push` pushes that image as it is named, and does not need `clay.yaml`. The name must include a registry or a Docker Hub account, for example `registry.example.com/my-block:v0.0.1` or `my-account/my-block:v0.0.1`. A name without `/`, such as `my-block:v0.0.1`, is rejected, because Docker would push it to `docker.io/library`, where only official images can be pushed.

### Run

Run a block's Docker image locally. Run it in the project folder: it reads `gpu` from `clay.yaml`.

```shell
clay run [IMAGE] [ARGS...] [flags]
```

| Argument | Description | Default |
|----------|-------------|---------|
| `IMAGE` | Docker image to run | `<name>:<version>` from `clay.yaml`, the image that `clay build` makes |
| `ARGS` | Arguments passed to the container. They need `IMAGE` before them, or the first one is taken as the image | — |

| Flag | Description | Default |
|------|-------------|---------|
| `-e, --env` | Set environment variables (`KEY=VALUE` format) | — |
| `--input` | Set an input: `name=value`, `name.field=value` or `name=@file.json`. Can be repeated. Input JSON, a list or an object, is also accepted | — |
| `--input-file` | Read inputs from a JSON file: a local path, a URI such as `s3://bucket/in.json`, or `-` for stdin | — |
| `--input-uri` | The same as `--input-file`. Give only one of the two | — |
| `--output-dir` | Copy the block's output folder and an `outputs.json` to this folder | — |
| `--local` | Run the block in the current Python environment, without Docker | `false` |

The input flags are passed to the block, which checks the inputs against `clay.yaml` before it starts. Inputs that are left out get their `default` when `preprocess()` takes them. For example, in the project folder:

```shell
clay run --input text="I love it" --input scale=1
clay run --input-file tests/sample_block_inputs.json
echo '{"text": "I love it"}' | clay run --input-file -
```

Local files are mounted read-only into the container under `/clay/host/`, and the block gets their path in the container. This applies to:

- `--input name=@file.json`, when the file exists;
- `--input name=value`, when `value` is an existing file or folder and contains a `/` or `\` or has an extension, such as `./scene.tif`. A plain word such as `positive` is passed as text;
- `--input-file` with a local file.

`--input-file` takes precedence over input JSON given with `--input`; `--input name=value` flags are applied on top of the file. `--input-file -` connects your stdin to the container; from a terminal, end the input with Ctrl-D. URIs such as `s3://` are passed unchanged. A value that starts with `@` is always read as a file; to pass text that starts with `@`, use the input JSON: `--input '{"handle": "@pixxel"}'`.

The block prints its outputs on stdout as one JSON object by output name. Numbers and booleans are JSON numbers and booleans. Logs, and anything the block prints, go to stderr:

```shell
$ clay run --input text="I love it" 2>/dev/null
{"score": 0.9759, "label": "positive"}
$ clay run --input text="I love it" | jq -r .label
positive
```

`--output-dir ./out` keeps the container until the run ends, then copies its `/tmp/clay/outputs` folder to `./out`, with one folder for each output, and writes the stdout JSON to `./out/outputs.json`. When `-e OUTPUT_JSON_PATH=...` or `-e REMOTE_OUTPUT_PATH=...` points to another folder in the container, that folder is copied instead. When `REMOTE_OUTPUT_PATH` is a URI such as `s3://...`, the output files are uploaded there and not copied; `outputs.json` has their URIs. Nothing is copied when the block fails. When the last stdout line is not an outputs JSON object, as with an image built with an earlier clay runtime, `clay run` fails and nothing is written; rebuild the image with `clay build`. The `spec.json` files keep values as text.

Flags for the block itself go after the image and `--`, for example `clay run my-block:0.1.0 -- --help`. Without `--`, `clay run` reads them as its own flags. See [Passing input](env-requirements.md#2-passing-input-input-and-input-file).

#### Run without Docker

`clay run --local` runs the block from the project code, with no build:

```shell
clay run --local --input text="I love it"
```

It runs `python entry.py` in the block's package folder with the `python3` (or `python`) on `PATH`, which is how the image runs it. That Python needs the block's requirements and `pixxel-clay`. `--input name=value` needs `pixxel-clay` from this release or later. When the block fails to import a module, the error has a hint with the install command for `requirements.txt` or `conda.yaml`.

`--local` takes the same `--input`, `--input-file`, `--env` and `--output-dir` flags, and no image. Parameters come from `clay.yaml` in the project: edit it to change them, with no build. Local paths in the input flags are passed as absolute paths, and the block sends no callbacks. Inputs and outputs go to a temporary folder of the run, which is removed when the run ends, as the image's container is: the output paths on stdout then name a removed folder. `--output-dir` writes the outputs to that folder instead and keeps them. `-e REMOTE_OUTPUT_PATH=...` and `-e OUTPUT_JSON_PATH=...` take the place of the run folder or of `--output-dir` for the output files and the `spec.json` files; `outputs.json` still goes to `--output-dir`. When the last stdout line is not an outputs JSON object, as with an earlier `pixxel-clay` in that Python, `--output-dir` fails; upgrade `pixxel-clay`.

If `gpu: true` is set in `clay.yaml`, the container runs with `--gpus all`. This needs the [NVIDIA Container Toolkit](https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/latest/install-guide.html).

### Publish

Build the image, push it to a Docker registry, and register the block in the Clay registry in one command. The image is tagged `<docker-registry>/<name>:<version>`. Of the build flags, only `-f, --file` is accepted; use `clay build` for `--no-cache`, `--secret`, `--build-arg` and `--platform`.

```shell
clay publish [flags]
```

| Flag | Description | Default |
|------|-------------|---------|
| `--docker-registry` | Docker image registry. Required unless `CLAY_DOCKER_REGISTRY` is set | — |
| `--clay-registry` | Clay block registry URL. Required unless `CLAY_REGISTRY_HOST` is set | — |
| `-f, --file` | Dockerfile path. Use your own Dockerfile instead of the generated one | — |
| `--catalog-url` | URL of the published `catalog.yaml` (see [Upload Catalog Media](#upload-catalog-media)) | — |

Before building, `clay publish` asks the Clay registry whether the `name` and `version` from `clay.yaml` are already published. If they are, it stops with an error before building or pushing anything. Bump `version` in `clay.yaml` to publish a new version.

The registry stores each version in full `MAJOR.MINOR.PATCH` form, without a leading `v`: `v0.0.1` is stored as `0.0.1`, and `0.1` as `0.1.0`. The check looks up `version` in that form, so `v0.0.1` in `clay.yaml` finds a published `0.0.1`.

A `version` that is not a semantic version, such as `latest`, stops `clay publish` before the build.

---

## Block Commands

Commands for managing blocks in the registry.

### List Blocks

List blocks in the registry, as JSON.

```shell
clay block list [flags]
```

| Flag | Description | Default |
|------|-------------|---------|
| `-n, --name` | List all versions of this block | — |
| `-v, --version` | With `--name`, show only this version | — |
| `-o, --output` | Output format: `table`, `json` or `yaml` | `table` in a terminal, `json` otherwise |
| `--clay-registry` | Clay block registry URL. Required unless `CLAY_REGISTRY_HOST` is set | — |

Without flags, `clay block list` shows the latest version of each block: the highest semantic version. `-v` is ignored without `-n`. `-v 0.1.0`, `-v v0.1.0` and `-v 0.1` all find the version the registry stores as `0.1.0` (see [Publish](#publish)); `-v latest` shows the highest version.

Both `clay block list` and `clay block describe` read `--clay-registry`, falling back to `CLAY_REGISTRY_HOST` when the flag is omitted (the flag wins when both are set). A `localhost`, `127.0.0.1` or `[::1]` URL without a scheme, such as `localhost:8089`, gets `http://`; any other URL needs `http://` or `https://`.

`clay block list -n` with a name that is not in the registry prints `[]`, or `No blocks found` on stderr with table output. With `-v` as well, it looks up that one version, and a missing version is an error, as in `clay block describe`.

#### Output formats

In a terminal, `clay block list` and `clay block describe` print a table:

```console
$ clay block list
NAME        LATEST   UPDATED
sentiment   0.1.0    2026-11-20
```

When stdout is piped or redirected, they print JSON. `-o` sets the format in both cases, so use `-o json` in scripts:

```shell
clay block list -o json | jq -r '.[].name'
```

`-o json` and `-o yaml` have the same fields. The output is a list of blocks, or one block when `-v` selects a version:

| Field | Description |
|-------|-------------|
| `id` | ID of the block, the same for all its versions |
| `name`, `kind`, `type`, `version` | As published from `clay.yaml` |
| `docker_image` | Image of this version |
| `created_at`, `updated_at` | Times of this version, in RFC 3339 format |
| `catalog_url` | Left out when the version has none, and by `clay block list` without `--name` |
| `specification` | Inputs, outputs, parameters and the other `clay.yaml` settings. Left out by `clay block list` without `--name` |

### Describe Block

List all versions of a block or get details for a specific version.

```shell
clay block describe <name> [flags]
```

| Argument | Description |
|----------|-------------|
| `name` | Name of the block |

| Flag | Description | Default |
|------|-------------|---------|
| `-v, --version` | Specific version to describe | — |
| `-o, --output` | Output format: `table`, `json` or `yaml` | `table` in a terminal, `json` otherwise |
| `--clay-registry` | Clay block registry URL. Required unless `CLAY_REGISTRY_HOST` is set | — |

As with `clay block list`, `-v 0.0.1` and `-v v0.0.1` find the same version. `-v latest` describes the highest version. With `-v`, the table output is the details of the version followed by its specification.

A block or version that is not in the registry is an error, and the command exits with code 1:

```console
error: block "nope" not found
error: version 9.9.9 of block "myblock" not found
```

---

## Block Assets Commands

Commands for managing block assets in cloud storage. The remote location is specified with a single `--url` flag.

Supported URL form (AWS S3 virtual-hosted HTTPS):

- `https://<bucket>.s3.<region>.amazonaws.com/<prefix>/`

The region must be in the URL. `s3://` URIs, other hosts (including path-style `https://s3.<region>.amazonaws.com/<bucket>/` URLs and hosts without a region), and URLs with a query string or fragment are rejected. See [Block Assets](block-assets.md).

### Upload Assets

Upload a file or directory to cloud storage at the location given by `--url`. A file is uploaded to `<--url>/<filename>`. For a directory, its contents are uploaded under `--url` with their paths relative to the directory; the directory's own name is not added.

```shell
clay block assets upload <path> [flags]
```

| Flag | Description | Default |
|------|-------------|---------|
| `--url` | Complete storage URL where assets will be uploaded (required) | — |

### Upload Catalog Media

Publish the media declared in the `catalog.yaml` in the current working directory. Each file in its `media:` section is uploaded to `<--url>/<key>/<filename>`; the local folders are dropped. Then a copy of `catalog.yaml`, with each `media:` value set to its uploaded URL, is uploaded next to the media, and its URL is printed for `clay publish --catalog-url`. Your `catalog.yaml` is not changed. `media:` values that are already `http(s)` URLs are not uploaded again. Bake the block/version into `--url`.

Each local `media:` path must name an existing file inside the current directory, relative to it. Absolute paths, paths that leave the directory with `..`, symlinks that point outside it, and directories are rejected. The `catalog.yaml` that `clay new --with catalog` creates lists `thumbnail.png`, `sample_input.png` and `sample_output.png`, which it does not create; add them or change the paths first.

```shell
clay block assets upload-catalog [flags]
```

| Flag | Description | Default |
|------|-------------|---------|
| `--url` | Complete storage URL where the catalog media will be uploaded (required) | — |

### List Assets

List the assets whose keys start with the path in `--url`. End `--url` with `/` to list one folder: `.../my-block/v1` also matches `.../my-block/v10/`. The list is printed to standard error.

```shell
clay block assets list [flags]
```

| Flag | Description | Default |
|------|-------------|---------|
| `--url` | Complete storage URL to list (required) | — |

### Download Assets

Download the asset at `--url` to the local filesystem. `--url` must point at a single file. If `--output` is an existing directory, the file is saved in it under its remote name; otherwise `--output` is the file path, and missing parent directories are created. An existing file at that path is overwritten.

```shell
clay block assets download [flags]
```

| Flag | Description | Default |
|------|-------------|---------|
| `--url` | Complete storage URL of the asset to download (required) | — |
| `-o, --output` | Local path to save the downloaded asset (directory or filename) | `.` |
