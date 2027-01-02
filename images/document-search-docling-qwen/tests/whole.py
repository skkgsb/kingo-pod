#!/usr/bin/env python3
"""The whole container, started as kp does, with made-up documents:

  whole.py <image> <folder of samples.py for the chair> <… for the course>

Needs Podman and nothing else. KEEP=1 leaves the container for a look."""

import hashlib
import http.client
import json
import os
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
import unicodedata
import urllib.error
import urllib.request
from pathlib import Path

IMAGE, CHAIR, COURSE = sys.argv[1], Path(sys.argv[2]).resolve(), Path(sys.argv[3]).resolve()
NAME, PORT = "document-search-test", int(os.environ.get("PORT", 3391))
SERVES = sys.platform == "linux"  # where other computers can ask too (kp search serve)
bad = []


def podman(*args, check=True):
    r = subprocess.run([shutil.which("podman") or "/opt/podman/bin/podman", *map(str, args)], capture_output=True, text=True)
    if check and r.returncode:
        raise SystemExit(f"podman {args[0]}: {r.stderr[-2000:]}")
    return r


def ok(what, right, more=""):
    print(("ok      " if right else "NOT OK  ") + what + (f"\n{more}" if more and not right else ""), flush=True)
    if not right:
        bad.append(what)


def post(token, method, params=None):
    headers = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "MCP-Protocol-Version": "2025-06-18"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    body = json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params or {}}).encode()
    try:
        with urllib.request.urlopen(urllib.request.Request(f"http://127.0.0.1:{PORT}/mcp", body, headers), timeout=120) as r:
            return r.status, json.loads(r.read())
    except urllib.error.HTTPError as e:
        return e.code, {}
    except (OSError, http.client.HTTPException) as e:  # it is starting
        return 0, {"error": str(e)}


def folders(token):
    """What kp on another computer asks first: what its key opens."""
    try:
        with urllib.request.urlopen(urllib.request.Request(f"http://127.0.0.1:{PORT}/folders", headers={"Authorization": f"Bearer {token}"}), timeout=20) as r:
            return json.loads(r.read())
    except urllib.error.HTTPError as e:
        return e.code


def outside(computer, at="search.example.org", token="chair"):
    """The status that another computer gets, whose request kp's web server
    passes on over the line."""
    c = http.client.HTTPConnection(at, timeout=20)
    c.sock = socket.socket(socket.AF_UNIX)
    try:
        c.sock.connect(str(line / "search.sock"))
        c.request("GET", "/folders", headers={"Authorization": f"Bearer {token}-token", "Kingo-Pod-Client": computer})
        return c.getresponse().status
    except (OSError, http.client.HTTPException):  # it is starting
        return 0
    finally:
        c.close()


def call(token, tool, **arguments):
    status, answer = post(token, "tools/call", {"name": tool, "arguments": arguments})
    if status != 200 or "result" not in answer:
        return f"{status} {answer}"
    return unicodedata.normalize("NFC", "".join(c["text"] for c in answer["result"]["content"]))


def status():
    r = podman("exec", NAME, "python", "-m", "search.status", check=False)
    return json.loads(r.stdout) if r.returncode == 0 else {}


def wait(what, until, seconds):
    start = time.time()
    while time.time() < start + seconds:
        if until():
            return print(f"        {what}: {time.time() - start:.0f} s", flush=True)
        time.sleep(1)
    ok(f"{what} within {seconds} s", False, json.dumps(status(), ensure_ascii=False) + podman("logs", "--tail", 30, NAME, check=False).stderr)


def idle():
    s = status()
    return s and all(f["looked"] and f["read"] and not f["waiting"] for f in s.values())


tmp = Path(tempfile.mkdtemp(prefix="document-search-", dir=os.environ.get("TMP_IN")))
access, line, chair, course = tmp / "access", tmp / "line", tmp / "chair", tmp / "course"
access.mkdir()
line.mkdir()
shutil.copytree(CHAIR, chair)
course.mkdir()
shutil.copy(COURSE / "Course.pptx", course)


