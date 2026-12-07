<#
.SYNOPSIS
  Transcribes recordings (a folder of WAV, FLAC, MP3, M4A ... files, or one
  file) for the piano and adds them to its library as an album
  (docs/AUDIO.md). For a CD, use Convert-CD.ps1.

.DESCRIPTION
  With no path it asks for a folder. The folder's name gives the album
  ("Pianist - Album" gives both); file names starting with a number give
  the track order ("03 - Title.wav"). An album.json in the folder, if
  there is one, gives the album, pianist, composer and titles. The audio
  and its transcription (a .notes.json beside each file) stay on this PC.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File Convert-Audio.ps1
  powershell -ExecutionPolicy Bypass -File Convert-Audio.ps1 -Path "D:\Music\Arrau - Chopin Nocturnes" -Composer Chopin
#>
param(
    [string]$Path,
    [string]$Server = 'http://raspberrypi.local',
    [string]$Album,
    [string]$Performer,
    [string]$Composer,
    [switch]$NoPause
)

$ErrorActionPreference = 'Continue'
$Sepianod = Join-Path $env:USERPROFILE 'sepiano\sepianod.exe'

function Done($code) {
    if (-not $NoPause) { Read-Host 'Press Enter to close this window' | Out-Null }
    exit $code
}

if (-not $Path) {
    Add-Type -AssemblyName System.Windows.Forms
    $pick = New-Object System.Windows.Forms.FolderBrowserDialog
    $pick.Description = 'Choose the folder of recordings to play on the piano'
    $pick.SelectedPath = Join-Path $env:USERPROFILE 'sepiano\audio'
    if ($pick.ShowDialog() -ne [System.Windows.Forms.DialogResult]::OK) { Done 1 }
    $Path = $pick.SelectedPath
}
if (-not (Test-Path $Path)) {
    Write-Host "Not found: $Path"
    Done 1
}

$a = @('audio', '-server', $Server)
if ($Album) { $a += @('-album', $Album) }
if ($Performer) { $a += @('-performer', $Performer) }
if ($Composer) { $a += @('-composer', $Composer) }
$a += $Path
# Another window may still be transcribing: wait for it, so the two never
# work on the same recordings.
$waited = $false
while (@(Get-CimInstance Win32_Process -Filter "Name = 'sepianod.exe'" | Where-Object { $_.CommandLine -match '\saudio\s' }).Count -gt 0) {
    if (-not $waited) { Write-Host 'Another window is still transcribing. This one waits for it to finish, then carries on (leave both open).'; $waited = $true }
    Start-Sleep -Seconds 15
}
Write-Host 'Transcribing for the piano: about a quarter as long as the music (a 70-minute CD in some 20 minutes). You can leave this window open and do other things.'
& $Sepianod @a 2>&1 | ForEach-Object { Write-Host "$_" }
if ($LASTEXITCODE -ne 0) {
    Write-Host 'Some recordings did not finish (see above). Run this again to finish them: what is done is kept.'
    Done 1
}
Write-Host 'Done. On the piano: Library, Albums.'
Done 0
