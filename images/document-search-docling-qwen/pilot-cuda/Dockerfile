# A trial, for one measurement (31 Dec 2026): the published image of the
# document search with Nvidia's packages in place of those without CUDA. The
# models and the server are the same. Nothing publishes it.
FROM ghcr.io/astral-sh/uv:0.13.13@sha256:b22461f453ec935bce4a4c3f81f6a0b108868936a28d19ba268187a561bb27af AS uv
FROM ghcr.io/skkgsb/kingo-pod-document-search-docling-qwen@sha256:b8c73c0152e6250a46e311858b4beaaaf32c15ccb6abfc5250ea56453d9fbf5c AS llama
COPY get.py /tmp/get.py
RUN mkdir -p /tmp/all /opt/cuda && python /tmp/get.py \
 && find /tmp/all \( -name 'llama-server' -o -name '*.so' -o -name '*.so.*' \) -exec cp -a {} /opt/cuda/ \; \
 && ls -l /opt/cuda

FROM ghcr.io/skkgsb/kingo-pod-document-search-docling-qwen@sha256:b8c73c0152e6250a46e311858b4beaaaf32c15ccb6abfc5250ea56453d9fbf5c
COPY --from=uv /uv /usr/local/bin/uv
COPY requirements.txt /tmp/requirements.txt
RUN export UV_NO_CACHE=1 UV_LINK_MODE=copy \
 && uv pip uninstall --python /opt/venv/bin/python onnxruntime torch torchvision \
 && uv pip install --python /opt/venv/bin/python --no-deps --require-hashes --index-strategy unsafe-best-match \
      --extra-index-url https://download.pytorch.org/whl/cu132 -r /tmp/requirements.txt \
 && rm -r /opt/llama
COPY --from=llama /opt/cuda /opt/llama
# With CUDA the reader takes more memory: at 2 GB it would start anew after
# each piece. The size of a batch can be set for the measurement.
RUN sed -i 's/^MEMORY = 2 << 30/MEMORY = 8 << 30/; s/^    options.do_ocr = True.*/&\n    options.layout_batch_size = options.ocr_batch_size = int(os.environ.get("BATCH", "4"))/' /opt/kingo/search/reader.py \
 && grep -q '^MEMORY = 8 << 30' /opt/kingo/search/reader.py && grep -q 'layout_batch_size = options' /opt/kingo/search/reader.py
