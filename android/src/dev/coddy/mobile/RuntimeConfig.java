package dev.coddy.mobile;

import android.content.Context;
import android.os.Build;
import java.io.File;
import java.io.IOException;
import java.util.Locale;

final class RuntimeConfig {
    static boolean smoke() {
        String fingerprint = Build.FINGERPRINT.toLowerCase(Locale.ROOT);
        return BuildOptions.SMOKE && (fingerprint.contains("sdk_gphone") || fingerprint.contains("generic") || fingerprint.contains("emulator"));
    }

    static File root(Context context) throws IOException {
        File root = smoke() ? new File(context.getFilesDir(), "smoke") : context.getFilesDir();
        if (!root.isDirectory() && !root.mkdirs() && !root.isDirectory())
            throw new IOException("Cannot create private root");
        return root;
    }
}
