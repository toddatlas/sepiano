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

# Fold "Frédéric" to "frederic", for comparing names.
function Fold-Name([string]$s) {
    $d = $s.Normalize([Text.NormalizationForm]::FormD)
    $b = New-Object Text.StringBuilder
    foreach ($ch in $d.ToCharArray()) {
        if ([Globalization.CharUnicodeInfo]::GetUnicodeCategory($ch) -ne [Globalization.UnicodeCategory]::NonSpacingMark) { [void]$b.Append($ch) }
    }
    return $b.ToString().ToLowerInvariant().Trim()
}

# Split-Credits tells the composer from the performers among a CD's
# credited names: a well-known composer; else, with two names or more, the
# first whose surname the library knows as a composer (Horowitz and
# Rubinstein are there too, so one name alone is a performer unless it is
# a well-known composer).
$FamousComposers = @('Albeniz', 'Bach', 'Bartok', 'Beethoven', 'Brahms', 'Busoni', 'Chopin', 'Clementi', 'Couperin', 'Czerny', 'Debussy',
    'Dvorak', 'Faure', 'Field', 'Franck', 'Gershwin', 'Godowsky', 'Granados', 'Grieg', 'Handel', 'Haydn', 'Janacek', 'Joplin', 'Liszt',
    'Mendelssohn', 'Messiaen', 'Mozart', 'Mussorgsky', 'Prokofiev', 'Rachmaninoff', 'Rachmaninov', 'Rameau', 'Ravel', 'Saint-Saens',
    'Satie', 'Scarlatti', 'Schoenberg', 'Schubert', 'Schumann', 'Scriabin', 'Shostakovich', 'Tchaikovsky', 'Telemann', 'Vivaldi')
