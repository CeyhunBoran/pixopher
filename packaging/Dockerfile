# The image on ghcr.io. goreleaser puts the release binaries of each platform
# in the build context, so nothing is compiled here. There is no RUN, which
# lets the arm64 image build on an amd64 machine without emulation.
#
# Alpine and not scratch: CI jobs that run inside an image need a shell, and
# commands need a temp directory.
FROM alpine:3
ARG TARGETPLATFORM
COPY $TARGETPLATFORM/pixopher $TARGETPLATFORM/pxo /usr/bin/
COPY LICENSE /usr/share/licenses/pixopher/LICENSE
COPY third_party/spleen/LICENSE /usr/share/licenses/pixopher/LICENSE.spleen
COPY internal/jpeg444/LICENSE /usr/share/licenses/pixopher/LICENSE.jpeg444
COPY palettes/README.md /usr/share/doc/pixopher/PALETTES.md
WORKDIR /work
ENTRYPOINT ["pxo"]
