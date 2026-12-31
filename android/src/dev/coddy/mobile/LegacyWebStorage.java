package dev.coddy.mobile;

import java.io.IOException;
import java.nio.file.FileVisitResult;
import java.nio.file.Files;
import java.nio.file.LinkOption;
import java.nio.file.Path;
import java.nio.file.SimpleFileVisitor;
import java.nio.file.attribute.BasicFileAttributes;

/** Before Chromium opens its profile, retire the old per-port token databases.
 * WebStorage.deleteAllData has no completion callback on supported Androids. */
final class LegacyWebStorage {
    private LegacyWebStorage() {}

    static void clear(Path profile) throws IOException {
        if (Files.isSymbolicLink(profile)) throw new IOException("Invalid WebView profile");
        for (Path dir : new Path[]{profile, profile.resolve("Default")}) {
            if (Files.isSymbolicLink(dir)) throw new IOException("Invalid WebView directory");
            for (String name : new String[]{"Local Storage", "Session Storage"}) {
                Path storage = dir.resolve(name);
                if (Files.notExists(storage, LinkOption.NOFOLLOW_LINKS)) continue;
                Files.walkFileTree(storage, new SimpleFileVisitor<Path>() {
                    @Override public FileVisitResult visitFile(Path file, BasicFileAttributes attrs) throws IOException {
                        Files.delete(file);
                        return FileVisitResult.CONTINUE;
                    }
                    @Override public FileVisitResult postVisitDirectory(Path path, IOException error) throws IOException {
                        if (error != null) throw error;
                        Files.delete(path);
                        return FileVisitResult.CONTINUE;
                    }
                });
            }
        }
    }
}
