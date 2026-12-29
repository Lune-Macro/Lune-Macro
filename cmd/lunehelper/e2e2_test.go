package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
)

// End-to-end tests for the newer modules (same fake Discord as e2e_test.go).

func lastPost(f *fakeDiscord, channel string) string {
	p := f.find("POST", "/channels/"+channel+"/messages")
	if len(p) == 0 {
		return ""
	}
	return p[len(p)-1].Raw
}

func onlyPick(t *testing.T) string {
	t.Helper()
	pendMu.Lock()
	defer pendMu.Unlock()
	var tok string
	for k := range pends {
		tok = k
	}
	return tok
}

func TestE2EParserNamesRepliesAndPicks(t *testing.T) {
	b, f := e2eBot(t)
	// a channel by name
	say(b, userBob, ",lock general")
	if len(f.find("PUT", "/channels/"+chanGeneral+"/permissions/"+guildID)) != 1 {
		t.Fatalf(",lock general:\n%s", f.dump())
	}
	// replying to someone names them
	f.reset()
	b.am = newAMState()
	m := &discordgo.Message{ID: "650000000000000001", GuildID: guildID, ChannelID: chanGeneral, Content: ",warn spamming links", Author: member(b, userBob).User,
		Member: &discordgo.Member{Roles: member(b, userBob).Roles}, ReferencedMessage: &discordgo.Message{ID: "650000000000000000", Author: member(b, userAlice).User}}
	b.onMessage(m)
	if cs := b.userCases(guildID, userAlice); len(cs) != 1 || cs[0].Reason != "spamming links" {
		t.Fatalf("reply + ,warn: %+v\n%s", cs, f.dump())
	}
	// two members called "Dave": a menu to pick from, and picking runs the command
	f.reset()
	b.am = newAMState()
	b.cd.m = nil
	say(b, userAlice, ",userinfo Dave")
	p := lastPost(f, chanGeneral)
	if !strings.Contains(p, "pick:") || !strings.Contains(p, userDave) || !strings.Contains(p, userDave2) {
		t.Fatalf("no pick menu:\n%s", f.dump())
	}
	var tok string
	pickMu.Lock()
	for k := range picks {
		tok = k
	}
	pickMu.Unlock()
	click(b, userBob, "pick:"+tok, userDave2) // someone else can't pick
	f.reset()
	b.cd.m = nil
	click(b, userAlice, "pick:"+tok, userDave2)
	if p := lastPost(f, chanGeneral); !strings.Contains(p, userDave2) || strings.Contains(p, "pick:") {
		t.Fatalf("picking didn't run the command:\n%s", f.dump())
	}
	// right-click → Apps → Avatar
	f.reset()
	interactionN++
	i := &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{ID: fmt.Sprint(800000000000000000 + interactionN), AppID: botID, Token: "tok",
		Type: discordgo.InteractionApplicationCommand, GuildID: guildID, ChannelID: chanGeneral, Member: member(b, userAlice),
		Data: discordgo.ApplicationCommandInteractionData{Name: "Avatar", CommandType: discordgo.UserApplicationCommand, TargetID: userCarol,
			Resolved: &discordgo.ApplicationCommandInteractionDataResolved{Users: map[string]*discordgo.User{userCarol: member(b, userCarol).User}}}}}
	b.cd.m = nil
	b.onInteraction(i)
	if !strings.Contains(responses(f), "carol") {
		t.Fatalf("Avatar context menu:\n%s", f.dump())
	}
}

