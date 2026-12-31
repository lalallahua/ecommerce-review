$ErrorActionPreference = 'Stop'
Set-Location "$PSScriptRoot/.."
foreach ($app in 'review-b','review-o','review-service','review-cdc','review-job') {
    $path = ".local\$app.pid"
    if (!(Test-Path $path)) { continue }
    $proc = Get-Process -Id (Get-Content $path) -ErrorAction SilentlyContinue
    if ($proc -and $proc.Path -eq (Join-Path $PWD "bin\$app.exe")) {
        Stop-Process -InputObject $proc
        Write-Output "Stopped $app"
    }
}
