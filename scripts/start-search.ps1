$ErrorActionPreference = 'Stop'
Set-Location "$PSScriptRoot/.."
New-Item -ItemType Directory -Force -Path .local | Out-Null

docker compose -f compose.search.yaml up -d --wait kafka elasticsearch
if ($LASTEXITCODE) { throw 'Failed to start Kafka or Elasticsearch' }
docker compose -f compose.search.yaml exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:9092 --create --if-not-exists --topic reviewdb_review_info --partitions 1 --replication-factor 1
if ($LASTEXITCODE) { throw 'Failed to create Kafka topic' }

$index = 'http://127.0.0.1:9200/review'
try {
    Invoke-RestMethod -Method Head -Uri $index | Out-Null
} catch {
    if ($_.Exception.Response.StatusCode.value__ -ne 404) { throw }
    Invoke-RestMethod -Method Put -Uri $index -ContentType 'application/json' -InFile review-job/index.json | Out-Null
}

docker compose -f compose.search.yaml up -d --wait canal
if ($LASTEXITCODE) { throw 'Failed to start Canal' }

$pidFile = '.local\review-job.pid'
$exe = Join-Path $PWD 'bin\review-job.exe'
if (Test-Path $pidFile) {
    $running = Get-Process -Id (Get-Content $pidFile) -ErrorAction SilentlyContinue
    if ($running -and $running.Path -eq $exe) { return }
}
go build -o $exe ./review-job/cmd/review-job
if ($LASTEXITCODE) { throw 'Build failed for review-job' }
$proc = Start-Process -WindowStyle Hidden -FilePath $exe -WorkingDirectory $PWD.Path -RedirectStandardOutput .local\review-job.log -RedirectStandardError .local\review-job.err.log -PassThru
$proc.Id | Set-Content $pidFile
Write-Output "review-job PID $($proc.Id)"