func TestE2ENicknameAndMassRole(t *testing.T) {
	b, f := e2eBot(t)
	slash(b, ownerID, "nickname", opt("user", userCarol), opt("nickname", "Rob"))
	if p := f.find("PATCH", "/members/"+userCarol); len(p) != 1 || !strings.Contains(p[0].Raw, "Rob") {
		t.Fatalf("nickname:\n%s", f.dump())
	}
	f.reset()
	slash(b, userBob, "nickname", opt("user", userCarol), opt("nickname", "x")) // no Manage Nicknames
	if len(f.find("PATCH", "/members/")) != 0 {
		t.Fatal("a mod without Manage Nicknames renamed someone")
	}
	massDelay = 0
	f.reset()
	slash(b, ownerID, "massrole", opt("action", "add"), &discordgo.ApplicationCommandInteractionDataOption{Name: "role", Type: discordgo.ApplicationCommandOptionRole, Value: roleBee}, opt("who", "humans"))
	click(b, ownerID, "cf:"+onlyPick(t)+":y")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		massMu.Lock()
		running := massJobs[guildID] != nil
		massMu.Unlock()
		if !running {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	// humans: owner, alice, bob, carol, dave, dave2 (not the bot)
	if n := len(f.find("PUT", "/roles/"+roleBee)); n != 6 {
		t.Fatalf("mass role gave %d:\n%s", n, f.dump())
	}
	if !strings.Contains(lastPost(f, chanGeneral), "Done") {
		t.Fatalf("no summary:\n%s", f.dump())
	}
}

func TestE2ESecurity(t *testing.T) {
	sec = &secTracker{events: map[string][]time.Time{}, acted: map[string]time.Time{}, perms: map[string]int64{}} // fresh counters for each run
	b, f := e2eBot(t)
	slash(b, ownerID, "security", subOpt("toggle", opt("enabled", true)))
	if !b.cfg.get(guildID).Security.Enabled {
		t.Fatal("security not on")
	}
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.Logs.Security = chanModLog; return nil })
	// alice (untrusted) deletes 4 channels in a minute: limit is 3, so her roles are stripped
	member(b, userAlice).Roles = []string{roleBee}
	for i := 0; i < 4; i++ {
		ch := fmt.Sprint(300000000000000000 + i)
		f.mu.Lock()
		f.audit = []map[string]any{auditEntry(discordgo.AuditLogActionChannelDelete, userAlice, ch)}
		f.mu.Unlock()
		b.secEvent(guildID, userAlice, "channel_delete", "")
	}
	if len(f.find("DELETE", "/members/"+userAlice+"/roles/"+roleBee)) != 1 || !strings.Contains(lastPost(f, chanModLog), "nuke") {
		t.Fatalf("not stopped:\n%s", f.dump())
	}
	// the owner is never stopped
	f.reset()
	for i := 0; i < 10; i++ {
		b.secEvent(guildID, ownerID, "channel_delete", "")
	}
	if len(f.find("DELETE", "/members/")) != 0 {
		t.Fatal("punished the owner")
	}
	// a bot added by someone untrusted is kicked; by the owner, kept
	f.reset()
	f.mu.Lock()
	f.audit = []map[string]any{auditEntry(discordgo.AuditLogActionBotAdd, userAlice, "555000000000000001")}
	f.mu.Unlock()
	b.secBotAdded(guildID, &discordgo.User{ID: "555000000000000001", Username: "nukebot", Bot: true})
	if len(f.find("DELETE", "/members/555000000000000001")) != 1 {
		t.Fatalf("untrusted bot not kicked:\n%s", f.dump())
	}
	f.reset()
	f.mu.Lock()
	f.audit = []map[string]any{auditEntry(discordgo.AuditLogActionBotAdd, ownerID, "555000000000000002")}
	f.mu.Unlock()
	b.secBotAdded(guildID, &discordgo.User{ID: "555000000000000002", Username: "goodbot", Bot: true})
	if len(f.find("DELETE", "/members/555000000000000002")) != 0 {
		t.Fatal("kicked a bot the owner added")
	}
	// dangerous permissions given to a role by someone untrusted are put back
	f.reset()
	sec.setPerms(guildID, roleBee, 0)
	f.mu.Lock()
	f.audit = []map[string]any{auditEntry(discordgo.AuditLogActionRoleUpdate, userAlice, roleBee)}
	f.mu.Unlock()
	b.secRolePerms(guildID, &discordgo.Role{ID: roleBee, Permissions: discordgo.PermissionAdministrator}, 0, discordgo.PermissionAdministrator)
	if p := f.find("PATCH", "/roles/"+roleBee); len(p) != 1 || !strings.Contains(p[0].Raw, `"permissions":"0"`) {
		t.Fatalf("permissions not reverted:\n%s", f.dump())
	}
	// trusting her stops all of that
	slash(b, ownerID, "security", subOpt("trust", opt("user", userAlice)))
	if !b.trusted(guildID, userAlice) {
		t.Fatal("trust didn't save")
	}
}

