"""llama.cpp with CUDA, the build of the search's image (b13368), with Nvidia's
libraries that it needs: each file by its hash."""
import hashlib, subprocess, urllib.request

FROM = "https://github.com/ggml-org/llama.cpp/releases/download/b13368/"
for name, sha in {
    "llama-b13368-bin-ubuntu-cuda-13.5-x64.tar.gz": "5e02a5c20816617e12a1a80bccb28adb796effd60a277280bedece458d7f3ebd",
    "cudart-llama-b13368-bin-ubuntu-cuda-13.5-x64.tar.gz": "23b3f4a151e762dc15690450a4504b6d0e32cce441a6b6fbe9ae9c5cb3cb875d",
}.items():
    seen = hashlib.sha256()
    with urllib.request.urlopen(FROM + name) as r, open("/tmp/" + name, "wb") as f:
        while part := r.read(1 << 20):
            seen.update(part)
            f.write(part)
    if seen.hexdigest() != sha:
        raise SystemExit(f"{name} is another file than expected")
    subprocess.run(["tar", "-xzf", "/tmp/" + name, "-C", "/tmp/all"], check=True)
