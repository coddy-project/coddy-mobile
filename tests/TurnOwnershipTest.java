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
    }
}