func TestE2ECustomCommandsAndResponders(t *testing.T) {
	b, f := e2eBot(t)
	slash(b, ownerID, "customcommand", subOpt("add", opt("name", "rules"), opt("response", "Hi {mention}, read the rules in {server}. {random:A|A}")))
	b.am = newAMState()
	say(b, userAlice, ",rules")
	if p := lastPost(f, chanGeneral); !strings.Contains(p, userAlice) || !strings.Contains(p, "read the rules in Lune. A") {
		t.Fatalf(",rules:\n%s", f.dump())
	}
	// alias, embed, cooldown, channel restriction
	slash(b, ownerID, "customcommand", subOpt("alias", opt("name", "rules"), opt("alias", "r")))
	slash(b, ownerID, "customcommand", subOpt("options", opt("name", "rules"), opt("embed", true), opt("cooldown", float64(60))))
	f.reset()
	say(b, userCarol, ",r")
	if p := lastPost(f, chanGeneral); !strings.Contains(p, `"embeds":[{`) {
		t.Fatalf(",r (embed):\n%s", f.dump())
	}
	f.reset()
	say(b, userCarol, ",r")
	if lastPost(f, chanGeneral) != "" {
		t.Fatal("cooldown ignored")
	}
	slash(b, ownerID, "customcommand", subOpt("restrict", opt("name", "rules"), &discordgo.ApplicationCommandInteractionDataOption{Name: "channel", Type: discordgo.ApplicationCommandOptionChannel, Value: chanStaff}))
	f.reset()
	b.cd.m = nil
	say(b, userAlice, ",rules")
	if lastPost(f, chanGeneral) != "" {
		t.Fatal("ran outside its channel")
	}
	// built-in names are refused
	f.reset()
	slash(b, ownerID, "customcommand", subOpt("add", opt("name", "ban"), opt("response", "x")))
	if !strings.Contains(responses(f), "built-in") {
		t.Fatal("took a built-in name")
	}
	// a regex autoresponder with an embed
	slash(b, ownerID, "autoresponder", subOpt("add", opt("trigger", `\bwhat'?s the ip\b`), opt("response", "No IP, {user}."), opt("match", "regex"), opt("embed", true)))
	f.reset()
	b.am = newAMState()
	say(b, userAlice, "yo whats the ip")
	if p := lastPost(f, chanGeneral); !strings.Contains(p, "No IP, alice.") || !strings.Contains(p, `"embeds":[{`) {
		t.Fatalf("regex autoresponder:\n%s", f.dump())
	}
}

func TestE2ELeveling(t *testing.T) {
	b, f := e2eBot(t)
	slash(b, ownerID, "levels", subOpt("toggle", opt("enabled", true)))
	slash(b, ownerID, "levels", subOpt("reward", opt("level", float64(1)), &discordgo.ApplicationCommandInteractionDataOption{Name: "role", Type: discordgo.ApplicationCommandOptionRole, Value: roleBee}))
	if g := b.cfg.get(guildID).Levels; !g.Enabled || len(g.Rewards) != 1 {
		t.Fatalf("levels config: %+v", g)
	}
	f.reset()
	for i := 0; i < 10; i++ { // 10 messages, cooldown cleared each time: 150-250 XP, past level 1 (100)
		b.hcd.m = nil
		b.am = newAMState()
		say(b, userCarol, fmt.Sprintf("hello there %d", i))
	}
	var e XPEntry
	_ = b.st.Get(xpPath(guildID), userCarol, &e)
	if e.XP < 150 || e.Messages != 10 {
		t.Fatalf("xp: %+v", e)
	}
	if !strings.Contains(f.dump(), "reached **level 1**") || len(f.find("PUT", "/members/"+userCarol+"/roles/"+roleBee)) < 1 {
		t.Fatalf("no level-up message or reward:\n%s", f.dump())
	}
	// the cooldown: two quick messages count once
	_ = b.st.Delete(xpPath(guildID), userAlice)
	b.hcd.m = nil
	say(b, userAlice, "one")
	say(b, userAlice, "two")
	_ = b.st.Get(xpPath(guildID), userAlice, &e)
	if e.Messages != 1 {
		t.Fatalf("cooldown: %+v", e)
	}
	f.reset()
	slash(b, userAlice, "leaderboard")
	if r := responses(f); !strings.Contains(r, userCarol) || !strings.Contains(r, "#1") {
		t.Fatalf("leaderboard:\n%s", f.dump())
	}
	f.reset()
	slash(b, userAlice, "rank", opt("user", userCarol))
	if !strings.Contains(responses(f), "Level 1") {
		t.Fatalf("rank:\n%s", f.dump())
	}
	if l, into, need := levelOf(xpFor(0) + xpFor(1) + 5); l != 2 || into != 5 || need != xpFor(2) {
		t.Fatal(l, into, need)
	}
}

