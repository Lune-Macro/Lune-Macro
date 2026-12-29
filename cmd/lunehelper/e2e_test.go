package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
)

// End-to-end tests: real interactions and messages go through the bot's own handlers, and every
// call it makes to Discord's API is captured by a fake HTTP transport that answers like Discord.

type call struct {
	Method, Path string
	Body         map[string]any
	Raw          string
}

type fakeDiscord struct {
	mu    sync.Mutex
	calls []call
	n     int
	audit []map[string]any // entries the audit log endpoint returns
}

// auditEntry makes an audit log entry from just now.
func auditEntry(action discordgo.AuditLogAction, user, target string) map[string]any {
	id := (time.Now().UnixMilli() - 1420070400000) << 22
	return map[string]any{"id": fmt.Sprint(id + int64(randInt(1000))), "user_id": user, "target_id": target, "action_type": int(action)}
}

func (f *fakeDiscord) RoundTrip(r *http.Request) (*http.Response, error) {
	var raw []byte
	if r.Body != nil {
		raw, _ = io.ReadAll(r.Body)
	}
	body := map[string]any{}
	_ = json.Unmarshal(raw, &body)
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		// payload_json part
		if i := bytes.Index(raw, []byte(`{"`)); i >= 0 {
			if j := bytes.LastIndex(raw, []byte("}\r\n")); j > i {
				_ = json.Unmarshal(raw[i:j+1], &body)
			}
		}
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v9")
	f.mu.Lock()
	f.calls = append(f.calls, call{r.Method, path, body, string(raw)})
	f.n++
	id := fmt.Sprint(900000000000000000 + f.n)
	f.mu.Unlock()
	resp := func(code int, v any) (*http.Response, error) {
		b, _ := json.Marshal(v)
		return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(b)), Header: http.Header{"Content-Type": []string{"application/json"}}, Request: r}, nil
	}
	switch {
	case r.Method == "GET" && strings.HasPrefix(path, "/channels/404"):
		return resp(404, map[string]any{"message": "Unknown Channel", "code": 10003})
	case strings.HasSuffix(path, "/callback"):
		return resp(204, nil)
	case r.Method == "POST" && strings.HasPrefix(path, "/users/@me/channels"):
		return resp(200, map[string]any{"id": "500000000000000001", "type": 1})
	case r.Method == "GET" && strings.HasPrefix(path, "/users/"):
		uid := strings.TrimPrefix(path, "/users/")
		return resp(200, map[string]any{"id": uid, "username": "user" + uid[len(uid)-2:]})
	case strings.HasSuffix(path, "/audit-logs"):
		f.mu.Lock()
		var entries []map[string]any
		want := r.URL.Query().Get("action_type")
		for _, e := range f.audit {
			if want == "" || fmt.Sprint(e["action_type"]) == want {
				entries = append(entries, e)
			}
		}
		f.mu.Unlock()
		return resp(200, map[string]any{"audit_log_entries": entries})
	case strings.HasSuffix(path, "/invites"):
		return resp(200, []any{})
	case r.Method == "GET" && strings.Contains(path, "/messages"):
		return resp(200, []any{
			map[string]any{"id": "700000000000000001", "channel_id": chanGeneral, "content": "a", "timestamp": time.Now().Format(time.RFC3339), "author": map[string]any{"id": userAlice}},
			map[string]any{"id": "700000000000000002", "channel_id": chanGeneral, "content": "b", "timestamp": time.Now().Format(time.RFC3339), "author": map[string]any{"id": userBob}},
		})
	case r.Method == "POST" && (strings.HasSuffix(path, "/messages") || strings.HasPrefix(path, "/webhooks/")):
		return resp(200, map[string]any{"id": id, "channel_id": "x", "content": body["content"]})
	case r.Method == "PATCH" && strings.Contains(path, "/members/"):
		return resp(200, map[string]any{"user": map[string]any{"id": "x"}})
	case r.Method == "PUT" && strings.Contains(path, "/messages/") && strings.HasSuffix(path, "/threads"):
		return resp(200, map[string]any{"id": id})
	case r.Method == "POST" && strings.HasSuffix(path, "/threads"):
		return resp(200, map[string]any{"id": id, "type": 11})
	case r.Method == "PUT" && strings.Contains(path, "/commands"):
		return resp(200, []any{})
	case r.Method == "GET" && strings.Contains(path, "/commands"):
		return resp(200, []any{})
	case r.Method == "DELETE", r.Method == "PUT":
		return resp(204, nil)
	}
	return resp(200, map[string]any{"id": id})
}

func (f *fakeDiscord) reset() { f.mu.Lock(); f.calls = nil; f.mu.Unlock() }

func (f *fakeDiscord) find(method, pathPart string) []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []call
	for _, c := range f.calls {
		if c.Method == method && strings.Contains(c.Path, pathPart) {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeDiscord) dump() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var s []string
	for _, c := range f.calls {
		s = append(s, c.Method+" "+c.Path+" "+trunc(c.Raw, 200))
	}
	return strings.Join(s, "\n")
}

