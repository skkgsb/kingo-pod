# kingo-pod: the images

An app of kingo-pod, such as n8n or Jupyter, runs in a container, and a
container starts from an image: one download that holds the program and
everything the program needs. This guide says, for every image kingo-pod
downloads, who makes it, what is in it and in which version, how it is
built, and how you can check all of this yourself.

> **Jump to:** [The images](#the-images) ·
> [The images kingo-pod builds](#the-images-kingo-pod-builds) ·
> [How an image is built](#how-an-image-is-built) ·
> [Check an image on your laptop](#check-an-image-on-your-laptop)

## The images

**kingo-pod downloads an image when a course or a project first needs
it.** [The guide for teachers](TEACHER-GUIDE.md#apps) says what each app is
for and how much room it takes on a laptop.

| App | Version of the image | Who makes the image |
|---|---|---|
| PostgreSQL, with every app | `pg16-trixie` | the pgvector project: [`pgvector/pgvector`](https://hub.docker.com/r/pgvector/pgvector) on Docker Hub |
| `n8n` | `2.47.7` | n8n: [`n8nio/n8n`](https://hub.docker.com/r/n8nio/n8n) on Docker Hub |
| `n8n`, the runner of its Code node | `2.47.7-kingo2` | kingo-pod: [The code runner of n8n](#the-code-runner-of-n8n) |
| `langflow` | `1.13.2-kingo2` | kingo-pod: [Langflow](#langflow) |
| `qdrant` | `v1.20.3` | Qdrant: [`qdrant/qdrant`](https://hub.docker.com/r/qdrant/qdrant) on Docker Hub |
| `cloudbeaver` | `26.3.0` | DBeaver: [`dbeaver/cloudbeaver`](https://hub.docker.com/r/dbeaver/cloudbeaver) on Docker Hub |
| `metabase` | `v0.64.10` | Metabase: [`metabase/metabase`](https://hub.docker.com/r/metabase/metabase) on Docker Hub |
| `jupyter` | `2026-12-08-kingo6` | kingo-pod: [Jupyter with Python and Julia](#jupyter-with-python-and-julia) |
| `jupyter`, variant `ml` | `2026-12-08-tf2.22.0-kingo6` | kingo-pod: [Jupyter with TensorFlow](#jupyter-with-tensorflow) |
| `jupyter`, variant `project-packages` | `2026-12-30-kingo2` | kingo-pod: [Jupyter with the packages of the project](#jupyter-with-the-packages-of-the-project) |
| `mail` | `1.0.0-kingo6` | kingo-pod: [The mail service](#the-mail-service) |
| `hermes` | `v1.0.4` | Nous Research: [`nousresearch/hermes-agent`](https://hub.docker.com/r/nousresearch/hermes-agent) on Docker Hub |
| LibreOffice for the agents | `9.14.0-kingo3` | kingo-pod: [LibreOffice for the agents](#libreoffice-for-the-agents) |
| The document search for the agents | `1.0.0` | kingo-pod: [The document search](#the-document-search) |

**Where the last column names the app's maker, the image comes
unchanged.** kingo-pod takes it as its maker publishes it on Docker Hub.
Its version is the maker's own: `2.47.7` is n8n 2.47.7. PostgreSQL's image
is the one of the pgvector project, which is PostgreSQL's official image
with the extension `vector`.

**kingo-pod builds the other images itself,** where the maker's image
lacks what a course needs, or where there is none.
[The next chapter](#the-images-kingo-pod-builds) says what is in each of
them. In the version of such an image, the part before `kingo` is the
version of the program in it, or a date where the image holds several
programs, and the number after `kingo` is kingo-pod's own count. A version
is only a name: after a small change, kingo-pod has built an image anew
under the version it had. Only the digest names one image exactly.

**kingo-pod downloads each image by its digest, never by its version
alone.** A digest is a checksum over the whole image, a long number after
`sha256:`. An image with one byte changed has another digest. The digests
are part of kingo-pod itself, in
[`internal/apps/apps.toml`](https://github.com/skkgsb/kingo-pod/blob/main/internal/apps/apps.toml),
LibreOffice's in
[`internal/apps/office.go`](https://github.com/skkgsb/kingo-pod/blob/main/internal/apps/office.go)
and the document search's in
[`internal/apps/search.go`](https://github.com/skkgsb/kingo-pod/blob/main/internal/apps/search.go).
So every laptop with the same kingo-pod runs the same images, and neither
kingo-pod nor the app's maker can put another image under a version's name
later.

**A new image comes only with a new kingo-pod,** which `kp update` brings.
A course names the versions of its apps in one line, `from`, and its apps
keep these versions until its teacher changes that line, as
[the guide for teachers](TEACHER-GUIDE.md#apps) says.

## The images kingo-pod builds

Each part below says what the image is for and what kingo-pod puts in it,
and has a table of its parts with their versions.

**The tables show the files as they are on the branch `main` now.** An
image on your laptop may be a build of earlier files: its label names the
commit it was built from, and
[the last chapter](#check-an-image-on-your-laptop) shows how to read it.

**Read a table from the top.** The first row is the image itself, with its
Dockerfile: the file that says step by step how the image is made. Then
comes the image it starts from. The rows with a version number are the
packages kingo-pod chose. These packages need others, and the row "every
Python package" links to the list of all of them, each with its version
and its checksum. A row that ends with "by its checksum" is a file the
build downloads and takes only if it has the checksum the Dockerfile
names. A row that says "for a step of the build" is a tool: the build
uses it to make a part of the image, and it does not go into the image.

### Langflow

**For the app `langflow`.** It is Langflow's own image, and on top of it
the packages that the flows of a course use in their components: ragas,
statsmodels, NeMo Guardrails and Langflow's component for Qdrant. ragas
needs scikit-network to make a test set, and scikit-network has no
finished package for Python 3.14, so the build compiles it from its
source. What Langflow's own image holds is in
[`base.txt`](https://github.com/skkgsb/kingo-pod/blob/main/images/langflow-ragas-guardrails-qdrant/base.txt).

| What | Version | Where it comes from |
|---|---|---|
| this image | `1.13.2-kingo2` | kingo-pod builds it from its [`Dockerfile`](https://github.com/skkgsb/kingo-pod/blob/main/images/langflow-ragas-guardrails-qdrant/Dockerfile); [its page on GitHub](https://github.com/skkgsb/kingo-pod/pkgs/container/kingo-pod-langflow-ragas-guardrails-qdrant) |
| the image `langflowai/langflow`, which this one starts from | `1.13.2` | Docker Hub, by its digest |
| `libgomp` | the newest on the day of the build | Red Hat's packages, with `microdnf` |
| `gcc-c++`, `python3.14-devel`, for a step of the build | the newest on the day of the build | Red Hat's packages, with `microdnf` |
| `ragas` | 0.4.4 | PyPI |
| `statsmodels` | 0.15.0 | PyPI |
| `nemoguardrails` | 0.24.1 | PyPI |
| `lfx-bundles[qdrant]` | 1.2.13 | PyPI |
| every Python package kingo-pod installs: these and the ones they need |  | [`requirements.txt`](https://github.com/skkgsb/kingo-pod/blob/main/images/langflow-ragas-guardrails-qdrant/requirements.txt), each with its checksum |
| `cython`, for a step of the build | 3.3.2 | PyPI, by its checksum in [`build.txt`](https://github.com/skkgsb/kingo-pod/blob/main/images/langflow-ragas-guardrails-qdrant/build.txt) |
| `scikit-network`, built from its source | 0.33.5 | PyPI, by its checksum |

### The code runner of n8n

**For the app `n8n`, beside n8n's own image.** The Code node of n8n runs
its code in a container of its own, which n8n calls a task runner.
kingo-pod takes n8n's image of the runners, in the version of n8n itself,
and adds Python packages for optimization and for data. The Code node may
import these packages and a few modules of Python itself, as
[`n8n-task-runners.json`](https://github.com/skkgsb/kingo-pod/blob/main/images/n8n-runners-highs-pyomo-pulp/n8n-task-runners.json)
lists them.

| What | Version | Where it comes from |
|---|---|---|
| this image | `2.47.7-kingo2` | kingo-pod builds it from its [`Dockerfile`](https://github.com/skkgsb/kingo-pod/blob/main/images/n8n-runners-highs-pyomo-pulp/Dockerfile); [its page on GitHub](https://github.com/skkgsb/kingo-pod/pkgs/container/kingo-pod-n8n-runners-highs-pyomo-pulp) |
| the image `n8nio/runners`, which this one starts from | `2.47.7` | Docker Hub, by its digest |
| `numpy` | 2.5.5 | PyPI |
| `pandas` | 3.1.2 | PyPI |
| `scipy` | 1.18.1 | PyPI |
| `highspy` | 1.16.1 | PyPI |
| `pyomo` | 6.11.0 | PyPI |
| `pulp` | 4.3.1 | PyPI |
| every Python package kingo-pod installs: these and the ones they need |  | [`requirements.txt`](https://github.com/skkgsb/kingo-pod/blob/main/images/n8n-runners-highs-pyomo-pulp/requirements.txt), each with its checksum |

### Jupyter with Python and Julia

**For the app `jupyter`.** It starts from Python's official image.
kingo-pod adds JupyterLab, the packages for data that Jupyter's own image
`scipy-notebook` has, solvers for optimization with Pyomo and PuLP, and
Julia with JuMP. `jupyter-mcp-server` lets the agents work in the
notebooks. kingo-pod changes that package after it is installed, and
[`patch-mcp.py`](https://github.com/skkgsb/kingo-pod/blob/main/images/shared/patch-mcp.py)
says where and why.

| What | Version | Where it comes from |
|---|---|---|
| this image | `2026-12-08-kingo6` | kingo-pod builds it from its [`Dockerfile`](https://github.com/skkgsb/kingo-pod/blob/main/images/jupyter-python-julia-jump-ipopt/Dockerfile); [its page on GitHub](https://github.com/skkgsb/kingo-pod/pkgs/container/kingo-pod-jupyter-python-julia-jump-ipopt) |
| the image `python`, which this one starts from | `3.14-slim-trixie` | Docker Hub, by its digest |
| the image `ghcr.io/astral-sh/uv`, for a step of the build | `0.13.13` | GitHub's registry, by its digest |
| `tini`, `tzdata`, `coinor-ipopt`, `git`, `less`, `nano`, `unzip`, `pandoc`, `texlive-xetex`, `texlive-fonts-recommended`, `texlive-plain-generic` | the newest on the day of the build | Debian's packages, with `apt-get` |
| `gcc`, `pkg-config`, `coinor-libipopt-dev`, for a step of the build | the newest on the day of the build | Debian's packages, with `apt-get` |
| `jupyterlab` | 4.6.6 | PyPI |
| `notebook` | 7.6.5 | PyPI |
| `ipykernel` | 7.4.0 | PyPI |
| `altair` | 6.3.0 | PyPI |
| `beautifulsoup4` | 4.15.0 | PyPI |
| `bokeh` | 3.10.2 | PyPI |
| `bottleneck` | 1.6.1 | PyPI |
| `cloudpickle` | 3.1.3 | PyPI |
| `cython` | 3.3.2 | PyPI |
| `dask` | 2026.11.0 | PyPI |
| `distributed` | 2026.11.0 | PyPI |
| `lz4` | 4.4.5 | PyPI |
| `cytoolz` | 1.2.0 | PyPI |
| `tqdm` | 4.70.1 | PyPI |
| `dill` | 0.4.1 | PyPI |
| `h5py` | 3.16.0 | PyPI |
| `ipympl` | 0.10.0 | PyPI |
| `ipywidgets` | 8.1.9 | PyPI |
| `jupyterlab-git` | 0.55.0 | PyPI |
| `matplotlib` | 3.11.2 | PyPI |
| `numba` | 0.68.1 | PyPI |
| `numexpr` | 2.14.2 | PyPI |
| `openpyxl` | 3.1.5 | PyPI |
| `pandas` | 3.1.2 | PyPI |
| `patsy` | 1.0.3 | PyPI |
| `protobuf` | 7.35.1 | PyPI |
| `tables` | 3.11.1 | PyPI |
| `scikit-image` | 0.26.0 | PyPI |
| `scikit-learn` | 1.9.1 | PyPI |
| `scipy` | 1.18.1 | PyPI |
| `seaborn` | 0.13.2 | PyPI |
| `sqlalchemy` | 2.1.9 | PyPI |
| `statsmodels` | 0.15.0 | PyPI |
| `sympy` | 1.14.0 | PyPI |
| `widgetsnbextension` | 4.0.16 | PyPI |
| `xlrd` | 2.0.2 | PyPI |
| `pyomo` | 6.11.0 | PyPI |
| `highspy` | 1.16.1 | PyPI |
| `pulp` | 4.3.1 | PyPI |
| `psycopg[binary]` | 3.3.9 | PyPI |
| `jupyter-collaboration` | 5.0.4 | PyPI |
| `jupyter-mcp-server` | 2.2.6 | PyPI |
| `pip` | 26.3 | PyPI |
| `setuptools` | 84.2.1 | PyPI |
| every Python package kingo-pod installs: these and the ones they need |  | [`uv.lock`](https://github.com/skkgsb/kingo-pod/blob/main/images/jupyter-python-julia-jump-ipopt/uv.lock), each with its checksum |
| `cyipopt`, built from its source | 1.7.0 | PyPI, by its checksum |
| Julia | 1.12.4 | `julialang.org`, by its checksum |
| `HiGHS`, for Julia | 1.28.1 | Julia's registry of packages |
| `IJulia`, for Julia | 1.34.5 | Julia's registry of packages |
| `Ipopt`, for Julia | 1.17.0 | Julia's registry of packages |
| `JuMP`, for Julia | 1.32.1 | Julia's registry of packages |
| every Julia package kingo-pod installs: these and the ones they need |  | [`Manifest.toml`](https://github.com/skkgsb/kingo-pod/blob/main/images/jupyter-python-julia-jump-ipopt/Manifest.toml), each with its checksum |

### Jupyter with TensorFlow

**For the app `jupyter` in its variant `ml`.** It starts from Python's
official image too, and holds JupyterLab, TensorFlow with Keras, and the
MNIST pictures of handwritten digits, so that a first neural network
trains without the internet. It has no Julia. `jupyter-mcp-server` is
changed as in the image above.

| What | Version | Where it comes from |
|---|---|---|
| this image | `2026-12-08-tf2.22.0-kingo6` | kingo-pod builds it from its [`Dockerfile`](https://github.com/skkgsb/kingo-pod/blob/main/images/jupyter-tensorflow-mnist/Dockerfile); [its page on GitHub](https://github.com/skkgsb/kingo-pod/pkgs/container/kingo-pod-jupyter-tensorflow-mnist) |
| the image `python`, which this one starts from | `3.14-slim-trixie` | Docker Hub, by its digest |
| the image `ghcr.io/astral-sh/uv`, for a step of the build | `0.13.13` | GitHub's registry, by its digest |
| `tini`, `tzdata`, `pandoc`, `texlive-xetex`, `texlive-fonts-recommended`, `texlive-plain-generic` | the newest on the day of the build | Debian's packages, with `apt-get` |
| `jupyterlab` | 4.6.6 | PyPI |
| `ipykernel` | 7.4.0 | PyPI |
| `ipywidgets` | 8.1.9 | PyPI |
| `jupyter-collaboration` | 5.0.4 | PyPI |
| `jupyter-mcp-server` | 2.2.6 | PyPI |
| `tensorflow-cpu`, for Intel and AMD processors | 2.22.0 | PyPI |
| `tensorflow`, for ARM processors | 2.22.0 | PyPI |
| `numpy` | 2.5.5 | PyPI |
| `pandas` | 3.1.2 | PyPI |
| `matplotlib` | 3.11.2 | PyPI |
| `seaborn` | 0.13.2 | PyPI |
| `scikit-learn` | 1.9.1 | PyPI |
| `scipy` | 1.18.1 | PyPI |
| `highspy` | 1.16.1 | PyPI |
| `pulp` | 4.3.1 | PyPI |
| `pyomo` | 6.11.0 | PyPI |
| `psycopg[binary]` | 3.3.9 | PyPI |
| `pip` | 26.3 | PyPI |
| every Python package kingo-pod installs: these and the ones they need |  | [`uv.lock`](https://github.com/skkgsb/kingo-pod/blob/main/images/jupyter-tensorflow-mnist/uv.lock), each with its checksum |
| `mnist.npz` |  | `storage.googleapis.com/tensorflow/tf-keras-datasets`, by its checksum |

### Jupyter with the packages of the project

**For the app `jupyter` in its variant `project-packages`, and for Jupyter
in a project of your own.** The image holds JupyterLab,
`jupyter-mcp-server` (changed as above) and uv, and no package for data.
The notebooks take the packages that the project's own `pyproject.toml`
and `uv.lock` name. uv downloads those onto the laptop when the app
starts, so they are not part of the image, and this page cannot list
them: the project's `uv.lock` does.
[The image's README](https://github.com/skkgsb/kingo-pod/blob/main/images/jupyter-uv-project-packages/README.md)
says how this works, and
[the guide for teachers](TEACHER-GUIDE.md#a-course-with-python-notebooks)
how a course uses it.

| What | Version | Where it comes from |
|---|---|---|
| this image | `2026-12-30-kingo2` | kingo-pod builds it from its [`Dockerfile`](https://github.com/skkgsb/kingo-pod/blob/main/images/jupyter-uv-project-packages/Dockerfile); [its page on GitHub](https://github.com/skkgsb/kingo-pod/pkgs/container/kingo-pod-jupyter-uv-project-packages) |
| the image `python`, which this one starts from | `3.14-slim-trixie` | Docker Hub, by its digest |
| the image `ghcr.io/astral-sh/uv`, from which this one takes `/uv` and `/uvx` | `0.13.15` | GitHub's registry, by its digest |
| `tini`, `tzdata`, `libgomp1` | the newest on the day of the build | Debian's packages, with `apt-get` |
| `jupyterlab` | 4.6.6 | PyPI |
| `ipykernel` | 7.4.0 | PyPI |
| `jupyter-collaboration` | 5.0.4 | PyPI |
| `jupyter-mcp-server` | 2.2.6 | PyPI |
| `jupyter-server-nbmodel` | 0.2.10 | PyPI |
| `ipywidgets` | 8.1.9 | PyPI |
| every Python package kingo-pod installs: these and the ones they need |  | [`uv.lock`](https://github.com/skkgsb/kingo-pod/blob/main/images/jupyter-uv-project-packages/uv.lock), each with its checksum |

### The mail service

**For the app `mail`.** It is a program of kingo-pod's own,
[`mailcontainer`](https://github.com/skkgsb/kingo-pod/tree/main/images/mailbox-postgres-sync/mailcontainer),
which keeps one mailbox in step with tables in PostgreSQL. It runs on
Alpine with Python and three mail programs: mbsync (the package `isync`),
notmuch and goimapnotify. Alpine's packages have no version in the
Dockerfile, so the image lists the versions it got in a file of its own,
`/opt/kingo-packages.txt`.
[The image's README](https://github.com/skkgsb/kingo-pod/blob/main/images/mailbox-postgres-sync/README.md)
says what the service does and what it never does.

| What | Version | Where it comes from |
|---|---|---|
| this image | `1.0.0-kingo6` | kingo-pod builds it from its [`Dockerfile`](https://github.com/skkgsb/kingo-pod/blob/main/images/mailbox-postgres-sync/Dockerfile); [its page on GitHub](https://github.com/skkgsb/kingo-pod/pkgs/container/kingo-pod-mailbox-postgres-sync) |
| the image `alpine`, which this one starts from | `3.24` | Docker Hub, by its digest |
| `isync`, `notmuch`, `goimapnotify`, `python3`, `py3-psycopg`, `libpq`, `tini`, `ca-certificates`, `tzdata` | the newest on the day of the build | Alpine's packages, with `apk` |

### LibreOffice for the agents

**Not an app of a course: a project gets it with
`kp projects libreoffice on`, or with a line in the course.** It is
Gotenberg's image, which holds LibreOffice behind a small web service that
makes PDFs. kingo-pod adds one program of its own,
[kingo-office](https://github.com/skkgsb/kingo-pod/tree/main/images/libreoffice-gotenberg-recalc/server),
which recalculates a workbook, accepts the tracked changes of a document,
and turns a file into docx, pptx or xlsx. The build compiles it with Go's
image, and only the finished program goes into the image.

| What | Version | Where it comes from |
|---|---|---|
| this image | `9.14.0-kingo3` | kingo-pod builds it from its [`Dockerfile`](https://github.com/skkgsb/kingo-pod/blob/main/images/libreoffice-gotenberg-recalc/Dockerfile); [its page on GitHub](https://github.com/skkgsb/kingo-pod/pkgs/container/kingo-pod-libreoffice-gotenberg-recalc) |
| the image `gotenberg/gotenberg`, which this one starts from | `9.14.0-libreoffice` | Docker Hub, by its digest |
| the image `golang`, for a step of the build | `1.27.4-trixie` | Docker Hub, by its digest |

### The document search

**The agents of a project search your documents with it,** once you turn
the search on with `kp projects search on`, or a course does for its
project. One container searches for every project on the laptop. Docling
with RapidOCR reads the documents of a folder, the model Qwen3-Embedding
with llama.cpp and SQLite find the page that answers a question, and a
small server of kingo-pod's own,
[`search`](https://github.com/skkgsb/kingo-pod/tree/main/images/document-search-docling-qwen/search),
lets an agent search and read. Every model is in the image, so the
container needs no way to the internet.
[The image's README](https://github.com/skkgsb/kingo-pod/blob/main/images/document-search-docling-qwen/README.md)
says more.

| What | Version | Where it comes from |
|---|---|---|
| this image | `1.0.0` | kingo-pod builds it from its [`Dockerfile`](https://github.com/skkgsb/kingo-pod/blob/main/images/document-search-docling-qwen/Dockerfile); [its page on GitHub](https://github.com/skkgsb/kingo-pod/pkgs/container/kingo-pod-document-search-docling-qwen) |
| the image `python`, which this one starts from | `3.14-slim-trixie` | Docker Hub, by its digest |
| the image `ghcr.io/astral-sh/uv`, for a step of the build | `0.13.13` | GitHub's registry, by its digest |
| `tini`, `libgomp1` | the newest on the day of the build | Debian's packages, with `apt-get` |
| `docling-slim[convert-core,format-pdf,format-office,format-html,models-local]` | 2.159.0 | PyPI |
| `rapidocr` | 3.10.1 | PyPI |
| `onnxruntime` | 1.32.0 | PyPI |
| `pandas` | 3.1.2 | PyPI |
| `mcp` | 2.3.0 | PyPI |
| `numpy` | 2.5.5 | PyPI |
| `torch` | 2.15.0+cpu | `download.pytorch.org/whl/cpu` |
| `torchvision` | 0.29.2+cpu | `download.pytorch.org/whl/cpu` |
| every Python package kingo-pod installs: these and the ones they need |  | [`uv.lock`](https://github.com/skkgsb/kingo-pod/blob/main/images/document-search-docling-qwen/uv.lock), each with its checksum |
| `llama-b13368-bin-ubuntu-x64.tar.gz`, `llama-b13368-bin-ubuntu-arm64.tar.gz` | `b13368` | `github.com/ggml-org/llama.cpp`, by its checksum |
| `Qwen3-Embedding-0.6B-Q8_0.gguf` | the commit `370f27d7550e` | `huggingface.co/Qwen/Qwen3-Embedding-0.6B-GGUF`, by its checksum |
| `model.safetensors`, `config.json`, `preprocessor_config.json` | the commit `8f39ad3c0b4c` | `huggingface.co/docling-project/docling-layout-heron`, by its checksum |
| `tableformer_accurate.safetensors`, `tm_config.json` | the commit `fc0f2d45e221` | `huggingface.co/docling-project/docling-models`, by its checksum |
| `ch_PP-OCRv5_det_mobile.onnx`, `korean_PP-OCRv5_rec_mobile.onnx`, `ch_ppocr_mobile_v2.0_cls_mobile.onnx` | `v3.10.0` | `modelscope.cn/models/RapidAI/RapidOCR`, by its checksum |

## How an image is built

**GitHub builds every image of kingo-pod's from the files of its public
repository.** The workflow
[`kingo2-images.yml`](https://github.com/skkgsb/kingo-pod/blob/main/.github/workflows/kingo2-images.yml)
runs on GitHub's computers when a change to
[`images/`](https://github.com/skkgsb/kingo-pod/tree/main/images) reaches
the branch `main`. Nobody builds an image on a laptop and uploads it. Each
image is built twice, as `amd64` for Intel and AMD processors and as
`arm64` for ARM processors, and one digest stands for the two: Podman
takes the one for your laptop.

**What goes into an image is fixed before the build, by checksums:**

- the image it starts from, by the digest in the Dockerfile's `FROM` line;
- each Python package, by its version and checksum in the lock (`uv.lock`
  or `requirements.txt`), and each Julia package by `Manifest.toml`: the
  build takes no package with another checksum;
- each file the build downloads, such as Julia, a model or the MNIST
  pictures, by a checksum in the Dockerfile.

**One thing is not fixed before the build: the packages of the image's
operating system.** These are Debian's, Alpine's or Red Hat's packages, in
the rows that say "the newest on the day of the build". The build takes
them by name, for the image itself and for a step that compiles a package
from its source. Once the image is built, its digest fixes them too.

**A build checks what it made.** Most Dockerfiles end with a check inside
the new image: a solver solves a small problem, every chosen package
loads, the mail service passes its tests. If the check fails, the build
stops and nothing is published. The Jupyter image with the packages of the
project and the document search have a larger test each, which starts the
container and uses it:
[`whole.py` for Jupyter](https://github.com/skkgsb/kingo-pod/blob/main/images/jupyter-uv-project-packages/tests/whole.py)
and
[`whole.py` for the search](https://github.com/skkgsb/kingo-pod/blob/main/images/document-search-docling-qwen/tests/whole.py).
They run on the side branch of a change, before it reaches `main`.

**Each image says where it comes from,** in two labels the build writes
into it. `org.opencontainers.image.source` is the address of the
repository, and `org.opencontainers.image.revision` is the commit that
last changed the image's files.

**Then the digest goes into kingo-pod,** in a commit of its own. Before a
release, kingo-pod's tests start the apps with exactly these images, on
GitHub's computers.

**Licences.** The images hold other people's programs under their own
licences.
[`images/README.md`](https://github.com/skkgsb/kingo-pod/blob/main/images/README.md#licences)
names them for each image.

## Check an image on your laptop

**List the images on your laptop** with this line in the terminal:

```sh
podman images --format '{{.RepoDigests}}'
```

Each line is one image, by its name and its digest. A line may show two
digests for one image: the one that stands for both kinds of processors,
and the one for your laptop's processor. These are the images of this
page, each with the digest that stands for both:

```text
docker.io/pgvector/pgvector@sha256:c28c0b700f3f1b5eec14082b31ad6e7c8a566d14386323609c615315e7c0ffc8
docker.io/n8nio/n8n@sha256:b4b90747b81fcda7e76550c0d3aa7f0f64917a1e9573cff40d6834eaf2e0f8ea
ghcr.io/skkgsb/kingo-pod-n8n-runners-highs-pyomo-pulp@sha256:ad151e3d923f9ed6b03f0f39448128ea7cd8a2bbb2997d6a179c5b8f0962baa9
ghcr.io/skkgsb/kingo-pod-langflow-ragas-guardrails-qdrant@sha256:7151491f38debda85ba9cfbdb47e6524ccc732e9a4985ee3a7b955956c3a3257
docker.io/qdrant/qdrant@sha256:688a2aad51c5d5321b475f797ba54d706c712988b80a20d4a56bc70b321f3649
docker.io/dbeaver/cloudbeaver@sha256:a5a7db2e9c0b7c657a148d97af1db8391f741124759278d8602f8ba4f4b636a0
docker.io/metabase/metabase@sha256:7ec36e06187071aae517c76cdb64598d907c655772aa5fd5bf39aa204b1abd54
ghcr.io/skkgsb/kingo-pod-jupyter-python-julia-jump-ipopt@sha256:521170a5edf25a25cb386cf49a3c52a55e6982ade741fb6c830ff804ce1ba980
ghcr.io/skkgsb/kingo-pod-jupyter-tensorflow-mnist@sha256:aa140f0237e2b38773d376b5d8f828ecaeaff780f84155e52eafa83b6eabbfc7
ghcr.io/skkgsb/kingo-pod-jupyter-uv-project-packages@sha256:97f8fc72645835bf1e00b58adbfe0d57b18c793e04ef0628f464af0007e3a5a6
ghcr.io/skkgsb/kingo-pod-mailbox-postgres-sync@sha256:84419ecb1af0001cc2a2dde4e19d717b27afdc44a88e3fa27ed0f9b9845aa604
docker.io/nousresearch/hermes-agent@sha256:d4d5a7ccb8970eb225a094b96e310c3ab72f7ce271d79e9c54e91b5e7bf2bd7b
ghcr.io/skkgsb/kingo-pod-libreoffice-gotenberg-recalc@sha256:3d19ce7e202df698414cd086e0e2d5970c8c0a008c0bdb48ec1ea13c2447a565
ghcr.io/skkgsb/kingo-pod-document-search-docling-qwen@sha256:b8c73c0152e6250a46e311858b4beaaaf32c15ccb6abfc5250ea56453d9fbf5c
```

**An image of kingo-pod's on your laptop that is not in this list** comes
from another version of kingo-pod: this page shows kingo-pod's newest
state on GitHub, which may be ahead of the version on your laptop.
`kp --version` shows yours. Its list is the file `apps.toml` at that
version: for kingo-pod 2.0.0-rc.37, it is
`https://github.com/skkgsb/kingo-pod/blob/v2.0.0-rc.37/internal/apps/apps.toml`.

**See which commit built each image:**

```sh
podman images --format '{{.Repository}} {{index .Labels "org.opencontainers.image.revision"}}'
```

After the name of an image that kingo-pod builds comes a commit of
kingo-pod's repository. Put it after
`https://github.com/skkgsb/kingo-pod/commit/` in your browser, and GitHub
shows that commit: the last change to the image's files before the build.
An image of another maker shows that maker's commit, or nothing.
