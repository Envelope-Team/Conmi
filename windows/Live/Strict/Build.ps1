$ErrorActionPreference='Stop'
$csc=Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
& $csc /nologo /platform:x64 /target:winexe /r:System.ServiceProcess.dll /r:System.DirectoryServices.dll /out:"$PSScriptRoot\Conmi.Guard.exe" "$PSScriptRoot\Guard.cs" "$PSScriptRoot\StrictClock.cs"
if($LASTEXITCODE){throw 'Guard build failed'}