func TestE2EGiveaway(t *testing.T) {
	b, f := e2eBot(t)
	slash(b, userBob, "giveaway", subOpt("start", opt("prize", "Gifted Bee"), opt("duration", "1h"), opt("winners", float64(1))))
	if !strings.Contains(lastPost(f, chanGeneral), "gw:1") {
		t.Fatalf("no giveaway:\n%s", f.dump())
	}
	click(b, userAlice, "gw:1")
	click(b, userCarol, "gw:1")
	click(b, userDave, "gw:1")
	click(b, userDave, "gw:1") // leaves again
	var g Giveaway
	_ = b.st.Get(gwPath(guildID), Key(1), &g)
	if len(g.Entrants) != 2 {
		t.Fatalf("entrants: %v", g.Entrants)
	}
	// time's up
	g.Ends = time.Now().Add(-time.Second)
	_ = b.st.Put(gwPath(guildID), Key(1), g)
	f.reset()
	b.endGiveaways()
	_ = b.st.Get(gwPath(guildID), Key(1), &g)
	if !g.Ended || len(g.Won) != 1 || !contains(g.Entrants, g.Won[0]) || !strings.Contains(lastPost(f, chanGeneral), "won **Gifted Bee**") {
		t.Fatalf("ending: %+v\n%s", g, f.dump())
	}
	first := g.Won[0]
	slash(b, userBob, "giveaway", subOpt("reroll", opt("id", float64(1))))
	_ = b.st.Get(gwPath(guildID), Key(1), &g)
	if len(g.Won) != 1 || g.Won[0] == first {
		t.Fatalf("reroll picked the same winner: %v", g.Won)
	}
	// a role requirement
	slash(b, userBob, "giveaway", subOpt("start", opt("prize", "Stickers"), opt("duration", "1h"), &discordgo.ApplicationCommandInteractionDataOption{Name: "role", Type: discordgo.ApplicationCommandOptionRole, Value: roleBee}))
	f.reset()
	click(b, userAlice, "gw:2")
	if !strings.Contains(responses(f), "You need") {
		t.Fatal("role requirement ignored")
	}
}

