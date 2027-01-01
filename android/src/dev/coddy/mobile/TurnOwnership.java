package dev.coddy.mobile;

/** Main-thread state for one selected status source, independent of service instances. */
final class TurnOwnership {
    private static final long LIMIT_MS = 10 * 60 * 1000L;

    /** One tap, including the pause for Android's permission dialog, never a later visit. */
    static final class Approval {
        private final TurnOwnership owner;
        private final long generation, revision, expires;
        private enum Step { DIALOG, PERMISSION, VERIFY, CANCELLED }
        private Step step = Step.DIALOG;

        Approval(TurnOwnership owner, long revision, long now) {
            this.owner = owner;
            this.generation = owner.idleGeneration();
            this.revision = revision;
            this.expires = now + 60_000;
        }

        boolean confirm() {
            if (step != Step.DIALOG) return false;
            step = Step.PERMISSION;
            return true;
        }

        boolean grant() {
            if (step != Step.PERMISSION) return false;
            step = Step.VERIFY;
            return true;
        }

        void pause() { if (step != Step.PERMISSION) step = Step.CANCELLED; }

        boolean verifying() { return step == Step.VERIFY; }

        boolean matches(TurnOwnership current, long observed, long now) {
            return verifying() && owner == current && generation == current.idleGeneration()
                    && observed == revision && now < expires;
        }
    }

    static final class Lease {
        final long deadline;
        final String id = java.util.UUID.randomUUID().toString();
        private boolean claimed;

        private Lease(long deadline) { this.deadline = deadline; }
    }

    private final java.util.Set<Runnable> leaseListeners = new java.util.LinkedHashSet<>();
    private Lease lease;

    void addLeaseListener(Runnable listener) { leaseListeners.add(listener); }
    void removeLeaseListener(Runnable listener) { leaseListeners.remove(listener); }

    private void leaseChanged() {
        for (Runnable listener : leaseListeners) listener.run();
    }
    private long deadline = -1;
    private long revision = -1;
    private long activeBaseline = -1;
    private long idleGeneration;

    long idleGeneration() { return idleGeneration; }

    Lease request(long now, long observedRevision, long generation) {
        if (lease != null || generation != idleGeneration || expired(now)) return null;
        if (deadline < 0) deadline = now + LIMIT_MS;
        if (observedRevision < revision) revision = -1; // Server restarted before this turn.
        activeBaseline = observedRevision;
        idleGeneration++;
        lease = new Lease(deadline);
        leaseChanged();
        return lease;
    }

    Lease current() { return lease; }

    long deadline() { return deadline; }

    boolean expired(long now) { return deadline >= 0 && now >= deadline; }

    // Revoke immediately. Only a claimed command may be stopped through Android;
    // a pending foreground start must first reach onStartCommand.
    boolean stop(String id) {
        if (lease == null || !lease.id.equals(id)) return false;
        boolean stopService = lease.claimed;
        release(lease);
        return stopService;
    }

    Lease claim() {
        if (lease == null || lease.claimed) return null;
        lease.claimed = true;
        return lease;
    }

    boolean owns(Lease candidate) { return candidate != null && lease == candidate; }

    void release(Lease candidate) {
        if (!owns(candidate)) return;
        lease = null;
        idleGeneration++;
        leaseChanged();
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
                if (!active && (previous >= 0 || activeBaseline >= 0) && next > Math.max(previous, activeBaseline)) notice = event;
                break;
            default:
                break;
        }
        if (active && next < activeBaseline) activeBaseline = next;
        if (!active) resetWindow();
        return notice;
    }
}
