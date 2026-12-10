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
function Set-Typing([int]$first) {
    $global:SepianoTypeFirst = $first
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
Load-Functions (Join-Path $here 'Convert-YouTube.ps1') @('Confirm-Details', 'Read-Title')
Set-Typing 0
$info = [ordered]@{ album = 'Jeremy Denk Performs Brahms'; performer = 'WQXR'; composer = ''; year = ''; tracks = @('x'); source = 'x'; sources = @('x') }
$script:PerformerIsChannel = $true
$ok = Confirm-Details $info 'test'
Check ($ok -eq $true) 'YouTube box: the button goes on'
Check-Saved $info 'YouTube box'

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

Remove-Variable -Name SepianoConfirmHook, SepianoTypeFirst -Scope Global -ErrorAction SilentlyContinue
if ($failed) { Write-Host "$failed failed"; exit 1 }
Write-Host 'All passed'
