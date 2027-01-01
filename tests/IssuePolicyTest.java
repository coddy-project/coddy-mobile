package dev.coddy.mobile;

public final class IssuePolicyTest {
    private static void check(boolean value, String name) {
        if (!value) throw new AssertionError(name);
    }

    public static void main(String[] args) {
        String origin = "http://127.0.0.1:1234";
        String url = origin + "/coddy/mobile/open-report";
        check(IssuePolicy.opens(origin, url, true, true, "GET"), "tap");
        check(!IssuePolicy.opens(origin, url, false, true, "GET"), "subframe");
        check(!IssuePolicy.opens(origin, url, true, false, "GET"), "without gesture");
        check(!IssuePolicy.opens(origin, url, true, true, "POST"), "form");
        check(!IssuePolicy.opens(origin, url + "?text=private", true, true, "GET"), "query");
        check(!IssuePolicy.opens(origin, url + "#private", true, true, "GET"), "fragment");
        check(!IssuePolicy.opens(origin, url + "/", true, true, "GET"), "trailing slash");
        check(!IssuePolicy.opens(origin, url.replace("open-report", "%6fpen-report"), true, true, "GET"), "encoded path");
        check(!IssuePolicy.opens(origin, url.replace("1234", "4567"), true, true, "GET"), "port");
        check(IssuePolicy.NEW_ISSUE.equals("https://github.com/coddy-project/coddy-mobile/issues/new"), "empty form");
        check(IssuePolicy.allows(IssuePolicy.NEW_ISSUE, true), "new issue");
        check(IssuePolicy.allows("https://github.com/login?return_to=%2Fcoddy-project", true), "login");
        String asset = "https://github.githubassets.com/assets/app.js";
        check(IssuePolicy.allows(asset, false) && !IssuePolicy.allows(asset, true), "asset only");
        for (String bad : new String[]{origin, url, "http://github.com/", "https://github.com:9090/",
                "https://github.com.example.com", "https://github.com@evil.example/", "https://test@github.com/",
                "https://github.com\\@evil.example/", "https://127.0.0.1/", "file:///tmp/x", "javascript:void(0)",
                "intent://github.com", "content://github.com/", "https://evil.github.io/", "https://evil.githubassets.com/"}) {
            check(!IssuePolicy.allows(bad, true) && !IssuePolicy.allows(bad, false), bad);
        }
        System.out.println("Issue URL and user activation checks passed");
    }
}