const (
	guildID      = "100000000000000001"
	botID        = "100000000000000002"
	ownerID      = "100000000000000003"
	userAlice    = "100000000000000004" // a normal member
	userBob      = "100000000000000005" // a moderator (role)
	roleMod      = "100000000000000006"
	roleBot      = "100000000000000007"
	chanGeneral  = "100000000000000008"
	chanHelp     = "100000000000000009"
	chanStaff    = "100000000000000010"
	chanModLog   = "100000000000000011"
	userCarol    = "100000000000000012" // another normal member
	roleBee      = "100000000000000013" // a plain role
	chanVoiceHub = "100000000000000014"
	chanCounter  = "100000000000000015"
	userDave     = "100000000000000016" // shares a display name with dave2
	userDave2    = "100000000000000017"
)

func e2eBot(t *testing.T) (*Bot, *fakeDiscord) {
	t.Helper()
	fake := &fakeDiscord{}
	s, _ := discordgo.New("Bot test")
	s.Client = &http.Client{Transport: fake}
	s.State = discordgo.NewState()
	s.State.User = &discordgo.User{ID: botID, Username: "Lune", Bot: true}
	s.SyncEvents = true // run handlers inline so tests see their effects
	s.ShouldRetryOnRateLimit = false
	g := &discordgo.Guild{ID: guildID, Name: "Lune", OwnerID: ownerID, MemberCount: 7,
		Roles: []*discordgo.Role{
			{ID: guildID, Name: "@everyone", Permissions: discordgo.PermissionViewChannel | discordgo.PermissionSendMessages},
			{ID: roleMod, Name: "Mod", Position: 5, Permissions: discordgo.PermissionModerateMembers | discordgo.PermissionKickMembers | discordgo.PermissionBanMembers | discordgo.PermissionManageMessages},
			{ID: roleBot, Name: "Lune", Position: 10, Permissions: discordgo.PermissionAdministrator},
			{ID: roleBee, Name: "Bee Expert", Position: 2},
		},
		Channels: []*discordgo.Channel{
			{ID: chanGeneral, GuildID: guildID, Name: "general", Type: discordgo.ChannelTypeGuildText},
			{ID: chanVoiceHub, GuildID: guildID, Name: "Join to Create", Type: discordgo.ChannelTypeGuildVoice},
			{ID: chanCounter, GuildID: guildID, Name: "Members: 0", Type: discordgo.ChannelTypeGuildVoice},
			{ID: chanHelp, GuildID: guildID, Name: "help", Type: discordgo.ChannelTypeGuildForum},
			{ID: chanStaff, GuildID: guildID, Name: "staff", Type: discordgo.ChannelTypeGuildText},
			{ID: chanModLog, GuildID: guildID, Name: "mod-log", Type: discordgo.ChannelTypeGuildText},
		},
		Members: []*discordgo.Member{
			{GuildID: guildID, User: &discordgo.User{ID: ownerID, Username: "owner"}},
			{GuildID: guildID, User: &discordgo.User{ID: botID, Username: "Lune", Bot: true}, Roles: []string{roleBot}},
			{GuildID: guildID, User: &discordgo.User{ID: userAlice, Username: "alice"}, JoinedAt: time.Now().Add(-48 * time.Hour)},
			{GuildID: guildID, User: &discordgo.User{ID: userBob, Username: "bob"}, Roles: []string{roleMod}},
			{GuildID: guildID, User: &discordgo.User{ID: userCarol, Username: "carol", GlobalName: "Carol C"}, Nick: "robmyblox", JoinedAt: time.Now().Add(-72 * time.Hour)},
			{GuildID: guildID, User: &discordgo.User{ID: userDave, Username: "dave_one", GlobalName: "Dave"}},
			{GuildID: guildID, User: &discordgo.User{ID: userDave2, Username: "dave_two", GlobalName: "Dave"}},
		}}
	if err := s.State.GuildAdd(g); err != nil {
		t.Fatal(err)
	}
	st, err := OpenStore(filepath.Join(t.TempDir(), "e2e.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	b := NewBot(s, st, t.TempDir())
	b.Wire()
	_, _ = b.cfg.edit(guildID, func(c *GuildConfig) error {
		c.HelpChannel, c.StaffChannel, c.Logs.Moderation = chanHelp, chanStaff, chanModLog
		return nil
	})
	inviteCache.Store(guildID, cachedInvites{time.Now(), []string{"lune"}})
	return b, fake
}

func member(b *Bot, id string) *discordgo.Member {
	m, _ := b.S.State.Member(guildID, id)
	return m
}

var interactionN = 0

// slash runs a slash command as the given user.
func slash(b *Bot, user, name string, opts ...*discordgo.ApplicationCommandInteractionDataOption) {
	interactionN++
	m := member(b, user)
	i := &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{ID: fmt.Sprint(800000000000000000 + interactionN), AppID: botID, Token: "tok",
		Type: discordgo.InteractionApplicationCommand, GuildID: guildID, ChannelID: chanGeneral, Member: m,
		Data: discordgo.ApplicationCommandInteractionData{Name: name, Options: opts, Resolved: &discordgo.ApplicationCommandInteractionDataResolved{
			Users: map[string]*discordgo.User{userAlice: member(b, userAlice).User, userBob: member(b, userBob).User}}}}}
	b.onInteraction(i)
}

func click(b *Bot, user, customID string, values ...string) {
	interactionN++
	i := &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{ID: fmt.Sprint(800000000000000000 + interactionN), AppID: botID, Token: "tok",
		Type: discordgo.InteractionMessageComponent, GuildID: guildID, ChannelID: chanGeneral, Member: member(b, user),
		Message: &discordgo.Message{ID: "1"}, Data: discordgo.MessageComponentInteractionData{CustomID: customID, Values: values}}}
	b.onInteraction(i)
}

