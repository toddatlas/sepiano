<#
.SYNOPSIS
  Takes the audio of a YouTube video or playlist, transcribes it for the
  piano and adds it to the piano's library (docs/AUDIO.md).

.DESCRIPTION
  1. Asks for the link (a video, or a playlist for a whole album) unless
     one is given; a link already copied is filled in.
  2. Reads its details with yt-dlp (title, artist, album; a playlist's
     videos) and shows them in a box to check and change.
  3. Takes each video's audio (the best YouTube offers) into
     %USERPROFILE%\sepiano\audio\YouTube\<pianist> - <album>\ as WAV
     files. The audio stays on this PC.
  4. Runs "sepianod audio" on the folder as for a CD: Transkun transcribes
     each track, the note-burst check keeps damaged audio off the piano,
     and each piece is added in the collection "From YouTube
     (transcribed)", with its link in the piece's notes. Run it again to
     finish an interrupted one: what is done is not done again.

  YouTube's terms do not allow downloading. The owner chose to use this
  sparingly, for recordings they cannot get otherwise (2026-11-30).

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File Convert-YouTube.ps1
  powershell -ExecutionPolicy Bypass -File Convert-YouTube.ps1 -Url "https://www.youtube.com/watch?v=..." -Composer Chopin
#>
param(
    [string]$Url,
    [string]$Server = 'http://raspberrypi.local',
    [string]$Store = (Join-Path $env:USERPROFILE 'sepiano\audio\YouTube'),
    [string]$Album,
    [string]$Performer,
    [string]$Composer,
    [string]$Collection = 'From YouTube (transcribed)',
    # Take the audio only; do not transcribe or add to the piano.
    [switch]$DownloadOnly,
    [switch]$NoPause,
    # Go on without the box that shows the details first.
    [switch]$NoConfirm
)

$ErrorActionPreference = 'Continue'
$Home2 = Join-Path $env:USERPROFILE 'sepiano'
$Sepianod = Join-Path $Home2 'sepianod.exe'
# yt-dlp writes UTF-8 (--encoding); read it as such, so accents survive.
[Console]::OutputEncoding = [Text.Encoding]::UTF8

function Say($text) { Write-Host $text }
function Done($code) {
    if (-not $NoPause) { Read-Host 'Press Enter to close this window' | Out-Null }
    exit $code
}

function Find-YtDlp {
    $c = Get-Command yt-dlp -ErrorAction SilentlyContinue
    if ($c) { return $c.Source }
    $p = "$env:LOCALAPPDATA\Microsoft\WinGet\Links\yt-dlp.exe"
    if (Test-Path $p) { return $p }
    $f = Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages" -Filter 'yt-dlp.exe' -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($f) { return $f.FullName }
    return $null
}

function Safe-Name([string]$s) {
    $bad = [IO.Path]::GetInvalidFileNameChars() -join ''
    $clean = ($s -replace "[$([regex]::Escape($bad))]", '_').Trim().TrimEnd('.')
    if ($clean.Length -gt 120) { $clean = $clean.Substring(0, 120) }
    return $clean
}

# "Keith Jarrett - Topic" is YouTube's name for an artist's music channel.
function Clean-Artist([string]$s) {
    if (-not $s) { return '' }
    return ($s -replace '\s+-\s+Topic$', '').Trim()
}