$script:LibraryComposers = $null
function Split-Credits([string[]]$names) {
    if ($null -eq $script:LibraryComposers) {
        $script:LibraryComposers = @{}
        try {
            $v = Invoke-RestMethod -TimeoutSec 20 "$Server/api/v1/library/values?field=composer" -ErrorAction Stop
            foreach ($c in @(if ($v.values) { $v.values } else { $v })) { $script:LibraryComposers[(Fold-Name $c)] = $c }
        } catch { }
    }
    $famous = @{}; foreach ($c in $FamousComposers) { $famous[(Fold-Name $c)] = $c }
    $surname = { param($n) (Fold-Name (($n -split '\s+') | Select-Object -Last 1)) }
    $pick = -1
    for ($i = 0; $i -lt $names.Count; $i++) { if ($famous.ContainsKey((& $surname $names[$i]))) { $pick = $i; break } }
    if ($pick -lt 0 -and $names.Count -ge 2) {
        for ($i = 0; $i -lt $names.Count; $i++) { if ($script:LibraryComposers.ContainsKey((& $surname $names[$i]))) { $pick = $i; break } }
    }
    if ($pick -lt 0) { return @{ Composer = ''; Performer = ($names -join ' & ') } }
    $key = & $surname $names[$pick]
    $composer = if ($script:LibraryComposers.ContainsKey($key)) { $script:LibraryComposers[$key] } elseif ($famous.ContainsKey($key)) { $famous[$key] } else { ($names[$pick] -split '\s+')[-1] }
    $others = @(for ($i = 0; $i -lt $names.Count; $i++) { if ($i -ne $pick) { $names[$i] } })
    return @{ Composer = $composer; Performer = ($others -join ' & ') }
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

$info = [ordered]@{ album = $Album; performer = $Performer; composer = $Composer; year = ''; offset = 0; disc = 1; discs = 1; tracks = @() }
if ($tracks.Count -gt 0) {
    try {
        # The disc's TOC in CD sectors (75 a second, 150 before the first track).
        $offs = $tracks | ForEach-Object { [int][math]::Round($_.Start * 75) + 150 }
        $leadout = [int][math]::Round($tracks[-1].End * 75) + 150
        $tocText = (@(1, $tracks.Count, $leadout) + $offs) -join '+'
        $url = "https://musicbrainz.org/ws/2/discid/-?toc=$tocText&inc=artist-credits+recordings&fmt=json"
        # MusicBrainz turns busy callers away for a moment ("unavailable"):
        # ask again, a little later each time.
        $mb = $null
        foreach ($wait in 0, 3, 8, 20) {
            Start-Sleep -Seconds $wait
            try { $mb = Invoke-RestMethod -Uri $url -UserAgent 'sepiano-cd/1.0' -TimeoutSec 30 -ErrorAction Stop; break }
            catch { if ($wait -eq 20) { throw } }
        }
        # Of the editions holding this disc, the smallest set (a two-CD Book I
        # rather than a four-CD box of Books I and II), then the earliest.
        $rel = $mb.releases | Where-Object { $_.media | Where-Object { $_.'track-count' -eq $tracks.Count } } |
            Sort-Object @{ e = { @($_.media).Count } }, @{ e = { if ($_.date) { $_.date } else { '9999' } } } | Select-Object -First 1
        if ($rel) {
            # A set of several CDs: which one is in the drive? The disc of the
            # right track count whose track lengths are closest to this one's.
            # Its tracks carry on the numbering of the discs before it, so the
            # whole set is one album (2026-11-29: Gould's Well-Tempered
            # Clavier, Book I, on two CDs).
            $media = @($rel.media | Sort-Object { [int]$_.position })
            $lens = @($tracks | ForEach-Object { ($_.End - $_.Start) * 1000 })
            $medium = $null; $bestDiff = [double]::MaxValue
            foreach ($m in ($media | Where-Object { $_.'track-count' -eq $tracks.Count })) {
                $diff = 0.0; $i = 0
                foreach ($t in ($m.tracks | Sort-Object { [int]$_.position })) {
                    if ($t.length) { $diff += [math]::Abs([double]$t.length - $lens[$i]) } else { $diff += 1000 }
                    $i++
                }
                if ($diff -lt $bestDiff) { $bestDiff = $diff; $medium = $m }
            }
            $info.offset = 0
            $info.tracks = @()
            foreach ($m in $media) {
                if ([int]$m.position -lt [int]$medium.position) { $info.offset += [int]$m.'track-count' }
                $info.tracks += @($m.tracks | Sort-Object { [int]$_.position } | ForEach-Object { $_.title })
            }
            $info.disc = [int]$medium.position
            $info.discs = $media.Count
            if (-not $info.album) { $info.album = $rel.title }
            # A classical CD is often credited "composer; pianist"
            # ("Johann Sebastian Bach; Glenn Gould"): the composer goes in its
            # own field, written as the library writes it ("Bach").
            $credits = @($rel.'artist-credit' | ForEach-Object { $_.name })
            $split = Split-Credits $credits
            if (-not $info.composer -and $split.Composer) { $info.composer = $split.Composer }
            if (-not $info.performer) {
                $info.performer = if ($split.Composer) { $split.Performer } else { (($rel.'artist-credit' | ForEach-Object { $_.name + $_.joinphrase }) -join '').Trim() }
            }
            if ($rel.date) { $info.year = ($rel.date -split '-')[0] }
            $discText = if ($info.discs -gt 1) { " - CD $($info.disc) of $($info.discs), tracks $($info.offset + 1) to $($info.offset + $tracks.Count)" } else { '' }
            Say "MusicBrainz: $($info.performer) - $($info.album) ($($info.year))$discText"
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

# The file for this disc's track n: numbered in the whole set.
function Track-Name([int]$n) {
    $num = $n
    if ($info.offset) { $num = $n + $info.offset }
    $t = ''
    if ($num -le $info.tracks.Count) { $t = $info.tracks[$num - 1] }
    if (-not $t) { $t = "Track $num" }
    return ('{0:D2} - {1}.wav' -f $num, (Safe-Name $t))
}

# --- 3. Rip ------------------------------------------------------------------

# This disc's tracks already there (another disc of the set may share the folder).
$missing = 0
for ($n = 1; $n -le $tracks.Count; $n++) { if (-not (Test-Path (Join-Path $dir (Track-Name $n)))) { $missing++ } }
if ($tracks.Count -gt 0 -and $missing -eq 0) {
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
Say "This CD's $($tracks.Count) tracks are ripped ($(@(Get-ChildItem $dir -Filter '*.wav').Count) in the album's folder)."
if ($RipOnly) { Done 0 }

# --- 4. Transcribe and add to the piano --------------------------------------

# Another window may still be transcribing (the previous CD of a set, say):
# wait for it, so the two never work on the same tracks. The next CD can be
# ripped meanwhile.
$waited = $false
while (@(Get-CimInstance Win32_Process -Filter "Name = 'sepianod.exe'" | Where-Object { $_.CommandLine -match '\saudio\s' }).Count -gt 0) {
    if (-not $waited) { Say 'Another window is still transcribing. This one waits for it to finish, then carries on (leave both open).'; $waited = $true }
    Start-Sleep -Seconds 15
}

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
