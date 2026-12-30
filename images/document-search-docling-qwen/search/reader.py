"""Reads one document after the other, with Docling, in a process of its own:
it takes much memory, and a broken document may take it down. The worker holds
the class Reader, which starts the process when there is something to read,
gives it a line of JSON for each piece and gets one back."""

import functools
import io
import json
import logging
import os
import select
import subprocess
import sys
import time
import warnings
from pathlib import Path
from typing import NamedTuple

from .text import decoded, parts, without_long_numbers

READER = "1"  # another number reads every document again
MEMORY = 2 << 30  # above it, the process starts anew
IDLE = 60  # seconds without work until it ends: its models take some to load
# Half of the processors: with all of them a scan took 0.9 s a page, and 3.6 as
# soon as another program worked too; with half of them 1.2 and 1.6.
THREADS = max(2, (os.cpu_count() or 4) // 2)


class Kind(NamedTuple):
    unit: str  # what its pages are called
    at_once: int  # how many of them are read at a time; 0: all
    most: int  # MB; a larger file is not read


PICTURES = (".png", ".jpg", ".jpeg", ".tif", ".tiff", ".bmp", ".webp")
KINDS = {
    ".pdf": Kind("page", 10, 300),
    **dict.fromkeys(PICTURES, Kind("page", 2, 300)),  # a page of 600 dpi takes 100 MB
    ".docx": Kind("part", 0, 300),
    ".pptx": Kind("slide", 0, 300),
    ".xlsx": Kind("sheet", 0, 300),
    **dict.fromkeys((".html", ".htm", ".csv", ".md", ".txt"), Kind("part", 0, 20)),
}


def kind_of(name):
    return os.path.splitext(name)[1].lower()


class Reader:
    """The worker's side."""

    def __init__(self):
        self.child, self.used = None, 0

    def read(self, seconds, **piece):
        if self.child and self.child.poll() is not None:  # it ended while it waited, when memory was short
            self.stop()
        if self.child is None:
            # a session of its own: when the container stops, everybody else in
            # it gets the signal, and a document whose reader ends counts as broken
            self.child = subprocess.Popen([sys.executable, "-m", "search.reader"], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                text=True, encoding="utf-8", start_new_session=True)
        try:
            self.child.stdin.write(json.dumps(piece) + "\n")
            self.child.stdin.flush()
            if not select.select([self.child.stdout], [], [], seconds)[0]:
                self.stop()
                return {"error": f"it took longer than {seconds // 60} minutes"}
            answer = json.loads(self.child.stdout.readline())
        except (OSError, ValueError):
            self.stop()
            return {"error": "reading it took too much memory, or it is broken"}
        self.used = time.monotonic()
        if self.memory() > MEMORY:
            self.stop()
        return answer

    def memory(self):
        try:
            return int(Path(f"/proc/{self.child.pid}/statm").read_text().split()[1]) * os.sysconf("SC_PAGE_SIZE")
        except OSError:
            return 0

    def rest(self):
        if time.monotonic() > self.used + IDLE:
            self.stop()

    def stop(self):
        if self.child:
            self.child.kill()
            self.child.communicate()
            self.child = None


# ---- in the process


@functools.cache
def converter():
    from docling.datamodel.accelerator_options import AcceleratorOptions
    from docling.datamodel.base_models import InputFormat
    from docling.datamodel.pipeline_options import PdfPipelineOptions, RapidOcrOptions
    from docling.document_converter import DocumentConverter, PdfFormatOption
    from docling.models.postprocessing.reading_order_rb import ReadingOrderPredictor
    from docling.models.stages.ocr.rapid_ocr_model import RapidOcrModel
    from docling_core.types.doc import BoundingBox, CoordOrigin

    # Docling joins a paragraph that goes on after the end of its page, and
    # counts all of it to the first page: the second one lost its beginning,
    # and a page of one paragraph lost everything.
    ReadingOrderPredictor.predict_merges = lambda self, sorted_elements: {}

    # Docling gives RapidOCR one block of the page after the other. A heading
    # on its own is enlarged so much that it falls apart: "Costs" became
    # ".osts". So it gets the whole page as soon as one block needs it; a scan
    # also takes less time then. Docling drops each line that touches real
    # text of the page, with what a picture in the same line says.
    blocks = RapidOcrModel.get_ocr_rects

    def whole_page(self, page):
        return blocks(self, page) and [BoundingBox(l=0, t=0, r=page.size.width, b=page.size.height, coord_origin=CoordOrigin.TOPLEFT)]

    RapidOcrModel.get_ocr_rects = whole_page

    options = PdfPipelineOptions(artifacts_path="/models/docling")
    options.do_ocr = True  # only for pages and pictures without text of their own
    # use_cls: it would first check each line for being upside down, and it
    # turned right lines around and read nonsense. In 125 pages of Korean
    # authorities, 75% of the text came out right with it, 96% without.
    ocr = "/models/rapidocr/"
    options.ocr_options = RapidOcrOptions(lang=["korean"], use_cls=False, det_model_path=ocr + "ch_PP-OCRv5_det_mobile.onnx",
        rec_model_path=ocr + "korean_PP-OCRv5_rec_mobile.onnx", cls_model_path=ocr + "ch_ppocr_mobile_v2.0_cls_mobile.onnx",
        # RapidOCR makes a page smaller, to 2000 pixels, and then the gaps
        # between Korean words get lost: 49% of the words came out right.
        # Now it only finds the lines at that size and reads them as they
        # are: 54%, with the same memory. (Lines found at the full size: 57%,
        # and 0.35 GB more.)
        rapidocr_params={"Global.max_side_len": 2600, "Det.limit_type": "max", "Det.limit_side_len": 2000})
    options.accelerator_options = AcceleratorOptions(num_threads=THREADS)
    return DocumentConverter(format_options={InputFormat.PDF: PdfFormatOption(pipeline_options=options)})


def as_pdf(path, first, count):
    """Pages of a picture as a PDF with pages of about A4 (None when it has
    none of them), and how many the picture has. Docling takes each pixel for
    a point, so that a scan would be recognized at three times its size:
    slower, and with letters missing."""
    import numpy as np
    from PIL import Image, ImageOps

    pages = []
    with Image.open(path) as picture:
        of = getattr(picture, "n_frames", 1)
        for n in range(first - 1, min(of, first - 1 + count)):
            picture.seek(n)
            page = ImageOps.exif_transpose(picture)  # a phone writes how it was held
            if page.mode[0] in "IF":  # more than 256 greys: convert makes nearly all of them white
                points = np.asarray(page).astype(float)
                page = Image.fromarray((points.clip(0) * 255 / max(1, points.max())).astype("uint8"))
            page = page.convert("RGBA")
            pages.append(Image.new("RGB", page.size, "white"))
            pages[-1].paste(page, mask=page)
    if not pages:
        return None, of
    pdf = io.BytesIO()
    pages[0].save(pdf, "PDF", save_all=True, append_images=pages[1:], quality=92, resolution=max(100, *(max(p.size) * 72 / 842 for p in pages)))
    pdf.seek(0)
    return pdf, of


def read(path, kind, first, count):
    """Pages first to first + count - 1 of a PDF or a picture, or the whole of
    another document: {"pages": {number: text}, "of": how many it has}."""
    if kind in (".md", ".txt"):
        with open(path, "rb") as f:
            return in_parts(decoded(f.read()))

    from docling.datamodel.base_models import ConversionStatus, DocumentStream

    how = {"traverse_pictures": True, "escape_html": False, "escape_underscores": False, "image_placeholder": ""}
    if not count:
        if kind == ".csv":  # Docling takes one that is not UTF-8 for a Western one
            with open(path, "rb") as f:
                path = DocumentStream(name="table.csv", stream=io.BytesIO(decoded(f.read()).encode()))
        result = converter().convert(path)
        doc = result.document
        note = "" if result.status == ConversionStatus.SUCCESS else f"not all of it could be read: {problem(result)}"
        if not doc.pages:  # Word, a web page, a table
            return {**in_parts(doc.export_to_markdown(**how)), "note": note}
        return {"pages": {n: without_long_numbers(doc.export_to_markdown(page_no=n, **how)) for n in doc.pages}, "of": max(doc.pages), "note": note}

    begin = first  # of the pages in the PDF that Docling gets
    if kind in PICTURES:
        from PIL import UnidentifiedImageError

        try:
            pdf, of = as_pdf(path, first, count)
        except UnidentifiedImageError:
            return {"broken": "it is not a picture that can be opened"}
        if pdf:
            path, begin = DocumentStream(name="picture.pdf", stream=pdf), 1
    else:
        import pypdfium2

        try:
            pdf = pypdfium2.PdfDocument(path)
            of = len(pdf)
            pdf.close()
        except pypdfium2.PdfiumError as e:
            return {"broken": "it needs a password" if "assword" in str(e) else "it is not a PDF that can be opened"}
    last = min(of, first + count - 1)
    if first > last:  # the one before it was the last, and failed
        return {"pages": {}, "of": of}
    result = converter().convert(path, page_range=(begin, begin + last - first))
    if result.status != ConversionStatus.SUCCESS:
        return {"error": problem(result)}
    return {"pages": {n: without_long_numbers(result.document.export_to_markdown(page_no=n - first + begin, **how)) for n in range(first, last + 1)}, "of": of}


def in_parts(text):
    pages = dict(enumerate(parts(without_long_numbers(text)), 1))
    return {"pages": pages, "of": len(pages)}


def problem(result):
    return "; ".join(e.error_message for e in result.errors)[:200] or result.status.value


def main():
    os.nice(10)  # the apps and the search come first
    with open("/proc/self/oom_score_adj", "w") as f:
        f.write("1000")  # when memory is short, this process goes, not the search
    warnings.filterwarnings("ignore")
    logging.disable(logging.CRITICAL)
    answers = os.fdopen(os.dup(1), "w", encoding="utf-8")
    os.dup2(2, 1)  # what a library prints is no answer
    for line in sys.stdin:
        try:
            answer = read(**json.loads(line))
        except Exception as e:  # one bad document does not stop the others
            answer = {"error": f"{type(e).__name__}: {e}"[:200]}
        answers.write(json.dumps(answer) + "\n")
        answers.flush()


if __name__ == "__main__":
    main()
