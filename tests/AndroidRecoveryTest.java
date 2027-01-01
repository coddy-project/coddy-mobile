package dev.coddy.mobile;

import java.util.HashSet;
import java.util.Set;

public final class AndroidRecoveryTest {
    private static final String TEMPLATE = "App version: %1$s\nEmbedded agent revision: %2$s"
            + "\nAndroid version: %3$s (API %4$s)\nWebView version: %5$s\nCode: %6$s";

    public static void main(String[] args) {
        AndroidRecovery.Code failure = AndroidRecovery.Code.WEBVIEW_PAGE;
        String revision = "c73fc09e7f8ed2ddcd68e7b4275f37ff15759524";
        String expected = "App version: 1.5.73\nEmbedded agent revision: " + revision
                + "\nAndroid version: 16 (API 36)\nWebView version: 136.0.7103.87\nCode: ANDROID_WEBVIEW_PAGE";
        check(expected.equals(AndroidRecovery.report(TEMPLATE, "unknown", failure, "1.5.73", revision, "16", 36, "136.0.7103.87")),
                "valid allowlisted fields should be present verbatim");
        String privateInput = "https://example.test/secret?token=synthetic\n/data/user/0/private";
        String rejected = AndroidRecovery.report(TEMPLATE, "unknown", failure, privateInput, privateInput, privateInput, 100000, privateInput);
        check(rejected.equals("App version: unknown\nEmbedded agent revision: unknown\nAndroid version: unknown"
                + " (API unknown)\nWebView version: unknown\nCode: ANDROID_WEBVIEW_PAGE"), "unexpected values must be omitted");
        String missing = AndroidRecovery.report(TEMPLATE, "unknown", failure, null, null, null, 36, null);
        check(missing.contains("Embedded agent revision: unknown") && missing.contains("WebView version: unknown"),
                "missing metadata must not be fabricated");
        check(AndroidRecovery.report(TEMPLATE, "unknown", failure, "1".repeat(200), revision, "16", 36, "1.2\n3")
                .equals(AndroidRecovery.report(TEMPLATE, "unknown", failure, null, revision, "16", 36, null)), "versions must be bounded and single line");
        Set<String> codes = new HashSet<>();
        for (AndroidRecovery.Code code : AndroidRecovery.Code.values()) {
            check(code.value.matches("ANDROID_[A-Z_]+") && codes.add(code.value), "stable codes must be unique");
        }
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
