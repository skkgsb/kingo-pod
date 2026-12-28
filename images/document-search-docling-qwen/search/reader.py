"""Reads one document after the other with Docling, in a process of its own:
it takes much memory, and a broken document may take it down. It gets a line
of JSON for each piece to read and answers with one; it ends when nobody is
there any more. The worker starts it when there is something to read."""

import io
import json
import logging
import os
import sys
import warnings

PICTURES = {".png", ".jpg", ".jpeg", ".tif", ".tiff", ".bmp", ".webp"}
PAGED = {".pdf"} | PICTURES  # read some pages at a time
WITH_DOCLING = PAGED | {".docx", ".pptx", ".xlsx", ".html", ".htm", ".csv"}
UNIT = {**dict.fromkeys(PAGED, "page"), ".pptx": "slide", ".xlsx": "sheet"}


def converter():
    from docling.datamodel.accelerator_options import AcceleratorOptions
    from docling.datamodel.base_models import InputFormat
    from docling.datamodel.pipeline_options import PdfPipelineOptions, RapidOcrOptions
    from docling.document_converter import DocumentConverter, PdfFormatOption

    options = PdfPipelineOptions(artifacts_path="/models/docling")
    options.do_ocr = True  # only for pages and pictures without text of their own
    # use_cls: it would first check each line for being upside down, and it
    # turned right lines around and read nonsense. In 125 pages of Korean
    # authorities, 75% of the text came out right with it, 96% without.
    ocr = "/models/rapidocr/"
    options.ocr_options = RapidOcrOptions(lang=["korean"], use_cls=False, det_model_path=ocr + "ch_PP-OCRv5_det_mobile.onnx",
        rec_model_path=ocr + "korean_PP-OCRv5_rec_mobile.onnx", cls_model_path=ocr + "ch_ppocr_mobile_v2.0_cls_mobile.onnx")
    options.accelerator_options = AcceleratorOptions(num_threads=os.cpu_count() or 4)
    return DocumentConverter(format_options={InputFormat.PDF: PdfFormatOption(pipeline_options=options)})


def as_pdf(path, first, count):
    """Pages of a picture as a PDF with pages of about A4, and how many the
    picture has. Docling takes each pixel for a point, so that a scan would
    be recognized at three times its size: slower, and with letters missing."""
    from PIL import Image, ImageOps

    pages = []
    with Image.open(path) as picture:
        of = getattr(picture, "n_frames", 1)
        for n in range(first - 1, min(of, first - 1 + count)):
            picture.seek(n)
            page = ImageOps.exif_transpose(picture).convert("RGBA")  # a phone writes how it was held
            pages.append(Image.new("RGB", page.size, "white"))
            pages[-1].paste(page, mask=page)
    pdf = io.BytesIO()
    pages[0].save(pdf, "PDF", save_all=True, append_images=pages[1:], quality=92, resolution=max(100, *(max(p.size) * 72 / 842 for p in pages)))
    pdf.seek(0)
    return pdf, of


def read(conv, path, kind, first, count):
    """Pages first to first + count - 1 of a PDF or a picture, or the whole of
    another document: {"pages": {number: text}, "of": how many it has}."""
    from docling.datamodel.base_models import ConversionStatus, DocumentStream

    from .text import decoded, parts, without_long_numbers

    how = {"traverse_pictures": True, "escape_html": False, "escape_underscores": False, "image_placeholder": ""}
    if kind not in PAGED:
        if kind == ".csv":  # Docling takes one that is not UTF-8 for a Western one
            with open(path, "rb") as f:
                path = DocumentStream(name="table.csv", stream=io.BytesIO(decoded(f.read()).encode()))
        result = conv().convert(path)
        doc = result.document
        if doc.pages:
            pages = {n: without_long_numbers(doc.export_to_markdown(page_no=n, **how)) for n in doc.pages}
        else:  # Word, a web page, a table
            pages = dict(enumerate(parts(without_long_numbers(doc.export_to_markdown(**how))), 1))
        whole = result.status == ConversionStatus.SUCCESS
        return {"pages": pages, "of": max(pages, default=0), "note": "" if whole else f"not all of it could be read: {problem(result)}"}
    begin = first  # of the pages in the PDF that Docling gets
    if kind in PICTURES:
        try:
            pdf, of = as_pdf(path, first, count)
        except Exception:
            return {"broken": "it is not a picture that can be opened"}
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
    result = conv().convert(path, page_range=(begin, begin + last - first))
    if result.status != ConversionStatus.SUCCESS:
        return {"error": problem(result)}
    return {"pages": {n: without_long_numbers(result.document.export_to_markdown(page_no=n - first + begin, **how)) for n in range(first, last + 1)}, "of": of}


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
    made = []

    def conv():
        if not made:
            made.append(converter())
        return made[0]

    for line in sys.stdin:
        try:
            answer = read(conv, **json.loads(line))
        except Exception as e:  # one bad document does not stop the others
            answer = {"error": f"{type(e).__name__}: {e}"[:200]}
        answers.write(json.dumps(answer) + "\n")
        answers.flush()


if __name__ == "__main__":
    main()
