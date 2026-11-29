<#
.SYNOPSIS
  Rips the audio CD in this PC's CD drive, transcribes each track for the
  piano, and adds the album to the piano's library (docs/AUDIO.md).

.DESCRIPTION
  1. Finds the CD and reads its table of contents (FFmpeg).
  2. Looks the CD up at MusicBrainz for the album, pianist and track
     titles (nothing about you is sent: only the CD's track lengths).
  3. Rips the tracks to WAV files (fre:ac, else FFmpeg) into
     %USERPROFILE%\sepiano\audio\CDs\<pianist> - <album>\. The audio stays
     on this PC.
  4. Runs "sepianod audio" on the folder: Transkun transcribes each track
     (about a quarter as long as the music, on this PC), and each piece is added to
     the piano as the album's track, in the collection "My CDs
     (transcribed)". Run it again to finish an interrupted CD: what is
     done is not done again.

  For audio files that are not on a CD, use Convert-Audio.ps1.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File Convert-CD.ps1
  powershell -ExecutionPolicy Bypass -File Convert-CD.ps1 -Album "Chopin: Nocturnes" -Performer "Claudio Arrau" -Composer "Chopin"
#>
param(
    [string]$Server = 'http://raspberrypi.local',
    [string]$Store = (Join-Path $env:USERPROFILE 'sepiano\audio\CDs'),
    [string]$Album,
    [string]$Performer,
    [string]$Composer,
    [switch]$RipOnly,
    [switch]$NoPause
)

# Programs' warnings on their error output must not end the script
# (Windows PowerShell 5.1 turns each such line into an error record).
$ErrorActionPreference = 'Continue'
$Home2 = Join-Path $env:USERPROFILE 'sepiano'
$Sepianod = Join-Path $Home2 'sepianod.exe'

function Say($text) { Write-Host $text }
function Done($code) {
    if (-not $NoPause) { Read-Host 'Press Enter to close this window' | Out-Null }
    exit $code
}

function Find-Freac {
    $roots = @("$env:LOCALAPPDATA\Microsoft\WinGet\Packages", $env:ProgramFiles, ${env:ProgramFiles(x86)})
    foreach ($r in $roots) {
        if (-not $r -or -not (Test-Path $r)) { continue }
        $f = Get-ChildItem -Path $r -Filter 'freaccmd.exe' -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($f) { return $f.FullName }
    }
    return $null
}

function Safe-Name([string]$s) {
    $bad = [IO.Path]::GetInvalidFileNameChars() -join ''
    $clean = ($s -replace "[$([regex]::Escape($bad))]", '_').Trim().TrimEnd('.')
    if ($clean.Length -gt 120) { $clean = $clean.Substring(0, 120) }
    return $clean
}

# --- 1. The CD -------------------------------------------------------------

$drives = @(Get-CimInstance Win32_CDROMDrive)
if ($drives.Count -eq 0) {
    Say 'No CD drive is connected to this PC. Connect the CD drive, put the CD in, and run this again.'
    Done 1
}
$drive = $drives | Where-Object { $_.MediaLoaded } | Select-Object -First 1
if (-not $drive) {
    Say "The CD drive ($($drives[0].Drive)) has no CD in it, or Windows has not read it yet. Put the CD in, wait a few seconds, and run this again."
    Done 1
}
$letter = $drive.Drive
$driveIndex = [array]::IndexOf(@($drives | ForEach-Object { $_.Drive }), $letter)
Say "CD drive $letter`: $($drive.Name)"

# The table of contents: each track's start, from FFmpeg's CD reader.
$toc = $null
try {
    $json = & ffprobe -hide_banner -v error -f libcdio -i $letter -show_chapters -show_format -of json 2>$null
    if ($LASTEXITCODE -eq 0 -and $json) { $toc = ($json -join "`n") | ConvertFrom-Json }
} catch { $toc = $null }
$tracks = @()
if ($toc -and $toc.chapters) {
    foreach ($c in $toc.chapters) { $tracks += [pscustomobject]@{ Start = [double]$c.start_time; End = [double]$c.end_time } }
    Say "$($tracks.Count) tracks, $([math]::Round(($tracks[-1].End) / 60)) minutes."
} else {
    Say 'Could not read the table of contents with FFmpeg; the ripper will find the tracks.'
}

# --- 2. What the CD is (MusicBrainz) ----------------------------------------

$info = [ordered]@{ album = $Album; performer = $Performer; composer = $Composer; year = ''; tracks = @() }
if ($tracks.Count -gt 0) {
    try {
        # The disc's TOC in CD sectors (75 a second, 150 before the first track).
        $offs = $tracks | ForEach-Object { [int][math]::Round($_.Start * 75) + 150 }
        $leadout = [int][math]::Round($tracks[-1].End * 75) + 150
        $tocText = (@(1, $tracks.Count, $leadout) + $offs) -join '+'
        $url = "https://musicbrainz.org/ws/2/discid/-?toc=$tocText&inc=artist-credits+recordings&fmt=json"
        $mb = Invoke-RestMethod -Uri $url -UserAgent 'sepiano-cd/1.0' -TimeoutSec 30 -ErrorAction Stop
        $rel = $mb.releases | Where-Object { $_.media | Where-Object { $_.'track-count' -eq $tracks.Count } } | Select-Object -First 1
        if ($rel) {
            $medium = $rel.media | Where-Object { $_.'track-count' -eq $tracks.Count } | Select-Object -First 1
            if (-not $info.album) { $info.album = $rel.title }
            if (-not $info.performer) { $info.performer = (($rel.'artist-credit' | ForEach-Object { $_.name + $_.joinphrase }) -join '').Trim() }
            if ($rel.date) { $info.year = ($rel.date -split '-')[0] }
            $info.tracks = @($medium.tracks | Sort-Object { [int]$_.position } | ForEach-Object { $_.title })
            Say "MusicBrainz: $($info.performer) - $($info.album) ($($info.year))"
        } else {
            Say 'MusicBrainz does not know this CD; tracks will be named Track 1, Track 2 ...'
        }
    } catch {
        Say "MusicBrainz could not be asked ($($_.Exception.Message)); tracks will be named Track 1, Track 2 ..."
    }
}
if (-not $info.album) { $info.album = 'CD ' + (Get-Date -Format 'yyyy-MM-dd HH.mm') }
$folderName = if ($info.performer) { Safe-Name "$($info.performer) - $($info.album)" } else { Safe-Name $info.album }
$dir = Join-Path $Store $folderName
New-Item -ItemType Directory -Force $dir | Out-Null
Say "Saving to $dir"
$info | ConvertTo-Json -Depth 4 | Set-Content -Encoding UTF8 (Join-Path $dir 'album.json')

function Track-Name([int]$n) {
    $t = ''
    if ($n -le $info.tracks.Count) { $t = $info.tracks[$n - 1] }
    if (-not $t) { $t = "Track $n" }
    return ('{0:D2} - {1}.wav' -f $n, (Safe-Name $t))
}

# --- 3. Rip ------------------------------------------------------------------

$have = @(Get-ChildItem $dir -Filter '*.wav' -ErrorAction SilentlyContinue)
if ($tracks.Count -gt 0 -and $have.Count -ge $tracks.Count) {
    Say 'The tracks are already ripped.'
} else {
    $ripped = $false
    # fre:ac reads the CD with error checking. Its command-line options for CDs
    # appear only with a drive connected; this tries its usual ones.
    $freac = Find-Freac
    if ($freac) {
        $tmp = Join-Path $dir '_freac'
        New-Item -ItemType Directory -Force $tmp | Out-Null
        Say 'Ripping with fre:ac ...'
        & $freac -cd $driveIndex -t all -e sndfile-wave -d $tmp -p '<track>' 2>&1 | ForEach-Object { Write-Host "  $_" }
        $wavs = @(Get-ChildItem $tmp -Filter '*.wav' -Recurse -ErrorAction SilentlyContinue | Sort-Object Name)
        if ($wavs.Count -gt 0 -and ($tracks.Count -eq 0 -or $wavs.Count -eq $tracks.Count)) {
            $n = 0
            foreach ($w in $wavs) { $n++; Move-Item -Force $w.FullName (Join-Path $dir (Track-Name $n)) }
            $ripped = $true
        }
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }
    if (-not $ripped -and $tracks.Count -gt 0) {
        Say 'Ripping with FFmpeg ...'
        $n = 0
        foreach ($t in $tracks) {
            $n++
            $out = Join-Path $dir (Track-Name $n)
            if (Test-Path $out) { continue }
            Say ("  track {0} of {1}" -f $n, $tracks.Count)
            & ffmpeg -hide_banner -loglevel error -y -f libcdio -i $letter -ss $t.Start -to $t.End -c:a pcm_s16le "$out.part.wav"
            if ($LASTEXITCODE -ne 0) { throw "FFmpeg could not read track $n" }
            Move-Item -Force "$out.part.wav" $out
        }
        $ripped = $true
    }
    if (-not $ripped) {
        Say 'Neither fre:ac nor FFmpeg could read this CD.'
        Say "Rip it with Windows Media Player instead (Rip settings: format WAV), into $dir, then run Convert-Audio.ps1 on that folder."
        Done 1
    }
}
Say "$(@(Get-ChildItem $dir -Filter '*.wav').Count) tracks ripped."
if ($RipOnly) { Done 0 }

# --- 4. Transcribe and add to the piano --------------------------------------

Say 'Transcribing for the piano: about a quarter as long as the music (a 70-minute CD in some 20 minutes). You can leave this window open and do other things.'
$args2 = @('audio', '-server', $Server)
if ($Composer) { $args2 += @('-composer', $Composer) }
$args2 += $dir
& $Sepianod @args2 2>&1 | Where-Object { $_ -notmatch 'FutureWarning|warnings.warn|torch\.jit|NativeCommandError|^\s*$' } | ForEach-Object { Write-Host $_ }
if ($LASTEXITCODE -ne 0) {
    Say 'Some tracks did not finish (see above). Run this again to finish them: what is done is kept.'
    Done 1
}
Say "Done. On the piano: Library, Albums: $($info.album)."
Done 0
