$ErrorActionPreference = 'Stop'
Set-Location "$PSScriptRoot/.."
New-Item -ItemType Directory -Force -Path .local | Out-Null
$apps = 'review-service','review-b','review-o'
$targets = foreach ($app in $apps) { "./$app/cmd/$app" }
go build -o ./bin/ $targets
if ($LASTEXITCODE) { throw 'Build failed' }
foreach ($app in $apps) {
    $proc = Start-Process -WindowStyle Hidden -FilePath ".\bin\$app.exe" -WorkingDirectory (Get-Location).Path -RedirectStandardOutput ".local\$app.log" -RedirectStandardError ".local\$app.err.log" -PassThru
    $proc.Id | Set-Content ".local\$app.pid"
    Write-Output "$app PID $($proc.Id)"
}
Write-Output 'Open http://127.0.0.1:8482/ | Logs in .local/'
