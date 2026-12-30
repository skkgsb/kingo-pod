"""Runs at the start of each kernel (IPython's startup folder). It says in
the first cell why the packages of the project did not come (kernel), and
after %pip install what the project's list means for it."""


def _kingo():
    # in here: the notebook would have each name of this file
    import os
    import pathlib

    shell = get_ipython()  # noqa: F821: IPython's, there in each kernel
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
                "kingo-pod: %pip changes only this Jupyter. A package that is in the project's list goes back to\n"
                "the list's version when the kernel starts again. To change the list, so that your agent and other\n"
                "laptops have the package too, ask your agent: \"Add <package> to the project.\""
            )

    if pip:
        shell.register_magic_function(pip_and_list, "line", "pip")


_kingo()
del _kingo
