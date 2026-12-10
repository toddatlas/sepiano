<#
.SYNOPSIS
  Takes the audio of a YouTube video or playlist, transcribes it for the
  piano and adds it to the piano's library (docs/AUDIO.md).

.DESCRIPTION
  1. Asks for the link (a video, or a playlist for a whole album) unless
     one is given; a link already copied is filled in.
  2. Reads its details with yt-dlp (title, artist, album; a playlist's
     videos) and shows them in a box to check and change. For one video
     the box also has the part to take, from and to, the whole video
     unless changed (-Start and -End do the same); the piece's notes
     then say which part, and other parts of the same video can be taken
     as other tracks.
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
    # Take only part of a video: a start and an end such as 1:35 and 4:10
    # (both shown in the details box; empty: the whole video).
    [string]$Start,
    [string]$End,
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

function Find-Tool([string]$name) {
    $c = Get-Command $name -ErrorAction SilentlyContinue
    if ($c) { return $c.Source }
    $p = "$env:LOCALAPPDATA\Microsoft\WinGet\Links\$name.exe"
    if (Test-Path $p) { return $p }
    $f = Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages" -Filter "$name.exe" -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($f) { return $f.FullName }
    return $null
}
function Find-YtDlp { return Find-Tool 'yt-dlp' }

# Read-Time reads a time typed as seconds ("95"), minutes and seconds
# ("1:35") or hours too ("1:02:03"), with a fraction if wanted ("1:35.5").
# Empty gives $null; anything else not a time gives -1.
function Read-Time([string]$s) {
    $s = ($s -replace ',', '.').Trim()
    if (-not $s) { return $null }
    if ($s -notmatch '^\d+(:\d{1,2}){0,2}(\.\d+)?$') { return -1 }
    $parts = $s.Split(':')
    $t = 0.0
    for ($i = 0; $i -lt $parts.Count; $i++) {
        $v = [double]::Parse($parts[$i], [Globalization.CultureInfo]::InvariantCulture)
        if ($i -gt 0 -and $v -ge 60) { return -1 }
        $t = $t * 60 + $v
    }
    return $t
}

# Format-Time writes seconds as m:ss (h:mm:ss from an hour), with a tenth
# of a second when there is one.
function Format-Time([double]$t) {
    $t = [math]::Round($t, 1)
    $h = [math]::Floor($t / 3600); $m = [math]::Floor(($t % 3600) / 60); $s = $t % 60
    $ss = if ($s -eq [math]::Floor($s)) { '{0:00}' -f $s } else { ([string]::Format([Globalization.CultureInfo]::InvariantCulture, '{0:00.0}', $s)) }
    if ($h -gt 0) { return '{0}:{1:00}:{2}' -f $h, $m, $ss }
    return '{0}:{1}' -f $m, $ss
}

# Read-Part checks the part of a video typed in the details box. Empty
# boxes mean the start and the end. It gives ok and why (when not ok), and
# start and end in seconds, each $null when it is the video's own (so the
# whole video is start and end both $null).
function Read-Part([string]$from, [string]$to, [double]$duration) {
    $s = Read-Time $from; $e = Read-Time $to
    if ($s -eq -1 -or $e -eq -1) { return @{ ok = $false; why = 'Start and end are times like 1:35 (minutes:seconds) or 1:02:03.' } }
    if ($null -eq $s) { $s = 0.0 }
    if ($null -eq $e) { if ($duration -gt 0) { $e = $duration } else { $e = [double]::MaxValue } }
    if ($duration -gt 0 -and $s -ge $duration) { return @{ ok = $false; why = "The start is past the end of the video ($(Format-Time $duration))." } }
    if ($duration -gt 0 -and $e -gt $duration + 1) { return @{ ok = $false; why = "The video is only $(Format-Time $duration) long." } }
    if ($e -le $s + 1) { return @{ ok = $false; why = 'The end must come at least a second after the start.' } }
    $start = if ($s -le 0.05) { $null } else { $s }
    $end = if ($duration -gt 0 -and $e -ge $duration - 0.5) { $null } elseif ($e -eq [double]::MaxValue) { $null } else { $e }
    return @{ ok = $true; start = $start; end = $end }
}

# Part-Source writes a part into its link, as the piece's notes will show
# it: the link opens the video at the start, and the times follow
# ("https://www.youtube.com/watch?v=...&t=95s (from 1:35 to 4:10)").
function Part-Source([string]$url, $start, $end, [double]$duration) {
    if ($null -eq $start -and $null -eq $end) { return $url }
    $s = if ($null -eq $start) { 0.0 } else { [double]$start }
    $e = if ($null -eq $end) { $duration } else { [double]$end }
    $u = $url
    if ($s -gt 0) { $u = $url + $(if ($url -match '\?') { '&' } else { '?' }) + "t=$([int][math]::Floor($s))s" }
    return "$u (from $(Format-Time $s) to $(Format-Time $e))"
}

