package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Announcements: staff write one in a form, see a preview, then publish it now or schedule it.
// New Lune versions are announced automatically from the website's releases.json.

type Announcement struct {
	ID      int                     `json:"id"`
	Channel string                  `json:"channel"`
	Role    string                  `json:"role"` // pinged when posted ("everyone" for @everyone)
	Embed   *discordgo.MessageEmbed `json:"embed"`
	At      time.Time               `json:"at"` // when it goes out
	By      string                  `json:"by"`
	Sent    bool                    `json:"sent"`
	Message string                  `json:"message"` // once sent
	Error   string                  `json:"error,omitempty"`
}

type annDraft struct {
	user, channel, role, kind string
	at                        time.Time
	made                      time.Time
}

var (
	draftMu sync.Mutex
	drafts  = map[string]*annDraft{}
	annPrev = map[string]*Announcement{} // token -> preview waiting for Publish
)

func newToken() string { b := make([]byte, 6); _, _ = rand.Read(b); return hex.EncodeToString(b) }

func parseColor(s string) (int, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if s == "" {
		return colLune, true
	}
	n, err := strconv.ParseInt(s, 16, 32)
	if err != nil || len(s) != 6 {
		return 0, false
	}
	return int(n), true
}

func validURL(s string) bool {
	return s == "" || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
}

func (b *Bot) announceCommands() []*Command {
	b.modals["ann"] = b.announceForm
	b.comps["annp"] = b.announcePublish
	return []*Command{
		{Name: "announce", Desc: "Write an announcement (with a preview before it's posted)", Category: "Setup", Perm: PermStaff,
			Options: []*discordgo.ApplicationCommandOption{optChan("channel", "Where (default: the announcements channel)", false, discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews),
				optRole("ping", "Role to ping (needs permission to mention it)", false), optStr("when", "Schedule it: e.g. 2h, 1d, or 2027-01-01 18:00 UTC", false),
				optStr("type", "What kind of announcement (shown above the title)", false, "Announcement", "New release", "Patch notes", "Maintenance", "Known issue", "Community notice")},
			Run: func(c *Ctx) error {
				ch := orStr(c.ChannelOpt("channel"), c.Cfg().AnnounceChannel)
				if ch == "" {
					return c.Fail("Pick a channel, or set the announcements channel in `/config channels`.")
				}
				role := c.RoleOpt("ping")
				if role != "" {
					r, err := c.S.State.Role(c.Guild, role)
					canEveryone := c.B.memberPerms(c.Guild, ch, c.Member)&discordgo.PermissionMentionEveryone != 0
					if role == c.Guild {
						role = "everyone"
					}
					if (role == "everyone" || (err == nil && !r.Mentionable)) && !canEveryone {
						return c.Fail("You don't have permission to ping that role.")
					}
				}
				d := &annDraft{user: c.User.ID, channel: ch, role: role, made: time.Now(), kind: c.Str("type")}
				if w := c.Str("when"); w != "" {
					t, err := parseWhen(w)
					if err != nil {
						return c.Fail(capFirst(err.Error()) + ".")
					}
					d.at = t
				}
				tok := newToken()
				draftMu.Lock()
				drafts[tok] = d
				draftMu.Unlock()
				return c.Modal("ann:"+tok, "Announcement",
					ti("title", "Title", "", true, false, 256),
					ti("text", "Text (Markdown works)", "", true, true, 4000),
					ti("image", "Image link (optional)", "", false, false, 500),
					ti("thumb", "Thumbnail link (optional)", "", false, false, 500),
					ti("color", "Colour hex (optional, e.g. FDB61F)", "", false, false, 7))
			}},
		{Name: "announcements", Desc: "Scheduled and past announcements", Category: "Setup", Perm: PermStaff,
			Options: []*discordgo.ApplicationCommandOption{sub("list", "Show scheduled and recent announcements"), sub("cancel", "Cancel a scheduled one", optInt("id", "Its number", true, 1, 1e9))},
			Run: func(c *Ctx) error {
				if c.Sub == "cancel" {
					var a Announcement
					if err := c.B.st.Get([]string{"announcements", c.Guild}, Key(c.Int("id", 0)), &a); err != nil || a.Sent {
						return c.Fail("There's no scheduled announcement with that number.")
					}
					_ = c.B.st.Delete([]string{"announcements", c.Guild}, Key(a.ID))
					return c.Ok(fmt.Sprintf("Cancelled announcement #%d.", a.ID))
				}
				var sched, past []string
				_ = c.B.st.Each([]string{"announcements", c.Guild}, func(_ string, raw []byte) bool {
					var a Announcement
					if json.Unmarshal(raw, &a) != nil || a.Embed == nil {
						return true
					}
					if a.Sent {
						past = append(past, fmt.Sprintf("**#%d** [%s](%s) %s", a.ID, trunc(a.Embed.Title, 60), msgLink(c.Guild, a.Channel, a.Message), ts(a.At, "d")))
					} else {
						line := fmt.Sprintf("**#%d** %s · <#%s> · %s", a.ID, trunc(a.Embed.Title, 60), a.Channel, ts(a.At, "R"))
						if a.Error != "" {
							line += " · failed: " + a.Error
						}
						sched = append(sched, line)
					}
					return true
				})
				if len(past) > 10 {
					past = past[len(past)-10:]
				}
				e := Embed(colDark, "Announcements", "")
				e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Scheduled", Value: orStr(strings.Join(sched, "\n"), "None")},
					&discordgo.MessageEmbedField{Name: "Recent", Value: trunc(orStr(strings.Join(past, "\n"), "None"), 1024)})
				return c.Reply(e, true)
			}},
	}
}

