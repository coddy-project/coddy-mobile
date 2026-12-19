package dev.coddy.mobile;

import android.app.*;
import android.content.Intent;
import android.os.*;
import org.json.JSONObject;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class TurnService extends Service {
    private static final String CHANNEL = "coddy-turns";
    private final Handler handler = new Handler(Looper.getMainLooper());
    private final ExecutorService worker = Executors.newSingleThreadExecutor();
    private long deadline;
    private long revision = -1;
    private boolean stopped;
    @Override public void onCreate() {
        super.onCreate();
        NotificationManager manager = getSystemService(NotificationManager.class);
        manager.createNotificationChannel(new NotificationChannel(CHANNEL, "Coddy turns", NotificationManager.IMPORTANCE_DEFAULT));
        startForeground(1, notification("Coddy is working", true));
        deadline = SystemClock.elapsedRealtime() + 10 * 60 * 1000L;
        poll();
    }
    private Notification notification(String text, boolean ongoing) {
        Intent open = new Intent(this, MainActivity.class);
        PendingIntent pending = PendingIntent.getActivity(this, 0, open, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
        return new Notification.Builder(this, CHANNEL).setSmallIcon(android.R.drawable.stat_notify_sync)
                .setContentTitle("Coddy").setContentText(text).setContentIntent(pending)
                .setOngoing(ongoing).setAutoCancel(!ongoing).build();
    }
    private void poll() {
        if (stopped) return;
        if (SystemClock.elapsedRealtime() >= deadline) { stopSelf(); return; }
        worker.execute(() -> {
            try {
                byte[] result = CoddyNative.call(RuntimeConfig.root(this).getAbsolutePath().getBytes(StandardCharsets.UTF_8), "{\"op\":\"status\"}".getBytes(StandardCharsets.UTF_8));
                JSONObject status = new JSONObject(new String(result, StandardCharsets.UTF_8));
                StatusWidget.updateSnapshot(this, status);
                long next = status.getLong("revision");
                String event = status.getString("event");
                boolean active = status.getBoolean("active");
                handler.post(() -> {
                    if (stopped) return;
                    if (next != revision) {
                        revision = next;
                        String text = event.equals("done") ? "Turn completed" : event.equals("error") ? "Turn failed" : event.equals("permission") ? "Permission requested" : event.equals("question") ? "Question needs your attention" : null;
                        if (text != null) getSystemService(NotificationManager.class).notify(2, notification(text, false));
                    }
                    if (!active) stopSelf(); else handler.postDelayed(this::poll, 2000);
                });
            } catch (Exception e) { handler.post(this::stopSelf); }
        });
    }
    @Override public int onStartCommand(Intent intent, int flags, int startId) { return START_NOT_STICKY; }
    @Override public IBinder onBind(Intent intent) { return null; }
    @Override public void onDestroy() { stopped = true; handler.removeCallbacksAndMessages(null); worker.shutdown(); super.onDestroy(); }
}
