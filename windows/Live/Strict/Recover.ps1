#Requires -RunAsAdministrator
$ErrorActionPreference='Stop'
$key='HKLM:\SOFTWARE\Conmi\Strict16'
$config=Get-ItemProperty -LiteralPath $key
$user=Get-LocalUser -Name ConmiDaily
if($user.SID.Value -ne $config.Sid){throw 'Account identity mismatch'}
if(Get-Service ConmiDailyGuard -ErrorAction SilentlyContinue){
 Set-Service ConmiDailyGuard -StartupType Disabled
 Stop-Service ConmiDailyGuard
}
Set-ItemProperty $key Enabled 0
Enable-LocalUser -SID $user.SID
Set-ItemProperty -LiteralPath $key -Name State -Value ''
Remove-ItemProperty -LiteralPath 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run' -Name ConmiDailyAgent -ErrorAction SilentlyContinue
Write-Host 'Access restored. Strict mode is off. Existing documents and accounts are retained.'

