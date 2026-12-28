"""Reads the documents in /docs with Docling and writes their text to
/work/text, one file for each page, and what it did to /work/files.json.
A file that did not change since the last run is not read again.

--prepare reads a page of its own instead, so that every model is there
before the container loses the network.
"""

import argparse
import functools
import hashlib
import json
import logging
import os
import re
import resource
import time
import unicodedata
from pathlib import Path

DOCS, WORK = Path("/docs"), Path("/work")
MODELS = Path.home() / ".cache"
WITH_DOCLING = {
    ".pdf", ".docx", ".pptx", ".xlsx", ".html", ".htm", ".csv",
    ".png", ".jpg", ".jpeg", ".tif", ".tiff", ".bmp", ".webp",
}
PLAIN = {".md", ".txt"}
READER = "4"  # another number reads every file again


def converter(ocr):
    from docling.datamodel.accelerator_options import AcceleratorOptions
    from docling.datamodel.base_models import InputFormat
    from docling.datamodel.pipeline_options import EasyOcrOptions, PdfPipelineOptions, RapidOcrOptions
    from docling.document_converter import DocumentConverter, ImageFormatOption, PdfFormatOption

    options = PdfPipelineOptions()
    options.do_ocr = True  # only for pages and pictures without text of their own
    # Both would keep their models outside the volume, where the next
    # container, without the network, does not find them.
    if ocr == "easyocr":
        import easyocr

        # Without a graphics card it would shrink its model (quantize), and on
        # ARM (a Mac) the shrunk one reads nonsense. It is no faster either.
        easyocr.Reader = functools.partial(easyocr.Reader, quantize=False)
        # Docling drops lines that EasyOCR is less than 0.5 sure of, without a
        # word; in the test that took right lines with it.
        options.ocr_options = EasyOcrOptions(lang=["ko", "en"], confidence_threshold=0.2, model_storage_directory=str(MODELS / "easyocr"))
    else:
        # use_cls: it would first check each line for being upside down, and it
        # turned right lines around and read nonsense. In 125 pages of Korean
        # authorities, 75% of the text came out right with it, 96% without.
        options.ocr_options = RapidOcrOptions(lang=["korean"], use_cls=False, rapidocr_params={"Global.model_root_dir": str(MODELS / "rapidocr")})
    options.accelerator_options = AcceleratorOptions(num_threads=os.cpu_count() or 4)
    options.document_timeout = 1800
    return DocumentConverter(format_options={
        InputFormat.PDF: PdfFormatOption(pipeline_options=options),
        InputFormat.IMAGE: ImageFormatOption(pipeline_options=options),
    })


def scanned_pages(path):
    """The pages of a PDF with (almost) no text of their own."""
    import pypdfium2

    pdf = pypdfium2.PdfDocument(path)
    try:
        return sum(len(page.get_textpage().get_text_bounded().strip()) < 20 for page in pdf)
    finally:
        pdf.close()


def text_of(doc):
    """The text of each page, by its number; 0 for a file without pages."""
    how = {"traverse_pictures": True, "escape_html": False, "escape_underscores": False, "image_placeholder": ""}
    if not doc.pages:  # Word, Excel, a web page
        return {0: doc.export_to_markdown(**how)}
    return {n: doc.export_to_markdown(page_no=n, **how) for n in sorted(doc.pages)}


def without_long_numbers(text):
    """Of a table's rows that hold only numbers, the first 30 stay: nobody asks
    for one of 10,000 simulated days, and they would take hours to index."""
    out, numbers, left = [], 0, 0
    for line in [*text.split("\n"), ""]:
        table = line.startswith("|")
        if not table:
            numbers = 0
        elif not re.search(r"[^\W\d_]{2}", line):
            numbers += 1
            if numbers > 30:
                left += 1
                continue
        if left and not table:
            out.append(f"({left} more rows of numbers are not in the index.)")
            left = 0
        out.append(line)
    return "\n".join(out)


