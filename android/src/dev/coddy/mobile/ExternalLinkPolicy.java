package dev.coddy.mobile;

import java.net.URI;
import java.net.URISyntaxException;
import java.util.Locale;

final class ExternalLinkPolicy {
    static boolean allows(String url, boolean mainFrame, String method) {
        if (!mainFrame || !"GET".equals(method)) return false;
        try {
            URI uri = new URI(url);
            String host = uri.getHost();
            if (!"https".equalsIgnoreCase(uri.getScheme()) || host == null || uri.getRawUserInfo() != null) return false;
            host = host.toLowerCase(Locale.ROOT);
            if (host.endsWith(".")) host = host.substring(0, host.length() - 1);
            return host.contains(".") && !host.endsWith(".localhost") && !host.endsWith(".local")
                    && !host.matches("[0-9.]+") && uri.getPort() <= 65535;
        } catch (URISyntaxException invalid) {
            return false;
        }
    }

    static boolean confirmationRequired(boolean gesture) {
        return !gesture;
    }
}
