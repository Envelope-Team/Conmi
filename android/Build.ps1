param([Parameter(Mandatory)][string]$BuildTools,[Parameter(Mandatory)][string]$AndroidJar,[Parameter(Mandatory)][string]$Jdk)
$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
Add-Type -AssemblyName System.IO.Compression.FileSystem
function Run([string]$Exe, [string[]]$Arguments) {
    & $Exe @Arguments
    if ($LASTEXITCODE -ne 0) { throw "Build failed in $Exe" }
}
$work = Join-Path $PSScriptRoot ("conmi-build-" + [guid]::NewGuid())
$classes = "$work/classes"
New-Item -ItemType Directory $classes,"$work/gen","$work/dex" | Out-Null
Run "$BuildTools/aapt2.exe" @('compile','--dir','res','-o',"$work/res.zip")
Run "$BuildTools/aapt2.exe" @('link','--rename-manifest-package','org.pleta.conmi.preview','-A','assets','-I',$AndroidJar,'--manifest','AndroidManifest.xml','--java',"$work/gen",'-o',"$work/raw.apk","$work/res.zip")
$sources = (Get-ChildItem src,legacy,"$work/gen" -Recurse -Filter *.java).FullName
[IO.Compression.ZipFile]::ExtractToDirectory($AndroidJar,"$work/platform")
[IO.Compression.ZipFile]::ExtractToDirectory("$BuildTools/core-lambda-stubs.jar","$work/lambda")
Run "$Jdk/bin/javac.exe" (@('-encoding','UTF-8','-source','8','-target','8','-bootclasspath',"$work/lambda;$work/platform",'-d',$classes) + $sources)
Run "$Jdk/bin/jar.exe" @('cf',"$work/classes.jar",'-C',$classes,'.')
Run "$Jdk/bin/java.exe" @('-cp',"$BuildTools/lib/d8.jar",'com.android.tools.r8.D8','--min-api','24','--lib',$AndroidJar,'--output',"$work/dex","$work/classes.jar")
$zip=[IO.Compression.ZipFile]::Open("$work/raw.apk",'Update')
try { [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip,"$work/dex/classes.dex",'classes.dex') | Out-Null } finally { $zip.Dispose() }
Run "$BuildTools/zipalign.exe" @('-f','4',"$work/raw.apk","$work/aligned.apk")
$key = $env:CONMI_KEYSTORE
if (!$key -or !(Test-Path $key) -or !$env:CONMI_SIGN_PASSWORD) { throw "Signing key is missing: $key" }

Run "$Jdk/bin/java.exe" @('-jar',"$BuildTools/lib/apksigner.jar",'sign','--ks',$key,'--ks-pass','env:CONMI_SIGN_PASSWORD','--out','Conmi-test.apk',"$work/aligned.apk")
Run "$Jdk/bin/java.exe" @('-jar',"$BuildTools/lib/apksigner.jar",'verify','--verbose','Conmi-test.apk')





