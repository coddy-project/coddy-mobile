package dev.coddy.mobile;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.Intent;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.content.res.Configuration;
import android.database.Cursor;
import java.io.InputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.OutputStream;
import android.provider.OpenableColumns;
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
import android.webkit.RenderProcessGoneDetail;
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
import android.widget.ScrollView;
import android.widget.TextView;
import android.window.OnBackInvokedDispatcher;

import org.json.JSONException;
import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class MainActivity extends Activity {
    private static final int BACKGROUND = Color.rgb(16, 16, 22);
    private static final int IMPORT_REQUEST = 100;
    private static final int ZIP_INPUT_REQUEST = 101;
    private ValueCallback<Uri[]> zipInput;
    private static final int SAVE_ZIP_REQUEST = 102;
    private ArchiveSave pendingSave;

    private static final class ArchiveSave {
        final String id;
        final File path;
        volatile boolean cancelled;
        boolean copying;
        ArchiveSave(String id, File path) { this.id = id; this.path = path; }
    }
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
    private boolean starting;
    private View statusView;
    private boolean pageCommitted;
    private boolean pageFailed;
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
        if (Build.VERSION.SDK_INT >= 33)
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                    OnBackInvokedDispatcher.PRIORITY_DEFAULT, this::leaveActivity);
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
        showStarting();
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
        String message = getString(R.string.storage_message);
        if (upgrade) message += "\n\n" + getString(R.string.storage_upgrade);
        showChoice(R.string.storage_title, message, this::finish,
                new Choice(R.string.session_only, () -> startCore("session", false)),
                new Choice(R.string.save_on_device, () -> startCore("device", false)),
                new Choice(android.R.string.cancel, this::finish));
    }

    private void storageUnavailable(String storage) {
        mainHandler.post(() -> {
            if (activityDestroyed || isFinishing()) return;
            Choice alternative = null;
            if (!RuntimeConfig.smoke() && processStorage == null) {
                alternative = StorageKey.hasRecords(this)
                        ? new Choice(R.string.storage_reset_credentials, this::confirmStorageReset)
                        : new Choice(R.string.storage_choose, this::chooseStorage);
            }
            showRecovery(AndroidRecovery.Code.STORAGE, R.string.recovery_storage,
                    () -> startCore(storage, false), alternative);
        });
    }

    private void confirmStorageReset() {
        showChoice(R.string.storage_reset_credentials, getString(R.string.storage_reset_message), null,
                new Choice(R.string.storage_reset, () -> startCore("device", true)),
                new Choice(R.string.storage_reset_session, () -> startCore("session", true)),
                new Choice(android.R.string.cancel, null));
    }

    private void startCore(String choice, boolean reset) {
        if (starting || activityDestroyed || isFinishing()) return;
        starting = true;
        showStarting();
        lifecycle.execute(() -> {
            if (activityDestroyed) return;
            String storage = processStorage == null ? choice : processStorage;
            JSONObject start;
            try {
                start = new JSONObject().put("op", "start").put("owner", owner);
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
            } catch (Exception failure) {
                storageUnavailable(storage);
                return;
            }
            connectCore(start, storage);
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
                coreFailure(AndroidRecovery.Code.CORE_REPLY, storage);
                return;
            }
            JSONObject result;
            try { result = new JSONObject(new String(response, StandardCharsets.UTF_8)); }
            finally { java.util.Arrays.fill(response, (byte) 0); }
            if (!result.isNull("error") && !result.optString("error", "").isEmpty()) {
                if (result.optBoolean("storageError")) storageUnavailable(storage);
                else coreFailure(AndroidRecovery.Code.CORE_START, storage);
                return;
            }
            String url = result.getString("url");
            String token = result.getString("token");
            if (!url.matches("http://127\\.0\\.0\\.1:[0-9]{1,5}/")
                    || !token.matches("[0-9a-f]{64}")) {
                coreFailure(AndroidRecovery.Code.CORE_REPLY, storage);
                return;
            }
            int port = Uri.parse(url).getPort();
            if (port < 1 || port > 65535) {
                coreFailure(AndroidRecovery.Code.CORE_REPLY, storage);
                return;
            }
            processStorage = storage;
            origin = url.substring(0, url.length() - 1);
            mainHandler.post(() -> {
                if (activityDestroyed || isFinishing()) return;
                starting = false;
                coreStarted = true;
                if (visible) { mainHandler.removeCallbacks(statusPoll); mainHandler.post(statusPoll); }
                installCookieAndLoad(url, token);
            });
        } catch (JSONException invalid) {
            coreFailure(AndroidRecovery.Code.CORE_REPLY, storage);
        } catch (Exception | LinkageError unavailable) {
            coreFailure(AndroidRecovery.Code.CORE_START, storage);
        }
    }

    private void coreFailure(AndroidRecovery.Code code, String storage) {
        mainHandler.post(() -> {
            if (activityDestroyed || isFinishing()) return;
            showRecovery(code, R.string.recovery_core, () -> startCore(storage, false), null);
        });
    }

    private void installCookieAndLoad(String url, String token) {
        Runnable retry = () -> {
            showStarting();
            installCookieAndLoad(url, token);
        };
        try {
            CookieManager cookies = CookieManager.getInstance();
            cookies.setAcceptCookie(true);
            cookies.setCookie(url, "coddy_mobile=" + token + "; Path=/; HttpOnly; SameSite=Strict", accepted -> {
                if (activityDestroyed || isFinishing()) return;
                if (!Boolean.TRUE.equals(accepted)) {
                    showRecovery(AndroidRecovery.Code.WEBVIEW_SESSION, R.string.recovery_session, retry, null);
                    return;
                }
                try { cookies.flush(); }
                catch (RuntimeException unavailable) {
                    showRecovery(AndroidRecovery.Code.WEBVIEW_SESSION, R.string.recovery_session, retry, null);
                    return;
                }
                openWebView(initialPage());
            });
        } catch (RuntimeException | LinkageError unavailable) {
            showRecovery(AndroidRecovery.Code.WEBVIEW_INIT, R.string.recovery_webview, retry, null);
        }
    }

    private void openWebView(String page) {
        try {
            webView = new WebView(this);
            configureWebView(webView);
            importBar = createImportBar();
            container.addView(importBar, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            container.addView(webView, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1));
            loadPage(page);
        } catch (RuntimeException | LinkageError unavailable) {
            releaseWebView(false);
            showRecovery(AndroidRecovery.Code.WEBVIEW_INIT, R.string.recovery_webview, () -> openWebView(page), null);
        }
    }

    private void loadPage(String page) {
        clearStatus();
        pageFailed = false;
        webView.setVisibility(View.VISIBLE);
        updateInputMode(getResources().getConfiguration());
        webView.loadUrl(page);
    }

    private void maybeAskNotifications() {
        if (Build.VERSION.SDK_INT < 33 || !visible
                || checkSelfPermission("android.permission.POST_NOTIFICATIONS") == PackageManager.PERMISSION_GRANTED
                || getPreferences(MODE_PRIVATE).getBoolean("notifications-requested", false)) return;
        getPreferences(MODE_PRIVATE).edit().putBoolean("notifications-requested", true).apply();
        requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, 101);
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
        importBar.setVisibility(statusView == null ? View.VISIBLE : View.GONE);
        importBar.getChildAt(1).setVisibility(desktop ? View.VISIBLE : View.GONE);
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
        open.setText(R.string.import_action);
        open.setOnClickListener(v -> pickZip());
        bar.addView(open);
        TextView hint = new TextView(this);
        hint.setText(R.string.import_drop_here);
        hint.setSingleLine();
        hint.setTextColor(Color.rgb(187, 188, 214));
        bar.addView(hint, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1));
        bar.setOnDragListener(this::handleZipDrag);
        return bar;
    }

    @Override public boolean dispatchKeyEvent(KeyEvent event) {
        if (webView != null && statusView == null && event.getKeyCode() == KeyEvent.KEYCODE_O
                && event.hasModifiers(KeyEvent.META_CTRL_ON)) {
            if (event.getAction() == KeyEvent.ACTION_DOWN && event.getRepeatCount() == 0) pickZip();
            return true;
        }
        return super.dispatchKeyEvent(event);
    }

    private void pickZip() {
        if (!RuntimeConfig.smoke()) {
            if (hasTrustedPage()) {
                webView.evaluateJavascript("window.dispatchEvent(new CustomEvent('coddy:import-zip',{cancelable:true}))", handled -> {
                    if ("true".equals(handled) && hasTrustedPage()) showNotice(R.string.import_update);
                });
            }
            return;
        }
        Intent picker = zipPicker();
        try {
            startActivityForResult(picker, IMPORT_REQUEST);
        } catch (ActivityNotFoundException e) {
            showNotice(R.string.import_no_picker);
        }
    }

    private static Intent zipPicker() {
        return new Intent(Intent.ACTION_OPEN_DOCUMENT).setType("application/*")
                .putExtra(Intent.EXTRA_MIME_TYPES, new String[]{ZipPickerPolicy.ZIP, ZipPickerPolicy.ZIP_COMPRESSED, "application/octet-stream"})
                .addCategory(Intent.CATEGORY_OPENABLE);
    }

    private void completeZipInput(Uri uri) {
        ValueCallback<Uri[]> callback = zipInput;
        zipInput = null;
        if (callback != null) callback.onReceiveValue(uri == null ? null : new Uri[]{uri});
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
                    showNotice(R.string.import_one_zip);
                    return false;
                }
                DragAndDropPermissions grant = requestDragAndDropPermissions(event);
                if (grant == null) {
                    showNotice(R.string.import_no_access);
                    return false;
                }
                if (RuntimeConfig.smoke()) importZip(uri, grant);
                else dispatchDroppedZip(uri, grant);
                break;
        }
        return true;
    }

    private String zipFilename(Uri uri) {
        try (Cursor cursor = getContentResolver().query(uri, new String[]{OpenableColumns.DISPLAY_NAME}, null, null, null)) {
            if (cursor != null && cursor.moveToFirst()) {
                String name = cursor.getString(0);
                return ZipPickerPolicy.isZipFilename(name) ? name : null;
            }
        } catch (RuntimeException unavailable) {
            android.util.Log.w("Coddy", "Document provider did not return a ZIP name");
        }
        return null;
    }

    private File archiveDirectory() throws java.io.IOException {
        return new File(RuntimeConfig.root(this), "archive-transfer");
    }

    private boolean hasTrustedPage() {
        String page = webView == null ? null : webView.getUrl();
        return page != null && statusView == null && !pageFailed && isAllowed(Uri.parse(page));
    }

    private void dispatchDroppedZip(Uri uri, DragAndDropPermissions grant) {
        String id = java.util.UUID.randomUUID().toString().replace("-", "");
        final File directory;
        try { directory = archiveDirectory(); }
        catch (java.io.IOException unavailable) {
            grant.release();
            showNotice(R.string.import_failed);
            return;
        }
        File archive = new File(directory, id + ".drop");
        worker.execute(() -> {
            boolean complete = false;
            try {
                String name = zipFilename(uri);
                if (!directory.isDirectory() && !directory.mkdirs()) throw new java.io.IOException("No staging directory");
                try (InputStream input = getContentResolver().openInputStream(uri);
                     OutputStream output = new FileOutputStream(archive)) {
                    if (input == null) throw new java.io.IOException("Cannot open ZIP");
                    byte[] buffer = new byte[8192];
                    long size = 0;
                    for (int count; (count = input.read(buffer)) != -1; ) {
                        size += count;
                        if (size > MAX_IMPORT) throw new java.io.IOException("ZIP exceeds 20 MiB");
                        output.write(buffer, 0, count);
                    }
                }
                complete = true;
                mainHandler.post(() -> {
                    if (hasTrustedPage()) {
                        webView.evaluateJavascript("window.dispatchEvent(new CustomEvent('coddy:import-zip-file', {detail:"
                                + "{id:" + JSONObject.quote(id) + ",filename:" + JSONObject.quote(name == null ? "import.zip" : name)
                                + "}}))", null);
                        mainHandler.postDelayed(() -> deleteArchive(archive), 60_000);
                    } else deleteArchive(archive);
                });
            } catch (Exception failure) {
                mainHandler.post(() -> showNotice(R.string.import_drop_failed));
            } finally {
                grant.release();
                if (!complete) deleteArchive(archive);
            }
        });
    }

    private static void deleteArchive(File file) {
        if (!file.delete() && file.exists()) android.util.Log.w("Coddy", "Could not delete archive staging file");
    }

    private void archivePrompt(String operation, String value, JsPromptResult result) {
        if ("coddy:archive-cancel".equals(operation)) {
            ArchiveSave save = pendingSave;
            if (save != null && save.id.equals(value)) cancelArchiveSave();
            result.confirm("ok");
            return;
        }
        if (!visible || pendingSave != null || value == null || value.length() > 1024) { result.cancel(); return; }
        try {
            JSONObject request = new JSONObject(value);
            String id = request.getString("id");
            String filename = request.getString("filename");
            if (!id.matches("[a-f0-9]{32}") || !ZipPickerPolicy.isZipFilename(filename)) { result.cancel(); return; }
            File ready = new File(archiveDirectory(), id + ".ready");
            File claimed = new File(archiveDirectory(), id + ".saving");
            if (!ready.renameTo(claimed)) { result.cancel(); return; }
            pendingSave = new ArchiveSave(id, claimed);
            Intent picker = new Intent(Intent.ACTION_CREATE_DOCUMENT).setType(ZipPickerPolicy.ZIP)
                    .addCategory(Intent.CATEGORY_OPENABLE).putExtra(Intent.EXTRA_TITLE, filename);
            try {
                startActivityForResult(picker, SAVE_ZIP_REQUEST);
                result.confirm("queued");
            } catch (RuntimeException unavailable) {
                pendingSave = null;
                deleteArchive(claimed);
                result.cancel();
            }
        } catch (org.json.JSONException | java.io.IOException invalid) { result.cancel(); }
    }

    private void cancelArchiveSave() {
        ArchiveSave save = pendingSave;
        if (save == null) return;
        synchronized (save) { save.cancelled = true; }
        if (!save.copying) {
            finishActivity(SAVE_ZIP_REQUEST);
            if (webView == null) finishArchiveSave(save, "cancelled");
        }
    }

    private void finishArchiveSave(ArchiveSave save, String status) {
        deleteArchive(save.path);
        if (pendingSave != save) return;
        pendingSave = null;
        if (!activityDestroyed && hasTrustedPage()) {
            webView.evaluateJavascript("window.dispatchEvent(new CustomEvent('coddy:archive-save-result',{detail:{id:"
                    + JSONObject.quote(save.id) + ",status:" + JSONObject.quote(status) + "}}))", null);
        }
    }

    private void saveArchiveResult(int result, Intent data) {
        ArchiveSave save = pendingSave;
        if (save == null || save.copying) return;
        if (save.cancelled) { finishArchiveSave(save, "cancelled"); return; }
        Uri uri = result == RESULT_OK && data != null ? data.getData() : null;
        if (uri == null) { finishArchiveSave(save, "cancelled"); return; }
        if (!"content".equals(uri.getScheme()) || checkUriPermission(uri, android.os.Process.myPid(), android.os.Process.myUid(),
                Intent.FLAG_GRANT_WRITE_URI_PERMISSION) != PackageManager.PERMISSION_GRANTED) {
            finishArchiveSave(save, "failed"); return;
        }
        save.copying = true;
        worker.execute(() -> {
            String status = "failed";
            try (InputStream input = new FileInputStream(save.path)) {
                OutputStream destination;
                synchronized (save) {
                    destination = save.cancelled ? null : getContentResolver().openOutputStream(uri, "wt");
                }
                if (destination == null && !save.cancelled) throw new java.io.IOException("Cannot write ZIP");
                if (destination != null) try (OutputStream output = destination) {
                    byte[] buffer = new byte[64 * 1024];
                    for (int n; !save.cancelled && (n = input.read(buffer)) != -1; ) output.write(buffer, 0, n);
                }
                status = save.cancelled ? "cancelled" : "saved";
            } catch (Exception failure) { status = save.cancelled ? "cancelled" : "failed"; }
            String outcome = status;
            mainHandler.post(() -> finishArchiveSave(save, outcome));
        });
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
                showNotice(R.string.remote_invalid);
                return;
            }
            if ("forget".equals(op)) {
                showChoice(R.string.remote_forget, server + "\n\n" + getString(R.string.remote_forget_message), result::cancel,
                        new Choice(R.string.remote_forget_action, () -> runRemote("forget", server, "", "", "", false, result)),
                        new Choice(android.R.string.cancel, result::cancel));
                return;
            }
            if (!"connect".equals(op)) { result.cancel(); return; }
            String name = data.optString("name"), token = data.optString("token"), route = data.optString("route");
            if (!route.isEmpty() && server.equals(approvedRemote) && token.isEmpty()) {
                runRemote("connect", server, name, token, route, false, result);
                return;
            }
            Choice connect = new Choice(route.isEmpty() ? R.string.session_only : R.string.remote_connect_action,
                    () -> runRemote("connect", server, name, token, route, false, result));
            Choice remember = route.isEmpty() && "device".equals(processStorage)
                    ? new Choice(R.string.remote_remember, () -> runRemote("connect", server, name, token, route, true, result))
                    : null;
            showChoice(R.string.remote_connect, server + "\n\n" + getString(R.string.remote_connect_message),
                    result::cancel, connect, remember, new Choice(android.R.string.cancel, result::cancel));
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
                    showNotice(R.string.remote_failed);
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
            public void onPageCommitVisible(WebView view, String url) {
                if (view == webView && !pageFailed && isAllowed(Uri.parse(url))) {
                    pageCommitted = true;
                    maybeAskNotifications();
                }
            }

            @Override
            public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
                pageFailure(view, request, AndroidRecovery.Code.WEBVIEW_PAGE);
            }

            @Override
            public void onReceivedHttpError(WebView view, WebResourceRequest request, WebResourceResponse error) {
                pageFailure(view, request, AndroidRecovery.Code.WEBVIEW_HTTP);
            }

            @Override
            public boolean onRenderProcessGone(WebView view, RenderProcessGoneDetail detail) {
                if (view != webView) return true; // Already released.
                releaseWebView(true);
                // A new view would lose this tab's target receipt, even during a failed restore.
                showRecovery(AndroidRecovery.Code.WEBVIEW_RENDERER, R.string.recovery_renderer,
                        null, new Choice(R.string.recovery_close, MainActivity.this::finish));
                return true;
            }
        });
        view.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onJsPrompt(WebView source, String url, String message, String value, JsPromptResult result) {
                boolean archive = "coddy:archive-save".equals(message) || "coddy:archive-cancel".equals(message);
                if (!archive && !"coddy:vault".equals(message)) return false;
                String current = source.getUrl();
                if (RuntimeConfig.smoke() || activityDestroyed || source != webView || url == null || !isAllowed(Uri.parse(url))
                        || current == null || !isAllowed(Uri.parse(current))) result.cancel();
                else if (archive) archivePrompt(message, value, result);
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

                    @Override
                    public boolean onRenderProcessGone(WebView view, RenderProcessGoneDetail detail) {
                        closePopup.run();
                        return true;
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
                if (RuntimeConfig.smoke() || view != webView || zipInput != null || !hasTrustedPage()
                        || params.getMode() != FileChooserParams.MODE_OPEN || params.isCaptureEnabled()
                        || !ZipPickerPolicy.accepts(params.getAcceptTypes())) {
                    callback.onReceiveValue(null);
                    return true;
                }
                zipInput = callback;
                try {
                    startActivityForResult(zipPicker(), ZIP_INPUT_REQUEST);
                } catch (ActivityNotFoundException unavailable) {
                    completeZipInput(null);
                    showNotice(R.string.import_no_picker);
                }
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
                    .setMessage(getString(R.string.external_confirm, url))
                    .setNegativeButton(android.R.string.cancel, null)
                    .setPositiveButton(R.string.external_open, (dialog, which) -> launchExternal(url))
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
            showNotice(R.string.external_no_browser);
        }
    }

    private static WebResourceResponse forbiddenResponse() {
        return new WebResourceResponse("text/plain", "UTF-8", 403, "Forbidden",
                Collections.<String, String>emptyMap(), new ByteArrayInputStream(new byte[0]));
    }

    private String initialPage() {
        return origin + (useRussian() ? "/?lang=ru" : "/?lang=en");
    }

    private void pageFailure(WebView view, WebResourceRequest request, AndroidRecovery.Code code) {
        if (view != webView || !request.isForMainFrame() || !isAllowed(request.getUrl())) return;
        pageFailed = true;
        String page = request.getUrl().toString();
        // Retry only document GETs, never a form or a chat submission.
        Runnable retry = "GET".equals(request.getMethod()) ? () -> loadPage(page) : null;
        showRecovery(code, retry == null ? R.string.recovery_page_no_retry : R.string.recovery_page,
                retry, retry == null ? new Choice(R.string.recovery_close, this::finish) : null);
    }

    private void showStarting() {
        LinearLayout content = verticalPanel();
        content.addView(heading(R.string.startup_title));
        showStatus(content);
    }

    private void showRecovery(AndroidRecovery.Code code, int message, Runnable retry, Choice alternative) {
        if (activityDestroyed || isFinishing()) return;
        starting = false;
        LinearLayout content = verticalPanel();
        TextView title = heading(R.string.recovery_title);
        content.addView(title);
        content.addView(body(getString(message)));
        if (retry != null) content.addView(actionButton(R.string.recovery_retry, retry));
        content.addView(actionButton(R.string.recovery_details, () -> previewDetails(code)));
        if (alternative != null) content.addView(actionButton(alternative.label, alternative.action));
        if (Build.VERSION.SDK_INT >= 28) content.setAccessibilityPaneTitle(getText(R.string.recovery_title));
        title.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        showStatus(content);
    }

    private void clearStatus() {
        if (statusView != null) container.removeView(statusView);
        statusView = null;
    }

    private void showStatus(LinearLayout content) {
        clearStatus();
        if (webView != null) webView.setVisibility(View.GONE);
        if (importBar != null) importBar.setVisibility(View.GONE);
        statusView = scroll(content);
        container.addView(statusView, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1));
    }

    private static final class Choice {
        final int label;
        final Runnable action;

        Choice(int label, Runnable action) {
            this.label = label;
            this.action = action;
        }
    }

    private void showChoice(int title, CharSequence message, Runnable cancel, Choice... choices) {
        LinearLayout content = verticalPanel();
        content.addView(body(message));
        AlertDialog dialog = new AlertDialog.Builder(this).setTitle(title).setView(scroll(content)).create();
        if (cancel != null) dialog.setOnCancelListener(d -> cancel.run());
        for (Choice choice : choices) {
            if (choice == null) continue;
            content.addView(actionButton(choice.label, () -> {
                dialog.dismiss();
                if (choice.action != null) choice.action.run();
            }));
        }
        dialog.show();
    }

    private LinearLayout verticalPanel() {
        LinearLayout panel = new LinearLayout(this);
        panel.setOrientation(LinearLayout.VERTICAL);
        int padding = dp(20);
        panel.setPadding(padding, padding, padding, padding);
        return panel;
    }

    private ScrollView scroll(LinearLayout content) {
        ScrollView scroll = new ScrollView(this);
        scroll.addView(content, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        return scroll;
    }

    private TextView body(CharSequence message) {
        TextView text = new TextView(this);
        text.setTextColor(Color.WHITE);
        text.setTextSize(16);
        text.setText(message);
        text.setPadding(0, 0, 0, dp(12));
        return text;
    }

    private TextView heading(int label) {
        TextView text = body(getText(label));
        text.setTextSize(22);
        if (Build.VERSION.SDK_INT >= 28) text.setAccessibilityHeading(true);
        return text;
    }

    private Button actionButton(int label, Runnable action) {
        Button button = new Button(this);
        button.setAllCaps(false);
        button.setMinHeight(dp(48));
        button.setText(label);
        button.setOnClickListener(v -> action.run());
        return button;
    }

    private int dp(int value) { return Math.round(value * getResources().getDisplayMetrics().density); }

    private void previewDetails(AndroidRecovery.Code code) {
        String appVersion = null;
        String webViewVersion = null;
        try { appVersion = getPackageManager().getPackageInfo(getPackageName(), 0).versionName; }
        catch (PackageManager.NameNotFoundException unavailable) { /* Keep unavailable versions unknown. */ }
        try {
            PackageInfo provider = WebView.getCurrentWebViewPackage();
            if (provider != null) webViewVersion = provider.versionName;
        } catch (RuntimeException | LinkageError unavailable) { /* WebView itself can be missing. */ }
        String report = AndroidRecovery.report(getString(R.string.details_report), getString(R.string.details_unknown),
                code, appVersion, BuildOptions.AGENT_REVISION, Build.VERSION.RELEASE, Build.VERSION.SDK_INT, webViewVersion);
        showChoice(R.string.details_title, getString(R.string.details_message) + "\n\n" + report, null,
                new Choice(android.R.string.cancel, null), new Choice(R.string.details_share, () -> shareDetails(report)));
    }

    private void shareDetails(String report) {
        Intent send = new Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, report);
        try { startActivity(Intent.createChooser(send, getText(R.string.details_share))); }
        catch (ActivityNotFoundException unavailable) { showNotice(R.string.details_unavailable); }
    }

    @Override public void onBackPressed() { leaveActivity(); }

    private void leaveActivity() { moveTaskToBack(true); }

    @Override protected void onResume() {
        super.onResume();
        visible = true;
        if (coreStarted) { mainHandler.removeCallbacks(statusPoll); mainHandler.post(statusPoll); }
        if (pageCommitted && !pageFailed && statusView == null) maybeAskNotifications();
    }

    @Override protected void onPause() {
        visible = false;
        mainHandler.removeCallbacks(statusPoll);
        super.onPause();
    }

    @Override protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == SAVE_ZIP_REQUEST) {
            saveArchiveResult(resultCode, data);
            return;
        }
        if (requestCode == ZIP_INPUT_REQUEST) {
            Uri uri = resultCode == RESULT_OK && data != null ? singleResultUri(data) : null;
            boolean granted = uri != null && "content".equals(uri.getScheme())
                    && checkUriPermission(uri, android.os.Process.myPid(), android.os.Process.myUid(),
                        Intent.FLAG_GRANT_READ_URI_PERMISSION) == PackageManager.PERMISSION_GRANTED;
            if (!granted || !hasTrustedPage()) { completeZipInput(null); return; }
            // Some document providers label ZIPs as octet-stream. Check the
            // scoped result off the UI thread before returning it to WebView.
            worker.execute(() -> {
                boolean valid = false;
                try {
                    String type = getContentResolver().getType(uri);
                    valid = ZipPickerPolicy.validProviderType(type, zipFilename(uri));
                } catch (RuntimeException unavailable) { android.util.Log.w("Coddy", "Could not inspect chosen ZIP"); }
                boolean approved = valid;
                mainHandler.post(() -> {
                    completeZipInput(approved && hasTrustedPage() ? uri : null);
                    if (!approved) showNotice(R.string.import_choose_zip);
                });
            });
            return;
        }
        if (requestCode != IMPORT_REQUEST || !RuntimeConfig.smoke() || resultCode != RESULT_OK || data == null) return;
        Uri uri = data.getData();
        if (uri != null && "content".equals(uri.getScheme())) importZip(uri, null);
    }

    private static Uri singleResultUri(Intent data) {
        Uri uri = data.getData();
        ClipData clip = data.getClipData();
        if (clip == null) return uri;
        if (clip.getItemCount() != 1) return null;
        Uri clipped = clip.getItemAt(0).getUri();
        if (clipped == null || (uri != null && !uri.equals(clipped))) return null;
        return clipped;
    }

    private void showNotice(int message) { showNotice(getText(message)); }

    private void showNotice(CharSequence message) {
        if (!activityDestroyed && !isFinishing())
            new AlertDialog.Builder(this).setMessage(message).setPositiveButton(android.R.string.ok, null).show();
    }

    private static final class ArchiveTooLarge extends java.io.IOException {}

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
                        if (total > MAX_IMPORT) throw new ArchiveTooLarge();
                        output.write(buffer, 0, count);
                    }
                }
                ZipPickerPolicy.requireLegacySources(file);
                byte[] result = CoddyNative.call(root.getAbsolutePath().getBytes(StandardCharsets.UTF_8), "{\"op\":\"import\"}".getBytes(StandardCharsets.UTF_8));
                JSONObject json = new JSONObject(new String(result, StandardCharsets.UTF_8));
                if (json.has("error")) throw new java.io.IOException("Rejected import");
                String folder = json.getString("folder");
                if (!folder.matches("import-[A-Za-z0-9._-]+")) throw new java.io.IOException("Invalid import response");
                message = getString(R.string.import_success, folder);
            } catch (ZipPickerPolicy.PortableArchiveException portable) {
                message = getString(R.string.import_portable);
            } catch (ArchiveTooLarge tooLarge) {
                message = getString(R.string.import_too_large);
            } catch (Exception | LinkageError unavailable) {
                message = getString(R.string.import_failed);
            }
            finally {
                if (grant != null) grant.release();
                if (file != null && file.exists() && !file.delete()) file.deleteOnExit();
            }
            final String result = message;
            mainHandler.post(() -> showNotice(result));
        });
    }

    @Override
    protected void onDestroy() {
        activityDestroyed = true;
        mainHandler.removeCallbacks(statusPoll);
        if (ownedRemote != null && ownedRemote == RemoteAttention.current()) setAttentionSource(null, null);
        if (!RuntimeConfig.smoke()) lifecycle.execute(() -> {
            if (origin == null) return;
            try { RemoteVault.call(this, owner, "detach", "", "", "", "", false); }
            catch (Exception | LinkageError unavailable) { android.util.Log.w("Coddy", "Could not detach the closed activity"); }
        });
        worker.shutdown();
        releaseWebView(false);
        super.onDestroy();
    }

    private void releaseWebView(boolean rendererGone) {
        if (importBar != null) {
            container.removeView(importBar);
            importBar = null;
        }
        WebView view = webView;
        webView = null;
        completeZipInput(null);
        cancelArchiveSave();
        if (view != null) {
            if (!rendererGone) view.stopLoading();
            ViewParent parent = view.getParent();
            if (parent instanceof ViewGroup) ((ViewGroup) parent).removeView(view);
            view.destroy();
        }
    }
}