# Read-Title reads a video title that names its pianist, as concert
# channels write them: "Jeremy Denk Performs Brahms 'Intermezzo in B minor,
# Op 119, No 1'", "Yuja Wang plays Chopin: Ballade No. 1". It gives the
# pianist, the composer and the piece, or $null when the title does not
# read that way.
function Read-Title([string]$t) {
    if (-not $t) { return $null }
    $q = "['""\u2018\u2019\u201C\u201D]"
    $m = [regex]::Match($t, "^\s*(?<p>[^:|]+?)\s+(?:performs|plays|play|perform)\s+(?<c>[^:|'""\u2018\u201C]+?)\s*(?::|\s-\s|\s\u2013\s)?\s*$q(?<w>[^'""\u2019\u201D]+)$q\s*$", 'IgnoreCase')
    if (-not $m.Success) {
        $m = [regex]::Match($t, "^\s*(?<p>[^:|]+?)\s+(?:performs|plays|play|perform)\s+(?<c>[^:|]+?)\s*(?::|\s-\s|\s\u2013\s)\s*(?<w>.+?)\s*$", 'IgnoreCase')
    }
    if (-not $m.Success) { return $null }
    $p = $m.Groups['p'].Value.Trim(); $c = $m.Groups['c'].Value.Trim(); $w = $m.Groups['w'].Value.Trim()
    if ($p.Split(' ').Count -gt 4 -or $c.Split(' ').Count -gt 3 -or -not $w) { return $null }
    return @{ performer = $p; composer = $c; title = $w }
}

function Ask-Link {
    Add-Type -AssemblyName System.Windows.Forms
    Add-Type -AssemblyName System.Drawing
    $f = New-Object Windows.Forms.Form
    $f.Text = 'Piano - convert from YouTube'
    $f.Size = New-Object Drawing.Size(700, 200)
    $f.StartPosition = 'CenterScreen'
    $f.TopMost = $true
    $f.Font = New-Object Drawing.Font('Segoe UI', 10)
    $l = New-Object Windows.Forms.Label
    $l.Text = 'Paste the YouTube link: a video, or a playlist for a whole album.'
    $l.Location = New-Object Drawing.Point(12, 14); $l.Size = New-Object Drawing.Size(660, 24)
    $t = New-Object Windows.Forms.TextBox
    $t.Location = New-Object Drawing.Point(12, 44); $t.Size = New-Object Drawing.Size(660, 26)
    try {
        $clip = [Windows.Forms.Clipboard]::GetText()
        if ($clip -match '^\s*https?://(www\.|m\.|music\.)?(youtube\.com|youtu\.be)/') { $t.Text = $clip.Trim() }
    } catch { }
    $ok = New-Object Windows.Forms.Button
    $ok.Text = 'Next'; $ok.Location = New-Object Drawing.Point(462, 110); $ok.Size = New-Object Drawing.Size(100, 30)
    $ok.DialogResult = [Windows.Forms.DialogResult]::OK
    $cancel = New-Object Windows.Forms.Button
    $cancel.Text = 'Cancel'; $cancel.Location = New-Object Drawing.Point(572, 110); $cancel.Size = New-Object Drawing.Size(100, 30)
    $cancel.DialogResult = [Windows.Forms.DialogResult]::Cancel
    $f.Controls.AddRange(@($l, $t, $ok, $cancel))
    $f.AcceptButton = $ok; $f.CancelButton = $cancel
    if ($f.ShowDialog() -ne [Windows.Forms.DialogResult]::OK) { return $null }
    return $t.Text.Trim()
}

