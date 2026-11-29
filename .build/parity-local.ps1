# Run in the foreground. Ctrl+C stops the demo; the isolated SQLite data is retained.
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
$exe = Join-Path $repo 'tmp/cloudrevex_parity.exe'
if (!(Test-Path -LiteralPath $exe)) { throw 'Build the local executable first (see docs/pro-parity.zh-CN.md).' }
$dir = Join-Path $repo 'tmp/parity-demo'
[void][IO.Directory]::CreateDirectory($dir)
Push-Location -LiteralPath $dir
try {
    # Do not reuse credentials, config, data or ports from an existing installation.
    $env:CR_CONF_System__Listen = '127.0.0.1:15212'
    $env:CR_SETTING_siteURL = 'http://127.0.0.1:15212'
    & $exe server --use-working-dir --conf (Join-Path $dir 'conf.ini')
} finally { Pop-Location }