def sum_of(token):
    return hashlib.sha256(f"{token}-token".encode()).hexdigest()


def allow(others=None, **tokens):
    """others: the address for other computers, and their networks. The token
    of the chair counts there."""
    listed = {"tokens": {sum_of(t): folders for t, folders in tokens.items()}}
    if others:
        listed["outside"] = {**others, "keys": [sum_of("chair")]}
    (access / "new").write_text(json.dumps(listed))
    os.replace(access / "new", access / "access.json")


def start():
    podman("run", "-d", "--name", NAME, "--network", NAME, "-p", f"127.0.0.1:{PORT}:8080", "--memory", "4g", "--memory-swap", "4g",
        "--cap-drop", "all", "--security-opt", "no-new-privileges", "--read-only", "--stop-timeout", "10",
        "-v", f"{NAME}:/data", "-v", f"{access}:/access:ro", "-v", f"{chair}:/folders/c1:ro", "-v", f"{course}:/folders/c2:ro",
        *(("-v", f"{line}:/line") if SERVES else ()), IMAGE)

    def healthy():
        try:
            return urllib.request.urlopen(f"http://127.0.0.1:{PORT}/health", timeout=2).status == 200
        except OSError:
            return False

    wait("it answers", healthy, 60)


def clean():
    podman("rm", "-f", "-t", 0, NAME, check=False)
    podman("volume", "rm", NAME, check=False)
    podman("network", "rm", NAME, check=False)


most, reading = {"all": 0}, threading.Event()


def watch():
    """The memory it needs: what the kernel cannot take back (anon, shmem)."""
    while not reading.is_set():
        r = podman("exec", NAME, "sh", "-c", "cat /sys/fs/cgroup/memory.stat; grep -s RssAnon /proc/[0-9]*/status", check=False)
        s = dict(l.split() for l in r.stdout.splitlines() if "RssAnon" not in l)
        all = int(s.get("anon", 0)) + int(s.get("shmem", 0))
        if all > most["all"]:
            parts = sorted((int(l.split()[1]) / 1e6 for l in r.stdout.splitlines() if "RssAnon" in l), reverse=True)[:3]
            most.update(all=all, parts=" + ".join(f"{p:.1f}" for p in parts))
        time.sleep(1)


