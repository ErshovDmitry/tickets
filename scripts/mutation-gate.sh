#!/usr/bin/env bash
# WHY: callers (CI and local runs) depend on these fixed exit codes and semantics.
# scripts/mutation-gate.sh runs gremlins on packages with production Go changes
# (AMCR, non-test *.go) between merge-base(--base, HEAD) and HEAD, from the repo
# root, under ./.cache/mutation.lock and on a clean working tree.
# Exit codes:
#   0  PASS (generated > 0 and lived == 0) or explicit SKIP (no production Go changes)
#   1  FAIL (surviving mutants; lived > 0)
#   2  bad arguments, missing --base, or an unresolvable base revision
#   3  NO-MUTANTS (production Go files changed, generated == 0; NOT a pass)
#   4  environment/gremlins error (root check, lock, dirty tree, binary, run, report)
set -euo pipefail

# WHY: keep numeric parsing and regex character classes independent of caller locale.
export LC_ALL=C LANG=C

# WHY: gremlins v0.6.0 --diff keys diff files repo-relative (internal/paths/x.go)
# but matches token positions package-relative (x.go), skipping all mutants in
# subpackages; v0.10.1 matches them. v0.10.1 needs Go >= 1.27; the host build used GOTOOLCHAIN=local.
readonly GREMLINS_VERSION="v0.10.1"
readonly GREMLINS_MODULE="github.com/go-gremlins/gremlins"
readonly GREMLINS_PKG="${GREMLINS_MODULE}/cmd/gremlins"
readonly INSTALL_CMD="go install ${GREMLINS_PKG}@${GREMLINS_VERSION}"
readonly INSTALL_HINT="gremlins ${GREMLINS_VERSION} not found. Install it from the repository root: GOBIN=\"\$PWD/.cache/gobin\" ${INSTALL_CMD} (if GOBIN is already exported, install into it instead: GOBIN=\"\$GOBIN\" ${INSTALL_CMD}; an exported GOBIN must be an absolute path)"
readonly WORKERS=2
readonly TIMEOUT_COEFFICIENT=20
readonly CACHE_DIR=".cache"
readonly LOCK_FILE="${CACHE_DIR}/mutation.lock"

die() {
  printf '%s\n' "$1" >&2
  exit "${2:-4}"
}

usage() {
  cat <<EOF
Usage: mutation-gate.sh --base <git-rev> [-h]

Diff-scoped mutation gate for gremlins ${GREMLINS_VERSION}.

  --base <git-rev>  base ref of the diff; the gate computes
                    base_sha=\$(git merge-base <git-rev> HEAD) and runs gremlins
                    on packages with changed non-test *.go files (AMCR).
  -h, --help        print this help and exit 0

Run from the repository root with a clean working tree and no concurrent run.
Gremlins runs per package:
  gremlins unleash --diff <base_sha> --workers ${WORKERS} --timeout-coefficient ${TIMEOUT_COEFFICIENT} -o <report> ./<dir>

Binary lookup: \$GOBIN/gremlins when GOBIN is set and not empty, otherwise
./.cache/gobin/gremlins. PATH and \$(go env GOPATH)/bin are NOT searched.
Install gremlins into that same directory, run from the repository root:

  GOBIN="\$PWD/.cache/gobin" ${INSTALL_CMD}   (GOBIN unset or empty)
  GOBIN="\$GOBIN" ${INSTALL_CMD}   (GOBIN set; it must be absolute)

Exit codes:
  0  PASS: N mutants killed, 0 lived (generated > 0), or explicit SKIP line
     when no production Go files changed (SKIP means nothing was checked)
  1  FAIL: surviving mutants (list printed with file:line, mutator and status)
  2  bad arguments (missing/invalid --base, unknown or extra arguments)
  3  NO-MUTANTS: 0 generated mutants despite changed production Go files
     (gremlins ${GREMLINS_VERSION} does not mutate boolean assignments and unary !;
     this is NOT a pass)
  4  environment or gremlins error (not repo root, lock busy, dirty tree,
     missing/wrong binary, failed gremlins run, missing or empty report)
EOF
}

TMP_DIR=""
BIN=""
MUTATED=0

