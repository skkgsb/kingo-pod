# The document search for kingo-pod's agents (plan of 28 Dec 2026, part A):
# Docling reads the documents of a folder, llama.cpp with Qwen3-Embedding
# turns each page into vectors, SQLite keeps them beside the words, and a
# small server (search/) lets an agent search and read over MCP. One
# container serves the whole laptop; README.md says how.
#
# Every model is in the image, so that the container needs no way to the
# internet: kp gives it none. No CUDA: a variant with it comes later.
FROM ghcr.io/astral-sh/uv:0.13.13@sha256:b22461f453ec935bce4a4c3f81f6a0b108868936a28d19ba268187a561bb27af AS uv

# The packages into /opt/venv, each by version and hash (uv.lock).
FROM python:3.14-slim-trixie@sha256:f57c4c23b985d95deea5bc5249e2f9c8a512b4cc9d5d3fd31900cbd2f5f0a604 AS venv
COPY --from=uv /uv /usr/local/bin/uv
ENV UV_PROJECT_ENVIRONMENT=/opt/venv UV_PYTHON=/usr/local/bin/python3.14 \
    UV_PYTHON_DOWNLOADS=never UV_COMPILE_BYTECODE=1 UV_LINK_MODE=copy UV_NO_CACHE=1
COPY pyproject.toml uv.lock /tmp/kingo/
RUN cd /tmp/kingo \
 && uv sync --locked --no-install-project \
 && uv pip check --python /opt/venv/bin/python

# llama.cpp v1.2.0 (its build b13368), as its makers build it for Ubuntu:
# llama-server and its libraries, one for each kind of processor. Their own
# container image needs a newer glibc than Debian 13 has.
FROM scratch AS llama-amd64
ADD --checksum=sha256:20bc773e5520fd593df1cd7f51d9845f4b7e565296fbda940db739727358ba83 \
    https://github.com/ggml-org/llama.cpp/releases/download/b13368/llama-b13368-bin-ubuntu-x64.tar.gz /llama.tar.gz
FROM scratch AS llama-arm64
ADD --checksum=sha256:d8d87879ea308f4f3e6bfcd2ed2b913e39da20d1da890958607be6aa51494580 \
    https://github.com/ggml-org/llama.cpp/releases/download/b13368/llama-b13368-bin-ubuntu-arm64.tar.gz /llama.tar.gz
ARG TARGETARCH
FROM llama-${TARGETARCH} AS llama-packed
FROM python:3.14-slim-trixie@sha256:f57c4c23b985d95deea5bc5249e2f9c8a512b4cc9d5d3fd31900cbd2f5f0a604 AS llama
COPY --from=llama-packed /llama.tar.gz /tmp/
RUN mkdir -p /tmp/all /opt/llama && tar -xzf /tmp/llama.tar.gz -C /tmp/all --strip-components=1 \
 && cd /tmp/all && cp -a LICENSE* llama-server libllama-server-impl.so libllama-common.so* libllama.so* libmtmd.so* libggml*.so* /opt/llama/

FROM python:3.14-slim-trixie@sha256:f57c4c23b985d95deea5bc5249e2f9c8a512b4cc9d5d3fd31900cbd2f5f0a604
LABEL org.opencontainers.image.description="The document search for kingo-pod's agents: Docling and RapidOCR read PDF, Word, PowerPoint, Excel, pictures and scans, Qwen3-Embedding and SQLite find the page, over MCP."
RUN apt-get update \
 && apt-get install -y --no-install-recommends tini libgomp1 \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /models/rapidocr /models/docling/docling-project--docling-layout-heron \
      /models/docling/docling-project--docling-models/model_artifacts/tableformer/accurate

# The models, each file by its hash, before the packages: they change least.
# Their folders are made above: BuildKit gives a folder that ADD makes the
# mode of --chmod, and root without a capability (kp's run line) cannot open
# one of 644.
# Qwen3-Embedding 0.6B (Apache-2.0) for the vectors
ADD --checksum=sha256:06507c7b42688469c4e7298b0a1e16deff06caf291cf0a5b278c308249c3e439 --chmod=644 \
    https://huggingface.co/Qwen/Qwen3-Embedding-0.6B-GGUF/resolve/370f27d7550e0def9b39c1f16d3fbaa13aa67728/Qwen3-Embedding-0.6B-Q8_0.gguf /models/
