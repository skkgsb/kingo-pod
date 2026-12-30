# Jupyter with the packages of the project

Jupyter for kingo-pod without packages for data. A notebook has the packages
of the project it is in: those of `pyproject.toml` and `uv.lock`, the list
that the agent's uv keeps too. A course brings its list, and needs no image
of its own.

- `packages` gives the notebooks what the list names, with uv, into
  `~/.venv`. kingo-pod runs it when the apps start.
- `kernel` is Jupyter's kernel `python3` (`kernel.json`), the name that
  notebooks from Google Colab ask for. It runs `packages` before each start,
  so a package that the agent added with `uv add` is there after a restart of
  the kernel. Other notebooks that are open need a restart then too: they
  hold the old packages in memory, and the new ones are in the same folder.
- `startup.py` speaks in the notebook: when the packages did not come, and
  after a cell with `%pip install`, which works but changes only this Jupyter.
- uv works in `~/.cache/kingo-pod/list`, a folder of links to the project's
  files: it writes its uv.lock there when the project has none, or an old one.
- `/opt/venv` holds Jupyter itself and jupyter-mcp, the agent's way in. A
  notebook cannot change it.

**The project is read only here,** at `~/project`, and `~/project/notebooks`
is writable, so a path such as `../course-material/sales.csv` is the same for
the agent and in a notebook. Code in a notebook can read every file of the
project, a `.env` too, and the agent runs code there through jupyter-mcp.

**The home folder is the app's volume.** The packages, uv's cache and
Pythons, Jupyter's settings and what packages download there stay when the
container is made anew.

**The project names its Python** in `.python-version` or with
`requires-python = "==3.13.*"`. A list that says only `>=3.12` may get
another Python here than on the laptop.

**A project that is a package itself** can be imported in its notebooks. Its
build backend must write nothing into the project, as uv's own does.

**What it does not have:** Julia and Ipopt (`jupyter-python-julia-jump-ipopt`
has them), a compiler (a package needs a wheel for Linux), git, and LaTeX:
print a notebook from the browser for a PDF.

`tests/whole.py` starts the container as kingo-pod does. The CI runs it on a
side branch (`.github/workflows/kingo2-jupyter.yml`).
