$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$type=[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager,Windows.Media.Control,ContentType=WindowsRuntime]
$asTask=[System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
 $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.IsGenericMethod -and $_.GetGenericArguments().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1'
} | Select-Object -First 1
$task=$asTask.MakeGenericMethod($type).Invoke($null,@($type::RequestAsync()))
if(-not $task.Wait(5000)){exit 1}
$manager=$task.Result
# Each request originates in the local monitor; EOF also terminates the helper.
while($null -ne [Console]::ReadLine()){
 $playing=$false
 foreach($session in $manager.GetSessions()){if($session.GetPlaybackInfo().PlaybackStatus.ToString() -eq 'Playing'){$playing=$true;break}}
 [Console]::WriteLine([int]$playing)
}

