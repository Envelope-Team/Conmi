$ErrorActionPreference='Stop'
$compiler=Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$root=$PSScriptRoot
& $compiler /nologo /target:exe /out:"$root\native\Conmi.Live.exe" /r:System.Security.dll /r:System.Web.Extensions.dll /r:System.Windows.Forms.dll /r:System.Drawing.dll "$root\native\SupportCase.cs" "$root\native\DailyBudget.cs" "$root\native\BreakScreen.cs" "$root\native\Engine.cs" "$root\native\WindowsMonitor.cs" "$root\native\Discovery.cs" "$root\native\Host.cs" "$root\native\Playback.cs" "$root\Strict\StrictStatus.cs" "$root\Strict\StrictClock.cs"
if($LASTEXITCODE -ne 0){throw 'Build failed'}
