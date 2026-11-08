# 安裝 AI Office 的 office 指令（Windows）。
$ErrorActionPreference = "Stop"
$Repo = if ($env:REPO) { $env:REPO } else { "maimai886/ai-office" }
$Dir = if ($env:INSTALL_DIR) { $env:INSTALL_DIR } else { "$env:LOCALAPPDATA\Programs\ai-office" }
$Arch = if ([Environment]::Is64BitOperatingSystem -and $env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$Url = "https://github.com/$Repo/releases/latest/download/office_windows_$Arch.zip"
$Tmp = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
New-Item -ItemType Directory -Path $Tmp | Out-Null
Write-Host "下載 $Url"
Invoke-WebRequest -Uri $Url -OutFile "$Tmp\office.zip"
Expand-Archive "$Tmp\office.zip" -DestinationPath $Tmp
New-Item -ItemType Directory -Force -Path $Dir | Out-Null
Move-Item -Force "$Tmp\office.exe" "$Dir\office.exe"
Remove-Item -Recurse -Force $Tmp
$Path = [Environment]::GetEnvironmentVariable("Path", "User")
if (($Path -split ";") -notcontains $Dir) {
  [Environment]::SetEnvironmentVariable("Path", "$Path;$Dir", "User")
  Write-Host "已把 $Dir 加進 PATH，請重新開一個終端機視窗"
}
& "$Dir\office.exe" --version