var msgN = 0

func say(b *Bot, user, text string) *discordgo.Message {
	msgN++
	m := &discordgo.Message{ID: fmt.Sprint(600000000000000000 + msgN), GuildID: guildID, ChannelID: chanGeneral, Content: text,
		Author: member(b, user).User, Member: &discordgo.Member{Roles: member(b, user).Roles}, Timestamp: time.Now()}
	for _, w := range strings.Fields(text) {
		if mm := reUserMention.FindStringSubmatch(w); mm != nil {
			m.Mentions = append(m.Mentions, &discordgo.User{ID: mm[1]})
		}
	}
	b.onMessage(m)
	return m
}

func opt(name string, v any) *discordgo.ApplicationCommandInteractionDataOption {
	o := &discordgo.ApplicationCommandInteractionDataOption{Name: name, Value: v}
	switch v.(type) {
	case float64:
		o.Type = discordgo.ApplicationCommandOptionInteger
	case bool:
		o.Type = discordgo.ApplicationCommandOptionBoolean
	default:
		o.Type = discordgo.ApplicationCommandOptionString
		if s, ok := v.(string); ok && len(s) == 18 && strings.Trim(s, "0123456789") == "" && (name == "user") {
			o.Type = discordgo.ApplicationCommandOptionUser
		}
	}
	return o
}

func subOpt(name string, opts ...*discordgo.ApplicationCommandInteractionDataOption) *discordgo.ApplicationCommandInteractionDataOption {
	return &discordgo.ApplicationCommandInteractionDataOption{Name: name, Type: discordgo.ApplicationCommandOptionSubCommand, Options: opts}
}

// responseText is everything the bot answered an interaction with.
func responses(f *fakeDiscord) string {
	var out []string
	for _, c := range append(f.find("POST", "/callback"), f.find("POST", "/webhooks/")...) {
		out = append(out, c.Raw)
	}
	return strings.Join(out, "\n")
}

func TestE2EModeration(t *testing.T) {
	b, f := e2eBot(t)

	// a normal member can't warn
	slash(b, userAlice, "warn", opt("user", userBob), opt("reason", "test"))
	if !strings.Contains(responses(f), "permission") {
		t.Fatalf("alice could warn:\n%s", f.dump())
	}
	f.reset()

	// a moderator warns alice: a case, a DM, a mod log entry and a reply
	slash(b, userBob, "warn", opt("user", userAlice), opt("reason", "spamming"))
	if cs := b.userCases(guildID, userAlice); len(cs) != 1 || cs[0].Action != "warn" || cs[0].Reason != "spamming" || cs[0].Mod != userBob {
		t.Fatalf("case: %+v\n%s", cs, f.dump())
	}
	if len(f.find("POST", "/channels/"+chanModLog+"/messages")) != 1 {
		t.Fatalf("no mod log:\n%s", f.dump())
	}
	if len(f.find("POST", "/users/@me/channels")) != 1 || !strings.Contains(responses(f), "Warned") {
		t.Fatalf("no DM or reply:\n%s", f.dump())
	}
	// can't act on the owner, or on someone above you
	f.reset()
	slash(b, userBob, "warn", opt("user", ownerID))
	if !strings.Contains(responses(f), "server owner") {
		t.Fatalf("warned the owner:\n%s", f.dump())
	}

	// 3 warnings -> automatic timeout (default escalation)
	f.reset()
	slash(b, userBob, "warn", opt("user", userAlice), opt("reason", "2"))
	slash(b, userBob, "warn", opt("user", userAlice), opt("reason", "3"))
	if len(f.find("PATCH", "/guilds/"+guildID+"/members/"+userAlice)) != 1 {
		t.Fatalf("no escalation timeout:\n%s", f.dump())
	}
	cs := b.userCases(guildID, userAlice)
	if cs[len(cs)-1].Action != "timeout" || !cs[len(cs)-1].Auto {
		t.Fatalf("escalation case: %+v", cs[len(cs)-1])
	}

	// kick needs confirmation, then happens
	f.reset()
	slash(b, userBob, "kick", opt("user", userAlice), opt("reason", "bye"))
	if len(f.find("DELETE", "/members/"+userAlice)) != 0 {
		t.Fatal("kicked without confirming")
	}
	var tok string
	pendMu.Lock()
	for k := range pends {
		tok = k
	}
	pendMu.Unlock()
	click(b, userAlice, "cf:"+tok+":y") // someone else can't confirm
	if len(f.find("DELETE", "/members/"+userAlice)) != 0 {
		t.Fatal("someone else confirmed the kick")
	}
	click(b, userBob, "cf:"+tok+":y")
	if len(f.find("DELETE", "/guilds/"+guildID+"/members/"+userAlice)) != 1 {
		t.Fatalf("not kicked:\n%s", f.dump())
	}

	// tempban, then it gets lifted when it ends
	f.reset()
	slash(b, userBob, "ban", opt("user", userAlice), opt("duration", "1m"))
	pendMu.Lock()
	for k := range pends {
		tok = k
	}
	pendMu.Unlock()
	click(b, userBob, "cf:"+tok+":y")
	if len(f.find("PUT", "/bans/"+userAlice)) != 1 {
		t.Fatalf("not banned:\n%s", f.dump())
	}
	for _, c := range b.userCases(guildID, userAlice) {
		if c.Action == "tempban" {
			c.Until = time.Now().Add(-time.Second)
			_ = b.saveCase(guildID, c)
		}
	}
	b.liftTempbans()
	if len(f.find("DELETE", "/bans/"+userAlice)) != 1 {
		t.Fatalf("temp ban not lifted:\n%s", f.dump())
	}

	// message command version, with a prefix
	f.reset()
	say(b, userBob, ",warnings <@"+userAlice+">")
	if len(f.find("POST", "/channels/"+chanGeneral+"/messages")) != 1 {
		t.Fatalf(",warnings didn't answer:\n%s", f.dump())
	}
}

