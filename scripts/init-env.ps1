$ErrorActionPreference = 'Stop'
Set-Location "$PSScriptRoot/.."
if (Test-Path .env) { throw 'Root .env already exists. Keeping your local settings.' }
function New-DemoSecret([int]$length) {
    $raw = New-Object byte[] $length
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    $rng.GetBytes($raw)
    $rng.Dispose()
    return [BitConverter]::ToString($raw).Replace('-', '').ToLowerInvariant()
}
$mysql = New-DemoSecret 16
$canal = New-DemoSecret 24
New-Item -ItemType Directory -Force -Path .local/mysql-init | Out-Null
@"
CREATE USER 'review_canal'@'%' IDENTIFIED BY '$canal';
GRANT SELECT ON review_demo.review_info TO 'review_canal'@'%';
GRANT REPLICATION SLAVE, REPLICATION CLIENT ON *.* TO 'review_canal'@'%';
"@ | Set-Content -Path .local/mysql-init/02-canal.sql -Encoding Ascii
@"
MYSQL_PASSWORD=$mysql
MYSQL_DSN=review:${mysql}@tcp(127.0.0.1:13306)/review_demo?charset=utf8mb4&parseTime=true
CANAL_MYSQL_ADDRESS=host.docker.internal:13306
CANAL_MYSQL_DATABASE=review_demo
CANAL_MYSQL_USER=review_canal
CANAL_MYSQL_PASSWORD=$canal
JWT_SECRET=$(New-DemoSecret 32)
DEMO_PASSWORD=$(New-DemoSecret 10)
REDIS_ADDR=127.0.0.1:16379
ENABLE_AI=false
"@ | Set-Content -Path .env -Encoding Ascii
Write-Output 'Created .env with local credentials.'
