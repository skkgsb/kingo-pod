# Images of kingo-pod

**What is in each image, in which version, how it is built and how to
check it** is in the guide to the images,
[docs/IMAGES-GUIDE.md](../docs/IMAGES-GUIDE.md), whose tables a test makes
from the folders here (`docs/images_test.go`). After a change to a folder
here, to `internal/apps/apps.toml` or to LibreOffice's image in
`internal/apps/office.go`, write them anew:
`go test ./docs -run TestImagesGuide -update`. The test stops at a
Dockerfile that installs or downloads in a way it does not know. This file
is for the one who changes an image: what a folder holds, what the
workflow needs, and under which licences the parts are.

kingo-pod's own container images. The CI builds each folder here
(`.github/workflows/kingo2-images.yml`) and pushes it to
`ghcr.io/<owner>/kingo-pod-<folder>`; the digest of its index then goes
into `internal/apps/apps.toml` (plan of step 6, part 6a). A folder holds
its `Dockerfile`, the image's `tag` (kingo-pod only shows it; the digest
decides what it downloads), and the files the build needs. A push that changes a file of the folder, or
of `shared` for an image that mounts it, needs a `tag` that is not
published yet: else the workflow leaves that image out, builds the others
and ends red. It never moves a tag to another image. Its name, and so the
package's, says what the image holds beyond the app (Frank, 8 Dec 2026);
a course names the app, never the image. The Dockerfile says it in one
line, `LABEL org.opencontainers.image.description="…"`, which the package's
page on GitHub shows; without it the workflow leaves that image out too. One
Python package carries a patch of kingo-pod's: jupyter-mcp-server 2.2.6 lost the output of code it sent to a kernel, above
all right after a restart, and `shared/patch-mcp.py` (which says why) makes
it wait until the kernel answers. `shared` holds what several images use. The workflow passes it as
the build context `shared`, and a change there builds every image that
mounts it; to build such an image by hand:
`docker buildx build --build-context shared=images/shared images/jupyter-python-julia-jump-ipopt`.

The same inputs give the same layers: the workflow builds with one pinned
BuildKit and a cache per image and platform in the registry
(`kingo-pod-cache`), and the Dockerfiles copy what is large with `--link`,
so a change to one part does not ship the others again. The run's summary
says, per image and platform, how many layers differ from the image
`internal/apps/apps.toml` pins and how many MB they are: what a laptop
downloads after `kp update`.

