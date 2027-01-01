package dev.coddy.mobile;

public final class ZipPickerPolicyTest {
    public static void main(String[] args) throws Exception {
        expect(true, new String[]{".zip,application/zip,application/x-zip-compressed"});
        expect(true, new String[]{".zip", "application/zip", "application/x-zip-compressed"});
        expect(true, new String[]{" .ZIP "});
        expect(true, new String[]{"APPLICATION/ZIP, application/x-ZIP-compressed"});
        expect(false, new String[]{});
        expect(false, new String[]{".zip", "text/plain"});
        expect(false, new String[]{".zip,"});
        expect(false, new String[]{"application/octet-stream"});
        expect(false, new String[]{".zip,application/zip,*/*"});
        expect(false, new String[]{""});
        expect(false, null);
        if (!ZipPickerPolicy.validProviderType("application/octet-stream", "file.ZIP")
                || ZipPickerPolicy.validProviderType("application/octet-stream", "file.txt")
                || !ZipPickerPolicy.validProviderType(null, "file.zip")
                || ZipPickerPolicy.validProviderType(null, null)
                || ZipPickerPolicy.validProviderType("application/octet-stream", "../file.zip")
                || ZipPickerPolicy.validProviderType("text/plain", "file.zip")
                || !ZipPickerPolicy.validProviderType("APPLICATION/ZIP", null)) throw new AssertionError("provider type policy");
        if (!ZipPickerPolicy.isZipFilename("пример.ZIP") || ZipPickerPolicy.isZipFilename("../archive.zip")
                || ZipPickerPolicy.isZipFilename("archive.zip\n")) throw new AssertionError("unsafe ZIP name policy");
        legacyArchive("src/manifest.json", false);
        legacyArchive("./MANIFEST.JSON", true);
        legacyArchive("manifest.json", true);
    }


    private static void legacyArchive(String entry, boolean portable) throws Exception {
        java.nio.file.Path archive = java.nio.file.Files.createTempFile("coddy-test", ".zip");
        try {
            try (java.util.zip.ZipOutputStream zip = new java.util.zip.ZipOutputStream(java.nio.file.Files.newOutputStream(archive))) {
                zip.putNextEntry(new java.util.zip.ZipEntry(entry));
                zip.write(new byte[]{'{'});
            }
            boolean refused = false;
            try { ZipPickerPolicy.requireLegacySources(archive.toFile()); }
            catch (ZipPickerPolicy.PortableArchiveException expected) { refused = true; }
            if (refused != portable) throw new AssertionError(entry);
        } finally { java.nio.file.Files.delete(archive); }
    }

    private static void expect(boolean expected, String[] types) {
        if (ZipPickerPolicy.accepts(types) != expected) throw new AssertionError(java.util.Arrays.toString(types));
    }
}