# Confirm-Details shows album, pianist, composer and one title per track,
# all changeable. False: cancelled.
function Confirm-Details($info, [string]$status) {
    Add-Type -AssemblyName System.Windows.Forms
    Add-Type -AssemblyName System.Drawing
    $f = New-Object Windows.Forms.Form
    $f.Text = 'Piano - check the details before converting'
    $f.Size = New-Object Drawing.Size(760, 600)
    $f.StartPosition = 'CenterScreen'
    $f.TopMost = $true
    $f.Font = New-Object Drawing.Font('Segoe UI', 10)
    $hook = Get-Variable -Name SepianoConfirmHook -Scope Global -ValueOnly -ErrorAction SilentlyContinue
    $msg = New-Object Windows.Forms.Label
    $msg.Text = $status; $msg.Location = New-Object Drawing.Point(12, 12); $msg.Size = New-Object Drawing.Size(720, 44)
    $f.Controls.Add($msg)
    $script:cy = 62
    $add = {
        param($label, $value)
        $l = New-Object Windows.Forms.Label
        $l.Text = $label; $l.Location = New-Object Drawing.Point(12, ($script:cy + 3)); $l.Size = New-Object Drawing.Size(100, 24)
        $t = New-Object Windows.Forms.TextBox
        $t.Text = $value; $t.Location = New-Object Drawing.Point(115, $script:cy); $t.Size = New-Object Drawing.Size(615, 26)
        $f.Controls.Add($l); $f.Controls.Add($t)
        $script:cy += 34
        return $t
    }
    $tAlbum = & $add 'Album' $info.album
    $tPerf = & $add 'Pianist' $info.performer
    $tComp = & $add 'Composer' $info.composer
    # A pianist that is only the channel's name is marked, to be checked.
    if ($script:PerformerIsChannel) {
        $tPerf.BackColor = [Drawing.Color]::FromArgb(255, 243, 176)
        $msg.Text = $status + "  The pianist shown is the YouTube channel's name: type the pianist's own."
        $tPerf.Add_TextChanged({ $tPerf.BackColor = [Drawing.SystemColors]::Window }.GetNewClosure())
    }
    $lt = New-Object Windows.Forms.Label
    $lt.Text = "Titles, one a line ($(@($info.tracks).Count) tracks):"; $lt.Location = New-Object Drawing.Point(12, ($script:cy + 2)); $lt.Size = New-Object Drawing.Size(500, 24)
    $f.Controls.Add($lt); $script:cy += 28
    $tTracks = New-Object Windows.Forms.TextBox
    $tTracks.Multiline = $true; $tTracks.ScrollBars = 'Both'; $tTracks.WordWrap = $false
    $tTracks.Location = New-Object Drawing.Point(12, $script:cy); $tTracks.Size = New-Object Drawing.Size(718, (520 - $script:cy))
    $tTracks.Text = @($info.tracks) -join "`r`n"
    $f.Controls.Add($tTracks)
    $ok = New-Object Windows.Forms.Button
    $ok.Text = 'Get and convert'; $ok.Location = New-Object Drawing.Point(480, 528); $ok.Size = New-Object Drawing.Size(140, 30)
    $ok.DialogResult = [Windows.Forms.DialogResult]::OK
    $cancel = New-Object Windows.Forms.Button
    $cancel.Text = 'Cancel'; $cancel.Location = New-Object Drawing.Point(630, 528); $cancel.Size = New-Object Drawing.Size(100, 30)
    $cancel.DialogResult = [Windows.Forms.DialogResult]::Cancel
    $f.Controls.Add($ok); $f.Controls.Add($cancel)
    $f.AcceptButton = $ok; $f.CancelButton = $cancel
    if ($hook) { & $hook $f $null $ok }
    if ($f.ShowDialog() -ne [Windows.Forms.DialogResult]::OK) { return $false }
    $info.album = $tAlbum.Text.Trim()
    $info.performer = $tPerf.Text.Trim()
    $info.composer = $tComp.Text.Trim()
    $lines = @($tTracks.Text -split "`r?`n" | ForEach-Object { $_.Trim() })
    $titles = @($info.tracks)
    for ($i = 0; $i -lt $titles.Count; $i++) { if ($i -lt $lines.Count -and $lines[$i]) { $titles[$i] = $lines[$i] } }
    $info.tracks = $titles
    return $true
}

# Merge-Album adds this link's tracks to an album already in $dir (the same
# album and pianist typed for a second video): they follow its tracks, so
# each keeps its own number; a video already there is not added twice.
function Merge-Album([string]$dir, $info) {
    $aj = Join-Path $dir 'album.json'
    if (-not (Test-Path $aj)) { return 0 }
    $old = Get-Content -Raw -Encoding UTF8 $aj | ConvertFrom-Json
    $tracks = @(); if ($old.tracks) { $tracks = @($old.tracks) }
    $srcs = @(); if ($old.sources) { $srcs = @($old.sources) }
    while ($srcs.Count -lt $tracks.Count) { $srcs += '' }
    $before = $tracks.Count
    for ($i = 0; $i -lt @($info.tracks).Count; $i++) {
        $s = @($info.sources)[$i]
        if ($s -and ($srcs -contains $s)) { continue }
        $tracks += @($info.tracks)[$i]
        $srcs += $s
    }
    $info.tracks = $tracks
    $info.sources = $srcs
    if (-not $info.composer -and $old.composer) { $info.composer = $old.composer }
    if (-not $info.year -and $old.year) { $info.year = $old.year }
    return $before
}