| Folder | The app a course names | What it is, in the guide |
|---|---|---|
| `n8n-runners-highs-pyomo-pulp` | `n8n` (its code runner, `n8n-runners`) | [The code runner of n8n](../docs/IMAGES-GUIDE.md#the-code-runner-of-n8n) |
| `langflow-ragas-guardrails-qdrant` | `langflow` | [Langflow](../docs/IMAGES-GUIDE.md#langflow) |
| `jupyter-python-julia-jump-ipopt` | `jupyter` | [Jupyter with Python and Julia](../docs/IMAGES-GUIDE.md#jupyter-with-python-and-julia) |
| `jupyter-tensorflow-mnist` | `jupyter`, variant `ml` (`variants = { jupyter = "ml" }`) | [Jupyter with TensorFlow](../docs/IMAGES-GUIDE.md#jupyter-with-tensorflow) |
| `jupyter-uv-project-packages` | `jupyter`, variant `project-packages` (`variants = { jupyter = "project-packages" }`), and Jupyter in a project of a student's own | [Jupyter with the packages of the project](../docs/IMAGES-GUIDE.md#jupyter-with-the-packages-of-the-project) |
| `mailbox-postgres-sync` | `mail` | [The mail service](../docs/IMAGES-GUIDE.md#the-mail-service) |
| `libreoffice-gotenberg-recalc` | none: `kp projects libreoffice on`, or a course's `[agents] libreoffice = true` | [LibreOffice for the agents](../docs/IMAGES-GUIDE.md#libreoffice-for-the-agents) |
| `document-search-docling-qwen` | none: a project gets it, as with LibreOffice (part B of the plan of 28 Dec 2026) | [The document search](../docs/IMAGES-GUIDE.md#the-document-search) |


## Licences

The images hold other people's programs under their own licences. kingo-pod
gives them on free of charge, for teaching.

- `n8n-runners-highs-pyomo-pulp`: n8n's task runners are under n8n's Sustainable Use License
  (<https://github.com/n8n-io/n8n/blob/master/LICENSE.md>), which allows
  giving the software to others free of charge for non-commercial purposes.
  The added packages: HiGHS (MIT), Pyomo (BSD-3-Clause), PuLP (BSD), numpy,
  pandas and scipy (BSD-3-Clause), and what they need (pydantic: MIT;
  python-dateutil: Apache-2.0 and BSD; tzdata: Apache-2.0).
- `langflow-ragas-guardrails-qdrant`: Langflow is under the MIT License
  (<https://github.com/langflow-ai/langflow/blob/main/LICENSE>). The added
  packages: ragas, NeMo Guardrails, datasets, diskcache and fastembed
  (Apache-2.0); statsmodels, patsy and scikit-network (BSD); lfx-bundles, instructor, marshmallow, dataclasses-json, formulaic,
  interface-meta, narwhals, mmh3, py-rust-stemmers, simpleeval,
  typing-inspect, aiohttp-retry and appdirs (MIT). GCC's OpenMP library
  (libgomp, from Red Hat's UBI 10), which scikit-network uses: GPL-3.0 with the GCC
  Runtime Library Exception.
- `jupyter-python-julia-jump-ipopt`: Python is under the PSF License
  (<https://docs.python.org/3/license.html>), its official image under the
  MIT License, Debian's packages under their own free licences (tini: MIT;
  git and pandoc: GPL-2.0; TeX Live: LPPL and other free licences; Ipopt:
  Eclipse Public License 2.0, with the MUMPS solver, CeCILL-C; their
  sources are at <https://sources.debian.org/>). Julia
  (<https://julialang.org/>) and IJulia are under the MIT License; JuMP
  under the Mozilla Public License 2.0; HiGHS and HiGHS.jl under the MIT
  License; Ipopt.jl and cyipopt under the Eclipse Public License 2.0.
  Jupyter, numpy, pandas, scipy, scikit-learn, scikit-image, statsmodels,
  seaborn, bokeh, altair, dask, numba, sympy, PyTables, Pyomo,
  jupyter-mcp-server and jupyter-collaboration: BSD licences; matplotlib:
  its PSF-based licence; psycopg (LGPL-3.0: its source is at
  <https://github.com/psycopg/psycopg>); pyarrow, OpenTelemetry and
  python-multipart (Apache-2.0); HiGHS, PuLP, SQLAlchemy, openpyxl, mcp,
  FastAPI and the rest (MIT, ISC or BSD).
- `jupyter-tensorflow-mnist`: Python is under the PSF License
  (<https://docs.python.org/3/license.html>), its official image under the
  MIT License, Debian's packages under their own free licences (tini: MIT;
  pandoc: GPL-2.0-or-later; TeX Live: LPPL and other free licences; their
  sources are at <https://sources.debian.org/>). Jupyter, numpy, pandas,
  scipy, scikit-learn, seaborn, Pyomo, jupyter-mcp-server and
  jupyter-collaboration: BSD 3-Clause; matplotlib: its PSF-based licence;
  TensorFlow, Keras, absl-py, flatbuffers, google-pasta, grpcio, ml-dtypes,
  namex, optree, pyarrow and OpenTelemetry (Apache-2.0); libclang
  (Apache-2.0 with LLVM exceptions); gast and astunparse (BSD); psycopg
  (LGPL-3.0: its source is at <https://github.com/psycopg/psycopg>);
  HiGHS, PuLP, mcp, FastAPI, opt-einsum, termcolor and the rest (MIT, ISC
  or BSD). The MNIST data:
  Yann LeCun and Corinna Cortes, under CC BY-SA 3.0
  (<https://creativecommons.org/licenses/by-sa/3.0/>), from TensorFlow's
  copy that Keras loads.
- `jupyter-uv-project-packages`: Python is under the PSF License
  (<https://docs.python.org/3/license.html>), its official image under the
  MIT License, Debian's packages under their own free licences (tini: MIT;
  their sources are at <https://sources.debian.org/>); GCC's OpenMP library
  (libgomp): GPL-3.0 with the GCC Runtime Library Exception. uv: Apache-2.0
  or MIT. Jupyter, jupyter-mcp-server and jupyter-collaboration: BSD
  3-Clause; mcp, FastAPI and the rest: MIT, ISC, BSD or Apache-2.0; certifi:
  MPL-2.0. The packages of a project come from PyPI onto the student's
  laptop, not with the image.
- `libreoffice-gotenberg-recalc`: Gotenberg is under the MIT License
  (<https://github.com/gotenberg/gotenberg/blob/main/LICENSE>), LibreOffice
  under the Mozilla Public License 2.0 (<https://www.libreoffice.org/about-us/licenses>),
  Debian's packages under their own free licences (their sources are at
  <https://sources.debian.org/>). kingo-office is kingo-pod's (MIT); its two
  macros are those of Anthropic's skills (<https://github.com/anthropics/skills>,
  Apache-2.0).
- `document-search-docling-qwen`: Python is under the PSF License
  (<https://docs.python.org/3/license.html>), its official image under the
  MIT License, Debian's packages under their own free licences (tini: MIT;
  their sources are at <https://sources.debian.org/>). Docling, llama.cpp,
  the MCP package, ONNX Runtime and most of the others: MIT; RapidOCR,
  transformers, accelerate and safetensors: Apache-2.0; PyTorch, numpy,
  scipy and pandas: BSD licences; pypdfium2: BSD-3-Clause and Apache-2.0;
  certifi: MPL-2.0. Inside packages: FFmpeg (opencv-python-headless) and
  GEOS (shapely), LGPL-2.1, their sources at
  <https://github.com/opencv/opencv-python> and <https://libgeos.org/>. The
  models: Qwen3-Embedding-0.6B
  (<https://huggingface.co/Qwen/Qwen3-Embedding-0.6B-GGUF>), Docling's layout
  model Heron (<https://huggingface.co/docling-project/docling-layout-heron>)
  and PaddleOCR's models from RapidOCR
  (<https://www.modelscope.cn/models/RapidAI/RapidOCR>): Apache-2.0; Docling's
  TableFormer (<https://huggingface.co/docling-project/docling-models>):
  CDLA-Permissive-2.0.
- `mailbox-postgres-sync`: see `mailbox-postgres-sync/README.md`: GPL-3.0-or-later programs (isync, notmuch,
  goimapnotify), whose sources are Alpine's recipes at
  <https://gitlab.alpinelinux.org/alpine/aports>.
