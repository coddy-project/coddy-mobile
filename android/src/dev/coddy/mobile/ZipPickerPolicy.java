package dev.coddy.mobile;

import java.io.File;
import java.io.IOException;
import java.util.Arrays;
import java.util.zip.ZipFile;
import java.util.HashSet;
import java.util.Set;

final class ZipPickerPolicy {
    static final String ZIP = "application/zip";
    static final String ZIP_COMPRESSED = "application/x-zip-compressed";
    private static final Set<String> ACCEPT = new HashSet<>(Arrays.asList(".zip", ZIP, ZIP_COMPRESSED));

    private ZipPickerPolicy() {}

    static boolean accepts(String[] types) {
        if (types == null) return false;
        boolean found = false;
        for (String type : types) {
            if (type == null) return false;
            for (String value : type.split(",", -1)) {
                if (!ACCEPT.contains(value.trim().toLowerCase(java.util.Locale.ROOT))) return false;
                found = true;
            }
        }
        return found;
    }

    static boolean validProviderType(String type, String name) {
        String normalized = type == null ? "" : type.trim().toLowerCase(java.util.Locale.ROOT);
        return ZIP.equals(normalized) || ZIP_COMPRESSED.equals(normalized)
                || ((normalized.isEmpty() || "application/octet-stream".equals(normalized)) && isZipFilename(name));
    }

    static boolean isZipFilename(String name) {
        return name != null && name.length() <= 120 && !name.startsWith(".")
                && name.toLowerCase(java.util.Locale.ROOT).endsWith(".zip")
                && name.indexOf('/') < 0 && name.indexOf('\\') < 0
                && !name.chars().anyMatch(Character::isISOControl);
    }

    static void requireLegacySources(File archive) throws IOException {
        try (ZipFile zip = new ZipFile(archive)) {
            for (java.util.Enumeration<? extends java.util.zip.ZipEntry> entries = zip.entries(); entries.hasMoreElements();) {
                String name = entries.nextElement().getName();
                while (name.startsWith("./")) name = name.substring(2);
                if ("manifest.json".equalsIgnoreCase(name)) throw new PortableArchiveException();
            }
        }
    }

    static final class PortableArchiveException extends IOException {
        PortableArchiveException() { super("Portable ZIP requires the Coddy archive dialog"); }
    }

}
