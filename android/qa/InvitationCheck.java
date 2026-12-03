package com.example.kletb;
import java.util.UUID;
public final class InvitationCheck {
    static void check(String raw,String expect){if(!Invitation.parse(raw).equals(expect))throw new AssertionError(raw);}
    public static void main(String[] args){
        String pair=UUID.randomUUID()+"/"+UUID.randomUUID();
        String link="conmi://invite?server=https%3A%2F%2Fapi.pleta.org&code="+pair.replace("/","%2F");
        check(link,pair);check(pair,pair);check(link+" \\\n&#x20;\\\n"+pair,pair);
        String code="CN-2ABC-3JKM-78XY";
        check(code.toLowerCase(),code);check("cn2abc3jkm78xy",code);
        check("Код: "+code+"!",code);check("foo","");check("CN-AAAA-BBBB","");
        String permanent="CM-0123456789ABCDEF12345678";
        check(permanent.toLowerCase(),permanent);check("Conmi: "+permanent+"!",permanent);
        check(permanent+"9","");check(permanent.substring(0,20),"");
        System.out.println("12 invitation parser cases passed");
    }
}
