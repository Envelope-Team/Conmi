using System;
using System.IO;
using System.Net;
using System.Text;
using System.Security.Cryptography;
using System.Web.Script.Serialization;
using System.Collections.Generic;

namespace Conmi.ScreenTime {
 internal sealed class SupportCase {
    internal const string Site = "https://support.pleta.workers.dev";
    public string id, reader, device, session;
    static string FileFor(string folder, string reference) {
        return Path.Combine(folder, "support-" + Guid.ParseExact(reference.Substring(2), "N").ToString("N") + ".bin");
    }
    internal static SupportCase Load(string folder, string reference) {
        string path = FileFor(folder, reference);
        if (!File.Exists(path)) return null;
        byte[] bytes = ProtectedData.Unprotect(File.ReadAllBytes(path), null, DataProtectionScope.CurrentUser);
        return new JavaScriptSerializer().Deserialize<SupportCase>(Encoding.UTF8.GetString(bytes));
    }
    static string Call(string path, string method, string token, string body) {
        ServicePointManager.SecurityProtocol |= SecurityProtocolType.Tls12;
        var request = (HttpWebRequest)WebRequest.Create(Site + path);
        request.Method = method;
        request.AllowAutoRedirect = false;
        request.Timeout = request.ReadWriteTimeout = 12000;
        if (token != null) request.Headers["Authorization"] = "Bearer " + token;
        if (body != null) {
            byte[] data = Encoding.UTF8.GetBytes(body);
            request.ContentType = "application/json";
            request.ContentLength = data.Length;
            using (var stream = request.GetRequestStream()) stream.Write(data, 0, data.Length);
        }
        using (var response = request.GetResponse())
        using (var input = new StreamReader(response.GetResponseStream())) return input.ReadToEnd();
    }
    internal static SupportCase Open(string folder, string reference, long periodEnd) {
        var existing = Load(folder, reference);
        if (existing != null) return existing;
        var json = new JavaScriptSerializer();
        long now = DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();
        var ticket = json.Deserialize<SupportCase>(Call("/api/request", "POST", null,
            json.Serialize(new { client = reference.Substring(2,16), session = now.ToString(), expires = periodEnd>0 ? periodEnd : new DateTimeOffset(DateTime.Today.AddDays(1)).ToUnixTimeMilliseconds() })));
        Guid.Parse(ticket.id); Guid.Parse(ticket.reader); Guid.Parse(ticket.device);
        ticket.session = now.ToString();
        var bytes = ProtectedData.Protect(Encoding.UTF8.GetBytes(json.Serialize(ticket)), null, DataProtectionScope.CurrentUser);
        string path = FileFor(folder, reference), temp = path + ".tmp";
        File.WriteAllBytes(temp, bytes);
        File.Move(temp, path);
        return ticket;
    }
    internal bool Approved() {
        var result = new JavaScriptSerializer().Deserialize<Dictionary<string,string>>(Call("/api/status?id="+id,"GET",device,null));
        return result["session"] == session && result["state"] == "requested";
    }
    internal void Acknowledge() { Call("/api/ack?id="+id,"POST",device,"{}"); }
 }
}
