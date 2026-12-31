"""Text without files or models: how a page is cut into passages, and how a
question becomes the words to look for."""

import bisect
import codecs
import re
import unicodedata
from itertools import accumulate

# A passage holds at most SIZE of the model's tokens (about 300 English words
# or half a page of Korean), and OVERLAP of them are in the next one too, so
# that a sentence at a cut is whole in one of them. With 900 the right page
# came first a little less often (60 of 100 questions, with 450 it was 65),
# and an agent gets twice the text for each hit.
SIZE, OVERLAP = 450, 70

# Why a file of a cloud folder cannot be opened (folder.why). kp counts these
# (status.py), and tells the student how to keep them on the computer.
ONLY_ONLINE = "only online, not on this computer"

# Chinese characters, kana and Hangul
CJK = "\u1100-\u11ff\u3040-\u30ff\u3130-\u318f\u3400-\u4dbf\u4e00-\u9fff\uac00-\ud7af\uf900-\ufaff"


def nfc(text):
    """A Mac may write ü and 한 as several characters; here they are one. Half
    a character, as a broken PDF may have it, does not go into the index."""
    return unicodedata.normalize("NFC", text.encode("utf-8", "replace").decode())


def decoded(data):
    """The text of a file that does not say how it is written: UTF-8, or what
    Windows wrote (UTF-16, in Korea CP949, elsewhere CP1252)."""
    if data.startswith((codecs.BOM_UTF16_LE, codecs.BOM_UTF16_BE)):
        text = data.decode("utf-16", "replace")
    else:
        try:
            text = data.decode("utf-8-sig")
        except UnicodeDecodeError:
            text, high = data.decode("utf-8-sig", "replace"), len(re.findall(rb"[\x80-\xff]", data))
            if text.count("\ufffd") * 10 > high:  # more than some damage
                # CP949 takes Western text too: dean’s would become dean뭩. The
                # usual Hangul is two bytes that Western text hardly has.
                korean = 4 * len(re.findall(rb"[\xb0-\xc8][\xa1-\xfe]", data)) > high
                text = data.decode("cp949" if korean else "cp1252", "replace")
    return text.replace("\r\n", "\n").replace("\r", "\n")


def cut(text, lengths, size=SIZE, overlap=OVERLAP):
    """The passages of a text as (start, stop) in characters. lengths: how many
    bytes each of its tokens has. A cut is best before a heading, then after an
    empty line, then at the end of a line."""
    if len(lengths) <= size:
        return [(0, len(text))] if text.strip() else []
    ends = list(accumulate(lengths))  # where each token ends, in bytes
    starts = list(accumulate((len(c.encode()) for c in text), initial=0))  # and where each character begins
    char = {b: i for i, b in enumerate(starts)}
    lines = []  # (tokens before the line, how good a cut before it is, character)
    for m in re.finditer(r"\n+(?=(#{1,6} )?)", text):
        good = 3 if m[1] else 2 if len(m[0]) > 1 else 1
        lines.append((bisect.bisect_left(ends, starts[m.end()]) + 1, good, m.end()))
    tokens = [n for n, _, _ in lines]

    def token(n):
        """The first character that begins at token n or after it."""
        b = ends[n - 1]
        while b not in char:
            b += 1
        return char[b]

    out, first, start = [], 0, 0  # the passage's first token and character
    while len(ends) - first > size:
        a, b = bisect.bisect_left(tokens, first + size * 7 // 10), bisect.bisect_right(tokens, first + size)
        if a < b:
            after, _, stop = max(lines[a:b], key=lambda c: (c[1], c[0]))
        else:  # one long line: a word at the cut is whole in the next passage
            out.append((start, token(first + size)))
            first += size - overlap
            start = token(first)
            continue
        out.append((start, stop))
        back = bisect.bisect_left(tokens, max(after - overlap, first + 1))
        first, start = (tokens[back], lines[back][2]) if back < len(lines) and tokens[back] < after else (after, stop)
    out.append((start, len(text)))
    return [(a, b) for a, b in out if text[a:b].strip()]


def spaced(text):
    """The text for the index of words: each Chinese, Japanese or Korean
    character is a word of its own, so that 월세 is found in 월세는."""
    return re.sub(f"([{CJK}])", r" \1 ", text)


# Words that say nothing about what is asked
DULL = set(
    "a an and are as at be by can do does for from has have how i in is it many much must my of on or our the there this to was we "
    "what when where which who whom whose why will with you your "
    "am an auf aus bei bis das dass dem den der des die diese dürfen ein eine einem einen einer eines es für gibt haben hat ich im in "
    "ist kann können man mein mit muss nach nicht oder sie sind über um und uns von vor wann war warum was welche welchem welchen "
    "welcher welches wenn wer werden wie wir wird wo wofür zu zum zur".split()
)
# the particle at the end of a Korean word, also after KTX, 2026 or DEC-0054
PARTICLE = re.compile(r"^(.*?[^\W_]{2})(으로|에서|에게|까지|부터|은|는|이|가|을|를|의|에|로|과|와|도|만)$")


def words(question):
    """The words of a question that say something, the longest first."""
    out = {}
    for word in re.sub(r"[^\w.,\-]+|_|(?<!\d),|,(?!\d)", " ", question).split():  # 120,000 stays one
        word = word.strip(".-")
        if len(word) < 2 or word.lower() in DULL:
            continue
        particle = PARTICLE.match(word)
        out[particle[1] if particle else word] = None
    return sorted(out, key=len, reverse=True)[:40]


def match(word):
    """The word as SQLite's full text search wants it: a word also finds the
    longer ones that begin with it; what is cut in the index too (DEC-0054,
    월세) is found as a phrase."""
    parts = re.findall(r"\w+", spaced(word))
    if len(parts) == 1:
        return f'"{parts[0]}"*'
    return '"' + " ".join(parts) + '"' if parts else None


def without_long_numbers(text):
    """Of a table's rows without any letter, the first 30 stay: nobody asks for
    one of 10,000 simulated days, and they would take hours to index."""
    out, numbers = [], 0
    for line in [*text.split("\n"), ""]:
        if not line.startswith("|"):
            if numbers > 30:
                out.append(f"({numbers - 30} more rows of numbers are not in the index.)")
            numbers = 0
        elif not re.search(r"[^\W\d_]", re.sub(r"(?<=\d)[eE](?=[-+]?\d)", "", line)):  # 1.5E-05 is a number
            numbers += 1
            if numbers > 30:
                continue
        out.append(line)
    return "\n".join(out).strip()


def parts(text, size=6000):
    """A text without pages (Word, Markdown, a web page) in parts of about a
    page or two, cut before a heading or a paragraph."""
    out, start = [], 0
    while len(text) - start > size * 3 // 2:
        window = text[start + size // 2 : start + size]
        at = max((m.start() + 1 for m in re.finditer(r"\n#{1,6} ", window)), default=0) or window.rfind("\n\n") + 1 or window.rfind("\n") + 1 or len(window)
        out.append(text[start : start + size // 2 + at])
        start += size // 2 + at
    out.append(text[start:])
    return [p.strip() for p in out if p.strip()]
