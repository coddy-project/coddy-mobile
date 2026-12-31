package dev.coddy.mobile;

import android.content.Context;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import org.json.JSONObject;

/** Only native callers choose the operation. In particular a prompt cannot
 * ask the JNI bridge for an attention bearer, a key or a startup cookie. */
final class RemoteVault {
    private RemoteVault() {}

    static String call(Context context, String owner, String action, String origin, String name,
                       String token, String route, boolean remember) throws Exception {
        byte[] request = new JSONObject().put("op", "detach".equals(action) ? "detach" : "remote")
                .put("owner", owner).put("action", action)
                .put("origin", origin).put("name", name).put("token", token)
                .put("route", route).put("remember", remember).toString().getBytes(StandardCharsets.UTF_8);
        byte[] response = null;
        try {
            response = CoddyNative.call(RuntimeConfig.root(context).getAbsolutePath().getBytes(StandardCharsets.UTF_8), request);
            JSONObject reply = new JSONObject(new String(response, StandardCharsets.UTF_8));
            if (reply.has("error")) throw new IllegalStateException("Remote operation failed");
            return reply.optString("result", "");
        } finally {
            Arrays.fill(request, (byte) 0);
            if (response != null) Arrays.fill(response, (byte) 0);
        }
    }
}
