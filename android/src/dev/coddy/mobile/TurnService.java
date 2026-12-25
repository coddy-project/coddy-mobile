package dev.coddy.mobile;

import android.app.*;
import android.content.Context;
import android.content.Intent;
import android.os.*;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class TurnService extends Service {
    private static final String CHANNEL = "coddy-turns";
    private final Handler handler = new Handler(Looper.getMainLooper());
    private final ExecutorService worker = Executors.newSingleThreadExecutor();
    private static final int ALERT_ID = 2;
    private Run run;

    private static final class Run {
        final RemoteAttention.Source source;
        final TurnOwnership.Lease lease;
        int startId;

        Run(RemoteAttention.Source source, TurnOwnership.Lease lease, int startId) {
            this.source = source;
            this.lease = lease;
            this.startId = startId;
        }
    }

    static void cancelAlert(Context context) {
        context.getSystemService(NotificationManager.class).cancel(ALERT_ID);
    }

    @Override public void onCreate() {
        super.onCreate();
        NotificationManager manager = getSystemService(NotificationManager.class);
        manager.createNotificationChannel(new NotificationChannel(CHANNEL, "Coddy turns", NotificationManager.IMPORTANCE_DEFAULT));
        startForeground(1, notification("Coddy is working", true));
    }
    private Notification notification(String text, boolean ongoing) {
        Intent open = new Intent(this, MainActivity.class);
        PendingIntent pending = PendingIntent.getActivity(this, 0, open, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
        return new Notification.Builder(this, CHANNEL).setSmallIcon(android.R.drawable.stat_notify_sync)
                .setContentTitle("Coddy").setContentText(text).setContentIntent(pending)
                .setOngoing(ongoing).setAutoCancel(!ongoing).build();
    }
    @Override public int onStartCommand(Intent intent, int flags, int startId) {
        RemoteAttention.Source source = RemoteAttention.current();
        TurnOwnership.Lease lease = source.monitoring.claim();
        if (lease == null && run != null && run.source == source && source.monitoring.owns(run.lease)) {
            run.startId = startId;
            return START_NOT_STICKY;
        }
        clearRun();
        if (lease == null) {
            stopSelfResult(startId);
            return START_NOT_STICKY;
        }
        Run started = new Run(source, lease, startId);
        run = started;
        handler.postDelayed(() -> finish(started), Math.max(0, lease.deadline - SystemClock.elapsedRealtime()));
        poll(started);
        return START_NOT_STICKY;
    }

    private void clearRun() {
        if (run != null) run.source.monitoring.release(run.lease);
        run = null;
        handler.removeCallbacksAndMessages(null);
    }

    private void finish(Run expected) {
        if (run != expected) return;
        clearRun();
        stopSelfResult(expected.startId);
    }

    private boolean canPoll(Run expected) {
        if (run != expected) return false;
        if (expected.source == RemoteAttention.current() && expected.source.monitoring.owns(expected.lease)
                && SystemClock.elapsedRealtime() < expected.lease.deadline) return true;
        finish(expected);
        return false;
    }

    private void poll(Run expected) {
        if (!canPoll(expected)) return;
        worker.execute(() -> {
            TurnStatus status = null;
            try { status = TurnStatus.read(this, expected.source); }
            catch (Exception unavailable) { /* Handle invalid status like an unavailable endpoint. */ }
            final TurnStatus snapshot = status;
            handler.post(() -> applyStatus(expected, snapshot));
        });
    }

    private void applyStatus(Run expected, TurnStatus snapshot) {
        if (!canPoll(expected)) return;
        if (snapshot == null) {
            if (expected.source.origin == null) finish(expected);
            else handler.postDelayed(() -> poll(expected), 5000);
            return;
        }
        snapshot.updateLocalWidget(this);
        String event = expected.source.monitoring.record(snapshot.revision, snapshot.event, snapshot.active);
        if (event != null) {
            String text;
            switch (event) {
                case "done": text = "Turn completed"; break;
                case "error": text = "Turn failed"; break;
                case "permission": text = "Permission requested"; break;
                case "question": text = "Question needs your attention"; break;
                default: text = null;
            }
            if (text != null) getSystemService(NotificationManager.class).notify(ALERT_ID, notification(text, false));
        }
        if (!snapshot.active) finish(expected);
        else handler.postDelayed(() -> poll(expected), 2000);
    }

    @Override public IBinder onBind(Intent intent) { return null; }
    @Override public void onDestroy() { clearRun(); worker.shutdown(); super.onDestroy(); }
}
