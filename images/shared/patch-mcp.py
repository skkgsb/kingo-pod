"""jupyter-mcp-server 2.2.6 loses the printed output of code it sends to a
kernel: n8n's first execute_code after Jupyter started answered "[No output
generated]" although the code ran (CI runs 47547661583 and 47551909866).
execute_code_local makes a new client for every call, starts its channels,
sleeps 0.1 s and sends the code. A kernel that is starting, or starting
again after a restart, is not listening yet, and the new client's IOPub
channel may connect only after the kernel has printed, on a running kernel
too.

The patch: before it sends the code, execute_code_local asks the kernel
once (kernel_info_request) and waits for the reply on shell, then for the
kernel's status for that request on this client's IOPub, at most 2 s; when
none comes, IOPub is not connected yet, and it asks again. All of it within
the caller's timeout, whose rest then goes to the code; when the kernel does
not answer in time, the call ends with upstream's "[TIMEOUT ERROR: ...]" and
the code is not sent. A busy kernel gets one request in its queue, behind
which the code would wait anyway. It replaces upstream's sleep of 0.1 s.

The Jupyter images run it in a late layer of their last stage, so that a
change here costs a laptop that layer only. It is mounted from images/shared (the build context "shared"). Any other version, or a source that has moved,
stops the build, so that a new pin checks again whether the race is still
there. The checks in the images and in kingo-pod's tests look for the helper
_kingo_ready among the names that execute_code_local itself uses.

A second patch (8 Dec 2026, for Codex, part 8a): jupyter-mcp answers a
notification (a message without an id, such as notifications/initialized
right after initialize) with 200 and Content-Type text/event-stream, but no
body: its handler sets that header for every answer. The MCP spec says 202
Accepted with no body ("Streamable HTTP", sending messages to the server).
Claude Code and OpenCode take the 200; Codex's client (rmcp) stops there,
"expect accepted or json, got Sse(None)", and Codex gets none of Jupyter's
tools. Patched: 202, without that header. The checks look for
clear_header among the names that the loaded MCPSSEHandler.post uses (not
for 202: Python 3.14 loads a small number without a constant).

A third patch (30 Dec 2026): a cell that the agent runs right after
restart_notebook got no answer, only "[ERROR: Execution timed out ...]" (8
of 8 times on a Mac, CI run 52675992378). Cells of a notebook go through
jupyter-server-nbmodel, whose client for the kernel stays from before the
restart: its shell channel may find the new kernel before its IOPub channel
does, and then the kernel's answer is lost. Patched: restart_notebook drops
that client, and the next cell makes a new one, which waits until the kernel
answers on both channels.

jupyter-mcp 2.2.6 reaches nbmodel by the private name
_Extension__execution_stack, which jupyter-server-nbmodel 1.0.0 no longer
has: with it no cell of a notebook runs. The last check stops such a build."""

import importlib
import importlib.metadata
import pathlib
import py_compile
import sys

version = importlib.metadata.version("jupyter-mcp-server")
if version != "2.2.6":
    sys.exit(f"patch-mcp: jupyter-mcp-server {version}, not 2.2.6: check whether execute_code_local still loses output")

import jupyter_mcp_server.utils as utils

path = pathlib.Path(utils.__file__)
text = path.read_text()

wait = (
    "        if not client.channels_running:\n"
    "            client.start_channels()\n"
    "            # Wait for channels to be ready\n"
    "            await asyncio.sleep(0.1)\n"
)
waited = (
    "        if not client.channels_running:\n"
    "            client.start_channels()\n"
    "        try:\n"
    "            timeout = max(1, int(timeout - await _kingo_ready(client, timeout)))\n"
    "        except TimeoutError as e:\n"
    "            logger.warning(f\"Code execution on kernel {kernel_id}: {e}\")\n"
    "            return [f\"[TIMEOUT ERROR: {e}]\"]\n"
)
helper = '''async def _kingo_ready(client: Any, timeout: float) -> float:
    """Wait until the kernel answers this new client and the client hears it
    on IOPub (kingo-pod's patch, its images/shared/patch-mcp.py says why);
    it returns the seconds it took, or raises TimeoutError."""
    import queue

    loop = asyncio.get_event_loop()
    began = loop.time()
    deadline = began + timeout

    def left() -> float:
        rest = deadline - loop.time()
        if rest <= 0:
            raise TimeoutError(f"the kernel did not answer within {timeout:g} seconds, so the code was not sent")
        return rest

    while True:
        asked = client.kernel_info()
        while True:
            try:
                reply = await client.get_shell_msg(timeout=left())
            except queue.Empty:
                continue
            if reply.get("parent_header", {}).get("msg_id") == asked:
                break
        heard = min(deadline, loop.time() + 2)
        while loop.time() < heard:
            try:
                msg = await client.get_iopub_msg(timeout=max(0.001, heard - loop.time()))
            except queue.Empty:
                break
            if msg.get("parent_header", {}).get("msg_id") == asked:
                return loop.time() - began
        left()


async def execute_code_local(
'''
for anchor in (wait, "async def execute_code_local(\n"):
    if text.count(anchor) != 1:
        sys.exit(f"patch-mcp: execute_code_local is not as in 2.2.6 ({anchor.strip()!r})")
