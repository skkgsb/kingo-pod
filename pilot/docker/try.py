"""The search under Docker beside a Caddy: try.py <folder of samples.py>"""
import hashlib, json, os, shutil, subprocess, sys, time
from pathlib import Path

here = Path(__file__).resolve().parent
os.chdir(here)
os.umask(0o077)  # everything only for the user, as a home folder may have it
docs = Path("docs folder").resolve()
shutil.copytree(sys.argv[1], docs, copy_function=shutil.copyfile)
os.environ.update(WHO=f"{os.getuid()}:{os.getgid()}", DOCS=str(docs))
for d in ("access", "index"):
    Path(d).mkdir()
bad = []


def allow(*keys):
    tokens = {"nobody": {"team": "team"}} | {hashlib.sha256(k.encode()).hexdigest(): {"team": "team"} for k in keys}
    new = Path("access/access.new")
    new.write_text(json.dumps({"tokens": tokens, "people": {"kim": {"key": "…", "since": "2027-01-01"}}}))
    new.replace("access/access.json")


def run(*a, check=True):
    r = subprocess.run(a, capture_output=True, text=True)
    if check and r.returncode:
        sys.exit(f"{a}: {r.stdout[-1500:]}{r.stderr[-3000:]}")
    return r


def ok(what, right, more=""):
    print(("ok      " if right else "NOT OK  ") + what + (f"\n{more}" if not right else ""), flush=True)
    if not right:
        bad.append(what)


def ask(method, params=None, key="kim-key", host="search.example.org"):
    body = json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params or {}})
    r = run("curl", "-sk", "--resolve", f"{host}:18443:127.0.0.1", "-m", "120", "-w", "\n%{http_code}", "-H", "Content-Type: application/json",
            "-H", "Accept: application/json, text/event-stream", *(["-H", f"Authorization: Bearer {key}"] if key else []), "-d", body, f"https://{host}:18443/mcp", check=False)
    text, _, code = r.stdout.rpartition("\n")
    return code, text


def tool(name, **arguments):
    code, text = ask("tools/call", {"name": name, "arguments": arguments})
    return "".join(c["text"] for c in json.loads(text)["result"]["content"]) if code == "200" else f"{code} {text}"


def wait(what, until, seconds):
    start = time.time()
    while time.time() < start + seconds:
        if until():
            return print(f"        {what}: {time.time() - start:.0f} s", flush=True)
        time.sleep(1)
    ok(f"{what} within {seconds} s", False, run("docker", "compose", "logs", "--tail", "40", check=False).stdout)


def status():
    r = run("docker", "compose", "exec", "-T", "document-search", "python", "-m", "search.status", check=False)
    return json.loads(r.stdout).get("team", {}) if r.returncode == 0 else {}


def idle():
    s = status()
    return s and s["looked"] and s["read"] and not s["waiting"]


allow("kim-key")
run("docker", "compose", "up", "-d", "--quiet-pull")
wait("it answers through Caddy", lambda: ask("tools/list")[0] == "200", 120)
hello = {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "kingo-pod", "version": "2"}}
code, text = ask("initialize", hello)
ok("kp's first question", code == "200" and json.loads(text)["result"]["serverInfo"]["name"] == "documents", text)
ok("nobody without a key", ask("initialize", hello, key=None)[0] == "401" and ask("initialize", hello, key="wrong")[0] == "401" and ask("initialize", hello, key="nobody")[0] == "401")
ok("no other name", ask("initialize", hello, host="other.example.org")[0] == "000")
wait("the documents are read", idle, 600)
print("        " + json.dumps(status(), ensure_ascii=False)[:600])
answer = tool("search", query="What does the school pay for a night in Busan?")
ok("the right page", "[1] team / rules/Travel rules 2026.pdf, page 2" in answer, answer[:1200])
answer = tool("search", query="When does the lease end?")
ok("a scan", "[1] team / Lease.tif, page 2" in answer, answer[:1200])
(docs / "new.tmp").write_text("The coffee machine is cleaned by Mr. Osterhagen every Friday.")
(docs / "new.tmp").rename(docs / "coffee.txt")  # as a sync client writes a file
wait("a new file is found", lambda: "coffee.txt" in tool("search", query="Osterhagen"), 60)
(docs / "coffee.txt").unlink()
wait("a deleted one is gone", lambda: "coffee.txt" not in tool("search", query="Osterhagen"), 60)
allow("lee-key")
wait("a removed key is refused", lambda: ask("tools/list")[0] == "401", 15)
ok("a new key opens", ask("tools/list", key="lee-key")[0] == "200")
allow()
wait("the list may be empty", lambda: ask("tools/list", key="lee-key")[0] == "401", 15)
time.sleep(12)
ok("and the index stays", status().get("read", 0) > 5, str(status()))
allow("kim-key")
inside = lambda code: run("docker", "compose", "exec", "-T", "document-search", "sh", "-c", code, check=False).stdout
out = inside("python -c \"import socket\nfor a in ('1.1.1.1', 'huggingface.co'):\n  try: socket.create_connection((a, 443), 5); print('OUT', a)\n  except OSError as e: print('no way', a)\"")
ok("no way to the internet", out.count("no way") == 2 and "OUT" not in out, out)
out = inside("for p in /folders/team /access /opt /models /; do touch $p/x 2>/dev/null && echo WRITES $p; done; id -u; grep -E 'CapEff|NoNewPrivs' /proc/1/status")
ok("it writes nowhere else, as the user, without a capability", "WRITES" not in out and "0000000000000000" in out and f"{os.getuid()}\n" in out, out)
before = status()["read"]
run("docker", "compose", "down")
run("docker", "compose", "up", "-d")
wait("it answers again", lambda: ask("tools/list")[0] == "200", 120)
wait("with the index of before", lambda: idle() and status()["read"] == before, 20)
print(run("docker", "stats", "--no-stream", check=False).stdout)
print(run("docker", "compose", "logs", "document-search", check=False).stdout[-1500:])
sys.exit(f"{len(bad)} not ok" if bad else 0)
