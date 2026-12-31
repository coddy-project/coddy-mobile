package dev.coddy.mobile;

import android.content.Context;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import java.security.KeyStore;
import java.security.SecureRandom;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

final class StorageKey {
    private static final String ALIAS = "coddy-storage-key-v1";
    private static final String STOCK_ALIAS = "coddy-device-key-v1";
    private static final String STOCK_PREFS = "device-key";

    static String get(Context context) throws Exception {
        return unwrap(context, ALIAS, "native-key");
    }

    static boolean remembered(Context context) {
        return context.getSharedPreferences(STOCK_PREFS, Context.MODE_PRIVATE).contains("wrapped");
    }

    static boolean hasRecords(Context context) {
        java.io.File dir = new java.io.File(context.getFilesDir(), "coddy/mobile-credentials");
        if (!dir.exists()) return false;
        String[] names = dir.list();
        return names == null || names.length != 0;
    }

    static synchronized void forget(Context context) {
        if (!context.getSharedPreferences(STOCK_PREFS, Context.MODE_PRIVATE).edit().clear().commit())
            throw new IllegalStateException("Could not reset device key");
    }

    static synchronized String device(Context context, boolean reset) throws Exception {
        if (reset) {
            KeyStore store = KeyStore.getInstance("AndroidKeyStore");
            store.load(null);
            store.deleteEntry(STOCK_ALIAS);
            forget(context);
        } else if (hasRecords(context) && !remembered(context)) {
            throw new IllegalStateException("Wrapped device key missing");
        }
        return unwrap(context, STOCK_ALIAS, STOCK_PREFS);
    }

    private static synchronized String unwrap(Context context, String alias, String preferences) throws Exception {
        KeyStore store = KeyStore.getInstance("AndroidKeyStore");
        store.load(null);
        android.content.SharedPreferences prefs = context.getSharedPreferences(preferences, Context.MODE_PRIVATE);
        String saved = prefs.getString("wrapped", null);
        if (!store.containsAlias(alias)) {
            if (saved != null) throw new IllegalStateException("Storage key unavailable");
            KeyGenerator generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
            generator.init(new KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
            generator.generateKey();
        }
        SecretKey key = (SecretKey) store.getKey(alias, null);
        byte[] raw;
        if (saved == null) {
            raw = new byte[32];
            new SecureRandom().nextBytes(raw);
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.ENCRYPT_MODE, key);
            byte[] encrypted = cipher.doFinal(raw);
            byte[] combined = new byte[cipher.getIV().length + encrypted.length];
            System.arraycopy(cipher.getIV(), 0, combined, 0, cipher.getIV().length);
            System.arraycopy(encrypted, 0, combined, cipher.getIV().length, encrypted.length);
            if (!prefs.edit().putString("wrapped", Base64.encodeToString(combined, Base64.NO_WRAP)).commit()) {
                // A failed commit can still change this process's in-memory preferences.
                prefs.edit().remove("wrapped").apply();
                java.util.Arrays.fill(raw, (byte) 0);
                throw new IllegalStateException("Could not save storage key");
            }
        } else {
            byte[] combined = Base64.decode(saved, Base64.NO_WRAP);
            if (combined.length != 60) throw new IllegalStateException("Invalid storage key");
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.DECRYPT_MODE, key, new GCMParameterSpec(128, combined, 0, 12));
            raw = cipher.doFinal(combined, 12, combined.length - 12);
        }
        char[] hex = new char[64];
        char[] digits = "0123456789abcdef".toCharArray();
        for (int i = 0; i < raw.length; i++) { hex[2*i] = digits[(raw[i] & 255) >>> 4]; hex[2*i+1] = digits[raw[i] & 15]; }
        java.util.Arrays.fill(raw, (byte) 0);
        String result = new String(hex);
        java.util.Arrays.fill(hex, (char) 0);
        return result;
    }
}
