package dev.coddy.mobile;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.CookieHandler;
import java.net.HttpURLConnection;
import java.net.Proxy;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.TimeUnit;

final class RemoteAttention {
    private static final int TIMEOUT_MS = 3000;
    private static final int MAX_BYTES = 1024;
    private static volatile Source selected = new Source(null, "");

    private RemoteAttention() {}

    static final class Source {
        final String origin;
        private final String token;
        final String route;
        final TurnOwnership monitoring = new TurnOwnership();
        boolean startFailed;

        private Source(String origin, String token) {
            this(origin, token, null);
        }

        private Source(String origin, String token, String route) {
            this.route = route;
            this.origin = origin;
            this.token = token;
        }
    }

    // Only the activity's main thread selects or clears an approved source.
    static Source select(String origin, String token) {
        if (origin == null) {
            if (selected.origin != null) selected = new Source(null, "");
        } else {
            if (!RemotePolicy.valid(origin) || token == null || !token.matches("[!-~]{0,4096}"))
                throw new IllegalArgumentException("Invalid attention source");
            Source before = selected;
            if (!origin.equals(before.origin) || !token.equals(before.token))
                selected = new Source(origin, token);
        }
        return selected;
    }

    static Source managed(String origin, String route) {
        if (!RemotePolicy.valid(origin) || !route.matches("/coddy/remotes/[0-9a-f]{64}"))
            throw new IllegalArgumentException("Invalid managed route");
        if (!origin.equals(selected.origin) || !route.equals(selected.route))
            selected = new Source(origin, "", route);
        return selected;
    }

    static Source current() { return selected; }

    static String fetch(Source source) {
        return fetch(source, source.token);
    }

    static String fetch(Source source, String token) {
        if (source != selected || source.origin == null || !token.matches("[!-~]{1,4096}")) return null;
        // WebView has a separate cookie store; refuse to use an installed Java cookie handler.
        if (CookieHandler.getDefault() != null) return null;
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) URI.create(source.origin + "/coddy/attention").toURL().openConnection(Proxy.NO_PROXY);
            conn.setInstanceFollowRedirects(false);
            conn.setConnectTimeout(TIMEOUT_MS);
            conn.setReadTimeout(TIMEOUT_MS);
            conn.setUseCaches(false);
            conn.setRequestProperty("Authorization", "Bearer " + token);
            conn.setRequestProperty("Accept", "application/json");
            long deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(2 * TIMEOUT_MS);
            if (source != selected) return null;
            int code = conn.getResponseCode();
            if (source != selected) return null;
            if (code == 404 || code == 405 || code == 501) throw new UnsupportedOperationException();
            if (code != HttpURLConnection.HTTP_OK) return null;
            try (InputStream input = conn.getInputStream()) {
                ByteArrayOutputStream out = new ByteArrayOutputStream();
                byte[] buffer = new byte[256];
                int size;
                while ((size = input.read(buffer)) != -1) {
                    if (source != selected || System.nanoTime() >= deadline || out.size() + size > MAX_BYTES)
                        return null;
                    out.write(buffer, 0, size);
                }
                return source == selected && System.nanoTime() < deadline
                        ? new String(out.toByteArray(), StandardCharsets.UTF_8) : null;
            }
        } catch (UnsupportedOperationException unsupported) {
            throw unsupported;
        } catch (IOException | RuntimeException unavailable) {
            return null;
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

}
