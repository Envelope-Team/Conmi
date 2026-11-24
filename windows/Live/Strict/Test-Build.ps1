$ErrorActionPreference='Stop'
$compiler=Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$test=Join-Path $env:TEMP ("ConmiClock-"+[Guid]::NewGuid()+".exe")
& $compiler /nologo /out:$test "$PSScriptRoot\Checks.cs" "$PSScriptRoot\StrictClock.cs"
if($LASTEXITCODE){throw 'Compile failed'}
try { & $test; if($LASTEXITCODE){throw 'Test failed'} } finally {Remove-Item -LiteralPath $test}

