using System;
using Conmi.Strict;
class Checks {
 static void Require(bool value){if(!value)throw new Exception("Strict time regression");}
 static void Main(){
    var c=StrictClock.Load(480,"");c.Reset(new DateTime(2026,11,18));
    for(int i=0;i<5700;i++)c.Reserve(5);
    Require(c.WarningDue&&!c.Expired);c.Warned=true;
    var restart=StrictClock.Load(480,c.Encode());Require(!restart.WarningDue&&restart.Seconds==28500);
    for(int i=0;i<60;i++)restart.Reserve(5);
    Require(restart.Expired);
    restart.Held=true;var afterBoot=StrictClock.Load(480,restart.Encode());
    Require(afterBoot.Held&&afterBoot.Expired);
    afterBoot.Reset(new DateTime(2026,11,19));Require(!afterBoot.Held&&!afterBoot.Expired&&afterBoot.Seconds==0);
    bool rejected=false;try{StrictClock.Load(480,"bad");}catch(FormatException){rejected=true;}Require(rejected);
    Console.WriteLine("PASS warning, reload, threshold, held state after reload, next day, corrupt state");
 }
}
