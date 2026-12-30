#!/usr/bin/env python3
"""The container as kingo-pod starts it, with a project on this machine:

  whole.py <image> packages     the packages of a course in marketing, and all
                                that can go wrong with the list
  whole.py <image> tensorflow   a first neural network, from the list too

Needs Podman without root, and uv, which plays the agent's. KEEP=1 leaves the
container and the project for a look."""

import json
import os
import re
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

IMAGE, PART = sys.argv[1:]
NAME, PORT, TOKEN = f"jupyter-packages-{PART}", {"packages": 3401, "tensorflow": 3402}[PART], "made-up-token"
bad, session = [], {}


def run(*args, check=True, **more):
    r = subprocess.run([str(a) for a in args], capture_output=True, text=True, **more)
    if check and r.returncode:
        raise SystemExit(f"{' '.join(map(str, args))[:200]}: {r.stdout[-1500:]} {r.stderr[-3000:]}")
    return r


def ok(what, right, more=""):
    print(("ok      " if right else "NOT OK  ") + what + (f"\n{more}" if more and not right else ""), flush=True)
    if not right:
        bad.append(what)


def note(text):
    print("        " + text, flush=True)


def uv(*args):
    return run("uv", *args, cwd=project)


def http(method, path, body=None, **headers):
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(f"http://127.0.0.1:{PORT}{path}", data, {"Authorization": f"token {TOKEN}", "Content-Type": "application/json", **headers}, method=method)
    try:
        with urllib.request.urlopen(request, timeout=600) as r:
            if r.headers.get("Mcp-Session-Id"):
                session["Mcp-Session-Id"] = r.headers["Mcp-Session-Id"]
            return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()
    except OSError as e:  # it is starting
        return 0, str(e)


def away(volume=True):
    run("podman", "rm", "-f", "-t", "5", NAME, check=False)
    if volume:
        run("podman", "volume", "rm", "-f", NAME, check=False)


def start(*more, packages=True):
    """A new container on the same volume, as after kp update."""
    away(volume=False)
    run("podman", "run", "-d", "--name", NAME, "-p", f"127.0.0.1:{PORT}:8888", "--userns", "keep-id:uid=1000,gid=100",
        "-v", f"{NAME}:/home/jovyan", "-v", f"{project}:/home/jovyan/project:ro", "-v", f"{project}/notebooks:/home/jovyan/project/notebooks",
        "-e", f"JUPYTER_TOKEN={TOKEN}", *more, IMAGE)
    began = time.time()
    while "--network" not in more and http("GET", "/api")[0] != 200:
        if time.time() > began + 60:
            raise SystemExit("Jupyter does not answer:\n" + run("podman", "logs", NAME, check=False).stderr[-3000:])
        time.sleep(0.3)
    if packages:
        began = time.time()
        r = run("podman", "exec", NAME, "/opt/kingo/packages", check=False)
        note(f"it took {time.time() - began:.0f} s; the packages {size('/home/jovyan/.venv')}, with uv's cache and Python {size('/home/jovyan')}")
        return r


def lists(pyproject=None, python=None, lock=False):
    """The project's list from now on, and nothing of the one before it."""
    for name, text in {"pyproject.toml": pyproject, ".python-version": python, "uv.lock": None}.items():
        (project / name).unlink(missing_ok=True)
        if text:
            (project / name).write_text(text)
    if lock:
        uv("lock", "-q")
    run("podman", "exec", NAME, "rm", "-rf", "/home/jovyan/.cache/kingo-pod")


# ---- the agent, over jupyter-mcp


def mcp(method, params=None, notify=False):
    body = {"jsonrpc": "2.0", "method": method, "params": params or {}} | ({} if notify else {"id": 1})
    status, answer = http("POST", "/mcp", body, Accept="application/json, text/event-stream", **session)
    if notify:
        return {}
    data = [line[5:] for line in answer.splitlines() if line.startswith("data:")] or [answer]
    try:
        return json.loads(data[-1])
    except ValueError:
        return {"error": f"{status} {answer[:500]}"}


def tool(name, **arguments):
    answer = mcp("tools/call", {"name": name, "arguments": arguments})
    return "".join(c.get("text", "") for c in answer.get("result", {}).get("content", [])) or str(answer)


