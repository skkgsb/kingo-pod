"""Runs at the start of each kernel (IPython's startup folder). It says in
the first cell why the packages of the project did not come (kernel), and
after a cell that changed the packages what the project's list means for
that."""


def _kingo():
    # in here: the notebook would have each name of this file
    import os
    import re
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

    # %pip, !pip and !uv pip alike. One note for each thing that happened:
    # a student who installs a package reads nothing about versions.
    folder, before = sysconfig.get_path("purelib"), {}

    def installed():
        # "tabulate-0.9.0.dist-info": tabulate in 0.9.0. The name in one
        # spelling: a package's folder is not written the same in each of its
        # versions ("SQLAlchemy-1.4.54", "sqlalchemy-2.0.30").
        found, ends = {}, ".dist-info"
        for entry in os.listdir(folder):
            if entry.endswith(ends):
                name, _, version = entry[: -len(ends)].rpartition("-")
                found[re.sub("[-_.]+", "_", name).lower()] = version
        return found

    def look(*_):
        before.clear()
        before.update(installed())

    def compare(*_):
        now = installed()
        if now.keys() - before.keys():
            print(
                "kingo-pod: the new package is in this Jupyter only. Your agent and other laptops do not have it.\n"
                "To give it to them too, ask your agent: \"Add <package> to the project.\" Your agent then puts it\n"
                "on the project's list of packages, pyproject.toml."
            )
        if any(now[name] != before[name] for name in now.keys() & before.keys()):
            print(
                "kingo-pod: a package has another version now, in this Jupyter only. If the package is on the\n"
                "project's list, it goes back to the version of the project's list when the kernel starts again.\n"
                "To change the version on the project's list, ask your agent: \"Use <package> <version> in the project.\""
            )
        if before.keys() - now.keys():
            print(
                "kingo-pod: a package is gone, from this Jupyter only. If the package is on the project's list, it\n"
                "comes back when the kernel starts again. To take it off the project's list, ask your agent:\n"
                "\"Remove <package> from the project.\""
            )

    events.register("pre_run_cell", look)
    events.register("post_run_cell", compare)


_kingo()
del _kingo