func TestE2EAvatarShortcuts(t *testing.T) {
	b, f := e2eBot(t)
	for _, text := range []string{"<@" + botID + "> av <@" + userBob + ">", "<@" + botID + "> av", "<@" + botID + "> pfp", "<@" + botID + "> avatar <@" + userBob + ">", ",av"} {
		f.reset()
		b.cd.mu.Lock()
		b.cd.m = nil
		b.cd.mu.Unlock()
		say(b, userAlice, text)
		posts := f.find("POST", "/channels/"+chanGeneral+"/messages")
		if len(posts) != 1 || !strings.Contains(posts[0].Raw, "avatar") {
			t.Errorf("%q: no avatar reply:\n%s", text, f.dump())
		}
	}
	f.reset()
	b.cd.m = nil
	b.am = newAMState() // six messages in a row would (rightly) trip spam protection
	say(b, userAlice, "<@"+botID+"> av <@"+userBob+">")
	// message commands look the user up through the API (the fake answers "user05" for bob's ID)
	if !strings.Contains(f.find("POST", "/channels/")[0].Raw, "user05's avatar") {
		t.Error("@Lune av @bob didn't show bob's avatar", f.dump())
	}
}

func TestE2EHelpDetection(t *testing.T) {
	b, f := e2eBot(t)
	say(b, userAlice, "is lune broken?")
	posts := f.find("POST", "/channels/"+chanGeneral+"/messages")
	if len(posts) != 1 || !strings.Contains(posts[0].Raw, chanHelp) {
		t.Fatalf("no help pointer:\n%s", f.dump())
	}
	f.reset()
	say(b, userAlice, "my macro keeps crashing") // same person, inside the cooldown
	if len(f.find("POST", "/channels/")) != 0 {
		t.Fatal("answered twice inside the cooldown")
	}
	say(b, userBob, "is lune broken?") // staff aren't answered
	if len(f.find("POST", "/channels/")) != 0 {
		t.Fatal("answered staff")
	}
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.Help.AnswerStaff = true; return nil })
	b.am = newAMState()
	b.hcd.m = nil                      // the channel cooldown would (rightly) hold back a second identical answer
	say(b, userBob, "is lune broken?") // unless that's turned on
	if len(f.find("POST", "/channels/"+chanGeneral+"/messages")) != 1 {
		t.Fatalf("answer_staff didn't answer staff:\n%s", f.dump())
	}
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.Help.AnswerStaff = false; return nil })
	f.reset()
	say(b, ownerID, "i love lune") // not a question
	if len(f.find("POST", "/channels/")) != 0 {
		t.Fatal("answered normal chat")
	}
}

