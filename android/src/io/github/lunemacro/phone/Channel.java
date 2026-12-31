package io.github.lunemacro.phone;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Arrays;
import java.util.Base64;
import javax.crypto.Cipher;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;

final class Channel {
    private static final String ALPHABET = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";
    final String room;
    private final SecretKeySpec key;

    Channel(String code) throws Exception {
        String c = clean(code);
        if (c.length() != 26) throw new IllegalArgumentException("not a pairing code");
        key = new SecretKeySpec(sha("lune phone key v1:" + c), "AES");
        StringBuilder s = new StringBuilder();
        for (byte b : Arrays.copyOf(sha("lune phone room v1:" + c), 16)) s.append(String.format("%02x", b));
        room = s.toString();
    }

    static String clean(String code) {
        StringBuilder s = new StringBuilder();
        for (char ch : code.toUpperCase(java.util.Locale.ROOT).toCharArray()) {
            char x = ch == 'O' ? '0' : ch == 'I' || ch == 'L' ? '1' : ch;
            if (ALPHABET.indexOf(x) >= 0) s.append(x);
        }
        return s.toString();
    }

    private static byte[] sha(String s) throws Exception {
        return MessageDigest.getInstance("SHA-256").digest(s.getBytes(StandardCharsets.UTF_8));
    }

    String open(String kind, String d) throws Exception {
        byte[] b = Base64.getDecoder().decode(d);
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.DECRYPT_MODE, key, new GCMParameterSpec(128, b, 0, 12));
        c.updateAAD(kind.getBytes(StandardCharsets.UTF_8));
        return new String(c.doFinal(b, 12, b.length - 12), StandardCharsets.UTF_8);
    }
}