func (b *Bot) announceForm(c *Ctx, args []string, f map[string]string) error {
	if len(args) != 1 {
		return nil
	}
	draftMu.Lock()
	d := drafts[args[0]]
	delete(drafts, args[0])
	draftMu.Unlock()
	if d == nil || d.user != c.User.ID {
		return c.Fail("That form expired. Run /announce again.")
	}
	col, ok := parseColor(f["color"])
	if !ok {
		return c.Fail("The colour should be 6 hex digits, like FDB61F.")
	}
	if !validURL(f["image"]) || !validURL(f["thumb"]) {
		return c.Fail("Image links should start with https://.")
	}
	e := Embed(col, f["title"], f["text"])
	if d.kind != "" && d.kind != "Announcement" {
		e.Author = &discordgo.MessageEmbedAuthor{Name: d.kind}
	}
	if f["image"] != "" {
		e.Image = &discordgo.MessageEmbedImage{URL: f["image"]}
	}
	if f["thumb"] != "" {
		e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: f["thumb"]}
	}
	a := &Announcement{Channel: d.channel, Role: d.role, Embed: e, At: d.at, By: c.User.ID}
	tok := newToken()
	draftMu.Lock()
	annPrev[tok] = a
	draftMu.Unlock()
	where := fmt.Sprintf("Posts in <#%s>", d.channel)
	if d.role == "everyone" {
		where += " and pings @everyone"
	} else if d.role != "" {
		where += " and pings <@&" + d.role + ">"
	}
	label := "Publish now"
	if !d.at.IsZero() {
		where += " " + ts(d.at, "R") + " (" + ts(d.at, "f") + ")"
		label = "Schedule"
	}
	return c.send(&discordgo.InteractionResponseData{Content: "**Preview.** " + where + ".", Embeds: []*discordgo.MessageEmbed{e}, Components: []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: label, Style: discordgo.SuccessButton, CustomID: "annp:" + tok + ":y"},
			discordgo.Button{Label: "Discard", Style: discordgo.SecondaryButton, CustomID: "annp:" + tok + ":n"},
		}}}}, true)
}

func (b *Bot) announcePublish(c *Ctx, args []string) error {
	if len(args) != 2 {
		return nil
	}
	draftMu.Lock()
	a := annPrev[args[0]]
	if a != nil && a.By == c.User.ID {
		delete(annPrev, args[0])
	}
	draftMu.Unlock()
	if a == nil {
		return c.Update(Embed(colDark, "", "This preview expired. Run /announce again."))
	}
	if a.By != c.User.ID {
		return c.Fail("That isn't your announcement.")
	}
	if args[1] != "y" {
		return c.Update(Embed(colDark, "", "Discarded."))
	}
	id, err := c.B.st.NextID([]string{"seq", c.Guild, "announcements"})
	if err != nil {
		return err
	}
	a.ID = id
	if a.At.IsZero() {
		a.At = time.Now()
		if err := c.B.sendAnnouncement(c.Guild, a); err != nil {
			return err
		}
		return c.Update(Embed(colGood, "", fmt.Sprintf("Posted announcement #%d: %s", id, msgLink(c.Guild, a.Channel, a.Message))))
	}
	if err := c.B.st.Put([]string{"announcements", c.Guild}, Key(id), a); err != nil {
		return err
	}
	c.B.botLog(c.Guild, colBlue, "Announcement scheduled", fmt.Sprintf("#%d for %s by %s", id, ts(a.At, "f"), userTag(c.User)))
	return c.Update(Embed(colGood, "", fmt.Sprintf("Scheduled announcement #%d for %s. Cancel it with `/announcements cancel`.", id, ts(a.At, "f"))))
}

