package dev.coddy.mobile;

import java.net.URI;
import java.net.URISyntaxException;

/** A direct agent, not a general exception to the WebView navigation policy. */
final class RemotePolicy {
    private RemotePolicy() {}

    static boolean valid(String server) {
        if (server == null || server.length() > 300) return false;
        try {
            URI uri = new URI(server);
            String host = uri.getHost();
            int port = uri.getPort();
            if (host == null || uri.getRawUserInfo() != null || port == 0 || port > 65535
                    || !server.equals(uri.getScheme() + "://" + host + (port == -1 ? "" : ":" + port))) return false;
            return "https".equals(uri.getScheme()) || ("http".equals(uri.getScheme())
                    && "127.0.0.1".equals(host) && port > 0);
        } catch (URISyntaxException invalid) {
            return false;
        }
    }

    static boolean fromApp(String local, String source, String approved) {
        return local != null && local.equals(source) && approved != null && !local.equals(approved);
    }

    static boolean allows(String approved, String url, boolean mainFrame) {
        if (approved == null || mainFrame || !url.startsWith(approved + "/")) return false;
        try {
            String path = new URI(url).getPath();
            if (path == null || path.contains("%") || path.contains("\\") || path.contains("/../") || path.contains("/./")
                    || path.endsWith("/..") || path.startsWith("/coddy/mobile/")) return false;
            return path.startsWith("/v1/") || path.startsWith("/coddy/") || path.startsWith("/swarm/")
                    || path.equals("/openapi.yaml") || path.equals("/openapi.json");
        } catch (URISyntaxException invalid) {
            return false;
        }
    }
}