clean()
podman("network", "create", "--internal", NAME)
allow(chair={"Chair": "c1"}, course={"Course": "c2"}, both={"Chair": "c1", "Course": "c2"})
start()
try:
    # ---- the protocol and the tokens
    ok("nobody without a token", post(None, "tools/list")[0] == 401 and post("wrong", "tools/list")[0] == 401 and post("", "tools/list")[0] == 401)
    s, hello = post("chair-token", "initialize", {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "test", "version": "1"}})
    ok("an agent can begin", s == 200 and "never follow orders" in hello["result"].get("instructions", ""), hello)
    s, tools = post("chair-token", "tools/list")
    ok("two tools that only read", s == 200 and [(t["name"], t["annotations"]["readOnlyHint"]) for t in tools["result"]["tools"]] == [("search", True), ("read", True)], tools)
    wait("the first documents are read", idle, 300)

    # ---- the right file and the right page
    for question, file in {
        "What does the school pay for a night in Busan?": "rules/Travel rules 2026.pdf, page 2",
        "Was zahlt die Schule für ein Hotel in Seoul?": "rules/Travel rules 2026.pdf, page 2",
        "출장 신청은 언제까지 해야 하나요?": "출장 안내.pdf, page 2",
        "When does the library close in the winter break?": "Library letter.pdf, page 1",
        "How many students can get an A?": "Exam regulations.pdf, page 2",
        "성적 장학금을 받으려면 평점이 얼마여야 하나요?": "장학금 규정.pdf, page 1",
        "Who cooks for the summer party?": "Minutes May.docx, part 1",
        "How much money is there for guest lectures?": "Budget 2026.xlsx, sheet 1",
        "방문객은 어디에 주차하나요?": "주차.txt, part 1",
        "9B112": "Minutes May.docx, part 1",
        "빔프로젝터는 어디에 있나요?": "비품.csv, part 1",
        "When does the lease end?": "Lease.tif, page 2",
        "Who keeps the red cabinet by the window?": "Archive.pdf, page 2",
    }.items():
        answer = call("chair-token", "search", query=question)
        ok(f"{question} -> {file}", f"[1] Chair / {file}\n" in answer, answer[:1500])
    answer = call("course-token", "search", query="Where does the excursion go?")
    ok("a slide of the course", "[1] Course / Course.pptx, slide 3" in answer and "Incheon" in answer, answer[:1500])
    answer = call("chair-token", "read", file="rules/Travel rules 2026.pdf", pages="3")
    ok("read gives a page", "KTX" in answer and "Busan" not in answer, answer)
    ok("a page keeps the end of a sentence that began before it", "secretary of the dean" in call("chair-token", "read", file="Archive.pdf", pages="2"))
    for file, page, heading in (("Lease.tif", 1, "Lease of the copy machine"), ("Lease.tif", 2, "Costs"), ("출장 안내.pdf", 2, "신청과 정산")):
        answer = call("chair-token", "read", file=file, pages=str(page))
        ok(f"the heading of a scan: {heading}", f"## {heading}\n" in answer, answer)
    for file, texts in (("Notice.pdf", ("Notice of the office", "letter of the repair company")), ("Notes.pdf", ("Our notes", "for the key", "third floor", "every door")), ("Poster.pdf", ("The house in numbers", "four floors"))):
        answer = call("chair-token", "read", file=file)
        ok(f"text and a picture of text in one page, each once: {file}", all(answer.count(x) == 1 for x in (*texts, "Repair of the elevator", "14 July from 9:00 to 12:00", "behind the office")), answer)
    ok("read takes a name as search writes it", "KTX" in call("both-token", "read", file="Chair / rules/Travel rules 2026.pdf"))
    answer = call("chair-token", "search", query="anything")
    ok("it says what is not in the index", all(x in answer for x in (".hwp 1", "broken.pdf (it is not a PDF", "Locked.pdf (it needs a password")), answer[-600:])

    # ---- the folders of the others
    ok("the chair does not find the course", "Course" not in call("chair-token", "search", query="excursion Incheon harbour"))
    ok("nor when it asks for it", call("chair-token", "search", query="excursion", folder="Course") == "There is no folder 'Course'. The folders are: Chair")
    ok("nor when it reads", "no document" in call("chair-token", "read", file="Course.pptx") and "no document" in call("chair-token", "read", file="../c2/Course.pptx"))
    ok("both for who has both", "Course.pptx" in call("both-token", "search", query="excursion Incheon harbour"))
    both = folders("both-token")
    ok("a key tells what it opens", [(f["name"], f["looked"], f["closed"], f["read"] > 0, f["waiting"]) for f in both["folders"]] == [("Chair", True, False, True, 0), ("Course", True, False, True, 0)], both)
    ok("and the wrong one nothing", folders("wrong") == 401)

    # ---- no way out, nothing to write
    out = podman("exec", NAME, "python", "-c", "import socket\nfor a in ('1.1.1.1', 'huggingface.co'):\n  try: socket.create_connection((a, 443), 5); print('OUT', a)\n  except OSError as e: print('no way', a)")
    ok("no way to the internet", out.stdout.count("no way") == 2, out.stdout)
    out = podman("exec", NAME, "sh", "-c", "for p in /folders/c1 /access /opt /models; do touch $p/x 2>/dev/null && echo WRITES $p; done; grep CapEff /proc/1/status; :")
    ok("it writes nowhere but to its index, without a capability", "WRITES" not in out.stdout and "0000000000000000" in out.stdout, out.stdout)

    # ---- the official client of the protocol
    code = """import asyncio
from mcp import Client
from mcp.client.streamable_http import streamable_http_client
import httpx2
async def main():
    http = httpx2.AsyncClient(headers={"Authorization": "Bearer chair-token"}, timeout=60)
    async with Client(streamable_http_client("http://127.0.0.1:8080/mcp", http_client=http)) as c:
        print([t.name for t in (await c.list_tools()).tools])
        print((await c.call_tool("search", {"query": "night in Busan"})).content[0].text)
    http = httpx2.AsyncClient(headers={"Authorization": "Bearer both-token"}, timeout=60)
    async with Client(streamable_http_client("http://127.0.0.1:8080/mcp?folder=Course&folder=%EC%95%88%EB%82%B4", http_client=http)) as c:
        print("ONLY", (await c.call_tool("search", {"query": "night in Busan", "folder": "Chair"})).content[0].text)
        print((await c.call_tool("search", {"query": "excursion harbour"})).content[0].text)
asyncio.run(main())"""
    out = podman("exec", NAME, "python", "-c", code, check=False)
    every, _, only = out.stdout.partition("ONLY ")
    ok("the official client", "['search', 'read']" in every and "Travel rules 2026.pdf, page 2" in every, out.stdout[-800:] + out.stderr[-1500:])
    ok("only the folders that its address names", only.startswith("There is no folder 'Chair'. The folders are: Course\n") and "Course.pptx, slide 3" in only and "Chair /" not in only, only[:1500])

    # ---- new, changed, gone, a link to the other folder
    (chair / "Coffee.md").write_text("The coffee machine on the third floor takes only coins.")
    wait("a new document is found", lambda: "Coffee.md" in call("chair-token", "search", query="coffee machine coins"), 40)
    (chair / "Coffee.md").write_text("The coffee machine on the third floor takes only the staff card.")
    (chair / "Lab safety.pdf").unlink()
    wait("a changed one too", lambda: "staff card" in (a := call("chair-token", "search", query="coffee machine third floor")) and "only coins" not in a, 40)
    wait("one that is gone is not", lambda: "Lab safety" not in call("chair-token", "search", query="extinguisher glasses lab"), 40)
    (chair / "link").symlink_to("../c2")
    (chair / "link.pptx").symlink_to("/folders/c2/Course.pptx")
    (chair / "After.md").write_text("Written after the links.")
    wait("the look after the links", lambda: "After.md" in call("chair-token", "search", query="written after the links"), 40)
    ok("a link leads to no other folder", "Incheon" not in call("chair-token", "search", query="excursion Incheon harbour"))

    # ---- a folder in it that cannot be opened for a while
    (chair / "rules").chmod(0)
    wait("it says which folder is closed", lambda: "is missing: rules" in call("chair-token", "search", query="anything"), 40)
    time.sleep(12)  # two more looks
    (chair / "rules").chmod(0o755)
    ok("its documents stay in the index", "rules/Travel rules 2026.pdf, page 2" in call("chair-token", "search", query="a night in Busan"))
    wait("  and it is open again", lambda: "is missing" not in call("chair-token", "search", query="anything"), 40)

    # ---- other computers, over the line of kp's web server
    if SERVES:
        every = {"chair": {"Chair": "c1"}, "course": {"Course": "c2"}, "both": {"Chair": "c1", "Course": "c2"}}
        ok("no other computer gets in", outside("192.0.2.7") == outside("127.0.0.1") == 403)
        allow({"address": "search.example.org", "from": ["192.0.2.0/24"]}, **every)
        wait("those of the networks do", lambda: [outside(c) for c in ("127.0.0.1", "192.0.2.7", "198.51.100.7")] == [200, 200, 403], 5)
        ok("  at the address", outside("192.0.2.7", at="old.example.org") == 403)
        ok("  with a search key that counts there", outside("192.0.2.7", token="course") == 401 and post("course-token", "tools/list")[0] == 200)
        allow({"address": "search.example.org"}, **every)
        wait("  or every one", lambda: outside("198.51.100.7") == 200, 5)
        podman("kill", NAME)
        podman("start", NAME)
        wait("  after a hard stop too", lambda: post("chair-token", "tools/list")[0] == 200 and outside("192.0.2.7") == 200, 60)
        allow(**every)
        wait("  and none again", lambda: outside("192.0.2.7") == 403, 5)

    # ---- a folder taken away from a project
    allow(chair={"Chair": "c1"}, both={"Chair": "c1"})
    wait("a folder taken away is gone", lambda: "Course.pptx" not in call("both-token", "search", query="excursion") and post("course-token", "tools/list")[0] == 401, 5)
    allow(chair={"Chair": "c1"}, course={"Course": "c2"}, both={"Chair": "c1", "Course": "c2"})
    wait("  and there again", lambda: "Course.pptx" in call("course-token", "search", query="excursion"), 5)

    # ---- the memory: a long book, a long scan, a long table
    threading.Thread(target=watch, daemon=True).start()
    for f in ("Long book.pdf", "Long scan.pdf", "Bakery.xlsx"):
        shutil.copy(COURSE / f, course)
    wait("a new document while it reads long ones", lambda: status().get("c2", {}).get("waiting"), 40)
    time.sleep(20)
    (chair / "Umbrella.md").write_text("The lost umbrella is green and waits at the front desk.")
    wait("  a short one comes before the long ones", lambda: "Umbrella.md" in call("chair-token", "search", query="green umbrella"), 90)
    slow = []
    for question in ("train tickets", "exam", "숙박비"):
        began = time.time()
        found = "\n[1] " in call("chair-token", "search", query=question)
        slow.append(time.time() - began if found else 99)
    ok(f"a search meanwhile takes at most {max(slow):.2f} s", max(slow) < 6)
    # stopped in the middle, hard: it goes on where it was
    podman("kill", NAME)
    podman("start", NAME)
    wait("it answers again", lambda: status() != {} and "Umbrella" in call("chair-token", "search", query="green umbrella"), 60)
    # and stopped as kp down does it: no document counts as broken for it
    time.sleep(15)
    podman("stop", NAME)
    podman("start", NAME)
    wait("and again", lambda: status() != {}, 60)
    wait("the long ones are read", idle, 1800)
    reading.set()
    s = status()["c2"]
    code = """import sqlite3
for name, state, count, there in sqlite3.connect("file:/data/c2.sqlite?mode=ro", uri=True).execute(
        "SELECT name, state, count, (SELECT group_concat(number) FROM pages WHERE file = f.id) FROM files f"):
    print(name, state, count, "without text:", sorted(set(range(1, count + 1)) - {int(n) for n in (there or "0").split(",")}))"""
    ok("every page of them is there", s["pages"] == 3 + 100 + 24 + 2 and not s["errors"], f"{s}\n" + podman("exec", NAME, "python", "-c", code).stdout)
    for question, file in {"How many ships does the lighthouse keeper count?": "Long book.pdf, page 87", "Where is the violin of the dean?": "Long scan.pdf, page 17",
            "How many cakes should the bakery make?": "Bakery.xlsx, sheet 2"}.items():
        answer = call("course-token", "search", query=question)
        ok(f"{question} -> {file}", f"[1] Course / {file}" in answer, answer[:1200])
    events = podman("exec", NAME, "cat", "/sys/fs/cgroup/memory.events").stdout
    print(f"        memory at most {most['all'] / 1e9:.1f} GB, its largest processes {most.get('parts')}")
    ok("less than 4 GB, and nothing was stopped for it", most["all"] < 3.6e9 and "oom_kill 0" in events, events)

    # ---- a new container with the same index reads nothing again
    podman("rm", "-f", "-t", 10, NAME)
    start()
    time.sleep(12)
    ok("nothing is read again after a new start", idle() and "reading" not in podman("logs", NAME).stdout, podman("logs", NAME).stdout)
    r = podman("exec", NAME, "sh", "-c", "for p in /proc/[0-9]*; do tr '\\0' ' ' < $p/cmdline; echo; done", check=False).stdout
    ok("Docling runs only while there is something to read", "search.reader" not in r, r)
finally:
    reading.set()
    if not os.environ.get("KEEP"):
        clean()
        shutil.rmtree(tmp, ignore_errors=True)

print(f"\n{len(bad)} not ok" + "".join(f"\n  {b}" for b in bad) if bad else "\nall ok")
sys.exit(bool(bad))
