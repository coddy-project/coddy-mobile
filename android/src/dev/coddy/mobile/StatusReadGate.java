package dev.coddy.mobile;

/** Main-thread coalescing for wake hints and explicit refreshes. */
final class StatusReadGate {
    private boolean pending = true;
    private boolean reading;

    void request() { pending = true; }

    boolean begin(boolean ready) {
        if (!ready || reading || !pending) return false;
        pending = false;
        reading = true;
        return true;
    }

    boolean finish() {
        reading = false;
        return pending;
    }
}
