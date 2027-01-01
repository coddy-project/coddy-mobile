package dev.coddy.mobile;

import com.sun.net.httpserver.HttpServer;
import java.net.InetSocketAddress;
import java.net.CookieHandler;
import java.net.CookieManager;
import java.net.HttpCookie;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.FutureTask;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;

public final class RemoteAttentionTest {
    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }

    public static void main(String[] args) throws Exception {
        HttpServer server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        String origin = "http://127.0.0.1:" + server.getAddress().getPort();
        String body = "{\"active\":true,\"revision\":3,\"event\":\"question\"}";
        AtomicReference<String> auth = new AtomicReference<>();
        AtomicReference<String> cookie = new AtomicReference<>();
        AtomicInteger status = new AtomicInteger(200);
        AtomicInteger redirected = new AtomicInteger();
        AtomicInteger polls = new AtomicInteger();
        CountDownLatch requested = new CountDownLatch(1);
        CountDownLatch release = new CountDownLatch(1);
        server.createContext("/coddy/attention", exchange -> {
            polls.incrementAndGet();
            auth.set(exchange.getRequestHeaders().getFirst("Authorization"));
            cookie.set(exchange.getRequestHeaders().getFirst("Cookie"));
            byte[] data = body.getBytes(StandardCharsets.UTF_8);
            if (status.get() == 302) exchange.getResponseHeaders().set("Location", origin + "/target");
            int code = status.get();
            if (code == 202) {
                requested.countDown();
                try { release.await(3, TimeUnit.SECONDS); }
                catch (InterruptedException stopped) { Thread.currentThread().interrupt(); }
                code = 200;
            }
            exchange.sendResponseHeaders(code, data.length);
            try (var output = exchange.getResponseBody()) { output.write(data); }
        });
        server.createContext("/target", exchange -> { redirected.incrementAndGet(); exchange.close(); });
        CookieHandler original = CookieHandler.getDefault();
        CookieManager cookies = new CookieManager();
        HttpCookie planted = new HttpCookie("planted", "secret");
        planted.setPath("/");
        cookies.getCookieStore().add(URI.create(origin), planted);
        CookieHandler.setDefault(null);
        server.start();
        try {
            RemoteAttention.Source source = RemoteAttention.select(origin, "remote-token");
            check(RemoteAttention.fetch(source).equals(body), "read the attention endpoint");
            check("Bearer remote-token".equals(auth.get()), "bearer auth");
            check(cookie.get() == null, "no cookies");
            auth.set(null);
            CookieHandler.setDefault(cookies);
            check(RemoteAttention.fetch(source) == null && auth.get() == null, "fail closed with a global cookie handler");
            CookieHandler.setDefault(null);
            status.set(302);
            check(RemoteAttention.fetch(source) == null && redirected.get() == 0, "no redirects");
            status.set(503);
            check(RemoteAttention.fetch(source) == null, "temporary outage is not terminal");
            status.set(404);
            try {
                RemoteAttention.fetch(source);
                throw new AssertionError("old agent must be distinguishable from a temporary outage");
            } catch (UnsupportedOperationException expected) {
                check(expected.getMessage() == null, "do not surface server text");
            }
            status.set(202);
            FutureTask<String> pending = new FutureTask<>(() -> RemoteAttention.fetch(source));
            new Thread(pending).start();
            check(requested.await(3, TimeUnit.SECONDS), "request reached the server");
            RemoteAttention.Source replacement = RemoteAttention.select(origin, "replacement");
            release.countDown();
            check(pending.get(4, TimeUnit.SECONDS) == null, "discard the old response even if the request reached the server");
            check(source != replacement && RemoteAttention.current() == replacement && RemoteAttention.fetch(source) == null,
                "replacement invalidates stale requests");
            RemoteAttention.select(null, null);
            int disconnected = polls.get();
            check(RemoteAttention.current().origin == null && RemoteAttention.fetch(replacement) == null, "disconnect invalidates requests");
            check(polls.get() == disconnected, "no more traffic to a disconnected agent");
        } finally {
            release.countDown();
            CookieHandler.setDefault(original);
            server.stop(0);
        }
    }
}
