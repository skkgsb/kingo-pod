# Jupyter with the packages of the project (plan of 30 Dec 2026, part J1;
# Frank: "bau das kleine Jupyter-Image"): Jupyter, jupyter-mcp and uv, and
# no package for data. The kernel takes those from the project's
# pyproject.toml and uv.lock, the list the agent's uv keeps, so that a
# notebook and the agent have the same packages, and a course needs no
# image of its own. README.md says how it works.
#
# The build needs the build context "shared" (images/shared, for the patch
# of jupyter-mcp): docker buildx build --build-context shared=images/shared
# images/jupyter-uv-project-packages
FROM ghcr.io/astral-sh/uv:0.13.15@sha256:9e1afff0fa28872489c48436636abdb8b81f1a7cb4ad2052e73cb28b834f0027 AS uv

# Jupyter's own packages into /opt/venv, each by version and hash
# (uv.lock), no resolving; then pip check, with nothing excused.
FROM python:3.14-slim-trixie@sha256:f57c4c23b985d95deea5bc5249e2f9c8a512b4cc9d5d3fd31900cbd2f5f0a604 AS venv
COPY --from=uv /uv /usr/local/bin/uv
ENV UV_PROJECT_ENVIRONMENT=/opt/venv UV_PYTHON=/usr/local/bin/python3.14 \
    UV_PYTHON_DOWNLOADS=never UV_COMPILE_BYTECODE=1 UV_LINK_MODE=copy UV_NO_CACHE=1
COPY pyproject.toml uv.lock /tmp/kingo/
RUN --mount=type=bind,from=shared,source=patch-mcp.py,target=/mnt/kingo/patch-mcp.py \
    cd /tmp/kingo \
 && uv sync --locked --no-install-project \
 && uv pip check --python /opt/venv/bin/python \
 && /opt/venv/bin/python /mnt/kingo/patch-mcp.py

FROM python:3.14-slim-trixie@sha256:f57c4c23b985d95deea5bc5249e2f9c8a512b4cc9d5d3fd31900cbd2f5f0a604

# tini as the first process (Jupyter's kernels are its children), time
# zones for TZ, and GCC's OpenMP library, which LightGBM's package looks for
# in the system.
RUN apt-get update \
 && apt-get install -y --no-install-recommends tini tzdata libgomp1 \
 && rm -rf /var/lib/apt/lists/*

# jovyan, 1000:100, as in Jupyter's official images: kingo-pod maps the
# student to it (App.KeepID). Its home folder is the app's volume, so that
# the packages, uv's cache and Pythons, Jupyter's settings and what packages
# download there (Keras, NLTK, Hugging Face) stay when the container is made
# anew. The project comes into it at project/, read only, and
# project/notebooks/ writable.
RUN useradd --create-home --uid 1000 --gid 100 --shell /bin/bash jovyan \
 && install -d -o 1000 -g 100 /home/jovyan/project /home/jovyan/project/notebooks

COPY --link --from=uv /uv /uvx /usr/local/bin/
# root's: a notebook does not change Jupyter itself. --link: a layer of its
# own, the same whatever changed before it.
COPY --link --from=venv /opt/venv /opt/venv
COPY --chmod=755 packages kernel /opt/kingo/
COPY startup.py /etc/ipython/startup/kingo.py
COPY kernel.json /opt/venv/share/jupyter/kernels/python3/kernel.json
COPY jupyter_server_config.json /opt/venv/etc/jupyter/jupyter_server_config.json

# UV_PROJECT_ENVIRONMENT: the project's own .venv is the laptop's, for
# another system. VIRTUAL_ENV and PATH: %pip, !uv pip and Jupyter's terminal
# take the notebooks' Python too. JUPYTER_PATH: Jupyter's kernel first, then
# what packages of the project bring for the browser (ipympl's charts).
ENV HOME=/home/jovyan SHELL=/bin/bash \
    UV_PROJECT_ENVIRONMENT=/home/jovyan/.venv VIRTUAL_ENV=/home/jovyan/.venv \
    PATH=/home/jovyan/.venv/bin:/opt/venv/bin:$PATH JUPYTER_PATH=/opt/venv/share/jupyter:/home/jovyan/.venv/share/jupyter
USER 1000:100
WORKDIR /home/jovyan

# The build fails here, not in a student's notebook, when jupyter-mcp is not
# in Jupyter or not patched, or Jupyter would start another kernel.
RUN jupyter server extension list 2>&1 | tee /tmp/kingo-extensions.txt \
 && grep -q 'jupyter_mcp_server.*enabled' /tmp/kingo-extensions.txt \
 && /opt/venv/bin/python -c 'import jupyter_mcp_server.utils as u; assert u._kingo_ready.__name__ in u.execute_code_local.__code__.co_names' \
 && /opt/venv/bin/python -c 'import jupyter_mcp_server.jupyter_extension.handlers as h; assert "clear_header" in h.MCPSSEHandler.post.__code__.co_names' \
 && /opt/venv/bin/python -c 'from jupyter_client.kernelspec import KernelSpecManager as K; s = K().get_all_specs(); assert list(s) == ["python3"] and s["python3"]["spec"]["argv"][0] == "/opt/kingo/kernel", s' \
 && uv --version \
 && rm -rf /tmp/kingo-* /home/jovyan/.jupyter /home/jovyan/.local /home/jovyan/.cache

# Jupyter on the app's port (App.Port of jupyter in internal/apps/apps.go),
# for everyone in the container's network; the token comes from
# JUPYTER_TOKEN.
EXPOSE 8888
ENTRYPOINT ["tini", "-g", "--"]
CMD ["/opt/venv/bin/jupyter", "lab", "--ServerApp.ip=0.0.0.0", "--ServerApp.port=8888", "--ServerApp.open_browser=False"]

LABEL org.opencontainers.image.description="Jupyter with the packages of the project (pyproject.toml and uv.lock, by uv) and jupyter-mcp, for kingo-pod"
