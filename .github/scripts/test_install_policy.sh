#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
TEST_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/javms-installer-test-XXXXXX")"
trap 'rm -rf "$TEST_ROOT"' EXIT

FIXTURE_DIR="$TEST_ROOT/fixture"
mkdir -p "$FIXTURE_DIR"

OS="$(uname | tr '[:upper:]' '[:lower:]')"
case "$(uname -m)" in
  x86_64) ARCH="x86_64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) echo "Unsupported test architecture" >&2; exit 1 ;;
esac

FILENAME="javms-${OS}-${ARCH}.tar.gz"
mkdir -p "$FIXTURE_DIR/archive"
printf '#!/usr/bin/env sh\necho test\n' > "$FIXTURE_DIR/archive/javms"
printf '#!/usr/bin/env sh\necho helper\n' > "$FIXTURE_DIR/archive/javms-link"
chmod +x "$FIXTURE_DIR/archive/javms" "$FIXTURE_DIR/archive/javms-link"
tar -czf "$FIXTURE_DIR/$FILENAME" -C "$FIXTURE_DIR/archive" javms javms-link

if command -v sha256sum >/dev/null 2>&1; then
  HASH="$(sha256sum "$FIXTURE_DIR/$FILENAME" | awk '{print $1}')"
else
  HASH="$(shasum -a 256 "$FIXTURE_DIR/$FILENAME" | awk '{print $1}')"
fi
printf '%s  %s\n' "$HASH" "$FILENAME" > "$FIXTURE_DIR/javms_1.2.3_checksums.txt"

curl() {
  local output=""
  local url=""
  while (($#)); do
    case "$1" in
      -o) output="$2"; shift 2 ;;
      http*) url="$1"; shift ;;
      *) shift ;;
    esac
  done
  if [[ -z "$output" ]]; then
    printf '  "tag_name": "v1.2.3"\n'
  elif [[ "$url" == *_checksums.txt ]]; then
    cp "$MOCK_FIXTURE_DIR/javms_1.2.3_checksums.txt" "$output"
  else
    cp "$MOCK_FIXTURE_DIR/$MOCK_FILENAME" "$output"
  fi
}

gh() {
  printf '%s\n' "$*" >> "$MOCK_GH_LOG"
  return "${MOCK_GH_EXIT:-0}"
}
export -f curl gh

run_installer() {
  local home_dir="$1"
  shift
  mkdir -p "$home_dir"
  env \
    HOME="$home_dir" \
    XDG_CACHE_HOME="$home_dir/cache" \
    XDG_DATA_HOME="$home_dir/data" \
    MOCK_FIXTURE_DIR="$FIXTURE_DIR" \
    MOCK_FILENAME="$FILENAME" \
    MOCK_GH_LOG="$TEST_ROOT/gh.log" \
    "$@" \
    bash "$ROOT_DIR/install.sh" latest
}

run_installer "$TEST_ROOT/default" JAVMS_VERIFY_ATTESTATION=0 >/dev/null
if [[ -e "$TEST_ROOT/gh.log" ]]; then
  echo "default installation invoked gh" >&2
  exit 1
fi
# `javms switch` looks for javms-link next to javms. [Claude, 2026-11-30]
for binary in javms javms-link; do
  if [[ ! -x "$TEST_ROOT/default/.local/bin/$binary" ]]; then
    echo "$binary was not installed as an executable" >&2
    exit 1
  fi
done

run_installer "$TEST_ROOT/verified" JAVMS_VERIFY_ATTESTATION=1 >/dev/null
grep -Fq "attestation verify --repo Git-North/javms" "$TEST_ROOT/gh.log"
if grep -Fq ".github/workflows/" "$TEST_ROOT/gh.log"; then
  echo "installer exposed an internal workflow path" >&2
  exit 1
fi

if run_installer "$TEST_ROOT/rejected" JAVMS_VERIFY_ATTESTATION=1 MOCK_GH_EXIT=1 >/dev/null 2>&1; then
  echo "installation succeeded after attestation verification failure" >&2
  exit 1
fi
if [[ -e "$TEST_ROOT/rejected/.local/bin/javms" ]]; then
  echo "binary was installed after attestation verification failure" >&2
  exit 1
fi

if run_installer "$TEST_ROOT/invalid" JAVMS_VERIFY_ATTESTATION=yes >/dev/null 2>&1; then
  echo "installation accepted an invalid JAVMS_VERIFY_ATTESTATION value" >&2
  exit 1
fi

# An archive without javms-link must fail with a reason and install nothing. [Claude, 2026-11-30]
tar -czf "$FIXTURE_DIR/$FILENAME" -C "$FIXTURE_DIR/archive" javms
if command -v sha256sum >/dev/null 2>&1; then
  HASH="$(sha256sum "$FIXTURE_DIR/$FILENAME" | awk '{print $1}')"
else
  HASH="$(shasum -a 256 "$FIXTURE_DIR/$FILENAME" | awk '{print $1}')"
fi
printf '%s  %s\n' "$HASH" "$FILENAME" > "$FIXTURE_DIR/javms_1.2.3_checksums.txt"
if run_installer "$TEST_ROOT/nohelper" JAVMS_VERIFY_ATTESTATION=0 >/dev/null 2>"$TEST_ROOT/nohelper.err"; then
  echo "installation succeeded without javms-link in the archive" >&2
  exit 1
fi
if ! grep -Fq "Binary 'javms-link' not found" "$TEST_ROOT/nohelper.err"; then
  echo "the failure without javms-link does not name it:" >&2
  cat "$TEST_ROOT/nohelper.err" >&2
  exit 1
fi
if [[ -e "$TEST_ROOT/nohelper/.local/bin/javms" ]]; then
  echo "javms was installed without javms-link" >&2
  exit 1
fi

echo "Installer policy tests passed."