func (b *Bot) sendAnnouncement(guild string, a *Announcement) error {
	ms := &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{a.Embed}, AllowedMentions: &discordgo.MessageAllowedMentions{}}
	switch a.Role {
	case "":
	case "everyone":
		ms.Content = "@everyone"
		ms.AllowedMentions.Parse = []discordgo.AllowedMentionType{discordgo.AllowedMentionTypeEveryone}
	default:
		ms.Content = "<@&" + a.Role + ">"
		ms.AllowedMentions.Roles = []string{a.Role}
	}
	m, err := b.S.ChannelMessageSendComplex(a.Channel, ms)
	if err != nil {
		a.Error = friendlyErr(err).Error()
		_ = b.st.Put([]string{"announcements", guild}, Key(a.ID), a)
		b.botLog(guild, colBad, "Couldn't post an announcement", fmt.Sprintf("#%d in <#%s>: %s", a.ID, a.Channel, a.Error))
		return friendlyErr(err)
	}
	if ch, err := b.S.State.Channel(a.Channel); err == nil && ch.Type == discordgo.ChannelTypeGuildNews {
		_, _ = b.S.ChannelMessageCrosspost(a.Channel, m.ID) // publish to following servers
	}
	a.Sent, a.Message, a.Error = true, m.ID, ""
	return b.st.Put([]string{"announcements", guild}, Key(a.ID), a)
}

// sendScheduled posts announcements whose time has come (runs every 20 seconds).
func (b *Bot) sendScheduled() {
	for _, g := range b.S.State.Guilds {
		var due []*Announcement
		_ = b.st.Each([]string{"announcements", g.ID}, func(_ string, raw []byte) bool {
			var a Announcement
			if json.Unmarshal(raw, &a) == nil && !a.Sent && a.Error == "" && time.Now().After(a.At) {
				due = append(due, &a)
			}
			return true
		})
		for _, a := range due {
			_ = b.sendAnnouncement(g.ID, a)
		}
	}
	draftMu.Lock()
	for k, d := range drafts {
		if time.Since(d.made) > 30*time.Minute {
			delete(drafts, k)
		}
	}
	draftMu.Unlock()
}

// New Lune versions -------------------------------------------------------------------------------

var releasesURL = "https://lune-macro.github.io/releases.json" // a var so tests can point it at a local copy

var (
	feedMu   sync.Mutex
	feed     *Feed
	feedTime time.Time
)

// getFeed fetches the website's releases.json, cached for a minute.
func getFeed() (*Feed, error) {
	feedMu.Lock()
	defer feedMu.Unlock()
	if feed != nil && time.Since(feedTime) < time.Minute {
		return feed, nil
	}
	cl := &http.Client{Timeout: 15 * time.Second}
	resp, err := cl.Get(releasesURL + "?t=" + fmt.Sprint(time.Now().Unix()))
	if err != nil {
		return feed, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return feed, fmt.Errorf("the website answered %s", resp.Status)
	}
	var f Feed
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&f); err != nil {
		return feed, err
	}
	feed, feedTime = &f, time.Now()
	return feed, nil
}

type releaseState struct {
	Announced string `json:"announced"`
}

// checkReleases posts new Lune versions in every server's announcements channel. On the very first
// run it only remembers the current version, so an old release isn't announced.
func (b *Bot) checkReleases() {
	f, err := getFeed()
	if err != nil || f == nil || f.DownloadVersion == "" {
		if err != nil {
			log.Printf("couldn't check for a new version: %v", err)
		}
		return
	}
	var st releaseState
	_ = b.st.Get([]string{"meta"}, "release", &st)
	if st.Announced == f.DownloadVersion {
		return
	}
	if st.Announced == "" {
		// older versions of this bot kept the last version in lunebot_state.json
		if raw, err := os.ReadFile(filepath.Join(b.dir, "lunebot_state.json")); err == nil {
			_ = json.Unmarshal(raw, &st)
		}
		if st.Announced == "" || st.Announced == f.DownloadVersion {
			st.Announced = f.DownloadVersion
			_ = b.st.Put([]string{"meta"}, "release", st)
			return
		}
	}
	r := f.Release(f.DownloadVersion)
	if r == nil {
		return
	}
	posted := map[string]bool{}
	for _, g := range b.S.State.Guilds {
		cfg := b.cfg.get(g.ID)
		ch := cfg.AnnounceChannel
		if ch == "" {
			continue
		}
		ms := &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{ReleaseEmbed(f, *r, true)}, AllowedMentions: &discordgo.MessageAllowedMentions{}}
		if cfg.UpdatesRole != "" {
			ms.Content = "<@&" + cfg.UpdatesRole + ">"
			ms.AllowedMentions.Roles = []string{cfg.UpdatesRole}
		}
		if m, err := b.S.ChannelMessageSendComplex(ch, ms); err != nil {
			b.botLog(g.ID, colBad, "Couldn't announce a new version", friendlyErr(err).Error())
		} else {
			posted[ch] = true
			if c, err := b.S.State.Channel(ch); err == nil && c.Type == discordgo.ChannelTypeGuildNews {
				_, _ = b.S.ChannelMessageCrosspost(ch, m.ID)
			}
		}
	}
	if b.feedChannel != "" && !posted[b.feedChannel] {
		_, _ = b.S.ChannelMessageSendEmbed(b.feedChannel, ReleaseEmbed(f, *r, true))
	}
	log.Printf("announced v%s", f.DownloadVersion)
	st.Announced = f.DownloadVersion
	_ = b.st.Put([]string{"meta"}, "release", st)
}
