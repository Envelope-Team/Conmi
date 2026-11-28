param([switch]$Compose)
$ErrorActionPreference = 'Stop'

$toolsRoot = 'C:\chatgpt\Telephones\tools\android-build'
$buildTools = Join-Path $toolsRoot 'build\android-15'
$androidJar = Join-Path $toolsRoot 'platform\android-35\android.jar'
$jdk = Join-Path $toolsRoot 'jdk\jdk-17.0.20.1+1'
$key = 'C:\chatgpt\PedovkaProject\ConmiAndroid\conmi-debug.p12'
$apk = Join-Path $PSScriptRoot 'Conmi-test.apk'
$versionCode = if ($Compose) { '14' } else { '13' }
if ($Compose) {
    & "$PSScriptRoot\compose\Assemble.ps1" -ToolsRoot $toolsRoot -Jdk $jdk
    $unsigned = Join-Path $PSScriptRoot 'compose\build\outputs\apk\release\app-release-unsigned.apk'
    if (!(Test-Path $unsigned -PathType Leaf)) { throw 'Unsigned Compose APK missing.' }
    $apk = Join-Path $PSScriptRoot 'Conmi-compose-test.apk'
}
$expectedSigner = '54572ea4b4019c7ffdda73d93cd7756146a97680f6cf486aab04a8e78cbeeb2d'

foreach ($path in @("$buildTools\aapt2.exe", $androidJar, "$jdk\bin\javac.exe", $key)) {
    if (!(Test-Path -LiteralPath $path -PathType Leaf)) { throw "Missing file: $path" }
}

$previousKey = $env:CONMI_KEYSTORE
$previousPassword = $env:CONMI_SIGN_PASSWORD
try {
    if ([string]::IsNullOrEmpty($previousPassword)) {
        # Read the existing local test signing configuration as text, without executing it.
        $legacyScript = Join-Path (Split-Path -Parent $key) 'Build.ps1'
        if (!(Test-Path -LiteralPath $legacyScript -PathType Leaf)) {
            throw 'Local signing configuration missing. Set CONMI_SIGN_PASSWORD before building.'
        }
        $entries = [regex]::Matches([IO.File]::ReadAllText($legacyScript), "'--ks-pass'\s*,\s*'pass:([^'\r\n]+)'")
        if ($entries.Count -ne 1) {
            throw 'Local signing password unavailable. Set CONMI_SIGN_PASSWORD before building.'
        }
        $env:CONMI_SIGN_PASSWORD = $entries[0].Groups[1].Value
        $entries = $null
    }
    $env:CONMI_KEYSTORE = $key
    if ($Compose) {
        & "$jdk\bin\java.exe" -jar "$buildTools\lib\apksigner.jar" sign --ks $key --ks-pass env:CONMI_SIGN_PASSWORD --out $apk $unsigned
        if ($LASTEXITCODE -ne 0) { throw 'Compose APK signing failed.' }
    } else {
        & "$PSScriptRoot\Build.ps1" -BuildTools $buildTools -AndroidJar $androidJar -Jdk $jdk
    }
} finally {
    $env:CONMI_SIGN_PASSWORD = $previousPassword
    $env:CONMI_KEYSTORE = $previousKey
}

$cert = & "$jdk\bin\java.exe" -jar "$buildTools\lib\apksigner.jar" verify --print-certs $apk
if ($LASTEXITCODE -ne 0 -or $cert -notcontains "Signer #1 certificate SHA-256 digest: $expectedSigner") {
    throw 'APK signer differs from the previous test release or verification failed.'
}
$metadata = & "$buildTools\aapt2.exe" dump badging $apk
if ($LASTEXITCODE -ne 0 -or !($metadata -match "^package: name='org\.pleta\.conmi\.preview' versionCode='$versionCode' ")) {
    throw 'Unexpected APK package ID or versionCode.'
}
Write-Output "Ready: $apk"
