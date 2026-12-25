package dev.coddy.mobile;

/** Main-thread state for one selected status source, independent of service instances. */
final class TurnOwnership {
    private static final long LIMIT_MS = 10 * 60 * 1000L;

    static final class Lease {
        final long deadline;
        private boolean claimed;

        private Lease(long deadline) { this.deadline = deadline; }
    }

    private Lease lease;
    private long deadline = -1;
    private long revision = -1;
    private long activeBaseline = -1;
    private long idleGeneration;

    long idleGeneration() { return idleGeneration; }

    Lease request(long now, long observedRevision, long generation) {
        if (lease != null || generation != idleGeneration || (deadline >= 0 && now >= deadline)) return null;
        if (deadline < 0) deadline = now + LIMIT_MS;
        if (observedRevision < revision) revision = -1; // Server restarted before this turn.
        activeBaseline = observedRevision;
        lease = new Lease(deadline);
        return lease;
    }

    Lease claim() {
        if (lease == null || lease.claimed) return null;
        lease.claimed = true;
        return lease;
    }

    boolean owns(Lease candidate) { return candidate != null && lease == candidate; }

    void release(Lease candidate) {
        if (owns(candidate)) lease = null;
    }

    void observeInactive() {
        // If a service still owns the turn, let it read and announce the terminal status.
        if (lease == null) resetWindow();
    }

    private void resetWindow() {
        deadline = -1;
        activeBaseline = -1;
        idleGeneration++;
    }

    String record(long next, String event, boolean active) {
        long previous = revision;
        revision = next;
        String notice = null;
        switch (event) {
            case "permission":
            case "question":
                if (active && next != previous) notice = event;
                break;
            case "done":
            case "error":
                if ((previous >= 0 || activeBaseline >= 0) && next > Math.max(previous, activeBaseline)) notice = event;
                break;
            default:
                break;
        }
        if (active && next < activeBaseline) activeBaseline = next;
        if (!active) resetWindow();
        return notice;
    }
}