text = text.replace(wait, waited).replace("async def execute_code_local(\n", helper)
path.write_text(text)
py_compile.compile(str(path), doraise=True)

# by the code Python loads, not by the text
utils = importlib.reload(utils)
if "_kingo_ready" not in utils.execute_code_local.__code__.co_names:
    sys.exit("patch-mcp: the loaded execute_code_local does not wait")
print("patch-mcp: execute_code_local waits until the kernel answers")

# the second patch: a notification gets 202 Accepted, no body, no type
import jupyter_mcp_server.jupyter_extension.handlers as handlers

path = pathlib.Path(handlers.__file__)
text = path.read_text()
ok200 = (
    "                self.set_status(200)\n"
    "                self.finish()\n"
    "                return\n"
)
ok202 = (
    "                self.set_status(202)\n"
    "                self.clear_header(\"Content-Type\")\n"
    "                self.finish()\n"
    "                return\n"
)
if text.count(ok200) != 1 or "if request_id is None:" not in text:
    sys.exit("patch-mcp: MCPSSEHandler.post does not answer a notification as in 2.2.6")
path.write_text(text.replace(ok200, ok202))
py_compile.compile(str(path), doraise=True)
handlers = importlib.reload(handlers)
if "clear_header" not in handlers.MCPSSEHandler.post.__code__.co_names:
    sys.exit("patch-mcp: the loaded MCPSSEHandler.post does not answer 202")
print("patch-mcp: a notification gets 202 Accepted")

# the third patch: a restart drops the client from before it
import jupyter_mcp_server.tools.restart_notebook_tool as restart

path = pathlib.Path(restart.__file__)
text = path.read_text()
call = "                await kernel_manager.restart_kernel(kernel_id)\n"
helper = '''async def _kingo_new_client(kernel_manager: Any, kernel_id: str) -> None:
    """Drop nbmodel's client of the kernel from before its restart
    (kingo-pod's patch, its images/shared/patch-mcp.py says why)."""
    apps = kernel_manager.parent.extension_manager.extension_apps
    for app in apps.get("jupyter_server_nbmodel", ()):
        await app._Extension__execution_stack.cancel(kernel_id, timeout=3)


class RestartNotebookTool(BaseTool):
'''
for anchor in (call, "class RestartNotebookTool(BaseTool):\n"):
    if text.count(anchor) != 1:
        sys.exit(f"patch-mcp: restart_notebook is not as in 2.2.6 ({anchor.strip()!r})")
text = text.replace(call, call + "                await _kingo_new_client(kernel_manager, kernel_id)\n")
path.write_text(text.replace("class RestartNotebookTool(BaseTool):\n", helper))
py_compile.compile(str(path), doraise=True)
restart = importlib.reload(restart)
if "_kingo_new_client" not in restart.RestartNotebookTool.execute.__code__.co_names:
    sys.exit("patch-mcp: the loaded restart_notebook keeps the old client")

import jupyter_server_nbmodel.extension as nbmodel

if "_Extension__execution_stack" not in nbmodel.Extension.initialize_handlers.__code__.co_names:
    sys.exit("patch-mcp: this jupyter-server-nbmodel has no Extension.__execution_stack, through which jupyter-mcp 2.2.6 runs a notebook's cells: pin it below 1")
print("patch-mcp: restart_notebook drops the kernel's old client")
