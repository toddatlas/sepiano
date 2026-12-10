<#
.SYNOPSIS
  Checks the converters' details boxes keep what is typed in them, and
  that a YouTube title naming its pianist is read (docs/AUDIO.md).

.DESCRIPTION
  Runs Convert-YouTube.ps1's and Convert-CD.ps1's own Confirm-Details
  boxes (taken out of the scripts, nothing else of them runs), types into
  every field, presses the button, and checks what each would save; then
  Read-Title on some titles. Prints PASS or FAIL for each; exits 1 on a
  failure. Nothing is downloaded, ripped or sent to the piano.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File deploy\windows\Test-ConvertBoxes.ps1
#>
$ErrorActionPreference = 'Stop'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$failed = 0
function Check([bool]$ok, [string]$what) {
    if ($ok) { Write-Host "PASS  $what" } else { Write-Host "FAIL  $what"; $script:failed++ }
}

# Load-Functions defines the named functions of a script, and nothing else.
function Load-Functions([string]$path, [string[]]$names) {
    $toks = $null; $errs = $null
    $ast = [System.Management.Automation.Language.Parser]::ParseFile($path, [ref]$toks, [ref]$errs)
    Check (-not $errs) "$(Split-Path -Leaf $path) parses"
    $fns = $ast.FindAll({ $args[0] -is [System.Management.Automation.Language.FunctionDefinitionAst] }, $true)
    foreach ($fn in $fns) {
        if ($fn.Name -in $names) {
            # The whole definition, its parameters too, made global.
            $text = $fn.Extent.Text -replace "^function\s+$([regex]::Escape($fn.Name))", "function global:$($fn.Name)"
            . ([scriptblock]::Create($text))
        }
    }
}

# The hook types into the box's text fields (first: the field to start
# from) and presses its button. The box is never seen (fully transparent,
# not in the taskbar), and closes itself after 5 seconds whatever happens,
# so a test cannot leave a window on the screen.
function Set-Typing([int]$first, [string]$from = $null, [string]$to = $null) {
    $global:SepianoTypeFirst = $first
    $global:SepianoTypeFrom = $from
    $global:SepianoTypeTo = $to
    $global:SepianoConfirmHook = {
        param($f, $x, $ok)
        $f.Opacity = 0
        $f.ShowInTaskbar = $false
        $timer = New-Object Windows.Forms.Timer
        $timer.Interval = 5000
        $timer.Add_Tick({ $timer.Stop(); $f.DialogResult = [Windows.Forms.DialogResult]::Cancel; $f.Close() }.GetNewClosure())
        $timer.Start()
        $f.Add_Shown({
            try {
                $i = [int]$global:SepianoTypeFirst
                $boxes = @($f.Controls | Where-Object { $_ -is [Windows.Forms.TextBox] })
                $boxes[$i].Text = 'Brahms Intermezzi'
                $boxes[$i + 1].Text = 'Jeremy Denk'
                $boxes[$i + 2].Text = 'Johannes Brahms'
                $boxes[$i + 3].Text = 'Intermezzo in B minor, Op. 119 No. 1'
                # The part's boxes, when the box has them, come after the titles.
                if ($global:SepianoTypeFrom) { $boxes[$i + 4].Text = $global:SepianoTypeFrom }
                if ($global:SepianoTypeTo) { $boxes[$i + 5].Text = $global:SepianoTypeTo }
                $ok.PerformClick()
            } catch {
                $f.DialogResult = [Windows.Forms.DialogResult]::Cancel; $f.Close()
            }
        }.GetNewClosure())
    }
}

function Check-Saved($info, [string]$who) {
    Check ($info.album -eq 'Brahms Intermezzi') "$who keeps the album typed"
    Check ($info.performer -eq 'Jeremy Denk') "$who keeps the pianist typed"
    Check ($info.composer -eq 'Johannes Brahms') "$who keeps the composer typed"
    Check (@($info.tracks)[0] -eq 'Intermezzo in B minor, Op. 119 No. 1') "$who keeps the title typed"
}

# YouTube.
Load-Functions (Join-Path $here 'Convert-YouTube.ps1') @('Confirm-Details', 'Read-Title', 'Read-Time', 'Format-Time', 'Read-Part', 'Part-Source', 'Source-Part', 'Cut-Audio', 'Find-Tool')
Set-Typing 0
$info = [ordered]@{ album = 'Jeremy Denk Performs Brahms'; performer = 'WQXR'; composer = ''; year = ''; tracks = @('x'); source = 'x'; sources = @('x') }
$script:PerformerIsChannel = $true
$ok = Confirm-Details $info 'test'
Check ($ok -eq $true) 'YouTube box: the button goes on'
Check-Saved $info 'YouTube box'

# A part of one video (6:32 long): typed, left as it is, and wrong.
function New-VideoInfo { return [ordered]@{ album = 'a'; performer = 'p'; composer = ''; year = ''; tracks = @('x'); source = 'x'; sources = @('x'); duration = 392.0; start = $null; end = $null } }
$script:PerformerIsChannel = $false
Set-Typing 0 '1:05' '2:10'
$info = New-VideoInfo
$ok = Confirm-Details $info 'test'
Check ($ok -eq $true -and $info.start -eq 65 -and $info.end -eq 130) 'YouTube box keeps a part typed (1:05 to 2:10)'
Check-Saved $info 'YouTube box with a part'
Set-Typing 0
$info = New-VideoInfo
$ok = Confirm-Details $info 'test'
Check ($ok -eq $true -and $null -eq $info.start -and $null -eq $info.end) 'YouTube box: the part left as filled in is the whole video'
Set-Typing 0 '2:10' '1:05'
$info = New-VideoInfo
$ok = Confirm-Details $info 'test'
Check ($ok -eq $false -and $null -eq $info.start) 'YouTube box: an end before the start keeps the box open (closed unseen after 5 s)'

