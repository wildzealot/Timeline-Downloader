using System.Net;
using System.Security.Cryptography;
using System.Net.Http.Headers;
using System.Runtime.InteropServices;
using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;
using Microsoft.Identity.Client;
using Microsoft.Identity.Client.Broker;

// The Windows broker owns the Microsoft session. This process only returns
// the signed-in identity, bounded API responses and fixed diagnostic codes.
// The parent never receives an access token, refresh token or broker cache.
internal sealed record Request(
    string Op, string Tenant = "", string Client = "", long Window = 0, uint Owner = 0,
    bool Details = false, bool Choose = false, string Workspace = "", string Lake = "",
    string Reference = "", string Body = "");

internal sealed record Reply(
    string Error = "", string User = "", string Tenant = "", int Status = 0,
    string Retry = "", int Size = 0, string Binding = "");

internal sealed class SignInException(string code) : Exception
{
    public string Code { get; } = code;
}

internal sealed class WindowsSession : IDisposable
{
    private readonly HttpClient http = new(new HttpClientHandler {
        AllowAutoRedirect = false, UseCookies = false, AutomaticDecompression = DecompressionMethods.All
    }) { Timeout = TimeSpan.FromMinutes(4) };
    private IPublicClientApplication? client;
    private IAccount? account;
    private string directory = "";
    private string workspace = "", lake = "", archive = "";
    private bool details, scheduled;
    private const int MaxResponse = 96 << 20;
    private const string Graph = "https://graph.microsoft.com/v1.0/security/";
    private static readonly string[] Hunting = ["https://graph.microsoft.com/ThreatHunting.Read.All"];
    private static readonly string[] Full = [.. Hunting, "https://graph.microsoft.com/SecurityAlert.Read.All",
        "https://graph.microsoft.com/SecurityIncident.Read.All"];
    private static readonly string[] Logs = ["https://api.loganalytics.io/Data.Read"];
    private static readonly string[] Lake = ["4500ebfb-89b6-4b14-a480-7f749797bfcd/.default"];

    [DllImport("user32.dll")]
    private static extern uint GetWindowThreadProcessId(nint handle, out uint pid);

    private static bool GuidValue(string v) => Guid.TryParseExact(v, "D", out var id) && id != Guid.Empty;
    private static bool ValidId(string v) =>
        Regex.IsMatch(v, @"\A[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,511}\z");

    private static IPublicClientApplication Create(string app, string tenant, nint window)
    {
        if (!OperatingSystem.IsWindowsVersionAtLeast(10, 0, 17763) || (window != 0 && !Environment.UserInteractive))
            throw new SignInException("unavailable");
        var builder = PublicClientApplicationBuilder.Create(app)
            .WithAuthority(AzureCloudInstance.AzurePublic, tenant)
            .WithDefaultRedirectUri()
            .WithParentActivityOrWindow(() => window)
            .WithBroker(new BrokerOptions(BrokerOptions.OperatingSystems.Windows) {
                Title = "Timeline Downloader"
            });
        // The offline packaging test can run on a build agent without a desktop.
        if (window != 0 && !builder.IsBrokerAvailable()) throw new SignInException("unavailable");
        return builder.Build();
    }

    private async Task<AuthenticationResult> Authorize(string[] scopes, bool interactive, bool choose, CancellationToken ct)
    {
        if (client is null) throw new SignInException("disconnected");
        AuthenticationResult? result = null;
        if (!choose)
        {
            try
            {
                var silent = client.AcquireTokenSilent(scopes, account ?? PublicClientApplication.OperatingSystemAccount);
                if (account != null) silent = silent.WithTenantId(directory);
                result = await silent.ExecuteAsync(ct);
            }
            catch (MsalUiRequiredException) when (interactive) { }
            catch (MsalClientException ex) when (interactive &&
                ex.ErrorCode is "no_account_for_login_hint" or "no_account_for_silent_failed" or "no_account_for_silent") { }
        }
        if (result is null)
        {
            if (!interactive || scheduled) throw new SignInException("reauth");
            var prompt = client.AcquireTokenInteractive(scopes);
            if (account != null) prompt = prompt.WithAccount(account).WithTenantId(directory);
            if (choose) prompt = prompt.WithPrompt(Prompt.SelectAccount);
            result = await prompt.ExecuteAsync(ct);
        }
        if (result.Account?.HomeAccountId is null || !GuidValue(result.TenantId) ||
            (directory != "organizations" && !string.Equals(directory, result.TenantId, StringComparison.OrdinalIgnoreCase)) ||
            (account != null && !string.Equals(account.HomeAccountId.Identifier, result.Account.HomeAccountId.Identifier,
                StringComparison.OrdinalIgnoreCase)))
            throw new SignInException("account");
        account = result.Account;
        directory = result.TenantId;
        return result;
    }

