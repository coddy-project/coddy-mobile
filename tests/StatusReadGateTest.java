package dev.coddy.mobile;

public final class StatusReadGateTest {
    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        ownershipWakesVisibleReader();
        StatusReadGate gate = new StatusReadGate();
        check(!gate.begin(false), "wait for registration before the initial read");
        check(gate.begin(true), "initial read after registration, even without a hint");
        gate.request();
        gate.request();
        check(!gate.begin(true), "never overlap reads");
        check(gate.finish(), "a hint during a read requires a follow-up");
        check(gate.begin(true), "read the latest snapshot again");
        check(!gate.finish(), "coalesced hints don't generate duplicate reads");
        check(!gate.begin(true), "a quiet local core must not be polled");
        gate.request();
        check(gate.begin(true) && !gate.finish(), "poll timers and explicit refresh can request a read");
    }

    private static void ownershipWakesVisibleReader() {
        TurnOwnership owner = new TurnOwnership();
        StatusReadGate gate = new StatusReadGate();
        Runnable wake = gate::request;
        owner.addLeaseListener(wake);
        check(gate.begin(true) && !gate.finish(), "visible activity starts with a snapshot");
        TurnOwnership.Lease lease = owner.request(10, 1, owner.idleGeneration());
        check(owner.current() == lease && gate.begin(true) && !gate.finish(), "lease acquisition wakes the activity");
        owner.release(lease);
        check(owner.current() == null && owner.deadline() == lease.deadline && gate.begin(true) && !gate.finish(),
                "service release wakes the activity and preserves the original deadline");
        owner.removeLeaseListener(wake);
        owner.request(20, 1, owner.idleGeneration());
        check(!gate.begin(true), "a detached activity is not notified");
    }
}
