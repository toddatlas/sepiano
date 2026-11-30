<#
.SYNOPSIS
  Installs the CD and audio converter on this PC (docs/AUDIO.md):
  Python 3.12, Transkun (piano transcription) in its own folder, fre:ac (CD
  ripping), yt-dlp (audio from YouTube), and "Piano - convert a CD" /
  "Piano - convert recordings" / "Piano - convert from YouTube" shortcuts
  on the Desktop. FFmpeg must be installed already
  (winget install Gyan.FFmpeg). Run it again at any time: what is there is
  kept.

  sepianod.exe (built for Windows from this repository) goes in
  %USERPROFILE%\sepiano beside these scripts.
#>
param([string]$Tools = (Join-Path $env:USERPROFILE 'sepiano\tools\wav2se'))

$ErrorActionPreference = 'Continue'
$Home2 = Join-Path $env:USERPROFILE 'sepiano'

function Step($t) { Write-Host "== $t" }

Step 'Python 3.12'
$py312 = Join-Path $env:LOCALAPPDATA 'Programs\Python\Python312\python.exe'
if (-not (Test-Path $py312)) {
    winget install --id Python.Python.3.12 --scope user --silent --accept-package-agreements --accept-source-agreements --disable-interactivity
}

Step 'fre:ac (CD ripping)'
if (-not (Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages" -Filter 'freaccmd.exe' -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1)) {
    winget install --id enzo1982.freac --silent --accept-package-agreements --accept-source-agreements --disable-interactivity
}

Step 'yt-dlp (audio from YouTube, for Convert-YouTube.ps1)'
if (-not (Get-Command yt-dlp -ErrorAction SilentlyContinue) -and -not (Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages" -Filter 'yt-dlp.exe' -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1)) {
    winget install --id yt-dlp.yt-dlp --exact --scope user --silent --accept-package-agreements --accept-source-agreements --disable-interactivity
}

Step 'Transkun, in its own Python environment'
$py = Join-Path $Tools 'venv\Scripts\python.exe'
if (-not (Test-Path $py)) { & $py312 -m venv (Join-Path $Tools 'venv') }
& $py -m pip install --disable-pip-version-check --upgrade pip
& $py -m pip install --disable-pip-version-check torch torchaudio --index-url https://download.pytorch.org/whl/cpu
# Transkun's training and evaluation need ncls, which has no Windows build:
# install Transkun alone, then what transcription needs, and a stand-in for
# ncls (never used by transcription).
& $py -m pip install --disable-pip-version-check --no-deps transkun
& $py -m pip install --disable-pip-version-check pretty-midi scipy pydub soxr moduleconf mir-eval sox tqdm "setuptools<81" numpy
$ncls = Join-Path $Tools 'venv\Lib\site-packages\ncls'
New-Item -ItemType Directory -Force $ncls | Out-Null
@'
# A stand-in for the ncls package (interval trees), which Transkun imports for
# training and evaluation only. It has no Windows build; transcription never
# uses it. Installed by sepiano's Install-AudioTools.ps1 (docs/AUDIO.md).
class FNCLS:
    def __init__(self, *args, **kwargs):
        raise RuntimeError("ncls is not installed: Transkun training and evaluation are not available here")
class NCLS(FNCLS):
    pass
'@ | Set-Content -Encoding ASCII (Join-Path $ncls '__init__.py')
& $py -W ignore -c "import transkun.ModelTransformer, transkun.transcribe; print('Transkun is ready')"

Step 'Desktop shortcuts'
$desk = [Environment]::GetFolderPath('Desktop')
$ps = Join-Path $env:WINDIR 'System32\WindowsPowerShell\v1.0\powershell.exe'
$shell = New-Object -ComObject WScript.Shell
foreach ($s in @(
        @{ Name = 'Piano - convert a CD'; Script = 'Convert-CD.ps1' },
        @{ Name = 'Piano - convert recordings'; Script = 'Convert-Audio.ps1' },
        @{ Name = 'Piano - convert from YouTube'; Script = 'Convert-YouTube.ps1' })) {
    $lnk = $shell.CreateShortcut((Join-Path $desk ($s.Name + '.lnk')))
    $lnk.TargetPath = $ps
    $lnk.Arguments = "-NoProfile -ExecutionPolicy Bypass -File `"$(Join-Path $Home2 $s.Script)`""
    $lnk.WorkingDirectory = $Home2
    $lnk.IconLocation = "$env:SystemRoot\System32\imageres.dll,103"
    $lnk.Save()
}
New-Item -ItemType Directory -Force (Join-Path $Home2 'audio\CDs') | Out-Null
Step 'Done'
