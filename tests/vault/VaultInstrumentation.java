package dev.coddy.mobile.vaulttest;

import android.app.Activity;
import android.app.Instrumentation;
import android.content.Context;
import android.os.Bundle;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.lang.reflect.Method;
import java.net.HttpURLConnection;
import java.net.Proxy;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.LinkOption;
import java.nio.file.Path;
import java.util.Arrays;
import java.util.HashMap;
import java.util.Map;
import java.util.stream.Stream;
import org.json.JSONObject;

public final class VaultInstrumentation extends Instrumentation {
    private static final String MARKER = "android-vault-test-synthetic-12938476";
    private static final String TARGET = "dev.coddy.mobile";
    private Bundle args;
    private Method nativeCall;
    private Path root;
    private URL base;
    private String cookie;
    private String checkpoint = "arguments";

    @Override public void onCreate(Bundle arguments) {
        super.onCreate(arguments);
        args = arguments;
        start();
    }

    @Override public void onStart() {
        Bundle result = new Bundle();
        int code = Activity.RESULT_CANCELED;
        try {
            execute();
            result.putString("vault_result", "PASS");
            code = Activity.RESULT_OK;
        } catch (Throwable ignored) {
            // Exceptions and response bodies can contain credentials. Report only fixed labels.
            result.putString("vault_result", "FAIL " + checkpoint);
        }
        finish(code, result);
    }

    private void execute() throws Exception {
        Context target = getTargetContext();
        check(TARGET.equals(target.getPackageName()));
        check(android.os.Build.HARDWARE.matches("goldfish|ranchu"));
        String id = args.getString("id", "");
        String phase = args.getString("phase", "");
        check(id.matches("[a-f0-9]{32}"));
        check(phase.matches("(device|session)-(write|read)"));
        boolean device = phase.startsWith("device");
        boolean write = phase.endsWith("write");
        Path files = target.getFilesDir().getCanonicalFile().toPath();
        root = files.resolve("vault-instrumentation-" + id + (device ? "-device" : "-session"));
        checkpoint = "private test root";
        if (write) Files.createDirectory(root);
        check(Files.isDirectory(root, LinkOption.NOFOLLOW_LINKS));
        check(root.toRealPath().equals(root));

        checkpoint = "target JNI and Android Keystore";
        ClassLoader loader = target.getClassLoader();
        nativeCall = loader.loadClass(TARGET + ".CoddyNative").getDeclaredMethod("call", byte[].class, byte[].class);
        nativeCall.setAccessible(true);
        String key = "";
        if (device) {
            Method deviceKey = loader.loadClass(TARGET + ".StorageKey").getDeclaredMethod("device", Context.class, boolean.class);
            deviceKey.setAccessible(true);
            key = (String) deviceKey.invoke(null, target, false);
            check(key.matches("[0-9a-f]{64}"));
        }
        if (device && write) {
            seedLegacy();
            testLegacyBrowser(loader);
            testInvalidatedKey(loader, target, id);
        }
        if (device && !write) {
            checkpoint = "reject missing and incorrect device keys";
            check(startCore(true, "").optBoolean("storageError"));
            String wrong = (key.startsWith("0") ? "1" : "0") + key.substring(1);
            check(startCore(true, wrong).optBoolean("storageError"));
        }
        checkpoint = "stock core startup";
        JSONObject reply = startCore(device, key);
        check(!reply.has("error"));
        base = new URL(reply.getString("url"));
        check(base.getProtocol().equals("http") && base.getHost().equals("127.0.0.1") && base.getPort() > 0);
        check(base.getFile().equals("/") && base.getUserInfo() == null && base.getRef() == null);
        cookie = reply.getString("token");
        check(!cookie.isEmpty());
        checkpoint = "consent";
        request("PUT", "coddy/mobile/consent", "{\"accepted\":true,\"version\":4}");
        if (device && write) {
            checkpoint = "legacy migration and backup scrub";
            noPlaintext();
            check(Arrays.equals(Files.readAllBytes(root.resolve("project/a")), bytes("project")));
            check(Arrays.equals(Files.readAllBytes(root.resolve("coddy/sessions/a/message")), bytes("chat")));
            configured(false);
        }
        if (write) {
            checkpoint = "initial credential write and readback";
            put("-first");
            configured(true);
            noPlaintext();
            checkpoint = "manual connection and disconnect";
            JSONObject remote = new JSONObject().put("origin", "https://manual.invalid").put("token", MARKER).put("remember", device);
            check(callRemote("connect", remote).matches("/coddy/remotes/[0-9a-f]{64}"));
            callRemote("disconnect", new JSONObject());
            check(callRemote("list", new JSONObject()).contains("manual.invalid"));
            noPlaintext();
            Map<Path, byte[]> initial = records();
            check(device ? initial.size() >= 2 : initial.isEmpty());
            checkpoint = "credential rotation and backup scan";
            put("-replaced");
            configured(true);
            noPlaintext();
            Map<Path, byte[]> rotated = records();
            if (device) {
                check(rotated.size() == initial.size());
                check(initial.entrySet().stream().anyMatch(e -> !Arrays.equals(e.getValue(), rotated.get(e.getKey()))));
            } else check(rotated.isEmpty());
        } else {
            checkpoint = "credential lifetime after restart";
            configured(device);
            noPlaintext();
            checkpoint = "forget after origin change";
            check(callRemote("list", new JSONObject()).contains("manual.invalid") == device);
            callRemote("forget", new JSONObject().put("origin", "https://manual.invalid"));
            check(!callRemote("list", new JSONObject()).contains("manual.invalid"));
            callRemote("forget", new JSONObject().put("origin", "https://lab.invalid"));
            check(!request("GET", "coddy/config", null).contains("lab.invalid"));
            checkpoint = "credential removal and backup scan";
            request("PUT", "coddy/config", "{\"providers\":[{\"name\":\"work\",\"type\":\"openai\",\"clear_api_key\":true}]}");
            configured(false);
            noPlaintext();
        }
    }

