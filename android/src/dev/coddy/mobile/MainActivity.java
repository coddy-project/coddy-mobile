package dev.coddy.mobile;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.Intent;
import android.content.res.Configuration;
import android.content.pm.PackageManager;
import java.io.InputStream;
import java.io.File;
import java.io.FileOutputStream;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.Message;
import android.os.SystemClock;
import android.view.DragAndDropPermissions;
import android.view.DragEvent;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.ViewParent;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowManager;
import android.webkit.CookieManager;
import android.webkit.GeolocationPermissions;
import android.webkit.JsPromptResult;
import android.webkit.PermissionRequest;
import android.webkit.ServiceWorkerClient;
import android.webkit.ServiceWorkerController;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;

import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class MainActivity extends Activity {
    private static final int BACKGROUND = Color.rgb(16, 16, 22);
    private static final int IMPORT_REQUEST = 100;
    private static final long MAX_IMPORT = 20L * 1024 * 1024;

    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private final ExecutorService worker = Executors.newSingleThreadExecutor();
    private volatile boolean activityDestroyed;
    private volatile String origin;
    private volatile String approvedRemote;
    private WebView webView;
    private boolean externalPromptShowing;
    private LinearLayout container;
    private LinearLayout importBar;
    private boolean visible;
    private boolean coreStarted;
    // Activity recreation must not change a running process's storage policy.
    private static volatile String processStorage;
    private static final ExecutorService lifecycle = Executors.newSingleThreadExecutor();
    private final String owner = java.util.UUID.randomUUID().toString();
    private boolean statusPending;
    private RemoteAttention.Source ownedRemote;
    private final Runnable statusPoll = new Runnable() {
        @Override public void run() {
            if (!visible || !coreStarted || activityDestroyed || statusPending) return;
            RemoteAttention.Source source = RemoteAttention.current();
            long generation = source.monitoring.idleGeneration();
            statusPending = true;
            worker.execute(() -> {
                TurnStatus status = null;
                try { status = TurnStatus.read(MainActivity.this, source); }
                catch (Exception unavailable) { /* Retry without acting on an invalid snapshot. */ }
                final TurnStatus snapshot = status;
                mainHandler.post(() -> applyStatus(source, generation, snapshot));
            });
        }
    };

    private void applyStatus(RemoteAttention.Source source, long generation, TurnStatus snapshot) {
        statusPending = false;
        if (!visible || activityDestroyed) return;
        if (source != RemoteAttention.current()) {
            mainHandler.post(statusPoll);
            return;
        }
        if (snapshot != null && generation == source.monitoring.idleGeneration()) {
            snapshot.updateLocalWidget(this);
            if (snapshot.active) {
                TurnOwnership.Lease lease = source.monitoring.request(SystemClock.elapsedRealtime(), snapshot.revision, generation);
                if (lease != null) {
                    try { startForegroundService(new Intent(this, TurnService.class)); }
                    catch (RuntimeException unavailable) { source.monitoring.release(lease); }
                }
            } else {
                source.monitoring.observeInactive();
            }
        }
        mainHandler.postDelayed(statusPoll, snapshot == null ? 5000 : 2000);
    }

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        configureWindow();
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission("android.permission.POST_NOTIFICATIONS") != PackageManager.PERMISSION_GRANTED)
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, 101);
        container = new LinearLayout(this);
        container.setOrientation(LinearLayout.VERTICAL);
        container.setBackgroundColor(BACKGROUND);
        container.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
            @Override
            public WindowInsets onApplyWindowInsets(View view, WindowInsets windowInsets) {
                if (Build.VERSION.SDK_INT >= 30) {
                    int types = WindowInsets.Type.systemBars()
                            | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime();
                    android.graphics.Insets insets = windowInsets.getInsets(types);
                    view.setPadding(insets.left, insets.top, insets.right, insets.bottom);
                    return WindowInsets.CONSUMED;
                }
                return windowInsets;
            }
        });
        setContentView(container);
        showMessage("Starting Coddy...");
        if (RuntimeConfig.smoke()) {
            startCore("demo", false);
        } else if (processStorage != null) {
            startCore(processStorage, false);
        } else if (StorageKey.remembered(this) || StorageKey.hasRecords(this)) {
            startCore("device", false);
        } else {
            chooseStorage();
        }
    }

    private void chooseStorage() {
        boolean upgrade = new File(getFilesDir(), "coddy").exists() && !getPreferences(MODE_PRIVATE).getBoolean("vault-web-v2", false);
        String message = useRussian()
                ? "Сохранить ключи провайдеров и данные входа с защитой Android Keystore или вводить их при каждом запуске?"
                : "Protect provider keys and sign-ins with Android Keystore, or enter them again after the app process exits?";
        if (upgrade) message += useRussian()
                ? "\n\nКлючи и токены из старых версий будут удалены. Отзовите их у провайдеров и на серверах. Проекты и чаты останутся."
                : "\n\nOld keys and tokens will be removed. Revoke them at the provider or server. Projects and chats stay on this device.";
        new AlertDialog.Builder(this).setTitle(useRussian() ? "Хранение ключей" : "Credential storage")
                .setMessage(message)
                .setPositiveButton(useRussian() ? "На устройстве" : "Save on device", (d, w) -> startCore("device", false))
                .setNegativeButton(useRussian() ? "Только на сеанс" : "Session only", (d, w) -> startCore("session", false))
                .setOnCancelListener(d -> finish()).show();
    }

    private void storageUnavailable() {
        mainHandler.post(() -> {
            if (activityDestroyed) return;
            boolean saved = StorageKey.hasRecords(this);
            new AlertDialog.Builder(this)
                    .setMessage(useRussian() ? "Не удалось открыть хранилище. Разблокируйте устройство и повторите попытку."
                            : "Could not open credential storage. Unlock the device and retry.")
                    .setPositiveButton(useRussian() ? "Повторить" : "Retry", (d, w) -> startCore("device", false))
                    .setNegativeButton(saved ? (useRussian() ? "Сбросить ключи" : "Reset credentials")
                            : (useRussian() ? "Выбрать режим" : "Choose storage"), (d, w) -> {
                        if (!saved) { chooseStorage(); return; }
                        new AlertDialog.Builder(this).setMessage(useRussian()
                                ? "Удалить сохранённые ключи, токены и данные входа? Введите их заново после сброса. Проекты и чаты останутся."
                                : "Delete saved keys, tokens and sign-ins? Enter them again after reset. Projects and chats stay on this device.")
                                .setPositiveButton(useRussian() ? "Сбросить" : "Reset", (a, b) -> startCore("device", true))
                                .setNeutralButton(useRussian() ? "Сбросить и открыть сеанс" : "Reset and use session", (a, b) -> startCore("session", true))
                                .setNegativeButton(android.R.string.cancel, (a, b) -> finish())
                                .setOnCancelListener(a -> finish()).show();
                    }).setOnCancelListener(d -> finish()).show();
        });
    }

    private void startCore(String choice, boolean reset) {
        lifecycle.execute(() -> {
            if (activityDestroyed) return;
            String storage = processStorage == null ? choice : processStorage;
            try {
                JSONObject start = new JSONObject().put("op", "start").put("owner", owner);
                if (RuntimeConfig.smoke()) start.put("demo", true).put("key", StorageKey.get(this));
                else {
                    boolean clear = reset && processStorage == null;
                    start.put("storage", storage).put("reset", clear);
                    if (processStorage == null) {
                        if (!getPreferences(MODE_PRIVATE).getBoolean("vault-web-v2", false)) {
                            LegacyWebStorage.clear(getDir("webview", MODE_PRIVATE).toPath());
                            if (!getPreferences(MODE_PRIVATE).edit().putBoolean("vault-web-v2", true).commit())
                                throw new java.io.IOException("Could not mark migration complete");
                        }
                        if ("device".equals(storage)) start.put("key", StorageKey.device(this, clear));
                        else if (clear || !StorageKey.hasRecords(this)) StorageKey.forget(this);
                    }
                }
                connectCore(start, storage);
            } catch (Exception failure) {
                storageUnavailable();
            }
        });
    }

    private void connectCore(JSONObject start, String storage) {
        try {
            byte[] root = RuntimeConfig.root(this).getAbsolutePath().getBytes(StandardCharsets.UTF_8);
            byte[] request = start.toString().getBytes(StandardCharsets.UTF_8);
            byte[] response;
            try { response = CoddyNative.call(root, request); }
            finally { java.util.Arrays.fill(request, (byte) 0); }
            if (response == null) {
                showError("Coddy did not return a startup response.");
                return;
            }
            JSONObject result = new JSONObject(new String(response, StandardCharsets.UTF_8));
            if (!result.isNull("error") && !result.optString("error", "").isEmpty()) {
                if (result.optBoolean("storageError")) storageUnavailable();
                else showError("Coddy could not start. Please restart the app.");
                return;
            }
            String url = result.getString("url");
            String token = result.getString("token");
            if (!url.matches("http://127\\.0\\.0\\.1:[0-9]{1,5}/")
                    || !token.matches("[0-9a-f]{64}")) {
                showError("Coddy returned invalid startup settings.");
                return;
            }
            Uri parsed = Uri.parse(url);
            if (parsed.getPort() < 1 || parsed.getPort() > 65535) {
                showError("Coddy returned an invalid local port.");
                return;
            }
            processStorage = storage;
            origin = url.substring(0, url.length() - 1);
            mainHandler.post(new Runnable() {
                @Override
                public void run() {
                    if (activityDestroyed) return;
                    coreStarted = true;
                    if (visible) { mainHandler.removeCallbacks(statusPoll); mainHandler.post(statusPoll); }
                    installCookieAndLoad(url, token);
                }
            });
        } catch (Throwable error) {
            showError("Could not start Coddy. Please restart the app.");
        }
    }

    private void installCookieAndLoad(final String url, String token) {
        CookieManager cookies = CookieManager.getInstance();
        cookies.setAcceptCookie(true);
        cookies.setCookie(url, "coddy_mobile=" + token + "; Path=/; HttpOnly; SameSite=Strict",
                new ValueCallback<Boolean>() {
                    @Override
                    public void onReceiveValue(Boolean accepted) {
                        if (activityDestroyed) return;
                        if (!Boolean.TRUE.equals(accepted)) {
                            showMessage("Could not establish the local Coddy session. Please restart the app.");
                            return;
                        }
                        CookieManager.getInstance().flush();
                        webView = new WebView(MainActivity.this);
                        configureWebView(webView);
                        container.removeAllViews();
                        importBar = createImportBar();
                        container.addView(importBar, ViewGroup.LayoutParams.MATCH_PARENT,
                                ViewGroup.LayoutParams.WRAP_CONTENT);
                        container.addView(webView, new LinearLayout.LayoutParams(
                                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1));
                        updateInputMode(getResources().getConfiguration());
                        webView.loadUrl(url + (useRussian() ? "?lang=ru" : "?lang=en"));
                    }
                });
    }

    @Override public void onConfigurationChanged(Configuration config) {
        super.onConfigurationChanged(config);
        if (webView != null) updateInputMode(config);
    }

    private void updateInputMode(Configuration config) {
        boolean desktop = getPackageManager().hasSystemFeature(PackageManager.FEATURE_PC)
                || config.touchscreen == Configuration.TOUCHSCREEN_NOTOUCH
                || (config.uiMode & Configuration.UI_MODE_TYPE_MASK) == Configuration.UI_MODE_TYPE_DESK
                || (config.keyboard == Configuration.KEYBOARD_QWERTY
                    && config.hardKeyboardHidden == Configuration.HARDKEYBOARDHIDDEN_NO
                    && (config.screenWidthDp >= 960 || isInMultiWindowMode()));
        importBar.setVisibility(desktop ? View.VISIBLE : View.GONE);
        // On desktop, keep WebView's text selection and context menu intact.
        webView.setOnLongClickListener(desktop ? null : v -> {
            new AlertDialog.Builder(this).setItems(new String[]{"Import project ZIP"},
                    (dialog, which) -> pickZip()).setNegativeButton("Cancel", null).show();
            return true;
        });
    }

    private boolean useRussian() {
        return "ru".equals(getResources().getConfiguration().getLocales().get(0).getLanguage());
    }

    private LinearLayout createImportBar() {
        LinearLayout bar = new LinearLayout(this);
        bar.setGravity(Gravity.CENTER_VERTICAL);
        Button open = new Button(this, null, android.R.attr.borderlessButtonStyle);
        open.setAllCaps(false);
        open.setTextColor(Color.rgb(255, 186, 131));
        open.setText(useRussian() ? "Импорт ZIP    Ctrl+O" : "Import ZIP    Ctrl+O");
        open.setOnClickListener(v -> pickZip());
        bar.addView(open);
        TextView hint = new TextView(this);
        hint.setText(useRussian() ? "Перетащите ZIP на эту панель" : "Drop a ZIP file here");
        hint.setSingleLine();
        hint.setTextColor(Color.rgb(187, 188, 214));
        bar.addView(hint);
        bar.setOnDragListener(this::handleZipDrag);
        return bar;
    }

    @Override public boolean dispatchKeyEvent(KeyEvent event) {
        if (webView != null && event.getKeyCode() == KeyEvent.KEYCODE_O
                && event.hasModifiers(KeyEvent.META_CTRL_ON)) {
            if (event.getAction() == KeyEvent.ACTION_DOWN && event.getRepeatCount() == 0) pickZip();
            return true;
        }
        return super.dispatchKeyEvent(event);
    }

    private void pickZip() {
        Intent picker = new Intent(Intent.ACTION_OPEN_DOCUMENT).setType("application/zip")
                .addCategory(Intent.CATEGORY_OPENABLE);
        try {
            startActivityForResult(picker, IMPORT_REQUEST);
        } catch (ActivityNotFoundException e) {
            importMessage(useRussian() ? "Нет приложения для выбора файлов" : "No file picker available.");
        }
    }

    private boolean handleZipDrag(View bar, DragEvent event) {
        switch (event.getAction()) {
            case DragEvent.ACTION_DRAG_STARTED:
                return event.getClipDescription() != null
                        && (event.getClipDescription().hasMimeType("application/zip")
                        || event.getClipDescription().hasMimeType("application/x-zip-compressed"));
            case DragEvent.ACTION_DRAG_ENTERED:
                bar.setBackgroundColor(Color.DKGRAY);
                break;
            case DragEvent.ACTION_DRAG_EXITED:
            case DragEvent.ACTION_DRAG_ENDED:
                bar.setBackgroundColor(Color.TRANSPARENT);
                break;
            case DragEvent.ACTION_DROP:
                ClipData clip = event.getClipData();
                Uri uri = clip != null && clip.getItemCount() == 1 ? clip.getItemAt(0).getUri() : null;
                if (uri == null || !"content".equals(uri.getScheme())) {
                    importMessage(useRussian() ? "Перетащите один ZIP-архив" : "Drop one ZIP file at a time.");
                    return false;
                }
                DragAndDropPermissions grant = requestDragAndDropPermissions(event);
                if (grant == null) {
                    importMessage(useRussian() ? "Нет доступа к архиву. Выберите его через Ctrl+O."
                            : "Cannot read the archive. Select it with Ctrl+O.");
                    return false;
                }
                importZip(uri, grant);
                break;
        }
        return true;
    }

    private void configureWindow() {
        Window window = getWindow();
        window.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE);
        window.setStatusBarColor(BACKGROUND);
        window.setNavigationBarColor(BACKGROUND);
        if (Build.VERSION.SDK_INT >= 30) window.setDecorFitsSystemWindows(false);
    }

    private boolean isAllowed(Uri url) {
        if (url == null || origin == null) return false;
        Uri trusted = Uri.parse(origin);
        return "http".equals(url.getScheme())
                && "127.0.0.1".equals(url.getHost())
                && url.getPort() == trusted.getPort()
                && url.getUserInfo() == null;
    }

    private boolean allowResource(WebResourceRequest request) {
        Uri url = request.getUrl();
        if (isAllowed(url)) return true;
        if (!RuntimeConfig.smoke()) return false;
        String server = approvedRemote;
        return RemotePolicy.fromApp(origin, request.getRequestHeaders().get("Origin"), server)
                && !request.getRequestHeaders().containsKey("Cookie")
                && RemotePolicy.allows(server, url.toString(), request.isForMainFrame());
    }

    private void setAttentionSource(String server, String token) {
        RemoteAttention.Source previous = RemoteAttention.current();
        RemoteAttention.Source source = server != null && !RuntimeConfig.smoke()
                ? RemoteAttention.managed(server, token) : RemoteAttention.select(server, token);
        ownedRemote = server == null ? null : source;
        if (previous != source) {
            TurnService.cancelAlert(this);
            stopService(new Intent(this, TurnService.class));
            mainHandler.removeCallbacks(statusPoll);
            if (visible && !activityDestroyed && !statusPending) mainHandler.post(statusPoll);
        }
    }

    private void vaultPrompt(String value, JsPromptResult result) {
        if (value == null || value.length() > 9000) { result.cancel(); return; }
        try {
            JSONObject data = new JSONObject(value);
            String op = data.getString("op");
            if ("list".equals(op) || "disconnect".equals(op)) {
                runRemote(op, "", "", "", "", false, result);
                return;
            }
            String server = data.getString("origin");
            if (!RemotePolicy.valid(server) || ("connect".equals(op) && server.equals(origin))) {
                result.cancel();
                importMessage(useRussian() ? "Укажите HTTPS-адрес без пути или SSH-туннель http://127.0.0.1:порт."
                        : "Enter an HTTPS origin or an SSH tunnel at http://127.0.0.1:port.");
                return;
            }
            AlertDialog.Builder dialog = new AlertDialog.Builder(this)
                    .setNegativeButton(android.R.string.cancel, (d, w) -> result.cancel())
                    .setOnCancelListener(d -> result.cancel());
            if ("forget".equals(op)) {
                dialog.setTitle(useRussian() ? "Забыть сервер?" : "Forget server?")
                        .setMessage(server + "\n\n" + (useRussian()
                                ? "Приложение удалит подключение и остановит проверки этого сервера. Чтобы отозвать токен, удалите его на самом сервере."
                                : "Remove this connection and stop monitoring it. To revoke the token, delete it on the server too."))
                        .setPositiveButton(useRussian() ? "Забыть" : "Forget", (d, w) -> runRemote("forget", server, "", "", "", false, result)).show();
                return;
            }
            if (!"connect".equals(op)) { result.cancel(); return; }
            String name = data.optString("name"), token = data.optString("token"), route = data.optString("route");
            if (!route.isEmpty() && server.equals(approvedRemote) && token.isEmpty()) {
                runRemote("connect", server, name, token, route, false, result);
                return;
            }
            dialog.setTitle(useRussian() ? "Подключиться к серверу?" : "Connect to server?")
                    .setMessage(server + "\n\n" + (useRussian() ? "Сервер получит токен, сообщения и вложения."
                            : "This server will receive your token, messages and attachments."));
            if (route.isEmpty() && "device".equals(processStorage)) {
                dialog.setNeutralButton(useRussian() ? "Запомнить" : "Remember", (d, w) ->
                        runRemote("connect", server, name, token, route, true, result));
            }
            String label = route.isEmpty() ? (useRussian() ? "На сеанс" : "Session only")
                    : (useRussian() ? "Подключиться" : "Connect");
            dialog.setPositiveButton(label, (d, w) -> runRemote("connect", server, name, token, route, false, result)).show();
        } catch (Exception invalid) {
            result.cancel();
        }
    }

    private void runRemote(String action, String server, String name, String token, String route,
                           boolean remember, JsPromptResult result) {
        if ("disconnect".equals(action) || ("forget".equals(action) && server.equals(approvedRemote))) {
            approvedRemote = null;
            setAttentionSource(null, null);
        }
        lifecycle.execute(() -> {
            if (activityDestroyed) return;
            try {
                String answer = RemoteVault.call(this, owner, action, server, name, token, route, remember);
                mainHandler.post(() -> {
                    if (activityDestroyed) { result.cancel(); return; }
                    if ("connect".equals(action)) {
                        if (!answer.matches("/coddy/remotes/[0-9a-f]{64}")) { result.cancel(); return; }
                        approvedRemote = server;
                        setAttentionSource(server, answer);
                    }
                    result.confirm("disconnect".equals(action) || "forget".equals(action) ? "ok" : answer);
                });
            } catch (Exception unavailable) {
                mainHandler.post(() -> {
                    if ("forget".equals(action)) result.confirm("incomplete");
                    else result.cancel();
                    if (!activityDestroyed) importMessage(useRussian() ? "Не удалось обновить подключение. Проверьте хранилище и токен."
                            : "Could not update this connection. Check storage and the server token.");
                });
            }
        });
    }

    private void configureWebView(WebView view) {
        view.getSettings().setUserAgentString(view.getSettings().getUserAgentString() + " CoddyAndroid/1 CoddyAttention/1"
                + (RuntimeConfig.smoke() ? "" : " CoddyVault/1"));
        WebSettings settings = view.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setAllowFileAccessFromFileURLs(false);
        settings.setAllowUniversalAccessFromFileURLs(false);
        settings.setGeolocationEnabled(false);
        settings.setJavaScriptCanOpenWindowsAutomatically(true);
        settings.setSupportMultipleWindows(true);
        settings.setMediaPlaybackRequiresUserGesture(true);
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        view.setBackgroundColor(BACKGROUND);
        view.setVerticalScrollBarEnabled(false);
        view.setHorizontalScrollBarEnabled(false);
        WebView.setWebContentsDebuggingEnabled(false);
        CookieManager.getInstance().setAcceptThirdPartyCookies(view, false);
        ServiceWorkerController.getInstance().setServiceWorkerClient(new ServiceWorkerClient() {
            @Override
            public WebResourceResponse shouldInterceptRequest(WebResourceRequest request) {
                return allowResource(request) ? null : forbiddenResponse();
            }
        });
        view.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                if (IssuePolicy.PATH.equals(request.getUrl().getPath())) {
                    String current = view.getUrl();
                    if (current != null && isAllowed(Uri.parse(current)) && !request.isRedirect()
                            && IssuePolicy.opens(origin, request.getUrl().toString(), request.isForMainFrame(),
                                    request.hasGesture(), request.getMethod())) {
                        Class<?> target = Build.VERSION.SDK_INT >= 28 ? IssueActivity.class : IssueActivity.Legacy.class;
                        startActivity(new Intent(MainActivity.this, target));
                    }
                    return true;
                }
                if (isAllowed(request.getUrl())) return false;
                String current = view.getUrl();
                if (current != null && isAllowed(Uri.parse(current))
                        && ExternalLinkPolicy.allows(request.getUrl().toString(), request.isForMainFrame(), request.getMethod())) {
                    openExternal(request.getUrl().toString(), request.hasGesture() && !request.isRedirect());
                }
                return true;
            }

            @Override
            public boolean shouldOverrideUrlLoading(WebView view, String url) {
                return !isAllowed(Uri.parse(url));
            }

            @Override
            public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
                return allowResource(request) ? null : forbiddenResponse();
            }

            @Override
            public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
                if (request.isForMainFrame()) {
                    showMessage("Could not load Coddy. Please restart the app.");
                }
            }
        });
        view.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onJsPrompt(WebView source, String url, String message, String value, JsPromptResult result) {
                if (!"coddy:vault".equals(message)) return false;
                String current = source.getUrl();
                if (RuntimeConfig.smoke() || activityDestroyed || source != webView || url == null || !isAllowed(Uri.parse(url))
                        || current == null || !isAllowed(Uri.parse(current))) result.cancel();
                else vaultPrompt(value, result);
                return true;
            }

            @Override
            public boolean onCreateWindow(WebView source, boolean dialog, final boolean gesture, Message result) {
                String current = source.getUrl();
                if (current == null || !isAllowed(Uri.parse(current))) return false;
                final WebView popup = new WebView(MainActivity.this);
                popup.getSettings().setJavaScriptEnabled(false);
                popup.getSettings().setBlockNetworkLoads(true);
                final Runnable closePopup = new Runnable() {
                    private boolean closed;
                    @Override public void run() {
                        if (!closed) {
                            closed = true;
                            popup.destroy();
                        }
                    }
                };
                mainHandler.postDelayed(closePopup, 15000);
                popup.setWebViewClient(new WebViewClient() {
                    private boolean handled;

                    @Override
                    public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                        if (!handled && ExternalLinkPolicy.allows(request.getUrl().toString(), request.isForMainFrame(), request.getMethod())) {
                            handled = true;
                            openExternal(request.getUrl().toString(), gesture);
                        }
                        mainHandler.post(closePopup);
                        return true;
                    }

                    @Override
                    public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
                        return forbiddenResponse();
                    }
                });
                WebView.WebViewTransport transport = (WebView.WebViewTransport) result.obj;
                transport.setWebView(popup);
                result.sendToTarget();
                return true;
            }

            @Override
            public void onGeolocationPermissionsShowPrompt(String origin, GeolocationPermissions.Callback callback) {
                callback.invoke(origin, false, false);
            }
            @Override
            public void onPermissionRequest(PermissionRequest request) { request.deny(); }
            @Override
            public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> callback,
                                             WebChromeClient.FileChooserParams params) {
                callback.onReceiveValue(null);
                return true;
            }
        });
        view.setDownloadListener(new android.webkit.DownloadListener() {
            @Override
            public void onDownloadStart(String url, String agent, String disposition, String type, long length) {
                // No download destination is exposed by the demo profile.
            }
        });
    }

    private void openExternal(final String url, boolean gesture) {
        if (activityDestroyed) return;
        if (ExternalLinkPolicy.confirmationRequired(gesture)) {
            if (externalPromptShowing) return;
            externalPromptShowing = true;
            AlertDialog confirmation = new AlertDialog.Builder(this)
                    .setMessage("Open this link in your browser?\n\n" + url)
                    .setNegativeButton(android.R.string.cancel, null)
                    .setPositiveButton("Open", (dialog, which) -> launchExternal(url))
                    .create();
            confirmation.setOnDismissListener(dialog -> externalPromptShowing = false);
            confirmation.show();
        } else {
            launchExternal(url);
        }
    }

    private void launchExternal(String url) {
        try {
            Intent intent = new Intent(Intent.ACTION_VIEW, Uri.parse(url));
            intent.addCategory(Intent.CATEGORY_BROWSABLE);
            intent.setSelector(Intent.makeMainSelectorActivity(Intent.ACTION_MAIN, Intent.CATEGORY_APP_BROWSER));
            startActivity(intent);
        } catch (ActivityNotFoundException unavailable) {
            new AlertDialog.Builder(this).setMessage("No browser is available to open this link.")
                    .setPositiveButton(android.R.string.ok, null).show();
        }
    }

    private static WebResourceResponse forbiddenResponse() {
        return new WebResourceResponse("text/plain", "UTF-8", 403, "Forbidden",
                Collections.<String, String>emptyMap(), new ByteArrayInputStream(new byte[0]));
    }

    private void showError(final String message) {
        mainHandler.post(new Runnable() {
            @Override
            public void run() {
                if (!activityDestroyed) showMessage(message);
            }
        });
    }

    private void showMessage(String message) {
        container.removeAllViews();
        TextView text = new TextView(this);
        text.setTextColor(Color.WHITE);
        text.setTextSize(16);
        text.setPadding(32, 32, 32, 32);
        text.setText(message);
        container.addView(text);
    }

    @Override protected void onResume() {
        super.onResume();
        visible = true;
        if (coreStarted) { mainHandler.removeCallbacks(statusPoll); mainHandler.post(statusPoll); }
    }

    @Override protected void onPause() {
        visible = false;
        mainHandler.removeCallbacks(statusPoll);
        super.onPause();
    }

    @Override protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode != IMPORT_REQUEST || resultCode != RESULT_OK || data == null || data.getData() == null) return;
        importZip(data.getData(), null);
    }

    private void importMessage(String message) {
        if (!activityDestroyed) new AlertDialog.Builder(this).setMessage(message).setPositiveButton("OK", null).show();
    }

    private void importZip(Uri uri, DragAndDropPermissions grant) {
        worker.execute(() -> {
            File file = null;
            String message;
            try {
                File root = RuntimeConfig.root(this);
                file = new File(root, "import.zip");
                try (InputStream input = getContentResolver().openInputStream(uri); FileOutputStream output = new FileOutputStream(file)) {
                    if (input == null) throw new java.io.IOException("Cannot open ZIP");
                    byte[] buffer = new byte[8192];
                    long total = 0;
                    int count;
                    while ((count = input.read(buffer)) != -1) {
                        total += count;
                        if (total > MAX_IMPORT) throw new java.io.IOException("ZIP exceeds 20 MiB");
                        output.write(buffer, 0, count);
                    }
                }
                byte[] result = CoddyNative.call(root.getAbsolutePath().getBytes(StandardCharsets.UTF_8), "{\"op\":\"import\"}".getBytes(StandardCharsets.UTF_8));
                JSONObject json = new JSONObject(new String(result, StandardCharsets.UTF_8));
                if (json.has("error")) throw new java.io.IOException(json.getString("error"));
                String folder = json.getString("folder");
                if (!folder.matches("import-[A-Za-z0-9._-]+")) throw new java.io.IOException("Invalid import response");
                message = "Imported to project/" + folder;
            } catch (Exception e) { message = "Import failed: " + (e.getMessage() == null ? "unknown error" : e.getMessage()); }
            finally {
                if (grant != null) grant.release();
                if (file != null && file.exists() && !file.delete()) file.deleteOnExit();
            }
            final String result = message;
            mainHandler.post(() -> importMessage(result));
        });
    }

    @Override
    protected void onDestroy() {
        activityDestroyed = true;
        mainHandler.removeCallbacks(statusPoll);
        if (ownedRemote != null && ownedRemote == RemoteAttention.current()) setAttentionSource(null, null);
        if (!RuntimeConfig.smoke()) lifecycle.execute(() -> {
            try { RemoteVault.call(this, owner, "detach", "", "", "", "", false); }
            catch (Exception unavailable) { android.util.Log.w("Coddy", "Could not detach the closed activity"); }
        });
        worker.shutdown();
        WebView view = webView;
        webView = null;
        if (view != null) {
            view.stopLoading();
            ViewParent parent = view.getParent();
            if (parent instanceof ViewGroup) ((ViewGroup) parent).removeView(view);
            view.destroy();
        }
        super.onDestroy();
    }
}
