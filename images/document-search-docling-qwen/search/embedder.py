"""llama.cpp's server with Qwen3-Embedding: one for all folders, reached over
a Unix socket that only this container has."""

import base64
import http.client
import json
import os
import socket
import subprocess
import threading
import time

import numpy as np

SERVER, MODEL = "/opt/llama/llama-server", "/models/Qwen3-Embedding-0.6B-Q8_0.gguf"
SOCKET = "/tmp/embedder.sock"
TOKENS = 1024  # of one text at most; a passage has 450 and its file's name
# Not all processors: with all of them a passage took 0.22 s, and 0.56 as soon
# as another program worked too; with three quarters of them 0.27 and 0.50.
THREADS = max(2, (os.cpu_count() or 4) * 3 // 4)


class TooLong(Exception):
    pass


class Refused(Exception):
    """The model runs, and does not take this text."""


class Unix(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(self.timeout)
        self.sock.connect(SOCKET)


class Embedder:
    def __init__(self):
        self.process, self.lock = None, threading.Lock()

    def start(self):
        """Starts the server unless it runs, and waits until it answers."""
        with self.lock:
            if self.process and self.process.poll() is None:
                return
            if os.path.exists(SOCKET):
                os.unlink(SOCKET)
            # Two at a time: a question does not wait for the pages in the
            # queue. After ten minutes without work it gives its memory back
            # and loads the model again in about a second.
            self.process = subprocess.Popen([
                SERVER, "--model", MODEL, "--host", SOCKET, "--embeddings", "--pooling", "last",
                "--parallel", "2", "--ctx-size", str(2 * TOKENS), "--batch-size", str(TOKENS), "--ubatch-size", str(TOKENS),
                "--threads", str(THREADS), "--sleep-idle-seconds", "600",
                "--cache-ram", "0", "--no-ui", "--no-slots", "--offline", "--log-verbosity", "1",
            ], stdin=subprocess.DEVNULL)
            end = time.monotonic() + 120
            while time.monotonic() < end and self.process.poll() is None:
                try:
                    if self.send("GET", "/health")[0] == 200:
                        return
                except OSError:
                    pass
                time.sleep(0.1)
            self.process.kill()
            raise RuntimeError("the model for the search did not start")

    def send(self, method, path, body=None):
        c = Unix("embedder", timeout=300)
        try:
            c.request(method, path, json.dumps(body) if body is not None else None, {"Content-Type": "application/json"})
            r = c.getresponse()
            return r.status, r.read()
        finally:
            c.close()

    def ask(self, path, body):
        for again in (True, False):
            self.start()
            try:
                status, answer = self.send("POST", path, body)
                break
            except (OSError, http.client.HTTPException) as e:
                if not again:
                    raise Refused(f"the model for the search ended: {e}")
        if status == 200:
            return json.loads(answer)
        if status == 400 and b"exceed_context_size" in answer or b"too large to process" in answer:
            raise TooLong
        raise Refused(f"the model for the search answered {status}: {answer[:200]!r}")

    def lengths(self, text):
        """How many bytes each token of the text has."""
        pieces = self.ask("/tokenize", {"content": text, "with_pieces": True})["tokens"]
        return [len(p["piece"].encode()) if isinstance(p["piece"], str) else len(p["piece"]) for p in pieces]

    def vector(self, text):
        answer = self.ask("/v1/embeddings", {"input": text, "encoding_format": "base64"})
        v = np.frombuffer(base64.b64decode(answer["data"][0]["embedding"]), np.float32)
        return v / np.linalg.norm(v)

    def question(self, text):
        # as Qwen3-Embedding was trained; a passage has no such line
        try:
            return self.vector(f"Instruct: Retrieve relevant documents for the given query\nQuery: {text}")
        except TooLong:
            return self.question(text[: len(text) // 2])

    def stop(self):
        if self.process:
            self.process.terminate()