# --- 1. The link -----------------------------------------------------------

$yt = Find-YtDlp
if (-not $yt) {
    Say 'yt-dlp is not installed. Run Install-AudioTools.ps1 again (it installs yt-dlp), then this.'
    Done 1
}
if (-not $Url) { $Url = Ask-Link }
if (-not $Url) { Done 1 }
if ($Url -notmatch '^https?://') { Say "Not a link: $Url"; Done 1 }

# A link to a video inside a playlist takes that video; a playlist's own
# link ("playlist?list=...") takes the whole list.
$isList = ($Url -match '[?&]list=') -and ($Url -notmatch '[?&]v=') -and ($Url -notmatch 'youtu\.be/')
Say 'Reading the details from YouTube ...'
$jsonArgs = @('--no-warnings', '--encoding', 'utf-8', '--dump-single-json')
if ($isList) { $jsonArgs += '--flat-playlist' } else { $jsonArgs += '--no-playlist' }
$raw = & $yt @jsonArgs $Url 2>$null
if ($LASTEXITCODE -ne 0 -or -not $raw) {
    Say 'YouTube did not give the details of this link (is it right, and public?). If it keeps failing, yt-dlp may need updating: winget upgrade yt-dlp.yt-dlp'
    Done 1
}
$j = ($raw -join "`n") | ConvertFrom-Json

$info = [ordered]@{ album = ''; performer = ''; composer = ''; year = ''; tracks = @(); source = $Url; sources = @() }
if ($isList -and $j.entries) {
    $entries = @($j.entries | Where-Object { $_ -and $_.id })
    $info.album = $j.title -replace '^Album\s*-\s*', ''
    $info.performer = Clean-Artist $(if ($j.channel) { $j.channel } else { $j.uploader })
    $info.tracks = @($entries | ForEach-Object { $_.title })
    $info.sources = @($entries | ForEach-Object { "https://www.youtube.com/watch?v=$($_.id)" })
} else {
    $info.album = if ($j.album) { $j.album } else { $j.title }
    $artist = if ($j.artist) { $j.artist } elseif ($j.creator) { $j.creator } else { $j.channel }
    $info.performer = Clean-Artist (($artist -split ',')[0])
    $info.tracks = @($(if ($j.track) { $j.track } else { $j.title }))
    if (-not ($j.artist -or $j.creator)) {
        # No artist named: the channel's name is no pianist's, unless the
        # title says who plays ("Jeremy Denk Performs Brahms '...'").
        $read = Read-Title $j.title
        if ($read) {
            $info.performer = $read.performer
            $info.composer = $read.composer
            $info.tracks = @($read.title)
            $info.album = "$($read.composer): $($read.title)"
        } elseif ($j.channel -and -not ($j.channel -match '\s-\sTopic$')) {
            $script:PerformerIsChannel = $true
        }
    }
    $info.sources = @($(if ($j.webpage_url) { $j.webpage_url } else { $Url }))
    if ($j.release_year) { $info.year = [string]$j.release_year }
}
# Titles on YouTube often hold doubled spaces ("Op  56").
$info.album = ($info.album -replace '\s{2,}', ' ').Trim()
$info.tracks = @($info.tracks | ForEach-Object { ($_ -replace '\s{2,}', ' ').Trim() })
if ($Album) { $info.album = $Album }
if ($Performer) { $info.performer = $Performer; $script:PerformerIsChannel = $false }
if ($Composer) { $info.composer = $Composer }
$n = @($info.tracks).Count
if ($n -eq 0) { Say 'This link holds no videos.'; Done 1 }
$mins = 0
if ($isList) { $mins = [math]::Round((@($j.entries | ForEach-Object { [double]$_.duration }) | Measure-Object -Sum).Sum / 60) } else { $mins = [math]::Round([double]$j.duration / 60) }
$status = "From YouTube: $n track(s), about $mins minutes. Check the details (the pianist and composer especially), then go on."
Say $status
if (-not $NoConfirm) {
    if (-not (Confirm-Details $info $status)) { Say 'Cancelled: nothing taken.'; Done 1 }
}
if (-not $info.album) { $info.album = 'YouTube ' + (Get-Date -Format 'yyyy-MM-dd HH.mm') }
Say "Saving as: pianist '$($info.performer)', composer '$($info.composer)', album '$($info.album)'"

