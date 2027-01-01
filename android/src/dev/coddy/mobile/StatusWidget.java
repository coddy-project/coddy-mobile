package dev.coddy.mobile;

import android.appwidget.AppWidgetManager;
import android.appwidget.AppWidgetProvider;
import android.content.ComponentName;
import android.content.Context;
import android.content.SharedPreferences;
import android.text.format.DateUtils;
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
        SharedPreferences prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
        long now = System.currentTimeMillis();
        long age = now - prefs.getLong("time", 0);
        if (event.equals(prefs.getString("event", "")) && age >= 0 && age < DateUtils.MINUTE_IN_MILLIS) return;
        prefs.edit().remove("label").putString("event", event).putLong("time", now).apply();
        refresh(context, AppWidgetManager.getInstance(context));
    }

    private static void refresh(Context context, AppWidgetManager manager) {
        int[] ids = manager.getAppWidgetIds(new ComponentName(context, StatusWidget.class));
        if (ids.length == 0) return;
        SharedPreferences prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
        int event = statusText(prefs.getString("event", ""));
        long time = prefs.getLong("time", 0);
        String label = event == R.string.widget_open || time <= 0 ? context.getString(R.string.widget_open)
                : context.getString(R.string.watch_local, DateUtils.formatDateTime(context, time,
                        DateUtils.FORMAT_SHOW_DATE | DateUtils.FORMAT_SHOW_TIME), context.getString(event));
        RemoteViews views = new RemoteViews(context.getPackageName(), R.layout.status_widget);
        views.setTextViewText(R.id.widget_status, label);
        views.setOnClickPendingIntent(R.id.widget_root, TurnService.openApp(context));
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