func TestE2EHelpDetectionContext(t *testing.T) {
	b, f := e2eBot(t)
	reset := func() { f.reset(); b.hcd.m = nil; b.am = newAMState() }
	replies := func() []call { return f.find("POST", "/channels/"+chanGeneral+"/messages") }

	// a vague follow-up counts after the same person mentioned Lune
	say(b, userCarol, "trying lune for the first time today")
	if len(replies()) != 0 {
		t.Fatalf("answered a normal message:\n%s", f.dump())
	}
	say(b, userCarol, "it wont open")
	if r := replies(); len(r) != 1 || !strings.Contains(r[0].Raw, "setting up Lune") || !strings.Contains(r[0].Raw, chanHelp) {
		t.Fatalf("follow-up not answered with the install answer:\n%s", f.dump())
	}
	// ...but not from someone who never mentioned it
	reset()
	say(b, userAlice, "it wont open")
	if len(replies()) != 0 {
		t.Fatal("answered a vague message with no context")
	}
	// staff already helping that person: don't interrupt
	reset()
	say(b, userBob, "<@"+userCarol+"> try running it as admin")
	say(b, userCarol, "lune keeps crashing")
	if len(replies()) != 0 {
		t.Fatalf("interrupted staff helping someone:\n%s", f.dump())
	}
	// the same message twice is only judged once
	reset()
	say(b, userAlice, "lune keeps crashing after updating")
	b.hcd.m = nil
	say(b, userAlice, "lune keeps crashing after updating")
	if len(replies()) != 1 {
		t.Fatalf("answered a repeat (%d replies)", len(replies()))
	}
	// a custom response is used
	reset()
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error {
		g.Help.Responses[catMacro] = "Macro trouble? See {help}, {user}."
		return nil
	})
	say(b, userAlice, "my macro is stuck")
	if r := replies(); len(r) != 1 || !strings.Contains(r[0].Raw, "Macro trouble?") || !strings.Contains(r[0].Raw, userAlice) {
		t.Fatalf("custom response:\n%s", f.dump())
	}
	// no help channel: nothing
	reset()
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.HelpChannel = ""; return nil })
	say(b, userCarol, "lune wont launch")
	if len(replies()) != 0 {
		t.Fatal("answered with no help channel set")
	}
	// a help channel that was deleted: nothing either
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.HelpChannel = "404000000000000001"; return nil })
	say(b, userCarol, "lune wont install")
	if len(replies()) != 0 {
		t.Fatal("answered with a missing help channel")
	}
	// detection turned off
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.HelpChannel, g.Help.Enabled = chanHelp, false; return nil })
	say(b, userCarol, "is lune down")
	if len(replies()) != 0 {
		t.Fatal("answered with detection off")
	}
	// it never makes posts, threads or channels for anyone
	if len(f.find("POST", "/threads")) != 0 || len(f.find("POST", "/guilds/"+guildID+"/channels")) != 0 {
		t.Fatalf("created a post or channel:\n%s", f.dump())
	}
}

func TestE2EAutomod(t *testing.T) {
	b, f := e2eBot(t)
	// phishing: deleted, timed out, staff told
	m := say(b, userAlice, "free nitro https://dlscord-gift.com/claim")
	if len(f.find("DELETE", "/messages/"+m.ID)) != 1 || len(f.find("PATCH", "/members/"+userAlice)) != 1 || len(f.find("POST", "/channels/"+chanStaff+"/messages")) != 1 {
		t.Fatalf("phishing not handled:\n%s", f.dump())
	}
	// spam: 6 messages in 5 seconds
	f.reset()
	for i := 0; i < 6; i++ {
		say(b, userAlice, fmt.Sprintf("msg %d", i))
	}
	if len(f.find("DELETE", "/messages/")) != 1 {
		t.Fatalf("spam not caught exactly once:\n%s", f.dump())
	}
	// staff are exempt
	f.reset()
	say(b, userBob, "https://bit.ly/abc")
	if len(f.find("DELETE", "/messages/")) != 0 {
		t.Fatal("staff message deleted")
	}
	// this server's own invite is fine, others aren't
	f.reset()
	say(b, userAlice, "join discord.gg/lune")
	if len(f.find("DELETE", "/messages/")) != 0 {
		t.Fatal("own invite deleted")
	}
	say(b, userAlice, "join discord.gg/other")
	if len(f.find("DELETE", "/messages/")) != 1 {
		t.Fatal("other invite kept")
	}
	// a regex rule with a reply
	f.reset()
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error {
		g.Regex = append(g.Regex, RegexRule{ID: 1, Name: "ip question", Pattern: `\bwhat'?s the ip\b`, Action: "none", Response: "There's no IP: Lune isn't a server.", Enabled: true})
		return nil
	})
	say(b, userAlice, "whats the ip")
	if p := f.find("POST", "/channels/"+chanGeneral+"/messages"); len(p) != 1 || !strings.Contains(p[0].Raw, "no IP") {
		t.Fatalf("regex reply missing:\n%s", f.dump())
	}
}

func TestE2EAliasesAndSetup(t *testing.T) {
	b, f := e2eBot(t)
	slash(b, ownerID, "alias", subOpt("add", opt("name", "whois"), opt("command", "userinfo")))
	if g := b.cfg.get(guildID); len(g.Aliases) != 1 || g.Aliases[0].Target != "userinfo" {
		t.Fatalf("alias not saved: %+v\n%s", g.Aliases, f.dump())
	}
	time.Sleep(50 * time.Millisecond) // registration runs in the background
	f.reset()
	slash(b, userAlice, "whois")
	if !strings.Contains(responses(f), "alice") {
		t.Fatalf("/whois didn't run /userinfo:\n%s", f.dump())
	}
	f.reset()
	say(b, userAlice, ",whois")
	if len(f.find("POST", "/channels/"+chanGeneral+"/messages")) != 1 {
		t.Fatalf("!whois didn't work:\n%s", f.dump())
	}
	// a staff command's alias stays staff-only
	f.reset()
	slash(b, ownerID, "alias", subOpt("add", opt("name", "w"), opt("command", "warn")))
	slash(b, userAlice, "w", opt("user", userBob))
	if !strings.Contains(responses(f), "permission") {
		t.Fatal("alias bypassed permissions")
	}
	// /setup opens the wizard; picking a channel saves it
	f.reset()
	slash(b, ownerID, "setup")
	if !strings.Contains(responses(f), "Setup") || !strings.Contains(responses(f), "setup:help") {
		t.Fatalf("no setup wizard:\n%s", f.dump())
	}
	click(b, ownerID, "setup:suggest", chanGeneral)
	if b.cfg.get(guildID).SuggestChannel != chanGeneral {
		t.Fatal("setup didn't save the channel")
	}
	click(b, userAlice, "setup:suggest", chanStaff) // non-admins can't
	if b.cfg.get(guildID).SuggestChannel != chanGeneral {
		t.Fatal("a member changed the setup")
	}
}