# WHY: invoked via trap and gated by MUTATED so refused dirty trees are untouched.
# shellcheck disable=SC2329
rollback_mutations() {
  local files=()
  [ "${MUTATED}" -eq 1 ] || return 0
  while IFS= read -r -d '' f; do
    files+=("${f}")
  done < <(git diff --name-only -z 2>/dev/null || true)
  [ "${#files[@]}" -eq 0 ] || git checkout -- "${files[@]}" >/dev/null 2>&1 || true
}

# WHY: invoked via EXIT/INT/TERM trap strings that shellcheck does not trace.
# shellcheck disable=SC2329
cleanup() {
  local rc="${1:-0}"
  trap - EXIT INT TERM
  rollback_mutations
  if [ -n "${TMP_DIR}" ] && [ -d "${TMP_DIR}" ]; then
    rm -rf "${TMP_DIR}"
  fi
  exit "${rc}"
}

trap 'cleanup $?' EXIT
trap 'cleanup 130' INT
trap 'cleanup 143' TERM

json_int() {
  local file="$1" key="$2" out
  out="$(grep -oE "\"${key}\"[[:space:]]*:[[:space:]]*[0-9]+" "${file}" 2>/dev/null |
    head -n 1 | sed -E 's/.*:[[:space:]]*//')" || true
  [ -n "${out}" ] || return 1
  printf '%s\n' "${out}"
}

# WHY: gremlins v0.10 JSON has package-relative file_name and puts literal braces
# into original/mutated source strings, so brace-splitting awk drops fields; parse
# real JSON and prefix file_name with the package directory.
lived_mutations() {
  python3 - "$1" "$2" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as fh:
    report = json.load(fh)
pkg_dir = sys.argv[2]
prefix = "" if pkg_dir == "." else pkg_dir + "/"
for entry in report.get("files", []):
    name = entry.get("file_name", "")
    if prefix and not name.startswith(prefix):
        name = prefix + name
    for mut in entry.get("mutations", []):
        if mut.get("status") == "LIVED":
            print(f"{name}:{mut['line']}  {mut['type']}  LIVED")
PY
}

base=""
base_set=0
while [ $# -gt 0 ]; do
  case "$1" in
    -h|--help)
      usage
      exit 0
      ;;
    --base)
      if [ $# -lt 2 ] || [ "${base_set}" -eq 1 ]; then
        printf 'invalid or duplicate --base option\n' >&2
        usage >&2
        exit 2
      fi
      base="$2"
      base_set=1
      shift 2
      ;;
    *)
      printf 'unknown or extra argument: %s\n' "$1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [ "${base_set}" -ne 1 ]; then
  printf 'missing required option: --base\n' >&2
  usage >&2
  exit 2
fi

ROOT="$(git rev-parse --show-toplevel 2>/dev/null)" ||
  die "not inside a git repository: run the script from the repository root" 4
if [ "${ROOT}" != "$(pwd -P)" ]; then
  die "run the script from the repository root (${ROOT}), current directory is $(pwd -P)" 4
fi

base_sha="$(git merge-base "${base}" HEAD 2>/dev/null)" ||
  die "cannot resolve merge base for --base ${base} and HEAD" 2
if ! [[ "${base_sha}" =~ ^[0-9a-f]{40}$ ]] ||
  ! git rev-parse --verify --quiet "${base_sha}^{commit}" >/dev/null; then
  die "cannot resolve merge base for --base ${base} and HEAD" 2
fi

mkdir -p "${CACHE_DIR}" || die "cannot create cache directory ${CACHE_DIR}" 4
exec 9>"${LOCK_FILE}" || die "cannot open lock file ${LOCK_FILE}" 4
if ! flock -n 9; then
  die "another mutation run is in progress (${LOCK_FILE} is locked)" 4
fi

dirty="$(git status --porcelain || true)"
if [ -n "${dirty}" ]; then
  printf '%s\n' "${dirty}" >&2
  die "refusing to mutate a dirty working tree" 4
fi

if [ -n "${GOBIN:-}" ]; then
  BIN="${GOBIN%/}/gremlins"
else
  BIN="./${CACHE_DIR}/gobin/gremlins"
fi

if [ ! -x "${BIN}" ]; then
  die "${INSTALL_HINT}" 4
fi

mod_info="$(go version -m "${BIN}" 2>/dev/null || true)"
if [ -z "${mod_info}" ]; then
  die "cannot read build info from ${BIN} (is go installed and is ${BIN} a Go binary?)" 4
