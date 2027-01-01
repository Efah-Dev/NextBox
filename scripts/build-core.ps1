# Builds the proxy core from source into build\bin\core\NextBoxCore.exe.
# The source is NextBox-core (https://github.com/Efah-Dev/NextBox-core), a
# modified sing-box; the core reports its own version (nextbox\VERSION) and the
# sing-box version it is based on. Only what NextBox uses is compiled in (see
# $tags below): the official sing-box release for Windows also has
# Tailscale, cloudflared, OpenConnect, IKEv2, SSTP, USB/IP, ACME and the CCM /
# OCM services, which NextBox never configures and which make the core more
# than twice as large. The NaiveProxy outbound loads
# libcronet.dll at run time; it is copied next to the core from the
# cronet-go module that the source pins (as sing-box's release workflow does).
# Usage:  powershell -ExecutionPolicy Bypass -File scripts\build-core.ps1 [-Source ..\NextBox-core]

param(
    [string]$Source = (Join-Path $PSScriptRoot '..\..\NextBox-core')
)

$ErrorActionPreference = 'Stop'
$Source = (Resolve-Path $Source).Path
$Out = Join-Path $PSScriptRoot '..\build\bin\core'
New-Item -ItemType Directory -Force $Out | Out-Null

# quic: Hysteria2, TUIC, DoQ, DoH3 (no with_gvisor: since sing-box 1.15 the
# TUN has its own TCP/IP stack and NextBox no longer chooses one);
# dhcp: the "dhcp" DNS server; wireguard: WireGuard nodes; utls: Reality and
# TLS fingerprints; clash_api: the API NextBox drives the core through;
# naive_outbound + purego: NaiveProxy (libcronet.dll); badlinkname and
# tfogo_checklinkname0 belong to the official build flags.
$tags = 'with_quic,with_dhcp,with_wireguard,with_utls,with_clash_api,with_naive_outbound,with_openvpn,with_purego,badlinkname,tfogo_checklinkname0'

# The sing-box version it is built on: nextbox\UPSTREAM (NextBox-core 1.0.3 and later;
# sing-box moved its change log out of the repository), else the first heading of
# the change log, e.g. "#### 1.14.4"
$upstream = Join-Path $Source 'nextbox\UPSTREAM'
if (Test-Path $upstream) {
    $version = (Get-Content $upstream -Raw).Trim()
} else {
    $version = (Select-String -Path (Join-Path $Source 'docs\changelog.md') -Pattern '^#### (.+)$' | Select-Object -First 1).Matches[0].Groups[1].Value
}
$sharedLd = (Get-Content (Join-Path $Source 'release\LDFLAGS') -Raw).Trim()
# NextBox-core's own version
$own = (Get-Content (Join-Path $Source 'nextbox\VERSION') -Raw).Trim()
$ldflags = "-X 'github.com/sagernet/sing-box/constant.Version=$version' -X 'github.com/sagernet/sing-box/constant.NextBoxVersion=$own' $sharedLd -s -w -buildid="

Write-Host "Building NextBox-core $own (sing-box $version)"
Write-Host "Tags: $tags"

# Its icon (ui\app\icon.rc: the icon alone, so that Windows shows the program
# under the name it always had). The Go linker takes a .syso from the folder
# of the main package, which is in the other repository: the file is put there
# for the time of the build and taken away again, also when the build fails,
# so that repository's working tree stays as it was.
$syso = Join-Path $Source 'cmd\sing-box\zz_nextbox_icon_windows_amd64.syso'
$sysoPlaced = $false
$windres = Get-ChildItem 'C:\Qt\Tools\mingw*\bin\windres.exe' -ErrorAction SilentlyContinue | Sort-Object FullName | Select-Object -Last 1
if (-not $windres) { $windres = Get-Command windres.exe -ErrorAction SilentlyContinue | Select-Object -First 1 | ForEach-Object { Get-Item $_.Source } }
if (-not $windres) {
    Write-Host 'no windres: NextBoxCore.exe is built without its icon'
}
elseif (Test-Path $syso) {
    # not ours to overwrite or to delete
    Write-Host "$syso is already there: NextBoxCore.exe is built with it as it is"
}
else {
    $path = $env:PATH
    Push-Location (Join-Path $PSScriptRoot '..\ui\app')
    try {
        $sysoPlaced = $true
        # (windres runs the compiler beside it as its preprocessor)
        $env:PATH = "$($windres.DirectoryName);$path"
        & $windres.FullName -O coff -i icon.rc -o $syso
        if ($LASTEXITCODE -ne 0) { Remove-Item -Force $syso -ErrorAction SilentlyContinue; throw "windres failed ($LASTEXITCODE)" }
    }
    finally {
        $env:PATH = $path
        Pop-Location
    }
}

Push-Location $Source
try {
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    go build -v -trimpath -tags $tags -ldflags $ldflags -o (Join-Path $Out 'NextBoxCore.exe') ./cmd/sing-box
    if ($LASTEXITCODE -ne 0) { throw "go build failed ($LASTEXITCODE)" }

    # libcronet.dll from the cronet-go version in sing-box's go.mod
    go mod download github.com/sagernet/cronet-go/lib/windows_amd64
    $libDir = (go list -m -f '{{.Dir}}' github.com/sagernet/cronet-go/lib/windows_amd64).Trim()
    if ($LASTEXITCODE -ne 0 -or -not $libDir) { throw 'cronet-go/lib/windows_amd64 not found' }
    Copy-Item -Force (Join-Path $libDir 'libcronet.dll') (Join-Path $Out 'libcronet.dll')
    # module cache files are read-only
    Set-ItemProperty (Join-Path $Out 'libcronet.dll') -Name IsReadOnly -Value $false

    # wintun.dll, the TUN driver's library: since sing-box 1.15.0-beta.7 the core no longer
    # carries it inside and loads it from its own folder (and checks its digest), so it is
    # copied next to the core from the sing-tun version in the core's go.mod, with its licence.
    # A core older than that has no such file in the module: nothing is copied then.
    $tunDir = (go list -m -f '{{.Dir}}' github.com/sagernet/sing-tun).Trim()
    if ($LASTEXITCODE -ne 0 -or -not $tunDir) { throw 'sing-tun not found' }
    $wintun = Join-Path $tunDir 'internal\wintun\amd64\wintun.dll'
    if (Test-Path $wintun) {
        Copy-Item -Force $wintun (Join-Path $Out 'wintun.dll')
        Set-ItemProperty (Join-Path $Out 'wintun.dll') -Name IsReadOnly -Value $false
        $licence = Join-Path $PSScriptRoot '..\ui\licenses\wintun-LICENSE.txt'
        Copy-Item -Force (Join-Path $tunDir 'internal\wintun\LICENSE.txt') $licence
        Set-ItemProperty $licence -Name IsReadOnly -Value $false
    }
    else {
        Remove-Item -Force (Join-Path $Out 'wintun.dll') -ErrorAction SilentlyContinue
    }
}
finally {
    if ($sysoPlaced) { Remove-Item -Force $syso -ErrorAction SilentlyContinue }
    Pop-Location
}
Write-Host "Done: $(Resolve-Path (Join-Path $Out 'NextBoxCore.exe'))"
Write-Host "      $(Resolve-Path (Join-Path $Out 'libcronet.dll'))"
if (Test-Path (Join-Path $Out 'wintun.dll')) { Write-Host "      $(Resolve-Path (Join-Path $Out 'wintun.dll'))" }