def read_one(path, kind, conv):
    if kind in PLAIN:
        return {0: path.read_text(encoding="utf-8", errors="replace")}, 0, 0
    scans = scanned_pages(path) if kind == ".pdf" else 0
    result = conv.convert(path)
    doc = result.document
    return text_of(doc), len(doc.pages), scans


def prepare(ocr):
    from PIL import Image, ImageDraw

    page = Image.new("RGB", (1240, 1754), "white")
    draw = ImageDraw.Draw(page)
    for i in range(12):
        draw.text((120, 150 + 90 * i), f"This is line {i} of a page to try the models.", fill="black", font_size=40)
    for name in ("easyocr", "rapidocr"):
        (MODELS / name).mkdir(parents=True, exist_ok=True)
    path = Path("/tmp/try.pdf")
    page.save(path)
    pages, _, _ = read_one(path, ".pdf", converter(ocr))
    if "line7" not in pages[1].replace(" ", ""):
        raise SystemExit(f"Docling did not read the page to try:\n{pages[1]}")
    print("Docling is ready.")


def main():
    logging.basicConfig(level=logging.ERROR)
    args = argparse.ArgumentParser()
    args.add_argument("--ocr", default="rapidocr")
    args.add_argument("--prepare", action="store_true")
    args = args.parse_args()
    if args.prepare:
        return prepare(args.ocr)

    import torch

    state = WORK / "files.json"
    last = json.loads(state.read_text(encoding="utf-8")) if state.exists() else {}
    before = last.get("files", {})
    now, conv = {}, None
    paths = sorted(p for p in DOCS.rglob("*") if p.is_file() and not any(part.startswith((".", "~$")) for part in p.relative_to(DOCS).parts))  # ~$: Office has a file open
    for i, path in enumerate(paths, 1):
        name = unicodedata.normalize("NFC", str(path.relative_to(DOCS)))
        kind = path.suffix.lower()
        key = hashlib.sha256(name.encode()).hexdigest()[:12]
        stat = path.stat()
        mark = f"{READER} {args.ocr} {stat.st_size} {stat.st_mtime_ns}"
        entry = {"name": name, "kind": kind, "mark": mark}
        now[key] = entry
        if kind not in WITH_DOCLING | PLAIN:
            entry["skipped"] = True
            print(f"  {i}/{len(paths)} not supported yet: {name}")
            continue
        if before.get(key, {}).get("mark") == mark and not before[key].get("error"):
            now[key] = before[key]
            print(f"  {i}/{len(paths)} as before: {name}")
            continue
        if conv is None and kind in WITH_DOCLING:
            conv = converter(args.ocr)
        start = time.time()
        try:
            pages, entry["pages"], entry["scans"] = read_one(path, kind, conv)
            pages = {n: without_long_numbers(text).strip() for n, text in pages.items() if text.strip()}
            if not pages:
                raise ValueError("no text found")
            entry["characters"] = sum(map(len, pages.values()))
            for old in (WORK / "text").glob(f"{key}*.md"):
                old.unlink()
            # Each page is a file of its own, so that the search finds the page
            # and not only the document. The name first: the search knows it too.
            for n, text in pages.items():
                (WORK / "text" / f"{key}-{n}.md").write_text(f"# {name}\n\n{text}\n", encoding="utf-8")
        except Exception as e:  # one bad file does not stop the others
            entry["error"] = f"{type(e).__name__}: {e}"[:300]
        entry["seconds"] = round(time.time() - start, 1)
        print(f"  {i}/{len(paths)} {'NOT READ' if 'error' in entry else 'read'} in {entry['seconds']} s: {name}", flush=True)
    for old in (WORK / "text").glob("*.md"):
        entry = now.get(old.stem.split("-")[0])
        if entry is None or "error" in entry or "skipped" in entry:
            old.unlink()
    memory = resource.getrusage(resource.RUSAGE_SELF).ru_maxrss * 1024
    state.write_text(json.dumps({
        "ocr": args.ocr, "gpu": torch.cuda.is_available(), "memory": max(memory, last.get("memory", 0)), "files": now,
    }, ensure_ascii=False, indent=1), encoding="utf-8")


main()
