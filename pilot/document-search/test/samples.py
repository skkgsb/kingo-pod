"""Made-up documents for the CI: PDFs with text, scans in Korean and
English, Word, Excel, Markdown, a HWP file and a broken PDF."""

import random
import sys
from pathlib import Path

from docx import Document
from openpyxl import Workbook
from PIL import Image, ImageDraw, ImageFilter, ImageFont
from reportlab.lib.pagesizes import A4
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.pdfgen import canvas

FONT = next(f for f in (
    "/usr/share/fonts/truetype/nanum/NanumGothic.ttf",
    "/System/Library/Fonts/Supplemental/AppleGothic.ttf",
) if Path(f).exists())
out = Path(sys.argv[1])
(out / "rules").mkdir(parents=True, exist_ok=True)
pdfmetrics.registerFont(TTFont("Nanum", FONT))


def pdf(name, pages):
    c = canvas.Canvas(str(out / name), pagesize=A4)
    for lines in pages:
        y = 780
        for i, line in enumerate(lines):
            c.setFont("Nanum", 18 if i == 0 else 11)
            c.drawString(60, y, line)
            y -= 34 if i == 0 else 19
        c.showPage()
    c.save()


def scan(name, pages):
    """Pictures of pages, a little crooked and grey, without any text layer."""
    random.seed(7)
    images = []
    for lines in pages:
        page = Image.new("L", (1654, 2339), 250)
        draw = ImageDraw.Draw(page)
        y = 180
        for i, line in enumerate(lines):
            draw.text((170, y), line, fill=30, font=ImageFont.truetype(FONT, 52 if i == 0 else 34))
            y += 110 if i == 0 else 62
        page = page.rotate(random.uniform(-0.8, 0.8), fillcolor=250).filter(ImageFilter.GaussianBlur(0.7))
        images.append(page.convert("RGB"))
    images[0].save(out / name, save_all=True, append_images=images[1:], resolution=200)


pdf("rules/Travel rules 2026.pdf", [
    ["Travel rules", "These rules hold for all trips of the members of the school.", "A trip needs an approval before it starts."],
    ["Hotels and meals", "In Seoul the school pays up to 150,000 won for a night.", "In Busan it pays up to 120,000 won for a night.", "Breakfast is not paid on its own."],
    ["Trains and flights", "KTX tickets are paid in the standard class.", "Flights within Korea need a reason."],
])
scan("출장 안내.pdf", [
    ["국내 출장 안내", "이 안내는 교직원의 국내 출장에 적용됩니다.", "출장 전에 부서장의 승인을 받아야 합니다."],
    ["신청과 정산", "출장 신청은 출발 7일 전까지 제출해야 합니다.", "영수증은 출장 후 14일 이내에 제출합니다.", "숙박비는 1박에 최대 120,000원입니다."],
])
scan("Library letter.pdf", [
    ["Opening hours of the library", "During the winter break the library closes at 17:00.", "On Saturdays it stays closed.", "Books can be returned at the gate at any time."],
])
pdf("Exam regulations.pdf", [
    ["Exam regulations", "A student who is ill hands in a certificate within three days.", "The make-up exam takes place in the last week of the term."],
    ["Grades", "At most 35 percent of a class can get an A.", "Appeals are possible within one week."],
])
pdf("Lab safety.pdf", [["Lab safety", "Wear glasses at all times.", "Food is not allowed in the lab.", "The next extinguisher hangs beside the door."]])
pdf("장학금 규정.pdf", [["장학금 규정", "성적 장학금은 평점 3.8 이상인 학생에게 지급됩니다.", "신청 기간은 매년 2월과 8월입니다."]])

d = Document()
d.add_heading("Minutes of the meeting in May", 1)
d.add_paragraph("The committee chose the Italian caterer for the summer party.")
d.add_paragraph("The next meeting is on 12 June in room 9B112.")
d.save(out / "Minutes May.docx")

w = Workbook()
s = w.active
s.title = "Budget"
for row in [("Item", "Amount in won"), ("Guest lectures", 4200000), ("Student helpers", 9600000), ("Software licences", 3100000)]:
    s.append(row)
w.save(out / "Budget 2026.xlsx")

(out / "Parking.md").write_text("# Parking\n\nGuests park in lot C. The barrier opens with the code from the front desk.\n", encoding="utf-8")
(out / "기안문.hwp").write_bytes(b"\xd0\xcf\x11\xe0 not a real one")
(out / "broken.pdf").write_bytes(b"%PDF-1.7 this ends too early")
