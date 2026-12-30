$ErrorActionPreference = 'Stop'
$env:Path = "$(go env GOPATH)\bin;$env:Path"
$deps = "$(go env GOMODCACHE)/github.com/go-kratos/kratos/v3@v3.0.0/third_party"
foreach ($module in 'review-service','review-b','review-o','review-job') {
    Push-Location "$PSScriptRoot/../$module"
    try {
        protoc -I . -I $deps --go_out=paths=source_relative:. internal/conf/conf.proto
        if ($LASTEXITCODE) { throw "config generation failed" }
        if ($module -eq 'review-job') { continue }
        $files = Get-ChildItem api -Recurse -Filter *.proto | ForEach-Object { (Resolve-Path -Relative $_.FullName).Substring(2).Replace('\','/') }
        protoc -I . -I $deps --go_out=paths=source_relative:. --go-grpc_out=paths=source_relative:. --go-http_out=paths=source_relative:. --validate_out=lang=go,paths=source_relative:. --go-errors_out=paths=source_relative:. --openapi_out=fq_schema_naming=true,default_response=false:. $files
        if ($LASTEXITCODE) { throw "API generation failed" }
    } finally { Pop-Location }
}
