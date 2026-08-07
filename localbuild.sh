#!/bin/sh
# Local build (and install) for termd — no GitHub release required.
#
# Usage:
#   ./localbuild.sh              # build ./termd and install it to $PREFIX
#   ./localbuild.sh --no-install # build ./termd only
#   ./localbuild.sh build-all    # cross-compile into ./dist (no install)
#
# Environment:
#   PREFIX   — install directory (default: $HOME/.local/bin)
#   VERSION  — version string    (default: git describe --tags --always, else "dev")
#   COMMIT   — commit hash       (default: git rev-parse HEAD, else "unknown")
#   DATE     — build timestamp   (default: now, UTC)
#   TARGETS  — build-all os/arch list (default: darwin+linux, amd64+arm64)
#
# Examples:
#   VERSION=v0.3.1 ./localbuild.sh
#   PREFIX=/usr/local/bin ./localbuild.sh
#   TARGETS="linux/amd64 windows/amd64" ./localbuild.sh build-all
#
# Equivalent without the script:
#   make build
#   go install -ldflags "..." .   # puts binary in $(go env GOPATH)/bin if GOBIN unset

set -e
ROOT=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
cd "$ROOT"

usage() {
	cat <<'EOF'
Usage:
  ./localbuild.sh                build ./termd and install it to $PREFIX
  ./localbuild.sh --no-install   build ./termd only
  ./localbuild.sh build-all      cross-compile into ./dist (no install)

Environment:
  PREFIX   install directory (default: $HOME/.local/bin)
  VERSION  version string    (default: git describe, else "dev")
  COMMIT   commit hash       (default: git HEAD, else "unknown")
  DATE     build timestamp   (default: now, UTC)
  TARGETS  build-all os/arch list (default: darwin/linux x amd64/arm64)
EOF
}

MODE=install
case "${1:-}" in
	"" | install) MODE=install ;;
	--no-install | build) MODE=build ;;
	build-all) MODE=build-all ;;
	-h | --help | help)
		usage
		exit 0
		;;
	*)
		echo "localbuild.sh: unknown argument: $1" >&2
		usage >&2
		exit 2
		;;
esac

VERSION="${VERSION:-$(git describe --tags --always 2>/dev/null || echo dev)}"
COMMIT="${COMMIT:-$(git rev-parse HEAD 2>/dev/null || echo unknown)}"
DATE="${DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
TARGETS="${TARGETS:-darwin/arm64 darwin/amd64 linux/amd64 linux/arm64}"

LDFLAGS="-s -w \
  -X 'termd/internal/version.Version=${VERSION}' \
  -X 'termd/internal/version.Commit=${COMMIT}' \
  -X 'termd/internal/version.Date=${DATE}'"

echo "  ->  go mod download"
go mod download

if [ "${MODE}" = "build-all" ]; then
	DIST="${ROOT}/dist"
	mkdir -p "${DIST}"
	for TARGET in ${TARGETS}; do
		GOOS="${TARGET%/*}"
		GOARCH="${TARGET#*/}"
		if [ "${GOOS}" = "${TARGET}" ] || [ -z "${GOOS}" ] || [ -z "${GOARCH}" ]; then
			echo "  !   skipping malformed target: ${TARGET}" >&2
			continue
		fi
		EXT=""
		if [ "${GOOS}" = "windows" ]; then
			EXT=".exe"
		fi
		# Same artifact naming as .github/workflows/release.yml and install.sh.
		OUT="${DIST}/termd-${GOOS}-${GOARCH}${EXT}"
		echo "  ->  go build ${GOOS}/${GOARCH}"
		CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" \
			go build -trimpath -ldflags "${LDFLAGS}" -o "${OUT}" .
		chmod +x "${OUT}"
		echo "  ✓   ${OUT}"
	done
	echo "  ✓   ${VERSION} (${COMMIT})"
	exit 0
fi

OUT="${ROOT}/termd"
echo "  ->  go build -o ${OUT}"
go build -trimpath -ldflags "${LDFLAGS}" -o "${OUT}" .

chmod +x "${OUT}"
echo "  ✓   Built: ${OUT}"
echo "  ✓   ${VERSION} (${COMMIT})"

if [ "${MODE}" = "install" ]; then
	DEST="${PREFIX:-$HOME/.local/bin}"
	mkdir -p "${DEST}"
	cp -f "${OUT}" "${DEST}/termd"
	chmod +x "${DEST}/termd"
	echo "  ✓   Installed: ${DEST}/termd"
	case ":${PATH}:" in
		*":${DEST}:"*) ;;
		*)
			echo ""
			echo "  !   ${DEST} is not in PATH. Add for example:"
			echo "      export PATH=\"${DEST}:\$PATH\""
			;;
	esac
fi
