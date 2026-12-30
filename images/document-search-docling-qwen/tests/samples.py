"""Made-up documents for whole.py: PDFs with text, scans in Korean and
English, Word, PowerPoint, Excel, text, a HWP file, a broken PDF and one with a
password, and a long PDF, a long scan and a long table for the memory.

  samples.py <folder for the chair> <folder for the course>"""

import random
import sys
from pathlib import Path

from docx import Document
from openpyxl import Workbook
from pptx import Presentation
from PIL import Image, ImageDraw, ImageFilter, ImageFont
from reportlab.lib.pagesizes import A4
from reportlab.lib.utils import ImageReader
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.pdfgen import canvas

FONT = next(f for f in (
    "/usr/share/fonts/truetype/nanum/NanumGothic.ttf",
    "/System/Library/Fonts/Supplemental/AppleGothic.ttf",
) if Path(f).exists())
out, course = Path(sys.argv[1]), Path(sys.argv[2])
(out / "rules").mkdir(parents=True, exist_ok=True)
course.mkdir(parents=True, exist_ok=True)
pdfmetrics.registerFont(TTFont("Nanum", FONT))


def pdf(name, pages, password=None, size=A4, image=None, at=()):
    """image: a picture in each page, at (x, y, width)."""
    c = canvas.Canvas(str(out / name), pagesize=size, encrypt=password)
    for lines in pages:
        y = 780
        for i, line in enumerate(lines):
            c.setFont("Nanum", 18 if i == 0 else 11)
            c.drawString(60, y, line)
            y -= 34 if i == 0 else 19
        if image:
            x, y, width = at
            c.drawImage(ImageReader(image), x, y, width, width * image.height / image.width)
        c.showPage()
    c.save()


def picture(lines):
    """A page as a scanner gives it, a little crooked and grey."""
    page = Image.new("L", (1654, 2339), 250)
    draw = ImageDraw.Draw(page)
    y = 180
    for i, line in enumerate(lines):
        draw.text((170, y), line, fill=30, font=ImageFont.truetype(FONT, 52 if i == 0 else 34))
        y += 110 if i == 0 else 62
    return page.rotate(random.uniform(-0.8, 0.8), fillcolor=250).filter(ImageFilter.GaussianBlur(0.7)).convert("RGB")


def scan(name, pages):
    """Pictures of pages, without any text layer."""
    random.seed(7)
    images = [picture(lines) for lines in pages]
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
scan("Lease.tif", [
    ["Lease of the copy machine", "The machine stands on the second floor."],
    ["Costs", "The lease costs 90,000 won each month and ends in March 2028."],
])
scan("Library letter.pdf", [
    ["Opening hours of the library", "During the winter break the library closes at 17:00.", "On Saturdays it stays closed.", "Books can be returned at the gate at any time."],
])
pdf("Exam regulations.pdf", [
    ["Exam regulations", "A student who is ill hands in a certificate within three days.", "The make-up exam takes place in the last week of the term."],
    ["Grades", "At most 35 percent of a class can get an A.", "Appeals are possible within one week."],
])
# a sentence that goes on after the end of its page
pdf("Archive.pdf", [
    ["The archive of the school", "The archive is on the first floor behind the copy machine, and", "it is open on Tuesdays from nine to eleven. The keys are kept by the"],
    ["secretary of the dean, in the red cabinet next to the window, and", "a second pair is with the guard at the main gate."],
])
# real text and a picture of text in one page: below it, beside it, and small
# in the page of a poster (A0)
letter = picture(["Repair of the elevator", "The elevator stands still on 14 July from 9:00 to 12:00.", "Please take the stairs behind the office."]).crop((0, 100, 1654, 500))
pdf("Notice.pdf", [["Notice of the office", "The picture shows the letter of the repair company."]], image=letter, at=(60, 560, 475))
pdf("Notes.pdf", [["Our notes", "Ask the porter for the key.", "Tell the third floor in time.", "Put a sign on every door."]], image=letter, at=(260, 700, 320))
pdf("Poster.pdf", [["The house in numbers", "It has four floors and one elevator."]], size=(2384, 3370), image=letter, at=(1500, 2500, 500))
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
(out / "비품.csv").write_bytes("비품,보관 장소\r\n빔프로젝터,3층 창고\r\n노트북,행정실\r\n".encode("cp949"))  # as Excel writes it in Korea
(out / "주차.txt").write_bytes("방문객 주차는 C구역입니다. 정기권은 총무팀에서 받습니다.\n".encode("cp949"))
pdf("Locked.pdf", [["Nobody reads this"]], password="secret")

p = Presentation()
for title, body in (("Term plan", "The course has fourteen weeks."), ("Grading", "The group project counts 40 percent."), ("Excursion", "In week nine we visit the harbour of Incheon.")):
    slide = p.slides.add_slide(p.slide_layouts[1])
    slide.shapes.title.text, slide.placeholders[1].text = title, body
p.save(course / "Course.pptx")

# for the memory: 100 pages of text, every fourth with a table, 24 scanned
# pages, a table with 20,000 rows of numbers
random.seed(3)
nouns = "supply demand warehouse truck bakery price order forecast customer stock season route driver shelf invoice contract".split()
line = lambda: " ".join(random.choice(nouns) for _ in range(13)).capitalize() + "."
c = canvas.Canvas(str(course / "Long book.pdf"), pagesize=A4)
for n in range(1, 101):
    c.setFont("Nanum", 16)
    c.drawString(60, 790, f"Chapter {n}")
    c.setFont("Nanum", 9)
    for i in range(34):
        c.drawString(60, 765 - 13 * i, line() if (n, i) != (87, 20) else "The lighthouse keeper of Busan counts 4711 ships in a year.")
    for x in range(6 if n % 4 == 0 else 0):
        c.line(60 + 90 * x, 300, 60 + 90 * x, 140)
    for y in range(11 if n % 4 == 0 else 0):
        c.line(60, 140 + 16 * y, 510, 140 + 16 * y)
        if y < 10:
            for x in range(5):
                c.drawString(65 + 90 * x, 144 + 16 * y, random.choice(nouns) if x == 0 else str(random.randint(1, 9999)))
    c.showPage()
c.save()
out = course
scan("Long scan.pdf", [[f"Letter {n}", *[line()[:70] for _ in range(24)], *(["The violin of the dean is kept in room 5021."] if n == 17 else [])] for n in range(1, 25)])
w = Workbook()
w.active.title = "Simulation"
w.active.append(["Day", "Demand", "Profit"])
for day in range(20000):
    w.active.append([day, random.randint(50, 150), random.random() * 100])
w.create_sheet("Result").append(["The bakery should make 115 cakes a day"])
w.save(course / "Bakery.xlsx")
