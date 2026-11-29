<#
.SYNOPSIS
  Backs up the piano's Pi into a folder on this PC: the owner's own data
  whole, and the library's pieces that are new since the last time.

.DESCRIPTION
  Two parts (see docs/BACKUPS.md):

  * Your data: one small .zip (sepiano-data-YYYYMMDD-HHMM.zip) with what
    only the Pi has: the recordings made on the piano and the copies made
    from them, play lists, favorites, the play history, settings, voicing,
    corrections, the piano's settings backups and the installed programs.
    The newest -Keep are kept.
  * The library: in the Library folder beside them, .zip files holding
    the library's pieces that are new or changed since the files already
    there (sepiano-library-YYYYMMDD-HHMMSS.zip). The first run sends the
    whole library, in files of about -MaxMB megabytes each. Every library
    file is needed to restore the library: none is removed.
    Library\library-state.txt lists what they hold; the Pi uses it to
    send only what is new. Without it, the next run starts the library
    again from the beginning (the files already there stay valid).

  -Full also saves everything in one file, as before (sepiano-backup-*.zip,
  the newest -Keep kept).

  Point -Folder at a folder inside Google Drive (for example
  "G:\My Drive\Piano backups") and the backup goes to the cloud as well.
  Install-PianoBackupTask.ps1 runs this every few days.

.EXAMPLE
  .\piano-backup.ps1 -Folder "G:\My Drive\Piano backups"
#>
param(
  [string]$Folder = (Join-Path $env:USERPROFILE 'Documents\Piano backups'),
  [string]$Pi = 'http://raspberrypi.local',
  [int]$Keep = 3,
  [int]$MaxMB = 400,
  [switch]$Full
)

$ErrorActionPreference = 'Stop'
# Windows PowerShell's download progress display slows Invoke-WebRequest
# many times over.
$ProgressPreference = 'SilentlyContinue'
Add-Type -AssemblyName System.IO.Compression.FileSystem
New-Item -ItemType Directory -Force -Path $Folder | Out-Null
$libDir = Join-Path $Folder 'Library'
New-Item -ItemType Directory -Force -Path $libDir | Out-Null
$log = Join-Path $Folder 'backup-log.txt'
$base = $Pi.TrimEnd('/') + '/api/v1'
$temp = [System.IO.Path]::GetTempPath()

function Write-Log([string]$text) {
  $line = '{0:yyyy-MM-dd HH:mm}  {1}' -f (Get-Date), $text
  Add-Content -Path $log -Value $line -Encoding UTF8
  Write-Output $line
}

# Check-Backup returns the number of entries of a complete sepiano backup
# (it has its manifest, written last), and fails otherwise. With $state, it
# also copies the library state the file ends with to $state.
function Check-Backup([string]$zipPath, [string]$state) {
  $zip = [System.IO.Compression.ZipFile]::OpenRead($zipPath)
  try {
    if (-not ($zip.Entries | Where-Object { $_.FullName -eq 'sepiano/manifest.json' })) {
      throw 'the download is not a complete sepiano backup'
    }
    if ($state) {
      $entry = $zip.Entries | Where-Object { $_.FullName -eq 'sepiano/library-state.txt' }
      if (-not $entry) { throw 'the library backup has no state' }
      [System.IO.Compression.ZipFileExtensions]::ExtractToFile($entry, $state, $true)
    }
    return $zip.Entries.Count
  } finally {
    $zip.Dispose()
  }
}

# Move-Into copies a finished download into the folder under a temporary
# name first, so a half-copied file is never taken for a backup.
function Move-Into([string]$part, [string]$final) {
  Move-Item -Path $part -Destination ($final + '.part') -Force
  Move-Item -Path ($final + '.part') -Destination $final -Force
}