    private void testLegacyBrowser(ClassLoader loader) throws Exception {
        checkpoint = "cross port browser migration";
        Path profile = root.resolve("app_webview");
        fixture("app_webview/Default/Local Storage/leveldb/old-port", MARKER);
        fixture("app_webview/Default/Session Storage/other-port", MARKER);
        fixture("app_webview/Local Storage/old-version", MARKER);
        fixture("app_webview/Default/keep", "unrelated");
        Method clear = loader.loadClass(TARGET + ".LegacyWebStorage").getDeclaredMethod("clear", Path.class);
        clear.setAccessible(true);
        clear.invoke(null, profile);
        // Retry after interruption before the migration flag was committed.
        clear.invoke(null, profile);
        check(Files.exists(profile.resolve("Default/keep")));
    }

    private void testInvalidatedKey(ClassLoader loader, Context target, String id) throws Exception {
        checkpoint = "invalidated wrapping key";
        String alias = "coddy-vault-test-" + id;
        Method unwrap = loader.loadClass(TARGET + ".StorageKey").getDeclaredMethod("unwrap", Context.class, String.class, String.class);
        unwrap.setAccessible(true);
        unwrap.invoke(null, target, alias, alias);
        java.security.KeyStore store = java.security.KeyStore.getInstance("AndroidKeyStore");
        store.load(null);
        store.deleteEntry(alias);
        try {
            unwrap.invoke(null, target, alias, alias);
            throw new AssertionError();
        } catch (java.lang.reflect.InvocationTargetException expected) {
            check(expected.getCause() instanceof IllegalStateException && !store.containsAlias(alias));
        } finally {
            target.deleteSharedPreferences(alias);
        }
    }

    private JSONObject startCore(boolean device, String key) throws Exception {
        JSONObject request = new JSONObject().put("op", "start").put("owner", "probe").put("storage", device ? "device" : "session").put("key", key);
        byte[] response = (byte[]) nativeCall.invoke(null, bytes(root.toString()), bytes(request.toString()));
        return new JSONObject(new String(response, StandardCharsets.UTF_8));
    }