# Source-Part reads a part back from such a link: the link alone, and the
# start and end in seconds ($null: the whole video).
function Source-Part([string]$src) {
    $m = [regex]::Match($src, '^(?<u>\S+)\s+\(from (?<s>[0-9:.]+) to (?<e>[0-9:.]+)\)\s*$')
    if (-not $m.Success) { return @{ url = $src.Trim(); start = $null; end = $null } }
    return @{ url = $m.Groups['u'].Value; start = (Read-Time $m.Groups['s'].Value); end = (Read-Time $m.Groups['e'].Value) }
}

# Cut-Audio keeps $start to $end seconds of a WAV file (to the sample),
# with 20 ms fades so the cut makes no click. False if FFmpeg failed.
function Cut-Audio([string]$ffmpeg, [string]$in, [string]$out, [double]$start, [double]$end) {
    $len = $end - $start
    $fadeAt = [string]::Format([Globalization.CultureInfo]::InvariantCulture, '{0:0.000}', [math]::Max(0, $len - 0.02))
    $ss = [string]::Format([Globalization.CultureInfo]::InvariantCulture, '{0:0.000}', $start)
    $tt = [string]::Format([Globalization.CultureInfo]::InvariantCulture, '{0:0.000}', $len)
    & $ffmpeg -nostdin -hide_banner -loglevel error -y -ss $ss -i $in -t $tt -af "afade=t=in:d=0.02,afade=t=out:st=$($fadeAt):d=0.02" -c:a pcm_s16le "$out.part.wav"
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path "$out.part.wav")) { Remove-Item "$out.part.wav" -ErrorAction SilentlyContinue; return $false }
    Move-Item -Force "$out.part.wav" $out
    return $true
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
    # One video: the part to take, the whole video unless changed. (Its
    # boxes join the form after the titles, so the fields keep their order.)
    $tFrom = $null; $tTo = $null; $partRow = @()
    $dur = 0.0; if ($info.Contains('duration') -and $info.duration) { $dur = [double]$info.duration }
    if ($dur -gt 0 -and @($info.tracks).Count -eq 1) {
        $lp = New-Object Windows.Forms.Label
        $lp.Text = 'Part: from'; $lp.Location = New-Object Drawing.Point(12, ($script:cy + 3)); $lp.Size = New-Object Drawing.Size(100, 24)
        $tFrom = New-Object Windows.Forms.TextBox
        $tFrom.Location = New-Object Drawing.Point(115, $script:cy); $tFrom.Size = New-Object Drawing.Size(80, 26)
        $tFrom.Text = Format-Time $(if ($null -ne $info.start) { $info.start } else { 0 })
        $lto = New-Object Windows.Forms.Label
        $lto.Text = 'to'; $lto.Location = New-Object Drawing.Point(203, ($script:cy + 3)); $lto.Size = New-Object Drawing.Size(24, 24)
        $tTo = New-Object Windows.Forms.TextBox
        $tTo.Location = New-Object Drawing.Point(230, $script:cy); $tTo.Size = New-Object Drawing.Size(80, 26)
        $tTo.Text = Format-Time $(if ($null -ne $info.end) { $info.end } else { $dur })
        $lh = New-Object Windows.Forms.Label
        $lh.Text = "The whole video is 0:00 to $(Format-Time $dur). Change the times to take only part (minutes:seconds)."
        $lh.Location = New-Object Drawing.Point(320, ($script:cy - 2)); $lh.Size = New-Object Drawing.Size(410, 34)
        $lh.Font = New-Object Drawing.Font('Segoe UI', 8.5)
        $partRow = @($lp, $lto, $lh, $tFrom, $tTo)
        $script:cy += 36
    }
    $lt = New-Object Windows.Forms.Label
    $lt.Text = "Titles, one a line ($(@($info.tracks).Count) tracks):"; $lt.Location = New-Object Drawing.Point(12, ($script:cy + 2)); $lt.Size = New-Object Drawing.Size(500, 24)
    $f.Controls.Add($lt); $script:cy += 28
    $tTracks = New-Object Windows.Forms.TextBox
    $tTracks.Multiline = $true; $tTracks.ScrollBars = 'Both'; $tTracks.WordWrap = $false
    $tTracks.Location = New-Object Drawing.Point(12, $script:cy); $tTracks.Size = New-Object Drawing.Size(718, (520 - $script:cy))
    $tTracks.Text = @($info.tracks) -join "`r`n"
    $f.Controls.Add($tTracks)
    foreach ($c in $partRow) { $f.Controls.Add($c) }
    # Tab goes down the box as it reads.
    $order = @($tAlbum, $tPerf, $tComp) + @($(if ($tFrom) { @($tFrom, $tTo) })) + @($tTracks)
    for ($k = 0; $k -lt $order.Count; $k++) { $order[$k].TabIndex = $k }
    $ok = New-Object Windows.Forms.Button
    $ok.Text = 'Get and convert'; $ok.Location = New-Object Drawing.Point(480, 528); $ok.Size = New-Object Drawing.Size(140, 30)
    $ok.DialogResult = [Windows.Forms.DialogResult]::OK
    $cancel = New-Object Windows.Forms.Button
    $cancel.Text = 'Cancel'; $cancel.Location = New-Object Drawing.Point(630, 528); $cancel.Size = New-Object Drawing.Size(100, 30)
    $cancel.DialogResult = [Windows.Forms.DialogResult]::Cancel
    $f.Controls.Add($ok); $f.Controls.Add($cancel)
    $f.AcceptButton = $ok; $f.CancelButton = $cancel
    if ($hook) { & $hook $f $null $ok }
    # A part that is not right keeps the box open, saying why.
    $part = $null
    while ($true) {
        if ($f.ShowDialog() -ne [Windows.Forms.DialogResult]::OK) { return $false }
        if (-not $tFrom) { break }
        $part = Read-Part $tFrom.Text $tTo.Text $dur
        if ($part.ok) { break }
        $msg.Text = $part.why
        $msg.ForeColor = [Drawing.Color]::Firebrick
    }
    if ($part) { $info.start = $part.start; $info.end = $part.end }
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

