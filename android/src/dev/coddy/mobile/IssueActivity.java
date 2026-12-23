package dev.coddy.mobile;

import android.app.Activity;
import android.os.Build;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowManager;
import android.webkit.CookieManager;
import android.webkit.ServiceWorkerController;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebStorage;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;

import java.io.ByteArrayInputStream;

public class IssueActivity extends Activity {
    // API 26-27 cannot select a separate WebView storage directory. Stay in the main
    // process there and never clear its shared cookies (including the chat session).
    public static final class Legacy extends IssueActivity {}
    private static boolean initialized;
    private WebView browser;
    private Button back;
    private TextView error;
    private boolean russian;

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        if (Build.VERSION.SDK_INT >= 28 && !initialized) {
            WebView.setDataDirectorySuffix("github");
            ServiceWorkerController.getInstance().getServiceWorkerWebSettings().setBlockNetworkLoads(true);
            initialized = true;
        }
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        russian = "ru".equals(getResources().getConfiguration().getLocales().get(0).getLanguage());
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        if (Build.VERSION.SDK_INT >= 30) {
            root.setOnApplyWindowInsetsListener((v, insets) -> {
                android.graphics.Insets bars = insets.getInsets(WindowInsets.Type.systemBars()
                        | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(bars.left, bars.top, bars.right, bars.bottom);
                return WindowInsets.CONSUMED;
            });
        }
        LinearLayout bar = new LinearLayout(this);
        bar.setGravity(Gravity.CENTER_VERTICAL);
        button(bar, russian ? "Закрыть" : "Close", v -> finish());
        TextView title = new TextView(this);
        title.setText("github.com");
        title.setGravity(Gravity.CENTER);
        title.setSingleLine(true);
        bar.addView(title, new LinearLayout.LayoutParams(0, -2, 1));
        back = button(bar, russian ? "Назад" : "Back", v -> browser.goBack());
        back.setEnabled(false);
        root.addView(bar);
        error = new TextView(this);
        error.setGravity(Gravity.CENTER);
        error.setText(russian ? "Не удалось открыть GitHub. Проверьте подключение." : "Could not open GitHub. Check your connection.");
        error.setVisibility(View.GONE);
        root.addView(error);
        Button retry = button(root, russian ? "Повторить" : "Retry", v -> open());
        retry.setVisibility(View.GONE);
        browser = new WebView(this);
        browser.setSaveEnabled(false);
        browser.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS);
        root.addView(browser, new LinearLayout.LayoutParams(-1, 0, 1));
        setContentView(root);
        configure(retry);
        if (Build.VERSION.SDK_INT >= 28) {
            WebStorage.getInstance().deleteAllData();
            CookieManager.getInstance().removeAllCookies(removed -> { if (!isDestroyed() && !isFinishing()) open(); });
        } else {
            open();
        }
    }

    private Button button(LinearLayout bar, String label, View.OnClickListener action) {
        Button button = new Button(this, null, android.R.attr.borderlessButtonStyle);
        button.setAllCaps(false);
        button.setText(label);
        button.setOnClickListener(action);
        bar.addView(button);
        return button;
    }

    private void open() {
        error.setVisibility(View.GONE);
        browser.setVisibility(View.VISIBLE);
        browser.loadUrl(IssuePolicy.NEW_ISSUE);
    }

    private void configure(Button retry) {
        WebSettings settings = browser.getSettings();
        settings.setAllowContentAccess(false);
        settings.setAllowFileAccess(false);
        settings.setGeolocationEnabled(false);
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        settings.setSupportMultipleWindows(true); // The default WebChromeClient rejects all popups.
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setCacheMode(WebSettings.LOAD_NO_CACHE);
        CookieManager.getInstance().setAcceptThirdPartyCookies(browser, false);
        browser.setWebChromeClient(new WebChromeClient());
        browser.setDownloadListener((url, agent, disposition, type, length) -> { /* No downloads. */ });
        browser.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                return !request.isForMainFrame() || !IssuePolicy.allows(request.getUrl().toString(), true);
            }
            @Override public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
                if (IssuePolicy.allows(request.getUrl().toString(), request.isForMainFrame())) return null;
                return new WebResourceResponse("text/plain", "UTF-8", 403, "Forbidden", null,
                        new ByteArrayInputStream(new byte[0]));
            }
            @Override public void onPageStarted(WebView view, String url, android.graphics.Bitmap icon) {
                retry.setVisibility(View.GONE);
                if (!IssuePolicy.allows(url, true)) {
                    view.stopLoading();
                    fail(view);
                }
            }
            @Override public void onPageFinished(WebView view, String url) { back.setEnabled(view.canGoBack()); }
            @Override public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError reason) {
                if (request.isForMainFrame()) fail(view);
            }
            private void fail(WebView view) {
                view.setVisibility(View.GONE);
                back.setEnabled(false);
                error.setVisibility(View.VISIBLE);
                retry.setVisibility(View.VISIBLE);
            }
        });
    }

    @Override protected void onDestroy() {
        browser.stopLoading();
        ((LinearLayout) browser.getParent()).removeView(browser);
        browser.destroy();
        if (Build.VERSION.SDK_INT >= 28) {
            CookieManager.getInstance().removeAllCookies(null);
            WebStorage.getInstance().deleteAllData();
        }
        super.onDestroy();
    }
}
