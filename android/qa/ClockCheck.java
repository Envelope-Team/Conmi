package com.example.kletb;
public class ClockCheck {
 static void eq(long a,long b){if(a!=b)throw new AssertionError(a+" != "+b);}
 public static void main(String[] args){
 UsageClock c=new UsageClock(100);c.event(30,1,"game");c.event(120,16,"android");c.event(130,17,"android");c.event(200,15,"android");c.event(230,18,"android");c.event(240,1,"chat");c.event(245,2,"game");c.event(265,2,"chat");c.advance(300);eq(c.total,55);eq(c.app("game"),30);eq(c.app("chat"),25);
 UsageClock d=new UsageClock(300);d.event(250,1,"chat");d.advance(310);eq(d.total,10);
 System.out.println("Day boundary, foreground, screen off and keyguard checks passed");}}
