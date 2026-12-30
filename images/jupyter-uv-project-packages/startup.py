"""Runs at the start of each kernel (IPython's startup folder). It says in
the first cell why the packages of the project did not come (kernel), and
after %pip install that the project's list does not have the package."""

import os
import pathlib

from IPython import get_ipython


def _kingo():
    shell = get_ipython()
    problem = os.environ.pop("KINGO_PACKAGES_PROBLEM", "")
    if problem:
        path = pathlib.Path(problem)
        said = path.read_text(errors="replace").strip()
        path.unlink()

        def tell(*_):
            shell.events.unregister("pre_run_cell", tell)
            print(
                "kingo-pod: this notebook did not get the packages of the project (pyproject.toml, uv.lock).\n"
                "It runs with those it had before. uv said:\n\n" + "\n".join(said.splitlines()[-15:]) + "\n\n"
                "Without the internet, connect the laptop. Otherwise ask your agent to repair the list.\n"
                "Then restart the kernel.\n"
            )

        shell.events.register("pre_run_cell", tell)

    pip = shell.find_line_magic("pip")

    def pip_and_list(line):
        pip(line)
        if line.split()[:1] == ["install"] and shell.user_ns.get("_exit_code") == 0:
            print(
                "kingo-pod: %pip installs only into this Jupyter. To put a package into the project's list, so that\n"
                "your agent and other laptops have it too, ask your agent: \"Add <package> to the project.\""
            )

    if pip:
        shell.register_magic_function(pip_and_list, "line", "pip")


_kingo()
del _kingo