func TestE2ECountersMilestonesSchedules(t *testing.T) {
	b, f := e2eBot(t)
	slash(b, ownerID, "counter", subOpt("add", &discordgo.ApplicationCommandInteractionDataOption{Name: "channel", Type: discordgo.ApplicationCommandOptionChannel, Value: chanCounter}, opt("template", "Members: {members}")))
	f.reset()
	b.updateCounters()
	if p := f.find("PATCH", "/channels/"+chanCounter); len(p) == 0 || !strings.Contains(p[len(p)-1].Raw, "Members: 7") {
		t.Fatalf("counter:\n%s", f.dump())
	}
	slash(b, ownerID, "counter", subOpt("milestone", opt("every", float64(4)), &discordgo.ApplicationCommandInteractionDataOption{Name: "channel", Type: discordgo.ApplicationCommandOptionChannel, Value: chanGeneral}))
	gd, _ := b.S.State.Guild(guildID)
	gd.MemberCount = 8
	f.reset()
	b.milestone(guildID)
	if !strings.Contains(lastPost(f, chanGeneral), "8 members") {
		t.Fatalf("milestone:\n%s", f.dump())
	}
	f.reset()
	b.milestone(guildID) // same milestone isn't announced twice
	if lastPost(f, chanGeneral) != "" {
		t.Fatal("milestone announced twice")
	}
	// a daily scheduled message
	slash(b, ownerID, "schedule", subOpt("add", &discordgo.ApplicationCommandInteractionDataOption{Name: "channel", Type: discordgo.ApplicationCommandOptionChannel, Value: chanGeneral},
		opt("when", "1h"), opt("message", "Daily reminder: update Lune"), opt("repeat", "daily")))
	var s Schedule
	_ = b.st.Get(schedPath(guildID), Key(1), &s)
	s.Next = time.Now().Add(-time.Minute)
	_ = b.st.Put(schedPath(guildID), Key(1), s)
	f.reset()
	b.sendSchedules()
	_ = b.st.Get(schedPath(guildID), Key(1), &s)
	if !strings.Contains(lastPost(f, chanGeneral), "Daily reminder") || s.Next.Before(time.Now().Add(23*time.Hour)) {
		t.Fatalf("schedule: next %v\n%s", s.Next, f.dump())
	}
}

func TestE2EReactionRolesAndVoice(t *testing.T) {
	b, f := e2eBot(t)
	link := "https://discord.com/channels/" + guildID + "/" + chanGeneral + "/777000000000000001"
	slash(b, ownerID, "reactionrole", subOpt("add", opt("message", link), opt("emoji", "🐝"), &discordgo.ApplicationCommandInteractionDataOption{Name: "role", Type: discordgo.ApplicationCommandOptionRole, Value: roleBee}))
	if len(f.find("PUT", "/messages/777000000000000001/reactions/")) != 1 || len(b.cfg.get(guildID).ReactionRoles) != 1 {
		t.Fatalf("reaction role setup:\n%s", f.dump())
	}
	f.reset()
	callHandlers(b, &discordgo.MessageReactionAdd{MessageReaction: &discordgo.MessageReaction{UserID: userCarol, MessageID: "777000000000000001", ChannelID: chanGeneral, GuildID: guildID, Emoji: discordgo.Emoji{Name: "🐝"}}})
	callHandlers(b, &discordgo.MessageReactionRemove{MessageReaction: &discordgo.MessageReaction{UserID: userCarol, MessageID: "777000000000000001", ChannelID: chanGeneral, GuildID: guildID, Emoji: discordgo.Emoji{Name: "🐝"}}})
	if len(f.find("PUT", "/members/"+userCarol+"/roles/"+roleBee)) != 1 || len(f.find("DELETE", "/members/"+userCarol+"/roles/"+roleBee)) != 1 {
		t.Fatalf("reaction role events:\n%s", f.dump())
	}
	// temp voice: joining the hub makes a channel and moves you in; leaving deletes it
	slash(b, ownerID, "voice", subOpt("setup", &discordgo.ApplicationCommandInteractionDataOption{Name: "channel", Type: discordgo.ApplicationCommandOptionChannel, Value: chanVoiceHub}))
	if b.cfg.get(guildID).Voice.Hub != chanVoiceHub {
		t.Fatal("voice setup didn't save")
	}
	f.reset()
	callHandlers(b, &discordgo.VoiceStateUpdate{VoiceState: &discordgo.VoiceState{GuildID: guildID, ChannelID: chanVoiceHub, UserID: userCarol}})
	made := f.find("POST", "/guilds/"+guildID+"/channels")
	if len(made) != 1 || !strings.Contains(made[0].Raw, "robmyblox's channel") || len(f.find("PATCH", "/members/"+userCarol)) != 1 {
		t.Fatalf("temp channel:\n%s", f.dump())
	}
	var tmp string
	_ = b.st.Each(vcPath(guildID), func(k string, _ []byte) bool { tmp = k; return true })
	var tv tempVC
	_ = b.st.Get(vcPath(guildID), tmp, &tv)
	tv.Created = time.Now().Add(-time.Minute)
	_ = b.st.Put(vcPath(guildID), tmp, tv)
	// /voice lock from inside it
	gd, _ := b.S.State.Guild(guildID)
	gd.VoiceStates = []*discordgo.VoiceState{{GuildID: guildID, ChannelID: tmp, UserID: userCarol}}
	_ = b.S.State.ChannelAdd(&discordgo.Channel{ID: tmp, GuildID: guildID, Name: "robmyblox's channel", Type: discordgo.ChannelTypeGuildVoice})
	f.reset()
	slash(b, userCarol, "voice", subOpt("lock"))
	if len(f.find("PUT", "/channels/"+tmp+"/permissions/"+guildID)) != 1 {
		t.Fatalf("/voice lock:\n%s", f.dump())
	}
	slash(b, userAlice, "voice", subOpt("lock")) // not in a temp channel
	gd.VoiceStates = nil
	f.reset()
	callHandlers(b, &discordgo.VoiceStateUpdate{VoiceState: &discordgo.VoiceState{GuildID: guildID, ChannelID: "", UserID: userCarol},
		BeforeUpdate: &discordgo.VoiceState{GuildID: guildID, ChannelID: tmp, UserID: userCarol}})
	if len(f.find("DELETE", "/channels/"+tmp)) != 1 {
		t.Fatalf("empty temp channel not deleted:\n%s", f.dump())
	}
}