# Docling: Heron for a page's layout (Apache-2.0), TableFormer for its
# tables (CDLA-Permissive-2.0)
ADD --checksum=sha256:00333a43451945aaf89db8ca9c0a17e75d1537c17db60fdb91aa95f4c7929e0c --chmod=644 \
    https://huggingface.co/docling-project/docling-layout-heron/resolve/8f39ad3c0b4c58e9c2d2c84a38465abf757272d8/model.safetensors /models/docling/docling-project--docling-layout-heron/
ADD --checksum=sha256:fdea30805ce2f5666b147fca941dcdd27ad468e27d6ed21902207d3da056a97d --chmod=644 \
    https://huggingface.co/docling-project/docling-layout-heron/resolve/8f39ad3c0b4c58e9c2d2c84a38465abf757272d8/config.json /models/docling/docling-project--docling-layout-heron/
ADD --checksum=sha256:cd38cd59999e7a95d68e487fbe5132df3d4e5c32a0836add57e6126ba0c4eaf1 --chmod=644 \
    https://huggingface.co/docling-project/docling-layout-heron/resolve/8f39ad3c0b4c58e9c2d2c84a38465abf757272d8/preprocessor_config.json /models/docling/docling-project--docling-layout-heron/
ADD --checksum=sha256:2a7d6c924b3cd12fb99a09280ca9c33a89c5d60b93253617d2e088c1a40374d9 --chmod=644 \
    https://huggingface.co/docling-project/docling-models/resolve/fc0f2d45e2218ea24bce5045f58a389aed16dc23/model_artifacts/tableformer/accurate/tableformer_accurate.safetensors /models/docling/docling-project--docling-models/model_artifacts/tableformer/accurate/
ADD --checksum=sha256:984e122ceb8ccf84d84c9d2882f6f2302a44b4f1e577babd6289892c36f3cffd --chmod=644 \
    https://huggingface.co/docling-project/docling-models/resolve/fc0f2d45e2218ea24bce5045f58a389aed16dc23/model_artifacts/tableformer/accurate/tm_config.json /models/docling/docling-project--docling-models/model_artifacts/tableformer/accurate/
# RapidOCR: PaddleOCR's models for scans, Korean with Latin (Apache-2.0)
ADD --checksum=sha256:4d97c44a20d30a81aad087d6a396b08f786c4635742afc391f6621f5c6ae78ae --chmod=644 \
    https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/onnx/PP-OCRv5/det/ch_PP-OCRv5_det_mobile.onnx /models/rapidocr/
ADD --checksum=sha256:cd6e2ea50f6943ca7271eb8c56a877a5a90720b7047fe9c41a2e541a25773c9b --chmod=644 \
    https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/onnx/PP-OCRv5/rec/korean_PP-OCRv5_rec_mobile.onnx /models/rapidocr/
# for upside-down lines: the reader does not ask it, but RapidOCR loads it
ADD --checksum=sha256:e47acedf663230f8863ff1ab0e64dd2d82b838fceb5957146dab185a89d6215c --chmod=644 \
    https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/onnx/PP-OCRv4/cls/ch_ppocr_mobile_v2.0_cls_mobile.onnx /models/rapidocr/

COPY --link --from=llama /opt/llama /opt/llama
COPY --link --from=venv /opt/venv /opt/venv
ENV PATH=/opt/venv/bin:$PATH VIRTUAL_ENV=/opt/venv PYTHONUNBUFFERED=1 HF_HUB_OFFLINE=1 TQDM_DISABLE=1 HOME=/tmp

COPY search /opt/kingo/search
WORKDIR /opt/kingo
# the checks without the models: a build with a failing one ships nothing
RUN --mount=type=bind,source=tests,target=/mnt/kingo \
    PYTHONPATH=/opt/kingo PYTHONDONTWRITEBYTECODE=1 python /mnt/kingo/test_search.py
# Root in this container is the student outside (Podman without root), who
# may read the folders; kp's run line takes every capability away.
EXPOSE 8080
ENTRYPOINT ["tini", "-g", "--"]
CMD ["python", "-m", "search.server"]
