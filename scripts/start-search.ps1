$ErrorActionPreference = 'Stop'
Set-Location "$PSScriptRoot/.."
New-Item -ItemType Directory -Force -Path .local | Out-Null

docker compose -f compose.search.yaml up -d --wait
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

go build -o ./bin/review-job.exe ./review-job/cmd/review-job
if ($LASTEXITCODE) { throw 'Build failed' }
$proc = Start-Process -WindowStyle Hidden -FilePath .\bin\review-job.exe -WorkingDirectory (Get-Location).Path -RedirectStandardOutput .local\review-job.log -RedirectStandardError .local\review-job.err.log -PassThru
$proc.Id | Set-Content .local\review-job.pid
Write-Output "review-job PID $($proc.Id)"
