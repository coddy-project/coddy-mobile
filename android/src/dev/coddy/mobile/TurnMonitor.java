package dev.coddy.mobile;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.provider.Settings;
import android.view.View;
import android.widget.Button;
import java.util.concurrent.ExecutorService;

/** A visible activity can offer a watch. Only an explicit tap can start one. */
final class TurnMonitor {
    static final int REQUEST_NOTIFICATIONS = 101;
    private static final String PERMISSION = "android.permission.POST_NOTIFICATIONS";
    private final Activity activity;
    private final ExecutorService worker;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private final Runnable poll = this::poll;
    private final Runnable refresh = this::refresh;
    private final StatusReadGate reads = new StatusReadGate();
    final Button button;
    private boolean visible;
    private long visibilityEpoch;
    private TurnOwnership owner;
    private LocalStatusEvents events;
    private TurnOwnership.Approval approval;

    TurnMonitor(Activity activity, ExecutorService worker) {
        this.activity = activity;
        this.worker = worker;
        button = new Button(activity, null, android.R.attr.borderlessButtonStyle);
        button.setAllCaps(false);
        button.setVisibility(View.GONE);
    }

    void setVisible(boolean visible) {
        this.visible = visible;
        if (!visible) {
            if (approval != null) approval.pause();
            detach();
        } else {
            RemoteAttention.Source source = RemoteAttention.current();
            if (owner != source.monitoring) {
                detach();
                owner = source.monitoring;
                owner.addLeaseListener(refresh);
                if (source.origin == null) events = LocalStatusEvents.subscribe(activity, refresh);
            }
            refresh();
        }
    }

    private void detach() {
        visibilityEpoch++;
        if (owner != null) owner.removeLeaseListener(refresh);
        owner = null;
        if (events != null) events.close();
        events = null;
        handler.removeCallbacks(poll);
        handler.removeCallbacks(refresh);
    }

    void sourceChanged() {
        approval = null;
        button.setVisibility(View.GONE);
        setVisible(visible);
    }

    private void refresh() {
        reads.request();
        handler.removeCallbacks(refresh);
        handler.removeCallbacks(poll);
        if (visible) handler.post(poll);
    }

    private void poll() {
        if (!visible) return;
        RemoteAttention.Source source = RemoteAttention.current();
        TurnOwnership.Lease lease = source.monitoring.current();
        if (lease != null) {
            // The service owns status reads and widget updates until it stops.
            showStop(lease);
            return;
        }
        if (!reads.begin(events == null || events.ready())) return;
        long generation = source.monitoring.idleGeneration(), epoch = visibilityEpoch;
        TurnOwnership.Approval verify = verification();
        worker.execute(() -> {
            TurnStatus snapshot = TurnStatus.read(activity, source);
            handler.post(() -> apply(source, generation, epoch, snapshot, verify));
        });
    }

    private TurnOwnership.Approval verification() {
        return approval != null && approval.verifying() ? approval : null;
    }

    private void apply(RemoteAttention.Source source, long generation, long epoch, TurnStatus snapshot, TurnOwnership.Approval verify) {
        boolean again = reads.finish();
        if (!visible) return;
        if (epoch != visibilityEpoch || source != RemoteAttention.current() || generation != source.monitoring.idleGeneration()
                || verify != verification() || source.monitoring.current() != null) {
            refresh();
            return;
        }
        if (again && verify != null) {
            refresh();
            return;
        }
        boolean start = verify != null && snapshot != null && snapshot.active
                && verify.matches(source.monitoring, snapshot.revision, SystemClock.elapsedRealtime());
        if (verify != null) {
            approval = null;
            if (!start) explain(snapshot == null || snapshot == TurnStatus.UNSUPPORTED
                    ? R.string.watch_not_started : R.string.watch_changed);
        }
        if (snapshot == null || snapshot == TurnStatus.UNSUPPORTED) {
            show(snapshot == null ? R.string.watch_unavailable : R.string.watch_unsupported,
                    v -> new AlertDialog.Builder(activity)
                            .setMessage(source.origin == null ? R.string.watch_local_error : R.string.watch_requirements)
                            .setNegativeButton(android.R.string.cancel, null)
                            .setPositiveButton(R.string.watch_retry, (dialog, which) -> setVisible(visible)).show());
            if (snapshot == TurnStatus.UNSUPPORTED && !again) return;
        } else {
            snapshot.updateLocalWidget(activity);
            if (!snapshot.active) {
                source.monitoring.observeInactive();
                source.startFailed = false;
                button.setVisibility(View.GONE);
            } else if (source.monitoring.expired(SystemClock.elapsedRealtime())) {
                show(R.string.watch_expired, v -> explain(R.string.watch_explanation));
            } else {
                show(source.startFailed ? R.string.watch_failed : R.string.watch_start,
                        v -> confirm(source, generation, snapshot.revision));
                if (start) start(source, generation, snapshot.revision);
            }
        }
        if (again) refresh();
        else if (source.monitoring.current() == null) {
            if (events == null || !events.receiving() || snapshot == null) {
                handler.postDelayed(refresh, snapshot == null ? 5000 : 2000);
            } else if (snapshot.active) {
                long remaining = source.monitoring.deadline() - SystemClock.elapsedRealtime();
                if (remaining > 0) handler.postDelayed(refresh, remaining);
            }
        }
    }

