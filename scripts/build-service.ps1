# Builds the NextBox service (cmd/nextbox-service) into
# build\bin\core\NextBoxService.exe, next to the core it installs together
# with. Its version must be NextBox's (internal/app/version.go), which NextBox compares with
# the installed service to offer "更新服务".
# Usage:  powershell -ExecutionPolicy Bypass -File scripts\build-service.ps1

$ErrorActionPreference = 'Stop'
$Root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$Out = Join-Path $Root 'build\bin\core'
New-Item -ItemType Directory -Force $Out | Out-Null

$version = (Select-String -Path (Join-Path $Root 'internal/app/version.go') -Pattern '^const Version = "(.+)"$').Matches[0].Groups[1].Value
Write-Host "Building NextBoxService $version"

# Its icon (ui\app\icon.rc: the icon alone, so that Windows shows the program
# under the name it always had), compiled into a .syso beside the Go sources,
# which the Go linker takes from there. As ui/build-core.sh does for NextBox.exe.
$syso = Join-Path $Root 'cmd\nextbox-service\rsrc_windows_amd64.syso'
$windres = Get-ChildItem 'C:\Qt\Tools\mingw*\bin\windres.exe' -ErrorAction SilentlyContinue | Sort-Object FullName | Select-Object -Last 1
if (-not $windres) { $windres = Get-Command windres.exe -ErrorAction SilentlyContinue | Select-Object -First 1 | ForEach-Object { Get-Item $_.Source } }
Remove-Item -Force $syso -ErrorAction SilentlyContinue
if ($windres) {
    $path = $env:PATH
    Push-Location (Join-Path $Root 'ui\app')
    try {
        # (windres runs the compiler beside it as its preprocessor)
        $env:PATH = "$($windres.DirectoryName);$path"
        & $windres.FullName -O coff -i icon.rc -o $syso
        if ($LASTEXITCODE -ne 0) { throw "windres failed ($LASTEXITCODE)" }
    }
    finally {
        $env:PATH = $path
        Pop-Location
    }
}
else {
    Write-Host 'no windres: NextBoxService.exe is built without its icon'
}

Push-Location $Root
try {
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    go build -trimpath -ldflags "-s -w -buildid= -H windowsgui -X main.Version=$version" -o (Join-Path $Out 'NextBoxService.exe') ./cmd/nextbox-service
    if ($LASTEXITCODE -ne 0) { throw "go build failed ($LASTEXITCODE)" }
}
finally {
    Pop-Location
}
Write-Host "Done: $(Join-Path $Out 'NextBoxService.exe')"
