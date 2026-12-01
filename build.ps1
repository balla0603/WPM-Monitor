param([string]$OutputDirectory = (Join-Path $PSScriptRoot 'dist'))
$ErrorActionPreference='Stop'
$version=(Get-Content -LiteralPath (Join-Path $PSScriptRoot 'VERSION') -Raw).Trim()
if($version -notmatch '^\d+\.\d+\.\d+$'){throw 'Invalid VERSION'}
$prefix="WPM_Monitor_v$version"
New-Item -ItemType Directory -Force -Path $OutputDirectory | Out-Null
$OutputDirectory=(Resolve-Path -LiteralPath $OutputDirectory).Path
go version | Set-Content -LiteralPath (Join-Path $OutputDirectory 'BUILD_TOOLCHAIN.txt') -Encoding utf8
go -C $PSScriptRoot test -count=1 -v ./... 2>&1 | Tee-Object -FilePath (Join-Path $OutputDirectory 'TEST_RESULTS.txt')
if($LASTEXITCODE -ne 0){throw 'Tests failed'}
go -C $PSScriptRoot vet ./...
if($LASTEXITCODE -ne 0){throw 'go vet failed'}
$env:CGO_ENABLED='0';$env:GOOS='windows';$env:GOARCH='amd64'
$exe=Join-Path $OutputDirectory "$prefix.exe"
go -C $PSScriptRoot build -buildvcs=false -trimpath -ldflags='-H=windowsgui -s -w' -o $exe .
if($LASTEXITCODE -ne 0){throw 'Build failed'}
$stage=Join-Path $OutputDirectory 'package-stage'
$sourceStage=Join-Path $stage "${prefix}_Source"
$appStage=Join-Path $stage "${prefix}_Windows_x64"
if((Test-Path -LiteralPath $sourceStage) -or (Test-Path -LiteralPath $appStage)){throw 'Use a fresh output directory for packaging'}
New-Item -ItemType Directory -Path $sourceStage,$appStage | Out-Null
$names=@('go.mod','main_windows.go','widget_windows.go','stats.go','stats_test.go','input.go','input_test.go','storage.go','storage_test.go','legacy.go','legacy_test.go','export.go','export_test.go','native_windows_test.go','app.ico','resource_windows_amd64.syso','make_resources.py','README.md','README.zh-TW.md','CHANGELOG.md','RELEASE_NOTES_v1.4.0.md',"RELEASE_NOTES_v$version.md",'VALIDATION.md','SOURCE_PROVENANCE.txt','VERSION','build.ps1','.gitignore')
foreach($name in $names){
    $path=Join-Path $PSScriptRoot $name
    if(-not(Test-Path -LiteralPath $path)){throw "Missing source file: $name"}
    Copy-Item -LiteralPath $path -Destination (Join-Path $sourceStage $name)
}
if(Test-Path -LiteralPath (Join-Path $PSScriptRoot '.github')){Copy-Item -LiteralPath (Join-Path $PSScriptRoot '.github') -Destination $sourceStage -Recurse}
Copy-Item -LiteralPath $exe -Destination $appStage
foreach($name in @('README.md','README.zh-TW.md','CHANGELOG.md','VALIDATION.md','RELEASE_NOTES_v1.4.0.md',"RELEASE_NOTES_v$version.md")){Copy-Item -LiteralPath (Join-Path $PSScriptRoot $name) -Destination $appStage}
Copy-Item -LiteralPath (Join-Path $OutputDirectory 'TEST_RESULTS.txt') -Destination $appStage
Compress-Archive -LiteralPath $sourceStage -DestinationPath (Join-Path $OutputDirectory "${prefix}_Source.zip")
Compress-Archive -LiteralPath $appStage -DestinationPath (Join-Path $OutputDirectory "${prefix}_Windows_x64.zip")
$checks=foreach($name in @("$prefix.exe","${prefix}_Windows_x64.zip","${prefix}_Source.zip",'TEST_RESULTS.txt','BUILD_TOOLCHAIN.txt')){
    $hash=(Get-FileHash -LiteralPath (Join-Path $OutputDirectory $name) -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  $name"
}
$checks | Set-Content -LiteralPath (Join-Path $OutputDirectory "SHA256SUMS_v$version.txt") -Encoding ascii
Write-Output "Built and packaged $prefix"