fi
bin_version="$(awk -v mod="${GREMLINS_MODULE}" '$1 == "mod" && $2 == mod { print $3; exit }' <<<"${mod_info}")"
if [ "${bin_version}" != "${GREMLINS_VERSION}" ]; then
  die "gremlins binary at ${BIN} is not ${GREMLINS_MODULE} ${GREMLINS_VERSION}. Rebuild it: ${INSTALL_CMD}" 4
fi

files_out="$(git diff --name-only --diff-filter=AMCR "${base_sha}" HEAD -- '*.go' ':(exclude)*_test.go')" ||
  die "git diff failed for ${base_sha}..HEAD" 4
files=()
if [ -n "${files_out}" ]; then
  mapfile -t files <<<"${files_out}"
fi
if [ "${#files[@]}" -eq 0 ]; then
  printf 'mutation-gate: SKIP: no production Go changes in %s..HEAD\n' "${base_sha}"
  exit 0
fi

dirs=()
while IFS= read -r dir; do
  if [ -n "${dir}" ]; then
    dirs+=("${dir}")
  fi
done < <(for f in "${files[@]}"; do dirname -- "${f}"; done | sort -u)

TMP_DIR="$(mktemp -d)" || die "cannot create temporary directory (check TMPDIR=${TMPDIR:-})" 4
lived_file="${TMP_DIR}/lived.txt"
: >"${lived_file}"

pkg_lines=()
tot_killed=0
tot_lived=0
tot_not_covered=0
tot_not_viable=0

for i in "${!dirs[@]}"; do
  dir="${dirs[i]}"
  report="${TMP_DIR}/report-${i}.json"
  unleash_cmd=("${BIN}" unleash --diff "${base_sha}" --workers "${WORKERS}" \
    --timeout-coefficient "${TIMEOUT_COEFFICIENT}" -o "${report}" "./${dir}")
  MUTATED=1
  if ! "${unleash_cmd[@]}"; then
    die "gremlins unleash failed for ./${dir} (report: ${report})" 4
  fi
  if [ ! -s "${report}" ]; then
    die "gremlins report is missing or empty: ${report}" 4
  fi

  killed="$(json_int "${report}" mutants_killed)" || die "cannot read mutants_killed from ${report}" 4
  lived="$(json_int "${report}" mutants_lived)" || die "cannot read mutants_lived from ${report}" 4
  not_covered="$(json_int "${report}" mutants_not_covered)" || die "cannot read mutants_not_covered from ${report}" 4
  not_viable="$(json_int "${report}" mutants_not_viable)" || not_viable=0

  tot_killed=$((tot_killed + killed))
  tot_lived=$((tot_lived + lived))
  tot_not_covered=$((tot_not_covered + not_covered))
  tot_not_viable=$((tot_not_viable + not_viable))
  pkg_lines+=("${dir}: killed=${killed} lived=${lived} not_covered=${not_covered}")
  if [ "${lived}" -gt 0 ]; then
    lived_mutations "${report}" "${dir}" >>"${lived_file}" ||
      die "cannot parse LIVED mutants from ${report} (python3 required)" 4
  fi
done

generated=$((tot_killed + tot_lived + tot_not_covered))
for line in "${pkg_lines[@]}"; do
  printf '%s\n' "${line}"
done
printf 'aggregate: killed=%s lived=%s not_covered=%s (not_viable=%s)\n' \
  "${tot_killed}" "${tot_lived}" "${tot_not_covered}" "${tot_not_viable}"

if [ "${generated}" -eq 0 ]; then
  printf 'mutation-gate: NO-MUTANTS: 0 mutants generated for the changed code (generated = killed + lived + not_covered = 0); gremlins %s does not mutate boolean assignments and unary ! — this is NOT a pass\n' \
    "${GREMLINS_VERSION}"
  exit 3
fi

if [ "${tot_lived}" -gt 0 ]; then
  printf 'mutation-gate: FAIL: %s survived mutant(s)\n' "${tot_lived}"
  if [ -s "${lived_file}" ]; then
    while IFS= read -r line; do
      printf '  %s\n' "${line}"
    done <"${lived_file}"
  fi
  printf 'mutation-gate: counters: killed=%s lived=%s not_covered=%s\n' \
    "${tot_killed}" "${tot_lived}" "${tot_not_covered}"
  exit 1
fi

printf 'mutation-gate: PASS: %s mutants killed, 0 lived (%s)\n' "${tot_killed}" "${dirs[*]}"
exit 0
