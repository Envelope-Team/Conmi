using Microsoft.Win32;
using System;
using System.Security.Principal;
using Conmi.Strict;

namespace Conmi.ScreenTime {
 internal static class StrictStatus {
    internal static StrictClock Read() {
        using(var key=RegistryKey.OpenBaseKey(RegistryHive.LocalMachine,RegistryView.Registry64))
        using(var config=key.OpenSubKey(@"SOFTWARE\Conmi\Strict16")) {
            if(config==null || Convert.ToString(config.GetValue("Sid"))!=WindowsIdentity.GetCurrent().User.Value ||
                Convert.ToInt32(config.GetValue("Enabled",0))!=1)return null;
            return StrictClock.Load(Convert.ToInt32(config.GetValue("Minutes")),Convert.ToString(config.GetValue("State")));
        }
    }
 }
}
