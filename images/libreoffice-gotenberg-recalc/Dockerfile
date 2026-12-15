# LibreOffice for kingo-pod's agents (parts P and S): Gotenberg 9.14.0,
# LibreOffice behind a small HTTP API for PDFs, and in front of it
# kingo-office (server/), which also recalculates a workbook, accepts the
# tracked changes of a document and turns a file into docx, pptx or xlsx:
# what Anthropic's office skills run LibreOffice for. kingo-office takes
# Gotenberg's port and starts Gotenberg behind it (server/main.go says
# how). Both images by their digests.
FROM docker.io/library/golang:1.27.4-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28 AS server
WORKDIR /src
COPY server/ ./
# its tests first: a build with a failing test ships nothing
RUN go vet ./... && go test ./... \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /kingo-office .

FROM docker.io/gotenberg/gotenberg:9.14.0-libreoffice@sha256:47e3d92917b6a9916709ce9cf1512a56739f849c87d79e9fc81795e74422a6b9
LABEL org.opencontainers.image.description="LibreOffice for kingo-pod's agents: Gotenberg 9.14.0 for PDFs, and kingo-office, which recalculates workbooks, accepts tracked changes and makes docx, pptx and xlsx."
COPY --link --from=server /kingo-office /usr/bin/kingo-office
# the profile with the two macros, made once here, by LibreOffice as
# Gotenberg's user: each request copies it (server/main.go, templateDir)
USER root
RUN install -d -o gotenberg -g gotenberg /opt/kingo-office
USER gotenberg
RUN ["/usr/bin/kingo-office", "--make-template"]
# tini, as Gotenberg's own image; kp's run line names Gotenberg and its
# flags, which kingo-office starts
ENTRYPOINT ["/usr/bin/tini", "--", "/usr/bin/kingo-office"]
CMD ["gotenberg"]
