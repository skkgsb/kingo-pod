#!/bin/bash
# soffice: LibreOffice for the agent, which runs in a container of its own,
# outside the sandbox (part P). It sends each file to the container with
# curl and writes the PDF, as soffice --headless --convert-to pdf would.
# kingo writes this file before each session (kingo 2.0, internal/tools).
set -u
url=${KINGO_LIBREOFFICE_URL:-}
if [ -z "$url" ]; then
	echo "soffice: LibreOffice does not run for this project, so nothing was converted. Do not look for a way around it, such as another LibreOffice or a compiler. Tell the student: kp projects libreoffice on in the project's folder gives it LibreOffice, then start the agent again. If it has LibreOffice already, kingo-pod said at the start why it did not start." >&2
	exit 1
fi

# the switches first, wherever they stand; soffice's other switches, such
# as --headless or -env:UserInstallation=…, mean nothing here
to= outdir=. value=
for arg; do
	case $value in
	to) to=$arg value= ; continue ;;
	outdir) outdir=$arg value= ; continue ;;
	skip) value= ; continue ;;
	esac
	case $arg in
	--convert-to) value=to ;;
	--convert-to=*) to=${arg#*=} ;;
	--outdir) value=outdir ;;
	--outdir=*) outdir=${arg#*=} ;;
	--printer-name | --pt) value=skip ;;
	esac
done
case $to in
pdf | pdf:*) ;;
*)
	echo "soffice: here LibreOffice only turns files into PDF: soffice --headless --convert-to pdf --outdir <folder> <file>. It runs in a container outside the sandbox, and nothing else comes back from it." >&2
	exit 2
	;;
esac

# convert sends the file $1 and writes <outdir>/<its name>.pdf.
convert() {
	local in=$1 base out tmp quoted
	if [ ! -f "$in" ]; then
		echo "soffice: $in is not a file." >&2
		return 1
	fi
	base=${in##*/}
	out=$outdir/${base%.*}.pdf
	tmp=$out.part.$$
	mkdir -p "$outdir" || return 1
	# curl's -F takes the file's name between quotes, with \ and " escaped
	quoted=${in//\\/\\\\}
	quoted=${quoted//\"/\\\"}
	if curl -sS --noproxy '*' --fail-with-body --max-time 600 -o "$tmp" -F "files=@\"$quoted\"" "$url/forms/libreoffice/convert"; then
		mv -f "$tmp" "$out" && echo "convert $in -> $out (LibreOffice in its container)"
		return
	fi
	if [ -s "$tmp" ]; then
		cat "$tmp" >&2
		echo >&2
	fi
	rm -f "$tmp"
	echo "soffice: LibreOffice could not convert $in." >&2
	return 1
}

status=0 value=
for arg; do
	if [ -n "$value" ]; then
		value=
		continue
	fi
	case $arg in
	--convert-to | --outdir | --printer-name | --pt) value=1 ;;
	-*) ;;
	*) convert "$arg" || status=1 ;;
	esac
done
exit $status