    private void show(int text, View.OnClickListener action) {
        button.setVisibility(View.VISIBLE);
        button.setText(text);
        button.setOnClickListener(action);
    }

    private void showStop(TurnOwnership.Lease lease) {
        show(R.string.watch_stop, v -> {
            TurnService.stop(activity, lease.id);
            setVisible(visible);
        });
    }

    private void confirm(RemoteAttention.Source source, long generation, long revision) {
        if (!visible) return;
        TurnOwnership.Approval choice = new TurnOwnership.Approval(source.monitoring, revision, SystemClock.elapsedRealtime());
        approval = choice;
        new AlertDialog.Builder(activity).setTitle(R.string.watch_start)
                .setMessage(R.string.watch_explanation).setNegativeButton(android.R.string.cancel, null)
                .setPositiveButton(R.string.watch_enable, (dialog, which) -> {
                    if (!visible || approval != choice) return;
                    if (source != RemoteAttention.current() || generation != source.monitoring.idleGeneration() || !choice.confirm()) {
                        explain(R.string.watch_changed);
                        return;
                    }
                    if (Build.VERSION.SDK_INT >= 33 && activity.checkSelfPermission(PERMISSION) != PackageManager.PERMISSION_GRANTED) {
                        activity.requestPermissions(new String[]{PERMISSION}, REQUEST_NOTIFICATIONS);
                    } else permissionResult(true);
                }).show();
    }

    void permissionResult(boolean granted) {
        if (approval == null) return;
        if (!granted || !TurnService.notificationsEnabled(activity)) {
            approval = null;
            new AlertDialog.Builder(activity).setMessage(R.string.watch_denied)
                    .setNegativeButton(android.R.string.cancel, null)
                    .setPositiveButton(R.string.watch_settings, (dialog, which) -> {
                        try {
                            activity.startActivity(new Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                                    .putExtra(Settings.EXTRA_APP_PACKAGE, activity.getPackageName()));
                        } catch (ActivityNotFoundException unavailable) { explain(R.string.watch_denied); }
                    }).show();
            return;
        }
        // Android can deliver the grant before onResume schedules the next read.
        if (approval.grant() && visible) setVisible(true);
    }

    private void start(RemoteAttention.Source source, long generation, long revision) {
        if (!TurnService.notificationsEnabled(activity)) { explain(R.string.watch_denied); return; }
        TurnOwnership.Lease lease = source.monitoring.request(SystemClock.elapsedRealtime(), revision, generation);
        if (lease == null) return;
        source.startFailed = false;
        try {
            activity.startForegroundService(new Intent(activity, TurnService.class).setAction(lease.id));
            showStop(lease);
        } catch (RuntimeException unavailable) {
            source.monitoring.release(lease);
            source.startFailed = true;
            explain(R.string.watch_failed);
        }
    }

    private void explain(int text) {
        new AlertDialog.Builder(activity).setMessage(text).setPositiveButton(android.R.string.ok, null).show();
    }
}