    private String callRemote(String action, JSONObject data) throws Exception {
        data.put("op", "remote").put("owner", "probe").put("action", action);
        byte[] response = (byte[]) nativeCall.invoke(null, bytes(root.toString()), bytes(data.toString()));
        JSONObject reply = new JSONObject(new String(response, StandardCharsets.UTF_8));
        check(!reply.has("error") && !reply.toString().contains(MARKER));
        return reply.optString("result", "");
    }

    private String request(String method, String path, String body) throws Exception {
        HttpURLConnection conn = (HttpURLConnection) new URL(base, path).openConnection(Proxy.NO_PROXY);
        try {
            conn.setInstanceFollowRedirects(false);
            conn.setConnectTimeout(10000);
            conn.setReadTimeout(10000);
            conn.setRequestMethod(method);
            conn.setRequestProperty("Cookie", "coddy_mobile=" + cookie);
            if (body != null) {
                conn.setDoOutput(true);
                conn.setRequestProperty("Content-Type", "application/json");
                try (java.io.OutputStream out = conn.getOutputStream()) { out.write(bytes(body)); }
            }
            check(conn.getResponseCode() == 200);
            try (InputStream in = conn.getInputStream(); ByteArrayOutputStream out = new ByteArrayOutputStream()) {
                byte[] buffer = new byte[8192];
                for (int n; (n = in.read(buffer)) != -1;) out.write(buffer, 0, n);
                String value = new String(out.toByteArray(), StandardCharsets.UTF_8);
                check(!value.contains(MARKER));
                return value;
            }
        } finally { conn.disconnect(); }
    }

    private void put(String suffix) throws Exception {
        String value = MARKER + suffix;
        request("PUT", "coddy/config", "{\"providers\":[{\"name\":\"work\",\"type\":\"openai\",\"api_key\":\""
                + value + "\"}],\"httpserver\":{\"remotes\":[{\"name\":\"lab\",\"url\":\"https://lab.invalid\",\"token\":\""
                + value + "\"}]}}");
    }

    private void configured(boolean expected) throws Exception {
        JSONObject config = new JSONObject(request("GET", "coddy/config", null));
        check(config.getBoolean("host_credentials"));
        JSONObject provider = config.getJSONArray("providers").getJSONObject(0);
        check(provider.getString("name").equals("work"));
        check(provider.optBoolean("api_key_configured") == expected);
    }

    private void seedLegacy() throws Exception {
        checkpoint = "synthetic migration fixtures";
        String legacy = "# old " + MARKER + "\nproviders:\n  - name: work\n    type: openai\n    api_key: " + MARKER
                + "\nhttpserver:\n  remotes:\n    - name: box\n      url: https://box.invalid\n      token: " + MARKER + "\n";
        for (String name : new String[]{"config.yaml", "config.yaml.prev", "config.yaml.bak", "config.yaml.bak-123"}) {
            fixture("coddy/" + name, legacy);
        }
        fixture("project/a", "project");
        fixture("coddy/sessions/a/message", "chat");
    }

    private void fixture(String name, String content) throws Exception {
        Path path = root.resolve(name);
        Files.createDirectories(path.getParent());
        Files.write(path, bytes(content));
    }

    private Map<Path, byte[]> records() throws Exception {
        Map<Path, byte[]> records = new HashMap<>();
        try (Stream<Path> paths = Files.list(root.resolve("coddy/mobile-credentials"))) {
            for (Path path : (Iterable<Path>) paths::iterator) {
                if (!path.getFileName().toString().equals("check")) records.put(path, Files.readAllBytes(path));
            }
        }
        return records;
    }

    private void noPlaintext() throws Exception {
        try (Stream<Path> paths = Files.walk(root)) {
            for (Path path : (Iterable<Path>) paths::iterator) {
                if (Files.isRegularFile(path, LinkOption.NOFOLLOW_LINKS)) {
                    check(!new String(Files.readAllBytes(path), StandardCharsets.ISO_8859_1).contains(MARKER));
                }
            }
        }
    }

    private static byte[] bytes(String value) { return value.getBytes(StandardCharsets.UTF_8); }
    private static void check(boolean condition) { if (!condition) throw new AssertionError(); }
}
