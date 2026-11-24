#Requires -RunAsAdministrator
param([ValidateRange(15,480)][int]$Minutes=480)
$ErrorActionPreference='Stop'
if(-not [Environment]::Is64BitProcess -or $Minutes%15){throw 'Use x64 PowerShell and a multiple of 15 minutes.'}
if((Get-CimInstance Win32_ComputerSystem).PartOfDomain){throw 'Requires a standalone PC.'}
$key='HKLM:\SOFTWARE\Conmi\Strict16'
$folder=Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'ConmiDailyGuard'
$runKey='HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run'
if((Test-Path $key) -or (Test-Path $folder) -or (Get-LocalUser ConmiDaily -ErrorAction SilentlyContinue) -or (Get-Service ConmiDailyGuard -ErrorAction SilentlyContinue) -or (Get-ItemPropertyValue $runKey ConmiDailyAgent -ErrorAction SilentlyContinue)){throw 'Existing installation or name conflict; no changes made.'}
Write-Host "Creates a NEW local standard account ConmiDaily with a $Minutes minute daily limit. Keep the current administrator account for offline recovery."
if((Read-Host 'Type ConmiDaily to continue') -cne 'ConmiDaily'){return}
$password=Read-Host 'Choose password for the new standard account' -AsSecureString
$user=$null
try {
 New-Item -ItemType Directory -Path $folder -ErrorAction Stop | Out-Null
 Copy-Item -LiteralPath "$PSScriptRoot\Conmi.Guard.exe","$PSScriptRoot\Recover.ps1" -Destination $folder
 $user=New-LocalUser -Name ConmiDaily -Password $password -Description 'Voluntary Conmi daily budget'
 $users=Get-LocalGroup -SID 'S-1-5-32-545'
 if(-not (Get-LocalGroupMember -Group $users | Where-Object SID -eq $user.SID)){Add-LocalGroupMember -Group $users -Member $user}
 New-Item -Path $key -Force | Out-Null
 New-ItemProperty $key Sid -Value $user.SID.Value -PropertyType String | Out-Null
 New-ItemProperty $key Enabled -Value 1 -PropertyType DWord | Out-Null
 New-ItemProperty $key Minutes -Value $Minutes -PropertyType DWord | Out-Null
 $app=Join-Path $folder 'Conmi.Guard.exe'
 New-Service ConmiDailyGuard -DisplayName 'Conmi daily time limit' -BinaryPathName ('"'+$app+'"') -StartupType Automatic | Out-Null
 New-ItemProperty $runKey ConmiDailyAgent -PropertyType String -Value ('"'+$app+'" --agent') | Out-Null
 Start-Service ConmiDailyGuard
 Write-Host "Installed. Test administrator recovery before using ConmiDaily. Recovery: $folder\Recover.ps1"
} catch {
 if($user -and (Test-Path $key) -and (Get-ItemPropertyValue $key Sid -ErrorAction SilentlyContinue) -eq $user.SID.Value){ & "$folder\Recover.ps1" }
 throw
}

