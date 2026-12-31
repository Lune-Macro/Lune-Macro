package io.github.lunemacro.phone;

import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.util.Base64;
import javax.net.ssl.HttpsURLConnection;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;

final class Ws {
    private static final int MAX = 1 << 21;
    private final Socket socket;
    private final DataInputStream in;
    private final OutputStream out;
    private final SecureRandom random = new SecureRandom();

    Ws(String url) throws Exception {
        URI u = new URI(url);
        boolean tls = u.getScheme().equals("wss");
        int port = u.getPort() > 0 ? u.getPort() : tls ? 443 : 80;
        Socket s = new Socket();
        boolean ok = false;
        try {
            s.connect(new InetSocketAddress(u.getHost(), port), 15000);
            s.setSoTimeout(20000);
            s.setTcpNoDelay(true);
            if (tls) {
                SSLSocket t = (SSLSocket) ((SSLSocketFactory) SSLSocketFactory.getDefault()).createSocket(s, u.getHost(), port, true);
                s = t;
                t.startHandshake();
                if (!HttpsURLConnection.getDefaultHostnameVerifier().verify(u.getHost(), t.getSession())) throw new IOException("wrong certificate");
            }
            byte[] k = new byte[16];
            random.nextBytes(k);
            String key = Base64.getEncoder().encodeToString(k);
            in = new DataInputStream(new BufferedInputStream(s.getInputStream()));
            out = s.getOutputStream();
            out.write(("GET " + u.getRawPath() + (u.getRawQuery() == null ? "" : "?" + u.getRawQuery()) + " HTTP/1.1\r\nHost: " + u.getHost() + (u.getPort() > 0 ? ":" + port : "")
                    + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: " + key + "\r\nSec-WebSocket-Version: 13\r\n\r\n").getBytes(StandardCharsets.US_ASCII));
            out.flush();
            String status = line();
            if (!status.startsWith("HTTP/1.1 101")) throw new IOException("the relay said " + status);
            String accept = "";
            for (String h; !(h = line()).isEmpty(); ) {
                int i = h.indexOf(':');
                if (i > 0 && h.substring(0, i).trim().equalsIgnoreCase("Sec-WebSocket-Accept")) accept = h.substring(i + 1).trim();
            }
            byte[] want = MessageDigest.getInstance("SHA-1").digest((key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").getBytes(StandardCharsets.US_ASCII));
            if (!accept.equals(Base64.getEncoder().encodeToString(want))) throw new IOException("not a WebSocket");
            ok = true;
        } finally {
            if (!ok) try { s.close(); } catch (IOException ignored) { }
        }
        socket = s;
    }

    private String line() throws IOException {
        StringBuilder s = new StringBuilder();
        for (int c; (c = in.read()) != '\n'; ) {
            if (c < 0) throw new EOFException();
            if (s.length() > 8192) throw new IOException("header too long");
            if (c != '\r') s.append((char) c);
        }
        return s.toString();
    }

    String read(int ms) throws IOException {
        socket.setSoTimeout(ms);
        ByteArrayOutputStream msg = new ByteArrayOutputStream();
        while (true) {
            int a = in.readUnsignedByte(), b = in.readUnsignedByte(), op = a & 15;
            long n = b & 127;
            if (n == 126) n = in.readUnsignedShort(); else if (n == 127) n = in.readLong();
            if ((b & 128) != 0 || n < 0 || n + msg.size() > MAX) throw new IOException("bad frame");
            byte[] p = new byte[(int) n];
            in.readFully(p);
            if (op == 8) throw new EOFException("closed");
            if (op == 9) { send(10, p); continue; }
            if (op == 10) continue;
            msg.write(p);
            if ((a & 128) != 0) return new String(msg.toByteArray(), StandardCharsets.UTF_8);
        }
    }

    void send(String text) throws IOException { send(1, text.getBytes(StandardCharsets.UTF_8)); }

    private synchronized void send(int op, byte[] p) throws IOException {
        ByteArrayOutputStream f = new ByteArrayOutputStream();
        f.write(128 | op);
        if (p.length < 126) f.write(128 | p.length); else if (p.length < 65536) { f.write(128 | 126); f.write(p.length >> 8); f.write(p.length); } else throw new IOException("too long");
        byte[] m = new byte[4];
        random.nextBytes(m);
        f.write(m);
        for (int i = 0; i < p.length; i++) f.write(p[i] ^ m[i & 3]);
        out.write(f.toByteArray());
        out.flush();
    }

    void close() { try { socket.close(); } catch (IOException ignored) { } }
}
