package dev.coddy.mobile;

import android.app.PendingIntent;
import android.appwidget.AppWidgetManager;
import android.appwidget.AppWidgetProvider;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.widget.RemoteViews;
import org.json.JSONObject;

public final class StatusWidget extends AppWidgetProvider {
    private static final String PREFS = "widget-status";

    static synchronized void updateSnapshot(Context context, JSONObject status) throws Exception {
        if (!status.optString("error", "").isEmpty()) throw new IllegalStateException("Status unavailable");
        boolean active = status.getBoolean("active");
        status.getLong("revision");
        String event = status.getString("event");
        if (event.isEmpty() || "idle".equals(event)) event = active ? "running" : "idle";
        if (statusText(event) == R.string.widget_open) throw new IllegalArgumentException("Unknown status event");
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString("event", event).apply();
        refresh(context, AppWidgetManager.getInstance(context));
    }

    private static void refresh(Context context, AppWidgetManager manager) {
        int[] ids = manager.getAppWidgetIds(new ComponentName(context, StatusWidget.class));
        if (ids.length == 0) return;
        String event = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString("event", "");
        RemoteViews views = new RemoteViews(context.getPackageName(), R.layout.status_widget);
        views.setTextViewText(R.id.widget_status, context.getText(statusText(event)));
        Intent open = new Intent(context, MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP);
        PendingIntent pending = PendingIntent.getActivity(context, 0, open,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
        views.setOnClickPendingIntent(R.id.widget_root, pending);
        manager.updateAppWidget(ids, views);
    }

    private static int statusText(String event) {
        if ("running".equals(event)) return R.string.turn_running;
        if ("idle".equals(event)) return R.string.turn_idle;
        int alert = TurnStatus.alertText(event);
        return alert != 0 ? alert : R.string.widget_open;
    }

    @Override public void onUpdate(Context context, AppWidgetManager manager, int[] ids) {
        refresh(context, manager);
    }
}
