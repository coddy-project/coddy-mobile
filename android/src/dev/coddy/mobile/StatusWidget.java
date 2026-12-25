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
        String label;
        switch (event) {
            case "done": label = "Turn completed"; break;
            case "error": label = "Turn failed"; break;
            case "permission": label = "Permission requested"; break;
            case "question": label = "Question needs attention"; break;
            case "running": label = "Turn running"; break;
            case "idle":
            case "": label = active ? "Turn running" : "Idle"; break;
            default: throw new IllegalArgumentException("Unknown status event");
        }
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString("label", label).apply();
        refresh(context, AppWidgetManager.getInstance(context));
    }

    private static void refresh(Context context, AppWidgetManager manager) {
        int[] ids = manager.getAppWidgetIds(new ComponentName(context, StatusWidget.class));
        if (ids.length == 0) return;
        String label = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
                .getString("label", "Open Coddy for status");
        int layout = context.getResources().getIdentifier("status_widget", "layout", context.getPackageName());
        int root = context.getResources().getIdentifier("widget_root", "id", context.getPackageName());
        int text = context.getResources().getIdentifier("widget_status", "id", context.getPackageName());
        RemoteViews views = new RemoteViews(context.getPackageName(), layout);
        views.setTextViewText(text, label);
        Intent open = new Intent(context, MainActivity.class);
        PendingIntent pending = PendingIntent.getActivity(context, 0, open,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
        views.setOnClickPendingIntent(root, pending);
        manager.updateAppWidget(ids, views);
    }

    @Override public void onUpdate(Context context, AppWidgetManager manager, int[] ids) {
        refresh(context, manager);
    }
}
