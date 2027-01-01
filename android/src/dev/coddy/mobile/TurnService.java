package dev.coddy.mobile;

import android.app.*;
import android.content.BroadcastReceiver;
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
        final StatusReadGate reads = new StatusReadGate();
        LocalStatusEvents events;
        int startId;

        Run(RemoteAttention.Source source, TurnOwnership.Lease lease, int startId) {
            this.source = source;
            this.lease = lease;
            this.startId = startId;
        }
    }

    private static void cancelAlert(Context context) {
        context.getSystemService(NotificationManager.class).cancel(ALERT_ID);
    }

    static boolean notificationsEnabled(Context context) {
        NotificationManager manager = context.getSystemService(NotificationManager.class);
        NotificationChannel channel = manager.getNotificationChannel(CHANNEL);
        return manager.areNotificationsEnabled() && (channel == null || channel.getImportance() != NotificationManager.IMPORTANCE_NONE);
    }

    public static final class Stop extends BroadcastReceiver {
        @Override public void onReceive(Context context, Intent intent) {
            stop(context, intent.getAction());
        }
    }

    static void stop(Context context, String id) {
        TurnOwnership owner = RemoteAttention.current().monitoring;
        if (owner.current() != null && owner.current().id.equals(id)) disconnect(context, owner);
    }

    static void disconnect(Context context, TurnOwnership owner) {
        cancelAlert(context);
        TurnOwnership.Lease lease = owner.current();
        if (lease != null && owner.stop(lease.id)) context.stopService(new Intent(context, TurnService.class));
    }

    static PendingIntent openApp(Context context) {
        Intent open = new Intent(context, MainActivity.class)
                .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP);
        // Request code zero may still refer to the pre-upgrade launch flags.
        return PendingIntent.getActivity(context, 1, open, PendingIntent.FLAG_IMMUTABLE);
    }

    private Notification notification(int text, TurnOwnership.Lease lease) {
        Notification.Builder builder = new Notification.Builder(this, CHANNEL).setSmallIcon(android.R.drawable.stat_notify_sync)
                .setContentTitle("Coddy").setContentText(getText(text)).setStyle(new Notification.BigTextStyle().bigText(getText(text)))
                .setContentIntent(openApp(this))
                .setOngoing(lease != null).setAutoCancel(lease == null);
        if (lease != null) {
            Intent stop = new Intent(this, Stop.class).setAction(lease.id);
            PendingIntent action = PendingIntent.getBroadcast(this, 0, stop, PendingIntent.FLAG_IMMUTABLE);
            builder.addAction(new Notification.Action.Builder(null, getText(R.string.watch_stop), action).build());
            if (Build.VERSION.SDK_INT >= 31) builder.setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE);
        }
        return builder.build();
    }

    @Override public int onStartCommand(Intent intent, int flags, int startId) {
        RemoteAttention.Source source = RemoteAttention.current();
        TurnOwnership.Lease current = source.monitoring.current();
        TurnOwnership.Lease lease = current != null && intent != null && current.id.equals(intent.getAction())
                ? source.monitoring.claim() : null;
        if (lease == null && run != null && run.source == source && source.monitoring.owns(run.lease)) {
            run.startId = startId;
            return START_NOT_STICKY;
        }
        clearRun();
        try {
            NotificationManager manager = getSystemService(NotificationManager.class);
            manager.createNotificationChannel(new NotificationChannel(CHANNEL, getText(R.string.notification_channel), NotificationManager.IMPORTANCE_DEFAULT));
            // Android may deliver a foreground start after Stop or a source switch.
            // Fulfil that start without claiming, polling or clearing another watch.
            startForeground(1, notification(lease == null ? R.string.watch_not_started : R.string.notification_working, lease));
        } catch (RuntimeException unavailable) {
            if (lease != null) {
                source.startFailed = true;
                source.monitoring.release(lease);
            }
            stopSelfResult(startId);
            return START_NOT_STICKY;
        }
        if (lease == null) {
            stopSelfResult(startId);
            return START_NOT_STICKY;
        }
        cancelAlert(this);
        Run started = new Run(source, lease, startId);
        run = started;
        handler.postDelayed(() -> canPoll(started), Math.max(0, lease.deadline - SystemClock.elapsedRealtime()));
        if (source.origin == null) {
            started.events = LocalStatusEvents.subscribe(this, () -> refresh(started));
            checkNotifications(started);
        }
        poll(started);
        return START_NOT_STICKY;
    }

    private void clearRun() {
        if (run != null) {
            if (run.events != null) run.events.close();
            run.source.monitoring.release(run.lease);
        }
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
        if (expected.source == RemoteAttention.current() && expected.source.monitoring.owns(expected.lease)) {
            if (notificationsEnabled(this)) {
                if (SystemClock.elapsedRealtime() < expected.lease.deadline) return true;
                alert(R.string.watch_expired);
            } else cancelAlert(this);
        }
        finish(expected);
        return false;
    }

    private void checkNotifications(Run expected) {
        if (canPoll(expected) && (!expected.events.ready() || expected.events.receiving())) {
            handler.postDelayed(() -> checkNotifications(expected), 2000);
        }
    }

    private void refresh(Run expected) {
        expected.reads.request();
        poll(expected);
    }

    private void poll(Run expected) {
        if (!canPoll(expected) || !expected.reads.begin(expected.events == null || expected.events.ready())) return;
        worker.execute(() -> {
            TurnStatus snapshot = TurnStatus.read(this, expected.source);
            handler.post(() -> applyStatus(expected, snapshot));
        });
    }

    private void alert(int text) {
        getSystemService(NotificationManager.class).notify(ALERT_ID, notification(text, null));
    }

    private void applyStatus(Run expected, TurnStatus snapshot) {
        if (!canPoll(expected)) return;
        boolean again = expected.reads.finish();
        if (again && (snapshot == null || !snapshot.active)) {
            // A hint overlapped the read; don't end a watch on a possibly superseded result.
            poll(expected);
            return;
        }
        if (snapshot == null || snapshot == TurnStatus.UNSUPPORTED) {
            alert(snapshot == null ? R.string.watch_lost : R.string.watch_unsupported);
            finish(expected);
            return;
        }
        snapshot.updateLocalWidget(this);
        String event = expected.source.monitoring.record(snapshot.revision, snapshot.event, snapshot.active);
        if (event != null) {
            int message = TurnStatus.alertText(event);
            if (message != 0) alert(message);
        } else if (!"permission".equals(snapshot.event) && !"question".equals(snapshot.event)) {
            cancelAlert(this);
        }
        if (!snapshot.active) finish(expected);
        else if (again) poll(expected);
        else if (expected.events == null || !expected.events.receiving()) {
            handler.postDelayed(() -> refresh(expected), 2000);
        }
    }

    @Override public IBinder onBind(Intent intent) { return null; }
    @Override public void onDestroy() { clearRun(); worker.shutdown(); super.onDestroy(); }
}