    private async Task<Reply> Connect(Request r, CancellationToken ct)
    {
        if (client != null || !GuidValue(r.Client) || (r.Tenant != "organizations" && !GuidValue(r.Tenant)))
            throw new SignInException("registration");
        scheduled = r.Op == "daily";
        if (scheduled)
        {
            if (r.Window != 0 || r.Choose || !GuidValue(r.Tenant) || !Environment.UserInteractive ||
                !Regex.IsMatch(r.Reference, @"\A[A-F0-9]{64}\z"))
                throw new SignInException("account");
        }
        else if (r.Window == 0 || r.Owner == 0 ||
            GetWindowThreadProcessId((nint)r.Window, out var owner) == 0 || owner != r.Owner)
            throw new SignInException("window");
        details = r.Details;
        directory = r.Tenant;
        client = Create(r.Client, r.Tenant, (nint)r.Window);
        var signedIn = await Authorize(details ? Full : Hunting, !scheduled, r.Choose, ct);
        // A stable fingerprint binds a future silent sign-in to this exact
        // desktop client, directory and account. It cannot authenticate anyone.
        string binding = Fingerprint(r.Client, directory, signedIn.Account.HomeAccountId.Identifier);
        if (scheduled && binding != r.Reference)
        {
            account = null;
            throw new SignInException("account");
        }
        return new Reply(User: signedIn.Account.Username ?? "", Tenant: directory, Binding: binding);
    }

    internal static string Fingerprint(string app, string tenant, string user) =>
        Convert.ToHexString(SHA256.HashData(Encoding.UTF8.GetBytes(
            string.Join("|", app, tenant, user).ToLowerInvariant())));

    private static string Destination(Request r, bool allowDetails, string active, string id, string name) =>
        r.Op switch
        {
            "hunt" => Graph + "runHuntingQuery",
            "alert" when allowDetails && ValidId(r.Reference) => Graph + "alerts_v2/" + r.Reference,
            "incident" when allowDetails && ValidId(r.Reference) => Graph + "incidents/" + r.Reference,
            "logs" when active == "logs" && GuidValue(id) && id == r.Workspace =>
                "https://api.loganalytics.azure.com/v1/workspaces/" + id + "/query",
            "lake" when active == "lake" && GuidValue(id) && name != "" && ValidDatabase(r.Body, name + "-" + id) =>
                "https://api.securityplatform.microsoft.com/lake/kql/v2/rest/query",
            _ => throw new SignInException("request")
        };

    private static bool ValidDatabase(string body, string db)
    {
        using var json = JsonDocument.Parse(body);
        return json.RootElement.GetProperty("db").GetString() == db;
    }

    public async Task<(Reply,byte[])> Execute(Request r, CancellationToken ct)
    {
        if (r.Op is "connect" or "daily") return (await Connect(r, ct), []);
        if (account is null) throw new SignInException("disconnected");
        if (r.Op == "prepare")
        {
            if (scheduled) throw new SignInException("request");
            if (!GuidValue(r.Workspace) || (r.Reference != "logs" && r.Reference != "lake") ||
                (r.Reference == "lake" && !Regex.IsMatch(r.Lake, @"\A[a-zA-Z0-9][a-zA-Z0-9-]{2,61}[a-zA-Z0-9]\z")))
                throw new SignInException("workspace");
            await Authorize(r.Reference == "logs" ? Logs : Lake, true, false, ct);
            (archive, workspace, lake) = (r.Reference,r.Workspace,r.Lake);
            return (new Reply(), []);
        }
        string url = Destination(r, details, archive, workspace, lake);
        var scopes = r.Op switch { "logs" => Logs, "lake" => Lake, _ => details ? Full : Hunting };
        var auth = await Authorize(scopes, false, false, ct);
        using var req = new HttpRequestMessage(r.Op is "alert" or "incident" ? HttpMethod.Get : HttpMethod.Post, url);
        if (req.Method == HttpMethod.Post) req.Content = new StringContent(r.Body, Encoding.UTF8, "application/json");
        req.Headers.Authorization = new AuthenticationHeaderValue("Bearer", auth.AccessToken);
        req.Headers.UserAgent.ParseAdd("Timeline-Downloader/0.7.1");
        using var res = await http.SendAsync(req, HttpCompletionOption.ResponseHeadersRead, ct);
        if (res.Content.Headers.ContentLength > MaxResponse) return (new Reply(Status:413), []);
        using var data = new MemoryStream();
        await using var src = await res.Content.ReadAsStreamAsync(ct);
        byte[] buf = new byte[65536];
        while (true)
        {
            var n = await src.ReadAsync(buf, ct);
            if (n == 0) break;
            if (n + data.Length > MaxResponse) return (new Reply(Status:413), []);
            data.Write(buf,0,n);
        }
        return (new Reply(Status:(int)res.StatusCode, Retry:res.Headers.RetryAfter?.ToString() ?? "",
            Size:(int)data.Length), data.GetBuffer());
    }

