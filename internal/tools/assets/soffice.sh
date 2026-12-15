#!/bin/bash
# soffice: LibreOffice for the agent, which runs in a container of its own,
# outside the sandbox (parts P and S). It sends each file to the container
# with curl and writes what comes back, as soffice would:
#   --convert-to pdf (Gotenberg), docx, pptx or xlsx (kingo-office) into
#   --outdir;
#   the two macros of Anthropic's office skills on a file, which comes back
#   changed in place: RecalculateAndSave (the xlsx skill's recalc.py) and
#   AcceptAllTrackedChanges (the docx skill's accept_changes.py). The
#   container runs its own copy of each; no other macro runs;
#   --terminate_after_init, with which those skills first make a profile
#   for their macro: here only the profile's folder for the macro.
# kingo writes this file before each session (kingo 2.0, internal/tools).
set -u
# the skills' soffice.py preloads its helper for Unix sockets (built with
# gcc under Linux); curl needs none
unset LD_PRELOAD
url=${KINGO_LIBREOFFICE_URL:-}

# the switches, wherever they stand, and the files; soffice's other
# switches, such as --headless or --norestore, mean nothing here
to= outdir=. value= profile= init= macro= files=()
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
	-env:UserInstallation=*) profile=${arg#*=} ;;
	--terminate_after_init | -terminate_after_init) init=1 ;;
	vnd.sun.star.script:*) macro=$arg ;;
	-*) ;;
	*) files+=("$arg") ;;
	esac
done

# profileDir is the folder of the profile's file:// address (also
# file://localhost/…), %-decoded as Python's Path.as_uri() writes it; ""
# without one. A \ of the address stays one: printf %b reads only the
# %-codes as escapes.
profileDir() {
	case $profile in
	file://*)
		local p=${profile#file://}
		p=${p#localhost}
		p=${p//\\/\\\\}
		printf '%b' "${p//\%/\\x}"
		;;
	esac
}

if [ -n "$init" ]; then
	# no container needed: what the skills look for after it is the folder
	# where they then write their macro
	dir=$(profileDir)
	if [ -z "$dir" ]; then
		echo "soffice: --terminate_after_init needs -env:UserInstallation=file://<folder> here." >&2
		exit 2
	fi
	mkdir -p "$dir/user/basic/Standard"
	exit
fi

if [ -n "$macro" ]; then
	name=${macro#vnd.sun.star.script:}
	name=${name%%\?*}
	short=${name##*.}
	case $name in
	Standard.Module1.RecalculateAndSave | Standard.Module1.AcceptAllTrackedChanges) ;;
	*)
		echo "soffice: here LibreOffice runs only the macros of Anthropic's xlsx and docx skills, Standard.Module1.RecalculateAndSave and Standard.Module1.AcceptAllTrackedChanges, in its container. $name is not one of them." >&2
		exit 2
		;;
	esac
	# The macro the skill wrote into its profile never runs: the container
	# has its own. It goes, so that the skill writes it anew next time.
	# accept_changes.py keeps its profile in /tmp, which under Linux the
	# sandbox may write but not read: it could not read the old one back.
	dir=$(profileDir)
	if [ -n "$dir" ]; then
		rm -f "$dir/user/basic/Standard/Module1.xba"
	fi
fi

if [ -z "$url" ]; then
	echo "soffice: LibreOffice does not run for this project, so nothing was done. Do not look for a way around it, such as another LibreOffice or a compiler. Tell the student: kp projects libreoffice on in the project's folder gives it LibreOffice, then start the agent again. If it has LibreOffice already, kingo-pod said at the start why it did not start." >&2
	exit 1
fi

# send posts the file $1 to the container's route $2 and writes the
# answer to $3, or names what went wrong. The answer comes into TMPDIR
# first: a skill that gives up kills this script but not its curl, which
# then leaves its file there, not beside the student's.
send() {
	local in=$1 route=$2 out=$3 tmp quoted
	if [ ! -f "$in" ]; then
		echo "soffice: $in is not a file." >&2
		return 1
	fi
	tmp=${TMPDIR:-/tmp}/soffice.$$.${out##*/}
	mkdir -p "$(dirname "$out")" || return 1
	# curl's -F takes the file's name between quotes, with \ and " escaped
	quoted=${in//\\/\\\\}
	quoted=${quoted//\"/\\\"}
	if curl -sS --noproxy '*' --fail-with-body --max-time 600 -o "$tmp" -F "files=@\"$quoted\"" "$url$route"; then
		mv -f "$tmp" "$out"
		return
	fi
	if [ -s "$tmp" ]; then
		cat "$tmp" >&2
		echo >&2
	fi
	rm -f "$tmp"
	return 1
}

if [ -n "$macro" ]; then
	if [ ${#files[@]} -eq 0 ]; then
		echo "soffice: the macro $short needs a file to run on." >&2
		exit 2
	fi
	status=0
	for f in "${files[@]}"; do
		if ! send "$f" "/forms/kingo/macro/$short" "$f"; then
			echo "soffice: LibreOffice could not run $short on $f." >&2
			status=1
		fi
	done
	exit $status
fi

format=${to%%:*}
case $format in
pdf) route=/forms/libreoffice/convert ;;
docx | pptx | xlsx) route=/forms/kingo/convert/$format ;;
*)
	echo "soffice: here LibreOffice runs in a container outside the sandbox and does three things: soffice --headless --convert-to pdf (or docx, pptx, xlsx) --outdir <folder> <file>; the macros of Anthropic's xlsx and docx skills (their recalc.py and accept_changes.py); and --terminate_after_init for those skills' profile." >&2
	exit 2
	;;
esac
status=0
# ${…+…}: bash 3.2, on a Mac, takes an empty array for unset under set -u
for f in ${files[@]+"${files[@]}"}; do
	base=${f##*/}
	out=$outdir/${base%.*}.$format
	if send "$f" "$route" "$out"; then
		echo "convert $f -> $out (LibreOffice in its container)"
	else
		echo "soffice: LibreOffice could not convert $f." >&2
		status=1
	fi
done
exit $status
