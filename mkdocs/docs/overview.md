---
title: Overview
order: 3
---

# Clay Architecture Overview

This document provides a high-level overview of Clay's architecture, components, and how they work together to enable standardized block deployment.

## Glossary

* **Block**: A function that takes inputs, performs computations, and returns outputs. It can be anything from simple arithmetic to complex deep learning blocks. Also Clay's terminology for a packaged block with its specification, container, and metadata.

* **BlockWrapper**: The Python interface that all Clay blocks implement, defining setup, preprocess, inference, and postprocess methods.

* **Orchestrator**: The system responsible for running blocks — this might be Kubernetes, Argo Workflows, Airflow, a custom scheduler, or any system capable of pulling a container and executing it against a Clay runner.

* **Runner**: Clay's execution engine that handles block lifecycle, input/output processing, and communication with the orchestrator.

* **Registry**: An optional HTTP service, which you run yourself, that stores block metadata, versions, and specifications.

* **Block Assets**: Files stored in cloud storage (S3) associated with a block, such as pre-trained block weights, configuration files, or reference data. You choose the storage layout through the URL you pass.

* **Type System**: Clay's standardized data types (Raster, Vector, Number, etc.) that enable blocks to communicate.

## High-Level Workflow

```
┌─────────────────┐
│ Block Developer │
└────────┬────────┘
         │
         ▼
┌─────────────────────────────────┐
│   Block Development (Clay)      │
│   • Write BlockWrapper code     │
│   • Define specification        │
│   • Test locally                │
└────────┬────────────────────────┘
         │
         ▼
┌─────────────────────────────────┐
│   Build & Package (Clay CLI)    │
│   • Generate Dockerfile         │
│   • Build container             │
│   • Publish to registry         │
└────────┬────────────────────────┘
         │
         ▼
┌─────────────────────────────────┐
│   Orchestrator (Your Choice)    │
│   • Pull container              │
│   • Provide environment         │
│   • Execute block               │
└────────┬────────────────────────┘
         │
         ▼
┌─────────────────────────────────┐
│   Clay Runtime (Runner)         │
│   • Validate inputs             │
│   • Execute BlockWrapper        │
│   • Handle outputs              │
└─────────────────────────────────┘
```

## Key Components

### 1. Clay CLI

Command-line tool for block development:

* Create project scaffolding
* Generate Dockerfiles
* Build containers
* Test locally
* Publish to registry

```bash
clay new my-block
cd my-block
clay build
clay run --input-file tests/sample_block_inputs.json
```
For complete reference, see [Command Reference](cli-reference.md)

### 2. Clay Python SDK

Runtime library providing:

* **BlockWrapper**: Base class for all blocks
* **Type System**: Raster, Vector, Number, String, Date, Tabular
* **Runners**: Clay's execution engine that handles block lifecycle, input/output processing, and  communication with the orchestrator.
* **Storage**: Abstraction over AWS S3 and the local filesystem. Set `AWS_ENDPOINT_URL` to use MinIO or another S3-compatible store
* **Logging**: [Structured JSON logging](logging.md)
* **Progress Tracking**: [Built-in progress reporting](progress.md)

### 3. Block Specification

YAML configuration declaring:

* Block metadata (name, version, author)
* Inputs and outputs with types
* Build instructions (dependencies, Python version)

For complete reference, see [Block Specifications](spec.md).

### 4. Clay Registry

An optional HTTP service that you run yourself:

* REST API under `/v1/blocks`
* PostgreSQL backend for metadata
* Records each published version with its Docker image and specification
* `clay block list` and `clay block describe` query it

For complete reference, see [Clay Registry](registry.md).

### 5. Block Assets

Cloud storage for block-related files:

* Upload, download, and list assets via CLI
* Each command takes one `--url`; the layout, such as one folder per block version, is up to you
* Backed by AWS S3; the CLI accepts `https://<bucket>.s3.<region>.amazonaws.com` URLs only

For complete reference, see [Block Assets Management](block-assets.md).

### 6. Type System

Standardized data types enabling block interoperability:

| Type | Purpose |
|------|---------|
| **Raster** | GeoTIFF, satellite imagery |
| **Vector** | GeoJSON, polygons |
| **Number** | Integers, floats |
| **String** | Text data |
| **Date** | Temporal data |
| **Tabular** | CSV, structured data |

Types provide validation, metadata, and consistent serialization.

For complete reference, see [Input/Output & Datatypes](IO.md).
## How Blocks Work

### The BlockWrapper Interface

Every Clay block implements four methods:

```python
from clay import BlockWrapper

class MyBlock(BlockWrapper):
    def setup(self, **parameters):
        """Initialize block once at startup"""
        # Load weights, initialize resources
        pass

    async def preprocess(self, **inputs):
        """Prepare inputs for inference"""
        # Validate, transform, prepare data
        return processed_data

    async def inference(self, **processed_data):
        """Run block predictions"""
        # Execute block logic
        return predictions

    async def postprocess(self, **predictions):
        """Format outputs"""
        # Convert to output types
        return formatted_outputs
```

In addition to the four lifecycle methods above, `BlockWrapper` exposes a small set of helpers your block code can call on `self`:

* `self.add_progress(delta)` — bump the current progress by a relative amount
* `self.set_progress(value)` — set the current progress to an absolute value
* `self.get_progress()` — read the current progress
* `self.add_asset(file_path, io_name, is_input=True)` — upload an extra file for an input or output to `REMOTE_INPUT_PATH/inputs|outputs/<io_name>/`. `REMOTE_INPUT_PATH` must be an `s3://` path; with the default local path `/tmp/clay/inputs`, `add_asset` raises `ValueError`
* `self.set_disclaimer(message)` — send a disclaimer about the results, such as a known limit of the model, in a callback. Call it from a stage, not from `setup()`

See [Indicating Progress](progress.md) for usage patterns.

### Execution Flow

1. **Startup**: Runner calls `setup()` with parameters from specification
2. **Input Processing**: Runner downloads input files if needed and checks the `validation` rules of string, number and date inputs
3. **Preprocessing**: Runner calls `preprocess()` with validated inputs
4. **Inference**: Runner calls `inference()` with preprocessed data
5. **Postprocessing**: Runner calls `postprocess()` with inference results
6. **Output Handling**: Runner checks that each output is a Clay datatype declared in the specification, then uploads files to storage
7. **Completion**: Runner reports success/failure to orchestrator

For tutorial on how to build a block, see [Tutorial](block-development.md)
## Environment Variables

Clay uses environment variables for runtime configuration:

For complete reference, see [Environment Variables](env-requirements.md).


