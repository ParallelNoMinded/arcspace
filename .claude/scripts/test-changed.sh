#!/usr/bin/env bash
# Run only tests related to changed files; trim output to the tail.
# Adjust per project. Env: TEST_TAIL=60 (lines of output kept).
set -uo pipefail
cd "${CLAUDE_PROJECT_DIR:-.}"

changed=$( { git diff --name-only HEAD 2>/dev/null; git ls-files --others --exclude-standard 2>/dev/null; } \
  | grep -E '\.(ts|tsx|js|jsx|mjs|cjs|py|go)$' | sort -u)
if [ -z "$changed" ]; then echo "No changed source files -> no tests to run."; exit 0; fi

run() { "$@" 2>&1 | tail -n "${TEST_TAIL:-60}"; return "${PIPESTATUS[0]}"; }

if [ -f package.json ]; then
  if grep -q '"vitest"' package.json; then
    run npx vitest related --run $changed
  elif grep -q '"jest"' package.json; then
    run npx jest --bail --findRelatedTests $changed
  else
    echo "No jest/vitest in package.json: configure test-changed.sh"; exit 2
  fi
elif [ -f pyproject.toml ] || [ -f pytest.ini ] || [ -f setup.cfg ] || [ -f tox.ini ]; then
  tests=""
  for f in $changed; do
    case "$f" in
      *test_*.py|*_test.py) tests="$tests $f" ;;
      *.py)
        stem=$(basename "$f" .py)
        found=$(find . -path ./node_modules -prune -o -path ./.venv -prune -o \( -name "test_${stem}.py" -o -name "${stem}_test.py" \) -print 2>/dev/null)
        tests="$tests $found" ;;
    esac
  done
  tests=$(printf '%s\n' $tests | sort -u | tr '\n' ' ')
  if [ -z "${tests// /}" ]; then echo "No related pytest files found."; exit 0; fi
  run python -m pytest -x -q $tests
elif [ -f go.mod ]; then
  pkgs=$(echo "$changed" | grep '\.go$' | xargs -r -n1 dirname | sort -u | sed 's#^#./#')
  [ -z "$pkgs" ] && { echo "No Go packages changed."; exit 0; }
  run go test $pkgs
else
  echo "Unknown stack: configure .claude/scripts/test-changed.sh"; exit 2
fi
