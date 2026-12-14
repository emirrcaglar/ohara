# Run from the repository root. Keep Python packages local to the benchmark.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$python = Join-Path $root 'tmp/reader-perf-env/Scripts/python.exe'
if (-not (Test-Path -LiteralPath $python)) {
    python -m venv (Join-Path $root 'tmp/reader-perf-env')
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
}
& $python -m pip install --disable-pip-version-check -r (Join-Path $PSScriptRoot 'requirements.txt')
if ($LASTEXITCODE) { exit $LASTEXITCODE }
if (-not (Test-Path -LiteralPath (Join-Path $root 'src/frontend/node_modules/vite/bin/vite.js'))) {
    npm.cmd ci --prefix (Join-Path $root 'src/frontend')
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
}
& $python -B (Join-Path $PSScriptRoot 'run.py') @args
exit $LASTEXITCODE