def notebook(name, *cells):
    """Runs a notebook from its folder, as Jupyter does, and gives what it
    printed or the error."""
    path = project / "notebooks" / f"{name}.ipynb"
    path.write_text(json.dumps({"nbformat": 4, "nbformat_minor": 5, "metadata": {"kernelspec": {"name": "python3", "display_name": "Python 3", "language": "python"}},
        "cells": [{"cell_type": "code", "id": f"c{n}", "metadata": {}, "outputs": [], "execution_count": None, "source": code} for n, code in enumerate(cells)]}))
    r = run("podman", "exec", "-w", "/home/jovyan/project/notebooks", NAME, "/opt/venv/bin/jupyter", "nbconvert", "--to", "notebook", "--execute", "--allow-errors",
        "--ExecutePreprocessor.startup_timeout=600", "--ExecutePreprocessor.timeout=600", "--stdout", path.name, check=False)
    try:
        cells = json.loads(r.stdout)["cells"]
    except ValueError:
        return r.stderr[-3000:]
    said = ""
    for o in (o for c in cells for o in c["outputs"]):
        if o["output_type"] == "stream":
            # as printed: one print may come in two outputs ("tabulate", then " 0.10.0")
            said += "".join(o["text"])
        elif o["output_type"] == "error":
            said += f"{o['ename']}: {o['evalue']}\n"
        elif "image/png" in o["data"]:
            said += "<picture>\n"
    return said


def size(folder):
    return run("podman", "exec", NAME, "du", "-sm", folder, check=False).stdout.split("\t")[0] + " MB"


LIST = """[project]
name = "marketing"
version = "1"
requires-python = "==3.13.*"
dependencies = [%s]
"""