func TestE2ESuggestionsPollsReminders(t *testing.T) {
	b, f := e2eBot(t)
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.SuggestChannel = chanGeneral; return nil })
	slash(b, userAlice, "suggest", opt("suggestion", "Add a dark mode to the bot"))
	var s Suggestion
	if err := b.st.Get([]string{"suggestions", guildID}, Key(1), &s); err != nil || s.Text != "Add a dark mode to the bot" {
		t.Fatalf("suggestion not saved: %v\n%s", err, f.dump())
	}
	click(b, userBob, "sg:1:up")
	click(b, userAlice, "sg:1:up")
	click(b, userAlice, "sg:1:up") // again removes it
	_ = b.st.Get([]string{"suggestions", guildID}, Key(1), &s)
	if up, _ := s.tally(); up != 1 {
		t.Fatalf("votes: %+v", s.Votes)
	}
	f.reset()
	slash(b, userBob, "suggestion", opt("id", float64(1)), opt("status", "approved"), opt("response", "Soon"))
	_ = b.st.Get([]string{"suggestions", guildID}, Key(1), &s)
	if s.Status != "approved" || len(f.find("POST", "/users/@me/channels")) != 1 {
		t.Fatalf("review didn't save or DM:\n%s", f.dump())
	}

	slash(b, userAlice, "poll", opt("question", "Best field?"), opt("options", "Pine | Rose"), opt("duration", "1h"))
	click(b, userBob, "poll:1:1")
	var p Poll
	_ = b.st.Get([]string{"polls", guildID}, Key(1), &p)
	if p.Votes[userBob] != 1 {
		t.Fatalf("poll vote: %+v", p.Votes)
	}

	slash(b, userAlice, "remindme", opt("in", "1m"), opt("about", "check the hive"))
	var r Reminder
	_ = b.st.Get([]string{"reminders"}, Key(1), &r)
	r.At = time.Now().Add(-time.Second)
	_ = b.st.Put([]string{"reminders"}, Key(1), r)
	f.reset()
	b.sendReminders()
	if p := f.find("POST", "/channels/"+chanGeneral+"/messages"); len(p) != 1 || !strings.Contains(p[0].Raw, "check the hive") {
		t.Fatalf("reminder not sent:\n%s", f.dump())
	}
	if b.st.Get([]string{"reminders"}, Key(1), &r) != ErrNotFound {
		t.Fatal("reminder not removed after sending")
	}
}

func TestE2ELogs(t *testing.T) {
	b, f := e2eBot(t)
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.Logs.Messages = chanStaff; return nil })
	m := say(b, userAlice, "a message that gets deleted")
	f.reset()
	b.S.SyncEvents = true
	b.S.State.MaxMessageCount = 0
	// simulate Discord's delete event through the session's handlers
	ev := &discordgo.MessageDelete{Message: &discordgo.Message{ID: m.ID, ChannelID: chanGeneral, GuildID: guildID}}
	callHandlers(b, ev)
	p := f.find("POST", "/channels/"+chanStaff+"/messages")
	if len(p) != 1 || !strings.Contains(p[0].Raw, "a message that gets deleted") || !strings.Contains(p[0].Raw, userAlice) {
		t.Fatalf("delete log:\n%s", f.dump())
	}
	// an edit
	f.reset()
	m2 := say(b, userAlice, "before text")
	callHandlers(b, &discordgo.MessageUpdate{Message: &discordgo.Message{ID: m2.ID, ChannelID: chanGeneral, GuildID: guildID, Content: "after text", Author: m2.Author}})
	p = f.find("POST", "/channels/"+chanStaff+"/messages")
	if len(p) != 1 || !strings.Contains(p[0].Raw, "before text") || !strings.Contains(p[0].Raw, "after text") {
		t.Fatalf("edit log:\n%s", f.dump())
	}
	// excluded channels aren't logged
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.Logs.Exclude.Channels = []string{chanGeneral}; return nil })
	f.reset()
	m3 := say(b, userAlice, "secret")
	callHandlers(b, &discordgo.MessageDelete{Message: &discordgo.Message{ID: m3.ID, ChannelID: chanGeneral, GuildID: guildID}})
	if len(f.find("POST", "/channels/"+chanStaff+"/messages")) != 0 {
		t.Fatal("excluded channel was logged")
	}
}

