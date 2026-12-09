# Installs the amigos command (Amigoscode Academy) on Windows.
#
#   irm https://raw.githubusercontent.com/amigoscode/devops-exercises/main/install.ps1 | iex
#
# It downloads the latest release from GitHub, checks it against the release's
# checksums, puts amigos.exe in %LOCALAPPDATA%\amigos\bin and adds that to your PATH.
# Run it again any time to update - or just run `amigos update`.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$repo = 'amigoscode/devops-exercises'
$base = if ($env:AMIGOS_DOWNLOAD_BASE) { $env:AMIGOS_DOWNLOAD_BASE } else { "https://github.com/$repo/releases/latest/download" }
$dest = if ($env:AMIGOS_INSTALL_DIR) { $env:AMIGOS_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'amigos\bin' }

$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64' -or $env:PROCESSOR_ARCHITEW6432 -eq 'ARM64') { 'arm64' } else { 'amd64' }
$asset = "amigos_windows_$arch.zip"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("amigos-" + [guid]::NewGuid())
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
try {
    Write-Host "Downloading amigos for windows/$arch ..."
    Invoke-WebRequest -UseBasicParsing "$base/$asset" -OutFile (Join-Path $tmp $asset)
    Invoke-WebRequest -UseBasicParsing "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')
    $line = Get-Content (Join-Path $tmp 'checksums.txt') | Where-Object { $_ -match "\s\*?$([regex]::Escape($asset))$" }
    if (-not $line) { throw "$asset is not in the release's checksums" }
    $want = ($line -split '\s+')[0].ToLower()
    $have = (Get-FileHash (Join-Path $tmp $asset) -Algorithm SHA256).Hash.ToLower()
    if ($want -ne $have) { throw 'the download does not match its checksum - not installing it' }

    Expand-Archive -Path (Join-Path $tmp $asset) -DestinationPath $tmp -Force
    New-Item -ItemType Directory -Force -Path $dest | Out-Null
    $exe = Join-Path $dest 'amigos.exe'
    # A running amigos.exe can't be overwritten, but it can be renamed out of the way.
    if (Test-Path $exe) { Move-Item $exe "$exe.old" -Force }
    Copy-Item (Join-Path $tmp 'amigos.exe') $exe -Force
    Remove-Item "$exe.old" -Force -ErrorAction SilentlyContinue

    Write-Host ""
    Write-Host "Installed: $exe ($(& $exe version))"
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($userPath -split ';') -notcontains $dest) {
        [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ";$dest"), 'User')
        $env:Path = "$env:Path;$dest"
        Write-Host "Added $dest to your PATH - new terminals will find amigos."
    }
    Write-Host ""
    Write-Host "Next:"
    Write-Host "  amigos doctor      check Docker and your setup"
    Write-Host "  amigos             open the Academy"
    Write-Host "  amigos help        every command"
}
finally {
    Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