with tempfile.TemporaryDirectory(delete="KEEP" not in os.environ) as folder:
    project = Path(folder) / "marketing"
    for d in ("notebooks", "course-material"):
        (project / d).mkdir(parents=True)
    (project / "course-material" / "sales.csv").write_text("campaign,spent,sold\nmail,100,12\nsearch,300,31\nposter,200,19\nradio,400,42\n")
    away()
    note(f"the image: {int(run('podman', 'image', 'inspect', '--format', '{{.Size}}', IMAGE).stdout) // 10**6} MB")

    if PART == "packages":
        # a course's list, as a teacher makes it with uv
        (project / "pyproject.toml").write_text(LIST % "")
        uv("add", "-q", "pandas", "seaborn", "statsmodels", "scikit-learn", "lightgbm")
        r = start()
        ok("the packages of the list come", r.returncode == 0, r.stderr[-2000:])
        r = run("podman", "exec", NAME, "/opt/kingo/packages", check=False)
        ok("a second time there is nothing to do", r.returncode == 0 and "Installed" not in r.stderr, r.stderr)

        said = notebook("campaigns", "import sys, pandas as pd, seaborn as sns, statsmodels.formula.api as smf, lightgbm, sklearn\nprint('Python', sys.version.split()[0], 'pandas', pd.__version__)",
            "sales = pd.read_csv('../course-material/sales.csv')\nprint('slope', round(smf.ols('sold ~ spent', sales).fit().params['spent'], 3))",
            "%matplotlib inline\nsns.scatterplot(sales, x='spent', y='sold');",
            "sales.to_csv('result.csv', index=False)\nopen('../course-material/new.csv', 'w')")
        agents = uv("run", "-q", "python", "-c", "import pandas; print(pandas.__version__)").stdout.strip()
        ok("a notebook has the packages, in the agent's version and the list's Python", f"pandas {agents}" in said and "Python 3.13." in said, said)
        ok("it reads the course's files by the same path as the agent", "slope 0.1" in said, said)
        ok("a chart comes", "<picture>" in said, said)
        ok("it writes in notebooks/, as the student", (project / "notebooks/result.csv").exists() and (project / "notebooks/result.csv").stat().st_uid == os.getuid(), said)
        ok("and nowhere else in the project", "Read-only file system" in said and not (project / "course-material/new.csv").exists(), said)
        ok("the project has nothing of Jupyter's", {p.name for p in project.iterdir()} == {"notebooks", "course-material", "pyproject.toml", "uv.lock", ".venv"}, str(list(project.iterdir())))

        # the agent adds a package, and restarts the kernel itself
        status, page = http("GET", f"/lab?token={TOKEN}")
        ok("JupyterLab opens, in notebooks/", status == 200 and re.search(r'"preferredPath": *"/?notebooks"', page), f"{status} {re.findall('.{0,40}preferredPath.{0,60}', page)} {page[:300]}")
        answer = mcp("initialize", {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "test", "version": "1"}})
        ok("jupyter-mcp answers", "result" in answer, str(answer))
        mcp("notifications/initialized", notify=True)
        said = tool("use_notebook", notebook_path="notebooks/campaigns.ipynb", notebook_name="campaigns")
        ok("the agent opens the student's notebook, by its path in the project", "campaigns" in said and "rror" not in said, said)
        # in the notebook: execute_code alone would take a kernel of its own,
        # as long as no cell of the notebook has run (jupyter-mcp 2.2.6), and
        # restart_notebook another one
        said = tool("insert_execute_code_cell", cell_index=-1, cell_source="import humanize", timeout=120)
        ok("a package that the list does not have", "ModuleNotFoundError" in said, said)
        uv("add", "-q", "humanize")
        said = tool("restart_notebook", notebook_name="campaigns") + "\n"
        said += tool("insert_execute_code_cell", cell_index=-1, cell_source="import humanize, sys; print('humanize', humanize.__version__, sys.prefix)", timeout=120)
        ok("after uv add and a restart of the kernel it is there", "humanize 4" in said and "/home/jovyan/.venv" in said, said)
        said = tool("execute_code", code="print('the same kernel:', humanize.__name__)")
        ok("execute_code runs in the notebook's kernel then", "the same kernel: humanize" in said, said)
        answers = []
        for n in range(8):
            tool("restart_notebook", notebook_name="campaigns")
            answers.append(tool("insert_execute_code_cell", cell_index=-1, cell_source=f"print('round', {n})", timeout=20))
        ok("a cell right after a restart gets its answer, each time", all(f"round {n}" in a for n, a in enumerate(answers)), "\n".join(answers))

        uv("add", "-q", "ipympl")
        run("podman", "exec", NAME, "/opt/kingo/packages")
        ok("a package's own part for the browser is in JupyterLab", '"jupyter-matplotlib"' in http("GET", f"/lab?token={TOKEN}")[1])

        # what a student does by hand
        said = notebook("by-hand", "%pip install -q tabulate", "print('and a plain cell')", "import tabulate; print('tabulate', tabulate.__version__, 'os' in dir())")
        ok("%pip install works, and says once what it means", "tabulate 0" in said and said.count("ask your agent") == 1 and "the new package is in this Jupyter only" in said, said)
        ok("a notebook has no names of kingo-pod's", said.strip().endswith("False"), said)
        said = notebook("by-hand-uv", "!uv pip install -q roman", "import roman; print(roman.toRoman(7))")
        ok("so does !uv pip install", "VII" in said and said.count("ask your agent") == 1, said)
        # a package of the list: the note is about its version, and the next kernel has the list's again
        agents = uv("run", "-q", "python", "-c", "import humanize; print(humanize.__version__)").stdout.strip()
        said = notebook("other-version", "%pip install -q humanize==4.9.0", "import humanize; print('humanize', humanize.__version__)")
        ok("another version of a package of the list: the note says that it goes back", agents != "4.9.0" and "humanize 4.9.0" in said and "another version now" in said
            and said.count("ask your agent") == 1 and "the new package" not in said, said)
        said = notebook("gone", "%pip uninstall -q -y humanize", "print('and a plain cell')")
        ok("a package of the list taken out: the note says that it comes back", "a package is gone" in said and said.count("ask your agent") == 1, said)
        said = notebook("back", "import humanize; print('humanize', humanize.__version__)")
        ok("the next kernel has the list's version again, without a note", said.strip() == f"humanize {agents}", said)
        # a package's folder is not written the same in each of its versions (SQLAlchemy 1.4, sqlalchemy
        # 2.0): what pip does then, played with the folder's name, there and back
        said = notebook("other-spelling",
            "import glob, os, sysconfig\nwas = glob.glob(sysconfig.get_path('purelib') + '/humanize-*.dist-info')[0]\n"
            "os.rename(was, os.path.dirname(was) + '/Humanize-0.1.dist-info')",
            "os.rename(os.path.dirname(was) + '/Humanize-0.1.dist-info', was)")
        ok("a folder written another way is another version, not another package", said.count("another version now") == 2
            and "the new package" not in said and "is gone" not in said, said)
        r = start("--network", "none")
        said = notebook("offline", "import tabulate, roman, humanize, pandas; print('all there')")
        ok("a new container without the internet has them all", r.returncode == 0 and "all there" in said, r.stderr + said)

        # what can go wrong with the list, from a new volume on
        away()
        start(packages=False)
        lists(LIST % '"kingo-no-such-package", "humanize"')
        said = notebook("broken", "import sys; print('it runs', sys.version[:4])", "%pip install -q tabulate", "import tabulate; print('tabulate', tabulate.__version__)")
        ok("a broken list: the notebook runs, and its first cell says why", "it runs 3.13" in said and "did not get the packages" in said and "kingo-no-such-package" in said, said)
        ok("and %pip install works there", "tabulate 0" in said, said)
        lists("[project]\nname = oops\n")
        said = notebook("no-toml", "print('it runs')")
        ok("a list that uv cannot read", "it runs" in said and "did not get the packages" in said and "oops" in said, said)
        lists(LIST % '"humanize"')
        said = notebook("no-lock", "import humanize; print('it runs')")
        ok("a list without uv.lock works, and nothing is written beside it", said.strip() == "it runs" and not (project / "uv.lock").exists(), said)
        lists(LIST % '"humanize"', lock=True)
        lock = (project / "uv.lock").read_text()
        (project / "pyproject.toml").write_text(LIST % '"humanize", "inflect"')
        said = notebook("by-hand-in-the-list", "import inflect; print('it runs')")
        ok("a package written into pyproject.toml without uv lock comes too", said.strip() == "it runs" and (project / "uv.lock").read_text() == lock, said)
        start("--network", "none", packages=False)
        said = notebook("by-hand-offline", "import inflect; print('it runs')")
        ok("and the next time it needs no internet", said.strip() == "it runs", said)

        # a project with code of its own, another Python, and no list
        start(packages=False)
        (project / "src/marketing").mkdir(parents=True)
        (project / "src/marketing/__init__.py").write_text("name = 'our own code'\n")
        lists((LIST % '"humanize"').replace("==3.13.*", ">=3.12") + '[build-system]\nrequires = ["uv_build"]\nbuild-backend = "uv_build"\n', python="3.12\n")
        said = notebook("own-code", "import sys, marketing; print(sys.version.split()[0], marketing.name)")
        ok("the project's own code, in the Python of .python-version", said.startswith("3.12.") and "our own code" in said, said)
        lists("[tool.ruff]\nline-length = 100\n")
        said = notebook("no-list-in-it", "print('it runs')")
        ok("a pyproject.toml that is no list", said.strip() == "it runs", said)
        lists()
        away()
        r = start()
        said = notebook("no-list", "print('it runs')")
        ok("a project without a list has a notebook too", r.returncode == 0 and said.strip() == "it runs", r.stderr + said)
        away()
        start("--network", "none", packages=False)
        said = notebook("never-online", "print('it runs')")
        ok("one that never had the internet too", "it runs" in said, said)

    if PART == "tensorflow":
        # The notebook of a first neural network, as in jupyter-tensorflow-mnist.
        # numpy: TensorFlow 2.22.0 takes any, but does not start with 2.6.0
        # (AttributeError: _tf_api_names; 30 Dec 2026). A course tries its
        # list before the class; uv.lock then keeps it as it was tried.
        (project / "pyproject.toml").write_text('''[project]
name = "networks"
version = "1"
requires-python = "==3.13.*"
dependencies = [
    "tensorflow-cpu==2.22.0; sys_platform == 'linux' and platform_machine == 'x86_64'",
    "tensorflow==2.22.0; sys_platform != 'linux' or platform_machine != 'x86_64'",
    "numpy<2.6",
]
''')
        uv("lock", "-q")
        r = start("--memory", "2g")
        ok("TensorFlow comes from the list", r.returncode == 0, r.stderr[-2000:])
        began = time.time()
        said = notebook("mnist", """import tensorflow as tf
from tensorflow.keras import layers, models
(x, y), (xt, yt) = tf.keras.datasets.mnist.load_data()
x, xt = x.astype('float32') / 255, xt.astype('float32') / 255
tf.keras.utils.set_random_seed(123)
net = models.Sequential([layers.Input([28, 28]), layers.Flatten(), layers.Dense(512, activation='sigmoid'), layers.Dense(10, activation='softmax')])
net.compile(optimizer='rmsprop', loss='sparse_categorical_crossentropy', metrics=['accuracy'])
net.fit(x, y, epochs=2, batch_size=128, validation_split=0.2, verbose=0)
print('test accuracy', round(net.evaluate(xt, yt, verbose=0)[1], 3))""")
        ok("a first neural network trains on MNIST", "test accuracy 0.9" in said, said)
        note(f"it took {time.time() - began:.0f} s, memory at most {int(run('podman', 'exec', NAME, 'cat', '/sys/fs/cgroup/memory.peak', check=False).stdout or 0) // 10**6} MB")
        start("--network", "none", "--memory", "2g", packages=False)
        said = notebook("offline", "import tensorflow as tf\nprint('images', len(tf.keras.datasets.mnist.load_data()[0][0]))")
        ok("a new container has the data too, without the internet", "images 60000" in said, said)

    if bad:
        print(re.sub(r"(?m)^(\[I | {20}).*\n", "", run("podman", "logs", NAME, check=False).stderr)[-6000:])
    if "KEEP" not in os.environ:
        away()
print(f"\n{len(bad)} NOT OK" if bad else "\nall ok")
sys.exit(bool(bad))
