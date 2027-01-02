package dev.coddy.mobile;

import android.content.Context;
import android.os.Handler;
import android.os.Looper;
import android.os.MessageQueue;
import android.os.ParcelFileDescriptor;
import android.system.ErrnoException;
import android.system.Os;
import android.system.OsConstants;
import java.io.FileDescriptor;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.JSONObject;

/** One local subscription per process. All subscriber and listener state lives on the main looper. */
final class LocalStatusEvents {
    private static final Handler MAIN = new Handler(Looper.getMainLooper());
    private static final ExecutorService WORKER = Executors.newSingleThreadExecutor();
    private static final Set<LocalStatusEvents> CLIENTS = new LinkedHashSet<>();
    private static final byte[] BUFFER = new byte[4096];
    private static final int INPUT = MessageQueue.OnFileDescriptorEventListener.EVENT_INPUT;
    private static final int ERROR = MessageQueue.OnFileDescriptorEventListener.EVENT_ERROR;
    private static ParcelFileDescriptor pipe;
    private static boolean opening, unavailable;
    private final Runnable wake;

    private LocalStatusEvents(Runnable wake) { this.wake = wake; }

    static LocalStatusEvents subscribe(Context context, Runnable wake) {
        LocalStatusEvents client = new LocalStatusEvents(wake);
        CLIENTS.add(client);
        if (pipe == null && !opening && !unavailable) {
            opening = true;
            Context app = context.getApplicationContext();
            WORKER.execute(() -> {
                ParcelFileDescriptor result = open(app);
                MAIN.post(() -> opened(result));
            });
        }
        return client;
    }

    boolean ready() { return !opening; }
    boolean receiving() { return pipe != null; }

    void close() {
        CLIENTS.remove(this);
        if (!CLIENTS.isEmpty()) return;
        closePipe();
        unavailable = false;
        // If a native call is in flight, opened() takes responsibility for its FD.
    }

    private static ParcelFileDescriptor open(Context context) {
        ParcelFileDescriptor descriptor = null;
        try {
            byte[] result = CoddyNative.call(RuntimeConfig.root(context).getAbsolutePath().getBytes(StandardCharsets.UTF_8),
                    "{\"op\":\"watchStatus\"}".getBytes(StandardCharsets.UTF_8));
            JSONObject response = new JSONObject(new String(result, StandardCharsets.UTF_8));
            Object fd = response.opt("fd");
            if (!(fd instanceof Integer) || (int) fd <= 0 || !response.optString("error", "").isEmpty()) return null;
            descriptor = ParcelFileDescriptor.adoptFd((int) fd);
            FileDescriptor raw = descriptor.getFileDescriptor();
            // Never install a listener for a descriptor that might block the looper.
            if (OsConstants.S_ISFIFO(Os.fstat(raw).st_mode)
                    && (Os.fcntlInt(raw, OsConstants.F_GETFL, 0) & OsConstants.O_NONBLOCK) != 0
                    && (Os.fcntlInt(raw, OsConstants.F_GETFD, 0) & OsConstants.FD_CLOEXEC) != 0) return descriptor;
        } catch (Exception | LinkageError unsupported) {
            // Older cores do not provide this optional operation.
        }
        closeDescriptor(descriptor);
        return null;
    }

    private static void opened(ParcelFileDescriptor result) {
        opening = false;
        if (CLIENTS.isEmpty()) {
            closeDescriptor(result);
            return;
        }
        pipe = result;
        if (pipe != null) {
            try {
                Looper.myQueue().addOnFileDescriptorEventListener(pipe.getFileDescriptor(), INPUT | ERROR, LocalStatusEvents::readable);
            } catch (RuntimeException unavailable) {
                closePipe();
            }
        }
        unavailable = pipe == null;
        wakeClients();
    }

    private static int readable(FileDescriptor fd, int events) {
        if (pipe == null || pipe.getFileDescriptor() != fd) return 0;
        boolean ended = (events & ERROR) != 0;
        // Normally one nonblocking read drains all hints. Bound work per dispatch
        // to keep a busy producer from monopolizing the main looper.
        for (int i = 0; !ended && i < 16; i++) {
            try {
                if (Os.read(fd, BUFFER, 0, BUFFER.length) == 0) ended = true;
            } catch (ErrnoException error) {
                if (error.errno == OsConstants.EINTR) continue;
                ended = error.errno != OsConstants.EAGAIN;
                break;
            } catch (java.io.InterruptedIOException interrupted) {
                break;
            }
        }
        if (ended) {
            closePipe();
            unavailable = true;
        }
        wakeClients();
        return ended ? 0 : INPUT | ERROR;
    }

    private static void wakeClients() {
        for (LocalStatusEvents client : new ArrayList<>(CLIENTS)) {
            if (CLIENTS.contains(client)) client.wake.run();
        }
    }

    private static void closePipe() {
        if (pipe == null) return;
        Looper.myQueue().removeOnFileDescriptorEventListener(pipe.getFileDescriptor());
        closeDescriptor(pipe);
        pipe = null;
    }

    private static void closeDescriptor(ParcelFileDescriptor descriptor) {
        if (descriptor == null) return;
        try { descriptor.close(); }
        catch (IOException ignored) { /* Already unusable. */ }
    }
}