$folderName = if ($info.performer) { Safe-Name "$($info.performer) - $($info.album)" } else { Safe-Name $info.album }
$dir = Join-Path $Store $folderName
New-Item -ItemType Directory -Force $dir | Out-Null
Say "Saving to $dir"
$had = Merge-Album $dir $info
$n = @($info.tracks).Count
if ($had -gt 0) {
    if ($n -gt $had) { Say "This album is here already with $had track(s): adding track(s) $($had + 1) to $n." } else { Say "This album is here already, with this video in it." }
}
$info | ConvertTo-Json -Depth 4 | Set-Content -Encoding UTF8 (Join-Path $dir 'album.json')

# --- 2. The audio ----------------------------------------------------------

for ($i = 0; $i -lt $n; $i++) {
    $base = Join-Path $dir ('{0:D2} - {1}' -f ($i + 1), (Safe-Name $info.tracks[$i]))
    if ((Test-Path "$base.wav") -or (Test-Path "$base.flac")) { continue } # kept as FLAC once transcribed
    Say ("  taking track {0} of {1}: {2}" -f ($i + 1), $n, $info.tracks[$i])
    & $yt --no-warnings --encoding utf-8 --no-playlist -f bestaudio -x --audio-format wav --postprocessor-args 'ExtractAudio:-ar 44100' -o "$base.%(ext)s" $info.sources[$i] 2>&1 |
        Where-Object { $_ -match 'ERROR|Destination: .*\.wav' } | ForEach-Object { Write-Host "    $_" }
    if (-not (Test-Path "$base.wav")) { Say "    track $($i + 1) could not be taken; run this again to try once more." }
}
$have = @(Get-ChildItem $dir | Where-Object { ($_.Extension -eq '.wav' -or $_.Extension -eq '.flac') -and $_.Name -notlike '*.unreadable.*' }).Count
Say "$have of $n tracks are here."
if ($DownloadOnly) { Done 0 }

# --- 3. Transcribe and add to the piano ------------------------------------

$waited = $false
while (@(Get-CimInstance Win32_Process -Filter "Name = 'sepianod.exe'" | Where-Object { $_.CommandLine -match '\saudio\s' }).Count -gt 0) {
    if (-not $waited) { Say 'Another window is still transcribing. This one waits for it to finish, then carries on (leave both open).'; $waited = $true }
    Start-Sleep -Seconds 15
}
Say 'Transcribing for the piano: about a quarter as long as the music. You can leave this window open and do other things.'
# A video of several pieces may hold real digital silence between them, so
# the CD drive's check for unreadable stretches is off; the check for
# bursts of notes that would hammer the piano stays on.
$a = @('audio', '-server', $Server, '-collection', $Collection, '-gaps=false')
if ($info.composer) { $a += @('-composer', $info.composer) }
$a += $dir
& $Sepianod @a 2>&1 | Where-Object { $_ -notmatch 'FutureWarning|warnings.warn|torch\.jit|NativeCommandError|^\s*$' } | ForEach-Object { Write-Host $_ }
if ($LASTEXITCODE -ne 0) {
    Say 'Some tracks did not finish (see above). Run this again to finish them: what is done is kept.'
    Done 1
}
Say "Done. On the piano: Library, Albums: $($info.album)."
Done 0
