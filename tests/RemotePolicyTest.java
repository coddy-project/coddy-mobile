package dev.coddy.mobile;

public final class RemotePolicyTest {
    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        String server = "https://box.example:8443";
        String models = server + "/v1/models";
        String local = "http://127.0.0.1:33333";
        check(RemotePolicy.fromApp(local, local, server), "app origin");
        check(!RemotePolicy.fromApp(local, null, server), "missing origin");
        check(!RemotePolicy.fromApp(local, server, server), "wrong origin");
        check(!RemotePolicy.fromApp(local, local, local), "own port");
        check(RemotePolicy.valid(server), "HTTPS server");
        check(RemotePolicy.valid("http://127.0.0.1:22345"), "SSH tunnel");
        for (String invalid : new String[]{"http://192.168.1.21:12345", "https://user@box.example",
                "https://box.example?secret", "https://box.example#fragment", "https://box.example/other",
                "https://box.example:99999", "file:///etc", "https://box.example\\@other"}) {
            check(!RemotePolicy.valid(invalid), invalid);
        }
        check(!RemotePolicy.allows(null, models, false), "no approval");
        check(RemotePolicy.allows(server, models, false), "API");
        check(RemotePolicy.allows(server, server + "/coddy/sessions?limit=5", false), "query");
        check(!RemotePolicy.allows(server, models, true), "navigation");
        for (String path : new String[]{"/", "/v1/../secret", "/coddy/mobile/consent", "/evil.js",
                "/coddy/%2e%2e/secret", "/v1/%252e%252e/secret", "@other/v1/models", "0/v1/models"}) {
            check(!RemotePolicy.allows(server, server + path, false), path);
        }
    }
}