// siteServer serves the website's real releases.json and docs.json (from the local site build).
func siteServer(t *testing.T) {
	t.Helper()
	rel, err1 := os.ReadFile("/home/claude/arc-macro.github.io/releases.json")
	doc, err2 := os.ReadFile("/home/claude/arc-macro.github.io/docs.json")
	if err1 != nil || err2 != nil {
		t.Skip("no local site build")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/releases.json"):
			_, _ = w.Write(rel)
		case strings.HasPrefix(r.URL.Path, "/docs.json"):
			_, _ = w.Write(doc)
		case strings.HasPrefix(r.URL.Path, "/translate"):
			q := r.URL.Query()
			if strings.HasPrefix(q.Get("langpair"), "Autodetect") && q.Get("q") == "???" {
				_, _ = w.Write([]byte(`{"responseData":{"translatedText":"'AUTODETECT' IS AN INVALID SOURCE LANGUAGE"},"responseStatus":403,"responseDetails":"'AUTODETECT' IS AN INVALID SOURCE LANGUAGE"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"responseData": map[string]any{"translatedText": "hello friend"}, "responseStatus": 200})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	oldR, oldD, oldT := releasesURL, docsURL, translateURL
	releasesURL, docsURL, translateURL = srv.URL+"/releases.json", srv.URL+"/docs.json", srv.URL+"/translate"
	feedMu.Lock()
	feed = nil
	feedMu.Unlock()
	docsMu.Lock()
	docs = nil
	docsMu.Unlock()
	t.Cleanup(func() { releasesURL, docsURL, translateURL = oldR, oldD, oldT })
}

func TestE2ELuneDocsTranslateSettings(t *testing.T) {
	siteServer(t)
	b, f := e2eBot(t)
	for sub, want := range map[string]string{"version": "Lune v", "requirements": "Windows 10 or 11", "status": "Works today", "guide": "Installation", "download": "", "info": "Bee Swarm"} {
		f.reset()
		b.cd.m = nil
		slash(b, userAlice, "lune", subOpt(sub))
		if r := responses(f); r == "" || !strings.Contains(r, want) || strings.Contains(r, "couldn't reach") {
			t.Errorf("/lune %s:\n%s", sub, trunc(f.dump(), 600))
		}
	}
	f.reset()
	b.cd.m = nil
	slash(b, userAlice, "lune", subOpt("changelog", opt("version", "0.18.0")))
	if !strings.Contains(responses(f), "0.18.0") {
		t.Errorf("/lune changelog:\n%s", f.dump())
	}
	for q, want := range map[string]string{"hotkey": "Troubleshooting", "webhook": "", "install": "Installation", "discord bot token": "Discord bot"} {
		f.reset()
		b.cd.m = nil
		slash(b, userAlice, "docs", opt("query", q))
		if r := responses(f); !strings.Contains(r, "lune-macro.github.io/docs/#") || !strings.Contains(r, want) {
			t.Errorf("/docs %s:\n%s", q, trunc(f.dump(), 800))
		}
	}
	// message command too
	f.reset()
	b.cd.m = nil
	b.am = newAMState()
	say(b, userAlice, ",docs crash")
	if !strings.Contains(lastPost(f, chanGeneral), "/docs/#") {
		t.Errorf(",docs crash:\n%s", f.dump())
	}
	// translate, and the "couldn't tell the language" path
	f.reset()
	slash(b, userAlice, "translate", opt("text", "hola amigo"))
	if !strings.Contains(responses(f), "hello friend") {
		t.Errorf("/translate:\n%s", f.dump())
	}
	f.reset()
	b.cd.m = nil
	slash(b, userAlice, "translate", opt("text", "???"))
	if !strings.Contains(responses(f), "pick **from**") {
		t.Errorf("/translate autodetect failure:\n%s", f.dump())
	}
	// settings: open, pick a section, flip a switch
	f.reset()
	slash(b, ownerID, "settings")
	if !strings.Contains(responses(f), "Pick a section") {
		t.Fatalf("/settings:\n%s", f.dump())
	}
	click(b, ownerID, "settings", "levels")
	click(b, ownerID, "setsw:levels")
	if !b.cfg.get(guildID).Levels.Enabled {
		t.Fatal("settings switch didn't turn leveling on")
	}
	click(b, userAlice, "setsw:levels")
	if !b.cfg.get(guildID).Levels.Enabled {
		t.Fatal("a member flipped a setting")
	}
	for _, m := range settingsModules {
		e, rows := b.settingsView(guildID, m.Key)
		if e.Description == "" || len(rows) > 5 || strings.Contains(e.Description, "<@&>") {
			t.Errorf("settings %s: %q", m.Key, e.Description)
		}
	}
}

func TestE2EBugReportFields(t *testing.T) {
	b, f := e2eBot(t)
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.BugChannel = chanStaff; return nil })
	slash(b, userAlice, "report", opt("version", "0.18.0"), opt("os", "win11"))
	if !strings.Contains(responses(f), `"custom_id":"bug"`) {
		t.Fatalf("no form:\n%s", f.dump())
	}
	f.reset()
	_ = b.bugSubmitted(&Ctx{B: b, S: b.S, Guild: guildID, Channel: chanGeneral, User: member(b, userAlice).User, Member: member(b, userAlice),
		I: &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{ID: "1", AppID: botID, Token: "t", GuildID: guildID, Member: member(b, userAlice), Type: discordgo.InteractionModalSubmit}}},
		nil, map[string]string{"title": "Quest menu", "desc": "d", "expected": "e", "actual": "a"})
	p := lastPost(f, chanStaff)
	if !strings.Contains(p, "0.18.0") || !strings.Contains(p, "Windows 11") || !strings.Contains(p, "Received") || !strings.Contains(p, "Investigating") {
		t.Fatalf("bug report:\n%s", f.dump())
	}
}

func TestE2EServerSettingsLog(t *testing.T) {
	b, f := e2eBot(t)
	_, _ = b.cfg.edit(guildID, func(g *GuildConfig) error { g.Logs.Server = chanModLog; return nil })
	gd, _ := b.S.State.Guild(guildID)
	callHandlers(b, &discordgo.GuildCreate{Guild: gd})
	changed := *gd
	changed.Name, changed.VerificationLevel = "Lune HQ", discordgo.VerificationLevelHigh
	f.mu.Lock()
	f.audit = []map[string]any{auditEntry(discordgo.AuditLogActionGuildUpdate, ownerID, guildID)}
	f.mu.Unlock()
	callHandlers(b, &discordgo.GuildUpdate{Guild: &changed})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && lastPost(f, chanModLog) == "" {
		time.Sleep(20 * time.Millisecond)
	}
	if p := lastPost(f, chanModLog); !strings.Contains(p, "Lune HQ") || !strings.Contains(p, "Verification") || !strings.Contains(p, ownerID) {
		t.Fatalf("server settings log:\n%s", f.dump())
	}
}