// callHandlers runs an event through every handler the bot registered for that event type.
func callHandlers(b *Bot, ev any) {
	for _, h := range b.hooks {
		fv := reflect.ValueOf(h)
		if fv.Type().NumIn() == 2 && fv.Type().In(1) == reflect.TypeOf(ev) {
			fv.Call([]reflect.Value{reflect.ValueOf(b.S), reflect.ValueOf(ev)})
		}
	}
}

func TestE2EForumChannels(t *testing.T) {
	b, f := e2eBot(t)
	// suggestions, bug reports and feedback all accept a forum: each item becomes its own post
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error {
		g.SuggestChannel, g.BugChannel, g.FeedbackChannel = chanHelp, chanHelp, chanHelp
		return nil
	})
	slash(b, userAlice, "suggest", opt("suggestion", "Add a forum test"))
	posts := f.find("POST", "/channels/"+chanHelp+"/threads")
	if len(posts) != 1 || !strings.Contains(posts[0].Raw, "Suggestion #1") || !strings.Contains(posts[0].Raw, "Add a forum test") {
		t.Fatalf("no forum post for the suggestion:\n%s", f.dump())
	}
	var s Suggestion
	_ = b.st.Get([]string{"suggestions", guildID}, Key(1), &s)
	if s.Channel == chanHelp || s.Channel == "" || s.Message != s.Channel {
		t.Fatalf("suggestion should point at its forum post: %+v", s)
	}
	f.reset()
	b.bugSubmitted(&Ctx{B: b, S: b.S, Guild: guildID, Channel: chanGeneral, User: member(b, userAlice).User, Member: member(b, userAlice),
		I: &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{ID: "1", AppID: botID, Token: "t", GuildID: guildID, Member: member(b, userAlice), Type: discordgo.InteractionModalSubmit}}},
		nil, map[string]string{"title": "Crash on start", "desc": "d", "expected": "e", "actual": "a", "version": "v0.18.0"})
	if p := f.find("POST", "/channels/"+chanHelp+"/threads"); len(p) != 1 || !strings.Contains(p[0].Raw, "Bug #1: Crash on start") {
		t.Fatalf("no forum post for the bug:\n%s", f.dump())
	}
	// a staff status change edits the post's message, which lives in the post's own thread
	var r BugReport
	_ = b.st.Get([]string{"bugs", guildID}, Key(1), &r)
	if r.Channel == chanHelp || r.Message != r.Channel {
		t.Fatalf("bug should point at its forum post: %+v", r)
	}
}

func TestE2ESetupPages(t *testing.T) {
	b, f := e2eBot(t)
	// Discord allows at most 5 rows of components per message
	g := b.cfg.get(guildID)
	for p := range setupPages {
		if _, rows := b.setupView(g, p); len(rows) > 5 {
			t.Errorf("setup page %d has %d rows", p+1, len(rows))
		}
	}
	if _, rows := b.setupFinish(g); len(rows) > 5 {
		t.Errorf("features page has %d rows", len(rows))
	}
	for p := 0; p <= len(setupPages); p++ {
		f.reset()
		click(b, ownerID, fmt.Sprintf("setupnav:%d", p))
		if len(f.find("POST", "/callback")) != 1 {
			t.Fatalf("page %d: no answer:\n%s", p, f.dump())
		}
	}
	for _, x := range []string{"help", "automod", "raid", "dm", "guide", "done"} {
		f.reset()
		click(b, ownerID, "setupfeat:"+x)
		if len(f.find("POST", "/callback")) == 0 {
			t.Fatalf("feature %s: no answer:\n%s", x, f.dump())
		}
	}
}

func TestE2EPrefixCommands(t *testing.T) {
	b, f := e2eBot(t)
	for _, c := range b.reg.list {
		if !c.Prefix {
			t.Errorf("/%s isn't a message command", c.Name)
		}
	}
	// staff commands with the prefix: purge asks to confirm, then deletes
	say(b, userBob, ",purge 5")
	if p := f.find("POST", "/channels/"+chanGeneral+"/messages"); len(p) != 1 || !strings.Contains(p[0].Raw, "cf:") {
		t.Fatalf("!purge didn't ask:\n%s", f.dump())
	}
	var tok string
	pendMu.Lock()
	for k := range pends {
		tok = k
	}
	pendMu.Unlock()
	click(b, userBob, "cf:"+tok+":y")
	if len(f.find("POST", "/bulk-delete")) != 1 {
		t.Fatalf("!purge didn't delete:\n%s", f.dump())
	}
	// a member can't use staff commands this way either
	f.reset()
	say(b, userAlice, ",purge 5")
	if p := f.find("POST", "/channels/"+chanGeneral+"/messages"); len(p) != 1 || !strings.Contains(p[0].Raw, "permission") {
		t.Fatalf("member ran !purge:\n%s", f.dump())
	}
	// subcommands, choices and the bot mention work too
	b.cd.m = nil
	f.reset()
	say(b, ownerID, "<@"+botID+"> helpdetect sensitivity high")
	if b.cfg.get(guildID).Help.Sensitivity != sensHigh {
		t.Fatalf("@Lune helpdetect sensitivity high didn't apply:\n%s", f.dump())
	}
	f.reset()
	say(b, ownerID, ",helpdetect settings on 1 1")
	if g := b.cfg.get(guildID); g.Help.CooldownS != 1 || g.Help.ChannelQuietS != 1 || !g.Help.Enabled {
		t.Fatalf("!helpdetect settings on 1 1: %+v\n%s", g.Help, f.dump())
	}
	// forms can't open from a message: it says so instead of failing silently
	f.reset()
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.BugChannel = chanStaff; return nil })
	say(b, userAlice, ",report 0.18.0 win11")
	if p := f.find("POST", "/channels/"+chanGeneral+"/messages"); len(p) != 1 || !strings.Contains(p[0].Raw, "slash command") {
		t.Fatalf("!report:\n%s", f.dump())
	}
}

