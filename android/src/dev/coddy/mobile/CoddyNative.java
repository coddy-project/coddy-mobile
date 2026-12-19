package dev.coddy.mobile;

final class CoddyNative {
    static {
        System.loadLibrary("coddy_jni");
    }

    private CoddyNative() {
    }

    static native byte[] call(byte[] root, byte[] json);
}