# Times and parts.
Check ((Read-Time '95') -eq 95 -and (Read-Time '1:35') -eq 95 -and (Read-Time '1:02:03') -eq 3723 -and (Read-Time '1:35.5') -eq 95.5 -and (Read-Time '1:35,5') -eq 95.5) 'reads times (95, 1:35, 1:02:03, 1:35.5)'
Check ((Read-Time '1:75') -eq -1 -and (Read-Time 'abc') -eq -1 -and $null -eq (Read-Time '  ')) 'refuses 1:75 and words; empty is none'
Check ((Format-Time 95) -eq '1:35' -and (Format-Time 3723) -eq '1:02:03' -and (Format-Time 95.5) -eq '1:35.5' -and (Format-Time 0) -eq '0:00') 'writes times'
$p = Read-Part '' '' 392; Check ($p.ok -and $null -eq $p.start -and $null -eq $p.end) 'empty part: the whole video'
$p = Read-Part '0:00' '6:32' 392; Check ($p.ok -and $null -eq $p.start -and $null -eq $p.end) '0:00 to 6:32 of 6:32: the whole video'
$p = Read-Part '1:00' '' 392; Check ($p.ok -and $p.start -eq 60 -and $null -eq $p.end) 'from 1:00 to the end'
$p = Read-Part '7:00' '' 392; Check (-not $p.ok) 'a start past the end is refused'
$p = Read-Part '1:00' '9:00' 392; Check (-not $p.ok) 'an end past the video is refused'
$s = Part-Source 'https://www.youtube.com/watch?v=abc' 95 250 392
Check ($s -eq 'https://www.youtube.com/watch?v=abc&t=95s (from 1:35 to 4:10)') "writes the part into the link: $s"
$b = Source-Part $s
Check ($b.url -eq 'https://www.youtube.com/watch?v=abc&t=95s' -and $b.start -eq 95 -and $b.end -eq 250) 'reads the part back from the link'
$b = Source-Part 'https://youtu.be/abc'
Check ($b.url -eq 'https://youtu.be/abc' -and $null -eq $b.start -and $null -eq $b.end) 'a plain link is the whole video'

# Cutting, on a tone made here (nothing downloaded).
$ff = Find-Tool 'ffmpeg'
if ($ff) {
    $tmp = Join-Path $env:TEMP ('sepiano-cut-test-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
    New-Item -ItemType Directory -Force $tmp | Out-Null
    & $ff -nostdin -hide_banner -loglevel error -y -f lavfi -i 'sine=frequency=440:sample_rate=44100:duration=10' -c:a pcm_s16le (Join-Path $tmp 'whole.wav')
    $cut = Cut-Audio $ff (Join-Path $tmp 'whole.wav') (Join-Path $tmp 'part.wav') 2.5 5.5
    $bytes = if (Test-Path (Join-Path $tmp 'part.wav')) { (Get-Item (Join-Path $tmp 'part.wav')).Length } else { 0 }
    # 3 s of 16-bit mono at 44,100 a second is 264,600 bytes of sound, plus the header.
    Check ($cut -and [math]::Abs(($bytes - 44) - 264600) -le 2 * 441) "cuts 2.5 to 5.5 s of a tone to 3 s ($bytes bytes)"
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
} else { Check $false 'FFmpeg found for the cutting test' }

$titles = @(
    @("Jeremy Denk Performs Brahms 'Intermezzo in B minor, Op 119, No 1'", 'Jeremy Denk', 'Brahms', 'Intermezzo in B minor, Op 119, No 1'),
    @('Yuja Wang plays Chopin: Ballade No. 1', 'Yuja Wang', 'Chopin', 'Ballade No. 1'),
    @(('Lang Lang plays Liszt ' + [char]0x2013 + ' La Campanella'), 'Lang Lang', 'Liszt', 'La Campanella'),
    @('Keith Jarrett - Over the Rainbow (Tokyo 1984) [Restored]', $null, $null, $null),
    @("Igor Levit plays Beethoven's Moonlight Sonata", $null, $null, $null)
)
foreach ($t in $titles) {
    $r = Read-Title $t[0]
    if ($t[1]) { Check ($r -and $r.performer -eq $t[1] -and $r.composer -eq $t[2] -and $r.title -eq $t[3]) "reads '$($t[0])'" }
    else { Check (-not $r) "leaves '$($t[0])' alone" }
}

# CD (its first field is the search).
Load-Functions (Join-Path $here 'Convert-CD.ps1') @('Confirm-Details')
Set-Typing 1
$info = [ordered]@{ offset = 0; album = 'CD 1'; performer = ''; composer = ''; year = ''; tracks = @('Track 1') }
$ok = Confirm-Details $info @(300.0) 'test'
Check ($ok -eq $true) 'CD box: the button goes on'
Check-Saved $info 'CD box'

Remove-Variable -Name SepianoConfirmHook, SepianoTypeFirst, SepianoTypeFrom, SepianoTypeTo -Scope Global -ErrorAction SilentlyContinue
if ($failed) { Write-Host "$failed failed"; exit 1 }
Write-Host 'All passed'
