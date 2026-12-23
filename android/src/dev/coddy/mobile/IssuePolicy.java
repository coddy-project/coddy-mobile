package dev.coddy.mobile;

import java.net.URI;
import java.net.URISyntaxException;

final class IssuePolicy {
    static final String NEW_ISSUE = "https://github.com/coddy-project/coddy-mobile/issues/new";
    static final String PATH = "/coddy/mobile/open-report";

    static boolean opens(String origin, String url, boolean mainFrame, boolean gesture, String method) {
        return origin != null && mainFrame && gesture && "GET".equals(method) && (origin + PATH).equals(url);
    }

    static boolean allows(String url, boolean mainFrame) {
        try {
            URI uri = new URI(url);
            if (!"https".equals(uri.getScheme())) return false;
            String host = uri.getRawAuthority();
            if ("github.com".equals(host)) return true;
            return !mainFrame && ("github.githubassets.com".equals(host)
                    || "avatars.githubusercontent.com".equals(host));
        } catch (URISyntaxException invalid) {
            return false;
        }
    }
}
