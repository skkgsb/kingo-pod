"""Runs at the start of each kernel (IPython's startup folder). It says in
the first cell why the packages of the project did not come (kernel), and
after a cell that installed something what the project's list means for it."""


def _kingo():
    # in here: the notebook would have each name of this file
    import os
    import sysconfig

    events = get_ipython().events  # noqa: F821: IPython's, there in each kernel
    problem = os.environ.pop("KINGO_PACKAGES_PROBLEM", None)
    if problem is not None:

        def tell(*_):
            events.unregister("pre_run_cell", tell)
            print(
                "kingo-pod: this notebook did not get the packages of the project (pyproject.toml, uv.lock).\n"
                f"It runs with those it had before. uv said:\n\n{problem}\n\n"
                "Without the internet, connect the laptop. Otherwise ask your agent to repair the list.\n"
                "Then restart the kernel.\n"
            )

        events.register("pre_run_cell", tell)

    # %pip, !pip and !uv pip alike
    folder, before = sysconfig.get_path("purelib"), set()

    def installed():
        return {name for name in os.listdir(folder) if name.endswith(".dist-info")}

    def look(*_):
        before.clear()
        before.update(installed())

    def compare(*_):
        if installed() != before:
            print(
                "kingo-pod: this changed only this Jupyter. A package that is in the project's list goes back to\n"
                "the list's version when the kernel starts again. To change the list, so that your agent and other\n"
                "laptops have the package too, ask your agent: \"Add <package> to the project.\""
            )

    events.register("pre_run_cell", look)
    events.register("post_run_cell", compare)


_kingo()
del _kingo