    // Exercises the deployed native interop and request restrictions offline.
    // No account enumeration, authentication, external request or UI.
    public static void SelfTest()
    {
        var lib = NativeLibrary.Load("msalruntime.dll", typeof(WindowsSession).Assembly, null);
        NativeLibrary.Free(lib);
        _ = Create(Guid.NewGuid().ToString(), "organizations", 0);
        var identity = Fingerprint("client", "directory", "user");
        if (identity.Length != 64 || identity == Fingerprint("client", "other", "user") ||
            identity == Fingerprint("client", "directory", "other") || identity == Fingerprint("other", "directory", "user"))
            throw new SignInException("account");
        if (Destination(new Request("alert",Reference:"a-b"),true,"","","") != Graph+"alerts_v2/a-b")
            throw new SignInException("request");
        foreach (var invalid in new []{new Request("alert",Reference:"../other"), new Request("incident", Reference:"a/2"),
            new Request("logs"),new Request("lake"),new Request("unknown")})
        {
            try { Destination(invalid,true,"","",""); }
            catch (SignInException) { continue; }
            throw new SignInException("request");
        }
    }
    public void Dispose() => http.Dispose();
}

internal static class Program
{
    // Only public, recognized sign-in codes may cross the local process boundary.
    // Authentication and access decisions stay with Microsoft.
    private static readonly Lazy<HashSet<string>> Codes = new(() => {
        using var stream = typeof(Program).Assembly.GetManifestResourceStream("access.json")!;
        using var doc = JsonDocument.Parse(stream);
        return doc.RootElement.GetProperty("reasons").EnumerateObject()
            .Select(x => x.Name).Where(x => x.StartsWith("AADSTS", StringComparison.Ordinal)).ToHashSet();
    });

    private static string? PublicCode(MsalException e)
    {
        if (e is MsalServiceException service && service.ErrorCodesForLogging is { } codes)
        {
            foreach (var number in codes)
                if (Codes.Value.Contains("AADSTS" + number)) return "AADSTS" + number;
        }
        var code = Regex.Match(e.Message, @"\bAADSTS[0-9]{4,8}\b").Value;
        return Codes.Value.Contains(code) ? code : null;
    }

    private static string Diagnostic(Exception e) => e switch
    {
        SignInException s => s.Code,
        OperationCanceledException => "canceled",
        MsalClientException m when m.ErrorCode is "authentication_canceled" or "user_canceled" => "canceled",
        MsalException m when PublicCode(m) is { } code => code,
        MsalUiRequiredException => "reauth",
        MsalServiceException => "policy",
        MsalException => "broker",
        HttpRequestException => "network",
        DllNotFoundException or BadImageFormatException or TypeInitializationException => "unavailable",
        _ => "failed"
    };

    private static Task<string?> Read() => Task.Run(Console.ReadLine);

    public static async Task<int> Main(string[] args)
    {
        if (args is ["--self-test"])
        {
            try
            {
                WindowsSession.SelfTest();
                if (Diagnostic(new MsalServiceException("test", "AADSTS65001: sample context")) != "AADSTS65001" ||
                    Diagnostic(new MsalServiceException("test", "AADSTS987654: sample context")) != "policy")
                    return 1;
                Console.WriteLine("Windows broker and fixed API routes ready");
                return 0;
            }
            catch (Exception e) { Console.WriteLine(Diagnostic(e)+" "+e.GetType().Name); return 1; }
        }
        if (args.Length != 0 || !Console.IsInputRedirected || !Console.IsOutputRedirected) return 2;
        Console.InputEncoding = new UTF8Encoding(false);
        using var session = new WindowsSession();
        var output = Console.OpenStandardOutput();
        var input = Read();
        while (await input is { } line)
        {
            input = Read();
            if (line == "cancel") continue;
            using var cts = new CancellationTokenSource(TimeSpan.FromMinutes(5));
            Reply reply;
            byte[] body = [];
            try
            {
                if (line.Length > 1048576) throw new SignInException("request");
                var call = JsonSerializer.Deserialize<Request>(line) ?? throw new SignInException("request");
                var result = session.Execute(call,cts.Token);
                while (!result.IsCompleted && await Task.WhenAny(result,input) == input)
                {
                    if (await input != "cancel") return 0;
                    cts.Cancel();
                    input = Read();
                }
                (reply,body) = await result;
            }
            catch (Exception e) { reply = new Reply(Error:Diagnostic(e)); }
            try
            {
                await output.WriteAsync(Encoding.UTF8.GetBytes(JsonSerializer.Serialize(reply)+"\n"));
                if (reply.Size > 0) await output.WriteAsync(body.AsMemory(0,reply.Size));
                await output.FlushAsync();
            }
            catch (IOException) { return 0; }
        }
        return 0;
    }
}
