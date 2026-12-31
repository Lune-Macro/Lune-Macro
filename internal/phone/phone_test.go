package phone

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"crypto/ecdh"
	"crypto/rand"

	"github.com/gorilla/websocket"
)

func TestCodeAndSeal(t *testing.T) {
	code := NewCode()
	if len(CleanCode(code)) != 26 || CleanCode(strings.ToLower(code)+" ") != CleanCode(code) {
		t.Fatalf("bad code %q", code)
	}
	a, _ := newChannel(code)
	b, _ := newChannel(strings.ReplaceAll(strings.ToLower(code), "-", " "))
	if a.room != b.room {
		t.Fatal("the same code typed differently must reach the same room")
	}
	d, _ := a.seal("cmd", command{Do: "stop"})
	var c command
	if b.open("cmd", d, &c) != nil || c.Do != "stop" {
		t.Fatal("couldn't open")
	}
	if b.open("feed", d, &c) == nil {
		t.Fatal("a message must not pass as another kind")
	}
	other, _ := newChannel(NewCode())
	if other.open("cmd", d, &c) == nil {
		t.Fatal("another code must not open it")
	}
}

func TestCopiedFolderGetsItsOwnCode(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	log := func(string, string) {}
	h1, err := Open(filepath.Join(a, "phone.json"), nil, log)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(a, "phone.json"))
	_ = os.WriteFile(filepath.Join(b, "phone.json"), raw, 0o600)
	again, _ := Open(filepath.Join(a, "phone.json"), nil, log)
	h2, _ := Open(filepath.Join(b, "phone.json"), nil, log)
	if again.Code() != h1.Code() || h2.Code() == h1.Code() {
		t.Fatal("codes: same folder keeps it, a copy gets a new one")
	}
}

func TestEndpoints(t *testing.T) {
	for s, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/x": true, "https://web.push.apple.com/x": true, "https://wns2-by3p.notify.windows.com/w": true,
		"http://fcm.googleapis.com/x": false, "https://127.0.0.1/x": false, "https://fcm.googleapis.com.evil.com/x": false, "https://evilpush.apple.com.x/": false,
	} {
		if validEndpoint(s) != want {
			t.Errorf("%s: want %v", s, want)
		}
	}
}

func TestPushEncryption(t *testing.T) {
	dir := os.Getenv("PUSH_NODE")
	if dir == "" {
		t.Skip("PUSH_NODE not set")
	}
	k, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	s := Sub{Endpoint: "https://fcm.googleapis.com/fcm/send/abc", P256dh: b64u.EncodeToString(k.PublicKey().Bytes()), Auth: b64u.EncodeToString(auth)}
	body, err := encryptPush(s, []byte("hello phone"))
	if err != nil {
		t.Fatal(err)
	}
	priv, _ := newVAPID()
	head, err := vapidHeader(s.Endpoint, priv, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	js := `const ece=require('http_ece'),c=require('crypto');const [b,priv,auth,h]=process.argv.slice(1);
const e=c.createECDH('prime256v1');e.setPrivateKey(Buffer.from(priv,'base64url'));
process.stdout.write(ece.decrypt(Buffer.from(b,'base64'),{version:'aes128gcm',privateKey:e,authSecret:auth}).toString());
const [,t,k]=h.match(/t=([^,]+), k=(.+)/);const p=t.split('.');const pub=Buffer.from(k,'base64url');
const key=c.createPublicKey({format:'jwk',key:{kty:'EC',crv:'P-256',x:pub.subarray(1,33).toString('base64url'),y:pub.subarray(33).toString('base64url')}});
process.stdout.write(' '+c.verify('sha256',Buffer.from(p[0]+'.'+p[1]),{key,dsaEncoding:'ieee-p1363'},Buffer.from(p[2],'base64url'))+' '+JSON.parse(Buffer.from(p[1],'base64url')).aud);`
	cmd := exec.Command("node", "-e", js, "--", stdB64(body), b64u.EncodeToString(k.Bytes()), s.Auth, head)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "hello phone true https://fcm.googleapis.com" {
		t.Fatalf("%v: %s", err, out)
	}
}

type fake struct{ st State }

func (f *fake) PhoneState() State { return f.st }
func (f *fake) PhoneDo(c, arg string) Reply {
	if c == "shot" {
		return Reply{Text: "Screenshot", Image: image.NewUniform(color.White)}
	}
	if c == "boom" {
		panic("x")
	}
	if c == "bad" {
		return Reply{Err: errors.New("nope")}
	}
	return Reply{Text: "did " + c + arg}
}

func TestThroughRelay(t *testing.T) {
	relay := os.Getenv("LUNE_RELAY")
	if relay == "" {
		t.Skip("LUNE_RELAY not set")
	}
	f := &fake{st: State{Name: "Lune", Kind: "lune", State: "Running", Can: []string{"stop"}}}
	h, err := Open(filepath.Join(t.TempDir(), "phone.json"), f, func(k, s string) { t.Log(k, s) })
	if err != nil {
		t.Fatal(err)
	}
	h.Feed("[01:00:00] before connecting", 1, image.NewRGBA(image.Rect(0, 0, 2000, 900)), false)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go h.Run(ctx)
	wait := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 100; i++ {
			if ok() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("timed out: " + what)
	}
	wait("connect", func() bool { on, _, _ := h.Info(); return on })
	time.Sleep(500 * time.Millisecond)

	u, _ := url.Parse(relay)
	c, _, err := websocket.DefaultDialer.Dial(u.String()+"/r/"+h.ch.room+"?role=phone", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	next := func(kind string) map[string]any {
		t.Helper()
		for {
			_ = c.SetReadDeadline(time.Now().Add(6 * time.Second))
			var m map[string]any
			if err := c.ReadJSON(&m); err != nil {
				t.Fatalf("waiting for %s: %v", kind, err)
			}
			if m["k"] == kind {
				return m
			}
		}
	}
	sync := next("sync")
	var st State
	if sync["on"] != true || h.ch.open("state", sync["state"].(string), &st) != nil || st.State != "Running" || st.Session == "" || st.Vapid == "" {
		t.Fatalf("sync: %v %+v", sync["on"], st)
	}
	var it feedItem
	if err := h.ch.open("feed", next("feed")["d"].(string), &it); err != nil || !strings.HasPrefix(it.Img, "data:image/jpeg") {
		t.Fatal(err)
	}
	wait("watch", func() bool { _, n, _ := h.Info(); return n == 1 })
	do := func(id, cmd, session string) map[string]any {
		d, _ := h.ch.seal("cmd", command{Session: session, ID: id, Do: cmd})
		_ = c.WriteJSON(frame{K: "cmd", D: d})
		var r map[string]any
		b, _ := json.Marshal(next("res"))
		var fr frame
		_ = json.Unmarshal(b, &fr)
		if err := h.ch.open("res", fr.D, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := do("1", "stop", st.Session); r["ok"] != true || r["text"] != "did stop" {
		t.Fatal(r)
	}
	old, _ := h.ch.seal("cmd", command{Session: st.Session, ID: "1", Do: "stop"})
	_ = c.WriteJSON(frame{K: "cmd", D: old})
	old, _ = h.ch.seal("cmd", command{Session: "old", ID: "2", Do: "stop"})
	_ = c.WriteJSON(frame{K: "cmd", D: old})
	if r := do("3", "boom", st.Session); r["id"] != "3" || r["ok"] != false {
		t.Fatal(r)
	}
	h.Live(image.NewRGBA(image.Rect(0, 0, 294, 71)))
	next("live")
	stop()
	for {
		if m := next("host"); m["on"] == false {
			break
		}
	}
}
