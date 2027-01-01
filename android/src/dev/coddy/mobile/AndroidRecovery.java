package dev.coddy.mobile;

import java.util.Locale;

final class AndroidRecovery {
    enum Code {
        STORAGE("ANDROID_STORAGE"),
        CORE_START("ANDROID_CORE_START"),
        CORE_REPLY("ANDROID_CORE_REPLY"),
        WEBVIEW_SESSION("ANDROID_WEBVIEW_SESSION"),
        WEBVIEW_INIT("ANDROID_WEBVIEW_INIT"),
        WEBVIEW_PAGE("ANDROID_WEBVIEW_PAGE"),
        WEBVIEW_HTTP("ANDROID_WEBVIEW_HTTP"),
        WEBVIEW_RENDERER("ANDROID_WEBVIEW_RENDERER");

        final String value;

        Code(String value) { this.value = value; }
    }

    private AndroidRecovery() {}

    static String report(String template, String unknown, Code code,
                         String app, String revision, String android, int api, String webView) {
        return String.format(Locale.ROOT, template, version(app, unknown),
                checked(revision, "[0-9a-f]{40}", unknown), version(android, unknown),
                api > 0 && api < 1000 ? Integer.toString(api) : unknown,
                version(webView, unknown), code.value);
    }

    private static String version(String version, String unknown) {
        return checked(version, "[0-9]{1,6}(\\.[0-9]{1,6}){0,3}", unknown);
    }

    private static String checked(String value, String format, String unknown) {
        return value != null && value.length() <= 40 && value.matches(format) ? value : unknown;
    }
}