$info = [ordered]@{ album = ''; performer = ''; composer = ''; year = ''; tracks = @(); source = $Url; sources = @(); duration = 0.0; start = $null; end = $null }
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
    if ($j.duration) { $info.duration = [double]$j.duration }
}
if ($Start -or $End) {
    if ($isList) { Say 'A start and end apply to one video, not a playlist.'; Done 1 }
    $p = Read-Part $Start $End $info.duration
    if (-not $p.ok) { Say $p.why; Done 1 }
    $info.start = $p.start; $info.end = $p.end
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
# A part of the video goes into its link, so the piece's notes say which
# part it is, and the same video's other parts are other tracks.
if ($null -ne $info.start -or $null -ne $info.end) {
    $info.sources = @(Part-Source @($info.sources)[0] $info.start $info.end $info.duration)
    $sp = Source-Part $info.sources[0]
    Say "Taking only $(Format-Time $(if ($null -ne $sp.start) { $sp.start } else { 0 })) to $(Format-Time $(if ($null -ne $sp.end) { $sp.end } else { $info.duration })) of the video."
}
foreach ($k in @('duration', 'start', 'end')) { $info.Remove($k) }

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
    $sp = Source-Part @($info.sources)[$i]
    if ($null -eq $sp.start -and $null -eq $sp.end) {
        & $yt --no-warnings --encoding utf-8 --no-playlist -f bestaudio -x --audio-format wav --postprocessor-args 'ExtractAudio:-ar 44100' -o "$base.%(ext)s" $sp.url 2>&1 |
            Where-Object { $_ -match 'ERROR|Destination: .*\.wav' } | ForEach-Object { Write-Host "    $_" }
    } else {
        # A part: the whole audio into a folder of its own (never the
        # album's, where the converter would take it for a track), then cut.
        $ff = Find-Tool 'ffmpeg'
        if (-not $ff) { Say '    FFmpeg is not installed, so a part cannot be cut. Run Install-AudioTools.ps1 again, then this.'; continue }
        $tmp = Join-Path $env:TEMP ('sepiano-youtube-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
        New-Item -ItemType Directory -Force $tmp | Out-Null
        & $yt --no-warnings --encoding utf-8 --no-playlist -f bestaudio -x --audio-format wav --postprocessor-args 'ExtractAudio:-ar 44100' -o (Join-Path $tmp 'whole.%(ext)s') $sp.url 2>&1 |
            Where-Object { $_ -match 'ERROR' } | ForEach-Object { Write-Host "    $_" }
        $whole = Join-Path $tmp 'whole.wav'
        if (Test-Path $whole) {
            $s = if ($null -ne $sp.start) { [double]$sp.start } else { 0.0 }
            $e = if ($null -ne $sp.end) { [double]$sp.end } else { 1e9 }
            if ($e -lt 1e9) { Say "    keeping $(Format-Time $s) to $(Format-Time $e)" }
            if (-not (Cut-Audio $ff $whole "$base.wav" $s $e)) { Say '    the part could not be cut.' }
        }
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }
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
