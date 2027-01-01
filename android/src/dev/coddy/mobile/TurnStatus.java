package dev.coddy.mobile;

import android.content.Context;
import java.nio.charset.StandardCharsets;
import org.json.JSONObject;

final class TurnStatus {
    static final TurnStatus UNSUPPORTED = new TurnStatus(false, 0, "", null);
    final boolean active;
    final long revision;
    final String event;
    final JSONObject local;

    private TurnStatus(boolean active, long revision, String event, JSONObject local) {
        this.active = active;
        this.revision = revision;
        this.event = event;
        this.local = local;
    }

    static TurnStatus read(Context context, RemoteAttention.Source source) {
        if (source != RemoteAttention.current()) return null;
        try {
            return readSnapshot(context, source);
        } catch (UnsupportedOperationException unsupported) {
            return UNSUPPORTED;
        } catch (Exception unavailable) {
            // Never surface a response body or a vault exception to the user.
            return null;
        }
    }

    private static TurnStatus readSnapshot(Context context, RemoteAttention.Source source) throws Exception {
        if (source.origin == null) {
            byte[] result = CoddyNative.call(RuntimeConfig.root(context).getAbsolutePath().getBytes(StandardCharsets.UTF_8),
                    "{\"op\":\"status\"}".getBytes(StandardCharsets.UTF_8));
            JSONObject status = new JSONObject(new String(result, StandardCharsets.UTF_8));
            if (!status.optString("error", "").isEmpty()) return null;
            return new TurnStatus(status.getBoolean("active"), status.getLong("revision"), status.getString("event"), status);
        }
        String response;
        if (source.route == null) response = RemoteAttention.fetch(source);
        else {
            String token = RemoteVault.call(context, "", "attention", source.origin, "", "", source.route, false);
            if (token.isEmpty()) return UNSUPPORTED;
            response = RemoteAttention.fetch(source, token);
        }
        if (response == null) return null;
        JSONObject status = new JSONObject(response);
        Object active = status.opt("active"), revision = status.opt("revision"), event = status.opt("event");
        if (!(active instanceof Boolean) || !(revision instanceof Integer || revision instanceof Long)
                || ((Number) revision).longValue() < 0 || !(event instanceof String)) return null;
        switch ((String) event) {
            case "running": case "permission": case "question":
                if (!(Boolean) active) return null;
                break;
            case "idle": case "done": case "error":
                if ((Boolean) active) return null;
                break;
            default: return null;
        }
        return new TurnStatus((Boolean) active, ((Number) revision).longValue(), (String) event, null);
    }

    static int alertText(String event) {
        switch (event) {
            case "done": return R.string.turn_done;
            case "error": return R.string.turn_error;
            case "permission": return R.string.turn_permission;
            case "question": return R.string.turn_question;
            default: return 0;
        }
    }

    void updateLocalWidget(Context context) {
        if (local == null) return;
        try { StatusWidget.updateSnapshot(context, local); }
        catch (Exception unavailable) { /* Widget status is optional. */ }
    }
}
