$ErrorActionPreference = "Stop"

$Repo = "VincentZyu233/go-http-file-server"
$Resp = Invoke-WebRequest -Uri "https://github.com/$Repo/releases/latest" -MaximumRedirection 0 -ErrorAction SilentlyContinue
if ($Resp -and $Resp.Headers.Location) {
    $Tag = ($Resp.Headers.Location -split "/")[-1]
} else {
    $Release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest"
    $Tag = $Release.tag_name
}
if (-not $Tag) {
    throw "Failed to fetch latest release tag"
}

$Asset = "go-http-file-server-$Tag-windows-amd64.exe"
$Url = "https://github.com/$Repo/releases/download/$Tag/$Asset"

$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\go-http-file-server"
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null

$MainExe = Join-Path $InstallDir "go-http-file-server.exe"
$AliasExe = Join-Path $InstallDir "ghfs.exe"

Write-Host "Downloading $Url ..."
Invoke-WebRequest -Uri $Url -OutFile $MainExe
Copy-Item -Force $MainExe $AliasExe

$UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (-not $UserPath) { $UserPath = "" }
$Parts = $UserPath -split ";" | Where-Object { $_ -ne "" }
if ($Parts -notcontains $InstallDir) {
    $NewPath = ($Parts + $InstallDir) -join ";"
    [Environment]::SetEnvironmentVariable("Path", $NewPath, "User")
    $env:Path = "$env:Path;$InstallDir"
    Write-Host "Added $InstallDir to User PATH (restart terminal if needed)."
}

Write-Host "Installed $Tag to $MainExe (alias: ghfs)"
Write-Host "Usage: ghfs [path]  (default: current directory)"
