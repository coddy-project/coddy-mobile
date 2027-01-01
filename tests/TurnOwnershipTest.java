package dev.coddy.mobile;

public final class TurnOwnershipTest {
    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        for (String origin : new String[]{null, "https://agent.example"}) {
            RemoteAttention.Source source = RemoteAttention.select(origin, "token");
            TurnOwnership monitoring = source.monitoring;
            long beforeCompletion = monitoring.idleGeneration();
            TurnOwnership.Lease first = monitoring.request(100, 1, monitoring.idleGeneration());
            check(first != null && monitoring.claim() == first, "service claims the activity's request");
            check(monitoring.request(200, 1, monitoring.idleGeneration()) == null, "no duplicate owner");
            check(monitoring.claim() == null, "a repeated service start cannot reset its deadline");
            check("permission".equals(monitoring.record(2, "permission", true)), "new permission is sent");
            monitoring.release(first);
            TurnOwnership.Lease recreated = monitoring.request(300, 2, monitoring.idleGeneration());
            check(recreated != null && monitoring.claim() == recreated, "recreate for the same turn");
            check(recreated.deadline == first.deadline, "recreating cannot extend the turn deadline");
            check(monitoring.record(2, "permission", true) == null, "permission is deduplicated across instances");
            check("question".equals(monitoring.record(3, "question", true)), "new question is sent");
            monitoring.release(first);
            check(monitoring.owns(recreated), "stale instance cannot release the replacement");
            monitoring.release(recreated);
            TurnOwnership.Lease afterQuestion = monitoring.request(350, 3, monitoring.idleGeneration());
            check(afterQuestion != null && monitoring.claim() == afterQuestion, "recreate for the same question");
            check(monitoring.record(3, "question", true) == null, "question is deduplicated across instances");
            check("done".equals(monitoring.record(4, "done", false)), "notify on completion");
            monitoring.release(afterQuestion);
            check(monitoring.record(4, "done", false) == null, "old terminal is deduplicated");
            check(monitoring.request(400, 3, beforeCompletion) == null, "stale active response predates known completion");
            TurnOwnership.Lease next = monitoring.request(500, 5, monitoring.idleGeneration());
            check(next != null && monitoring.claim() == next, "next active turn starts even when only service observed idle");
            check("error".equals(monitoring.record(6, "error", false)), "notice terminal between foreground observation and first service poll");
            monitoring.release(next);
            TurnOwnership.Lease timeout = monitoring.request(700, 7, monitoring.idleGeneration());
            monitoring.claim();
            check(timeout.deadline == 700 + 10 * 60 * 1000L, "retain the ten minute limit");
            monitoring.release(timeout);
            check(monitoring.request(timeout.deadline, 8, monitoring.idleGeneration()) == null, "expired turn cannot automatically extend its deadline");
            monitoring.observeInactive();
            check(monitoring.request(timeout.deadline + 1, 10, monitoring.idleGeneration()) != null, "an observed idle state allows the next turn");
        }
        RemoteAttention.Source previous = RemoteAttention.current();
        RemoteAttention.Source replacement = RemoteAttention.select(previous.origin, "replacement");
        check(previous.monitoring != replacement.monitoring, "credential replacement invalidates source-scoped state");
        check(replacement.monitoring.record(4, "done", false) == null, "new source does not announce prior completion");
        TurnOwnership restarted = new TurnOwnership();
        restarted.record(100, "done", false);
        restarted.request(200, 1, restarted.idleGeneration());
        check("done".equals(restarted.record(2, "done", false)), "first completion after server restart");
        TurnOwnership fresh = new TurnOwnership();
        TurnOwnership.Lease waiting = fresh.request(100, 4, fresh.idleGeneration());
        check(fresh.claim() == waiting && "permission".equals(fresh.record(4, "permission", true)),
                "the first live prompt is sent even at the foreground baseline revision");
        check(RemoteAttention.select(null, null).monitoring != replacement.monitoring, "disconnect invalidates source-scoped state");
        TurnOwnership invalid = new TurnOwnership();
        invalid.request(0, 1, invalid.idleGeneration());
        check(invalid.record(2, "done", true) == null, "an active turn cannot announce completion");
        check(invalid.record(3, "error", true) == null, "an active turn cannot announce failure");
        check(invalid.record(4, "idle", false) == null, "withdrawal or a cleared prompt is not success");
        TurnOwnership control = new TurnOwnership();
        long observed = control.idleGeneration();
        TurnOwnership.Approval earlier = new TurnOwnership.Approval(control, 4, 1);
        check(earlier.confirm() && earlier.grant(), "start verifying a previous confirmation");
        TurnOwnership.Lease watched = control.request(10, 4, observed);
        check(control.claim() == watched && control.stop(watched.id), "stop only the selected monitor");
        check(!control.owns(watched) && control.claim() == null, "stopped service cannot publish late results");
        check(!earlier.matches(control, 4, 50), "another watch invalidates earlier consent even at the same revision");
        check(control.idleGeneration() != observed && control.request(80, 4, observed) == null,
                "an outstanding read cannot act on a stopped watch");
        TurnOwnership.Lease resumed = control.request(100, 5, control.idleGeneration());
        check(resumed.deadline == watched.deadline, "manual restart cannot extend the window");
        check(!control.stop(watched.id) && control.owns(resumed), "stale notification cannot stop a later monitor");
        check(!new TurnOwnership().stop(resumed.id), "process recreation cannot recover a monitor");
        check(!control.stop(resumed.id) && control.current() == null && control.claim() == null,
                "revoke a pending start but let Android deliver the foreground command");
        TurnOwnership.Lease replacementLease = control.request(120, 5, control.idleGeneration());
        check(control.claim() == replacementLease && !control.stop(resumed.id) && control.owns(replacementLease),
                "a late action cannot tear down the new service");
        check(control.stop(replacementLease.id), "a promoted service can be stopped immediately");
        control.observeInactive();
        check(control.request(300, 6, observed) == null, "late grant after idle cannot monitor the next turn");

        TurnOwnership.Approval dialog = new TurnOwnership.Approval(control, 6, 90);
        dialog.pause();
        check(!dialog.confirm() && !dialog.grant(), "a paused confirmation cannot be accepted on return");
        TurnOwnership.Approval approval = new TurnOwnership.Approval(control, 6, 100);
        check(approval.confirm(), "confirm while visible before the permission pause");
        approval.pause();
        check(approval.grant() && approval.matches(control, 6, 200), "system permission dialog can pause the activity");
        check(!approval.matches(control, 7, 200), "revision change requires fresh confirmation");
        check(!approval.matches(new TurnOwnership(), 6, 200), "a changed source cannot inherit a grant");
        check(!approval.matches(control, 6, 60101), "a delayed approval expires");
        approval.pause();
        check(!approval.matches(control, 6, 300) && !approval.grant(), "leaving during verification prevents a delayed start");
        TurnOwnership.Approval pending = new TurnOwnership.Approval(control, 6, 400);
        check(pending.confirm() && !pending.matches(control, 6, 405), "permission is required");
        control.observeInactive();
        check(pending.grant() && !pending.matches(control, 6, 410), "a new activity window cannot inherit consent");
    }
}
