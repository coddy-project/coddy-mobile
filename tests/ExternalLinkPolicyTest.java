package dev.coddy.mobile;

public final class ExternalLinkPolicyTest {
    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        check(ExternalLinkPolicy.allows("https://example.com/device?code=abc", true, "GET"), "https");
        check(!ExternalLinkPolicy.allows("http://example.com", true, "GET"), "http");
        check(!ExternalLinkPolicy.allows("https://user@example.com", true, "GET"), "userinfo");
        check(!ExternalLinkPolicy.allows("https://localhost/device", true, "GET"), "localhost");
        check(!ExternalLinkPolicy.allows("https://localhost./device", true, "GET"), "localhost trailing dot");
        check(!ExternalLinkPolicy.allows("https://127.0.0.1/device", true, "GET"), "loopback");
        check(!ExternalLinkPolicy.allows("https://example.com", false, "GET"), "subframe");
        check(!ExternalLinkPolicy.allows("https://example.com", true, "POST"), "post");
        check(ExternalLinkPolicy.confirmationRequired(false), "script popup confirms");
        check(!ExternalLinkPolicy.confirmationRequired(true), "gesture may open");
    }
}