func TestE2EPrefix(t *testing.T) {
	b, f := e2eBot(t)
	if b.cfg.get(guildID).Prefix != "," {
		t.Fatal("default prefix isn't ,")
	}
	say(b, userAlice, ",prefix")
	if p := f.find("POST", "/channels/"+chanGeneral+"/messages"); len(p) != 1 || !strings.Contains(p[0].Raw, "The prefix is") {
		t.Fatalf(",prefix:\n%s", f.dump())
	}
	f.reset()
	b.cd.m = nil
	slash(b, userAlice, "prefix", opt("new", "?"))
	if b.cfg.get(guildID).Prefix != "," || !strings.Contains(responses(f), "Only admins") {
		t.Fatal("a member changed the prefix")
	}
	slash(b, ownerID, "prefix", opt("new", "!"))
	if g := b.cfg.get(guildID); g.Prefix != "!" || !g.PrefixSet {
		t.Fatalf("prefix not changed: %+v", g.Prefix)
	}
	f.reset()
	say(b, userAlice, "!av")
	if len(f.find("POST", "/channels/"+chanGeneral+"/messages")) != 1 {
		t.Fatal("new prefix doesn't work")
	}
	f.reset()
	b.cd.m = nil
	say(b, userAlice, ",av")
	if len(f.find("POST", "/channels/"+chanGeneral+"/messages")) != 0 {
		t.Fatal("old prefix still works")
	}
	slash(b, ownerID, "prefix", opt("new", "/x"))
	if b.cfg.get(guildID).Prefix != "!" {
		t.Fatal("accepted a / prefix")
	}
	// servers still on the old default move to ","; a chosen "!" stays
	_ = b.st.Put([]string{"config"}, "old1", map[string]any{"prefix": "!"})
	_ = b.st.Put([]string{"config"}, "old2", map[string]any{"prefix": "!", "prefix_set": true})
	if b.cfg.get("old1").Prefix != "," || b.cfg.get("old2").Prefix != "!" {
		t.Fatal("old prefix migration")
	}
}

func TestE2ERoles(t *testing.T) {
	b, f := e2eBot(t)
	say(b, userAlice, ",roles")
	if p := f.find("POST", "/channels/"+chanGeneral+"/messages"); len(p) != 1 || !strings.Contains(p[0].Raw, roleBee) || !strings.Contains(p[0].Raw, roleMod) {
		t.Fatalf(",roles:\n%s", f.dump())
	}
	// give a role by username, nickname, display name or ID; the role by name
	for _, who := range []string{"carol", "robmyblox", "Carol C", userCarol, "<@" + userCarol + ">", "rob"} {
		f.reset()
		b.cd.m = nil
		b.am = newAMState()
		say(b, ownerID, ",role "+who+" bee expert")
		if len(f.find("PUT", "/members/"+userCarol+"/roles/"+roleBee)) != 1 {
			t.Errorf(",role %s bee expert didn't give the role:\n%s", who, f.dump())
		}
	}
	// already has it: taken away
	m := member(b, userCarol)
	m.Roles = append(m.Roles, roleBee)
	f.reset()
	b.am = newAMState()
	say(b, ownerID, ",role carol Bee Expert")
	if len(f.find("DELETE", "/members/"+userCarol+"/roles/"+roleBee)) != 1 {
		t.Fatalf("didn't remove the role:\n%s", f.dump())
	}
	// a moderator without Manage Roles can't, members can't, and mod roles need an admin
	f.reset()
	b.am = newAMState()
	say(b, userBob, ",role carol bee expert")
	say(b, userAlice, ",role carol bee expert")
	if len(f.find("PUT", "/roles/")) != 0 {
		t.Fatalf("someone without permission gave a role:\n%s", f.dump())
	}
	// unknown names say so
	f.reset()
	b.am = newAMState()
	say(b, ownerID, ",role nobodyhere bee expert")
	if p := f.find("POST", "/channels/"+chanGeneral+"/messages"); len(p) != 1 || !strings.Contains(p[0].Raw, "find a member") {
		t.Fatalf("unknown member:\n%s", f.dump())
	}
	// other commands take names too
	f.reset()
	b.cd.m = nil
	b.am = newAMState()
	say(b, userAlice, ",av robmyblox")
	if len(f.find("POST", "/channels/"+chanGeneral+"/messages")) != 1 || len(f.find("GET", "/users/"+userCarol)) != 1 {
		t.Fatalf(",av by nickname:\n%s", f.dump())
	}
}
