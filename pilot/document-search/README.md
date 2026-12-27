# Pilot: document search

Does hybrid search find the right pages in real documents, also in Korean
and in scans? This pilot answers that before kingo-pod gets an app for it.
[Docling](https://github.com/docling-project/docling) reads the documents,
[qmd](https://github.com/tobi/qmd) searches them, both in Podman on one
computer: Linux, or a Mac.

**Get it:**

```sh
git clone -b pilot/document-search https://github.com/skkgsb/kingo-pod ~/document-search-pilot
```

**Put 20 to 50 documents into a folder of their own,** also scans. It reads
PDF, Word, PowerPoint, Excel, pictures, web pages, Markdown and text. HWP
files and the old Word format are not supported yet; the report names them.
Copy the files; do not name a OneDrive or iCloud folder itself, because some
of its files may be online only.

**Run it once, and it makes the file for your questions:**

```sh
cd ~/document-search-pilot/pilot/document-search && ./run.sh ~/pilot-documents
```

**Write about ten real questions** into `questions.txt`, one per line, with
a part of the name of the file that has the answer. Then run the same line
again. The first time, it downloads about 5 GB, and with a graphics card
about 8 GB.

**Read the report,** `work/report.html`: for each question the best hits by
words, by meaning, by both mixed, and by both put in order by a second
model. That model needs over 2 GB of memory more, so the question is whether
it finds more. The report holds passages from your documents.
`work/summary.txt` has only numbers.

**Scanned pages read badly?** EasyOCR reads them. Try the other program,
RapidOCR: `OCR=rapidocr ./run.sh ~/pilot-documents`. In the made-up Korean
scan of the test, EasyOCR made two small mistakes, one of them in a number;
RapidOCR lost most of one page. Check a number from a scan in the original.

## What stays on the computer

The documents, their text, the index and the report. The containers have the
internet only to fetch their models, before they see a document. The folder
is mounted read-only.

## On a Mac

**Stop the apps of kingo-pod first,** with `kp down`: the pilot shares their
memory, and it wants 6 GB. `run.sh` says so when Podman's machine has less.
The containers cannot use the graphics part of a Mac's processor, so a Mac
reads and searches with the processor alone.

## The graphics card

Podman reaches an NVIDIA card through NVIDIA's container toolkit. On Ubuntu:

```sh
curl -fsSL https://nvidia.github.io/libnvidia-container/gpgkey | sudo gpg --dearmor --yes -o /usr/share/keyrings/nvidia-container-toolkit-keyring.gpg && curl -fsSL https://nvidia.github.io/libnvidia-container/stable/deb/nvidia-container-toolkit.list | sed 's#deb https://#deb [signed-by=/usr/share/keyrings/nvidia-container-toolkit-keyring.gpg] https://#g' | sudo tee /etc/apt/sources.list.d/nvidia-container-toolkit.list && sudo apt-get update && sudo apt-get install -y nvidia-container-toolkit && sudo nvidia-ctk cdi generate --output=/etc/cdi/nvidia.yaml
```

After an update of NVIDIA's driver, run the last command of that line again.
Without a graphics card: `CPU=1 ./run.sh ~/pilot-documents`.

## Take it away again

```sh
podman volume rm document-search-pilot-docling document-search-pilot-qmd; podman rmi localhost/document-search-pilot:qmd-2.9.0; podman images | grep docling-serve
```

The volume `document-search-pilot-qmd` holds the text of your documents.
Then delete the folder `~/document-search-pilot`, and with `podman rmi` the
Docling image that the last command names.