# Save-Whole downloads a backup (data or everything) and keeps the newest $Keep.
function Save-Whole([string]$query, [string]$prefix) {
  $name = '{0}-{1:yyyyMMdd-HHmm}.zip' -f $prefix, (Get-Date)
  # Downloaded to this PC's own disk first: a Google Drive folder is slow
  # to write a long download into.
  $part = Join-Path $temp ($name + '.part')
  $started = Get-Date
  try {
    Invoke-WebRequest -Uri ($base + '/backup?' + $query + '&by=pc') -OutFile $part -UseBasicParsing -TimeoutSec 3600
    $count = Check-Backup $part $null
    $final = Join-Path $Folder $name
    Move-Into $part $final
    $size = (Get-Item $final).Length
    Write-Log ('saved {0} ({1:N1} MB, {2} files, {3:N0} s)' -f $name, ($size / 1MB), $count, ((Get-Date) - $started).TotalSeconds)
    Get-ChildItem -Path $Folder -Filter ($prefix + '-*.zip') |
      Sort-Object Name -Descending |
      Select-Object -Skip $Keep |
      ForEach-Object { Remove-Item -LiteralPath $_.FullName; Write-Log ('removed old {0}' -f $_.Name) }
  } finally {
    foreach ($p in @($part, (Join-Path $Folder ($name + '.part')))) {
      if (Test-Path -LiteralPath $p) { Remove-Item -LiteralPath $p -ErrorAction SilentlyContinue }
    }
  }
}

# Save-Library asks the Pi for the library pieces the files in Library lack,
# a file of about $MaxMB at a time, until nothing is new.
function Save-Library {
  $stateFile = Join-Path $libDir 'library-state.txt'
  for ($round = 1; $round -le 200; $round++) {
    $body = [byte[]]@()
    if (Test-Path -LiteralPath $stateFile) { $body = [System.IO.File]::ReadAllBytes($stateFile) }
    $name = 'sepiano-library-{0:yyyyMMdd-HHmmss}.zip' -f (Get-Date)
    $part = Join-Path $temp ($name + '.part')
    $newState = Join-Path $temp ($name + '.state')
    $started = Get-Date
    try {
      $r = Invoke-WebRequest -Method Post -Uri ($base + '/backup/library?by=pc&max_mb=' + $MaxMB) -Body $body `
        -ContentType 'text/plain' -OutFile $part -PassThru -UseBasicParsing -TimeoutSec 3600
      if ($r.StatusCode -eq 204) {
        Write-Log 'library: nothing new'
        return
      }
      $count = Check-Backup $part $newState
      $final = Join-Path $libDir $name
      Move-Into $part $final
      # The state only once its file is safely in the folder.
      Move-Into $newState $stateFile
      $remaining = [int]("0" + $r.Headers['X-Sepiano-Remaining'])
      $size = (Get-Item $final).Length
      Write-Log ('saved Library\{0} ({1:N1} MB, {2} pieces, {3:N0} s){4}' -f $name, ($size / 1MB), $r.Headers['X-Sepiano-Pieces'],
        ((Get-Date) - $started).TotalSeconds, $(if ($remaining) { ', {0} pieces to come' -f $remaining } else { '' }))
      if (-not $remaining) { return }
    } finally {
      foreach ($p in @($part, $newState, (Join-Path $libDir ($name + '.part')))) {
        if (Test-Path -LiteralPath $p) { Remove-Item -LiteralPath $p -ErrorAction SilentlyContinue }
      }
    }
  }
  throw 'the library backup did not finish in 200 files'
}

$failed = $false
foreach ($step in @(
    @{ What = 'your data'; Run = { Save-Whole 'part=data' 'sepiano-data' } },
    @{ What = 'the library'; Run = { Save-Library } },
    @{ What = 'everything'; Run = { if ($Full) { Save-Whole 'part=all' 'sepiano-backup' } } })) {
  try {
    & $step.Run
  } catch {
    Write-Log ('FAILED ({0}): {1}' -f $step.What, $_.Exception.Message)
    $failed = $true
  }
}
if ($failed) { exit 1 }
