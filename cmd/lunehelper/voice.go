package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Temporary voice channels: joining the "Join to Create" channel makes a voice channel for you,
// which you control with /voice (lock, hide, rename, limit, permit, kick...). It's deleted when
// it empties.

type VoiceConfig struct {
	Hub      string `json:"hub"`      // the join-to-create channel
	Category string `json:"category"` // where new channels go ("" = the hub's category)
	Name     string `json:"name"`     // "{user}'s channel"
	Limit    int    `json:"limit"`    // default user limit (0 = none)
}

type tempVC struct {
	Owner   string    `json:"owner"`
	Created time.Time `json:"created"`
}

func vcPath(guild string) []string { return []string{"tempvc", guild} }

// voiceCount is how many people are in a voice channel.
func (b *Bot) voiceCount(guild, channel string) int {
	g, err := b.S.State.Guild(guild)
	if err != nil {
		return -1
	}
	n := 0
	for _, vs := range g.VoiceStates {
		if vs.ChannelID == channel {
			n++
		}
	}
	return n
}

func (b *Bot) wireVoice() {
	b.on(func(s *discordgo.Session, e *discordgo.VoiceStateUpdate) {
		b.safe("temp voice", e.GuildID, func() {
			before := ""
			if e.BeforeUpdate != nil {
				before = e.BeforeUpdate.ChannelID
			}
			if before == e.ChannelID {
				return
			}
			g := b.cfg.get(e.GuildID)
			if e.ChannelID != "" && e.ChannelID == g.Voice.Hub {
				b.makeTempVC(e.GuildID, e.UserID, g.Voice)
			}
			if before != "" {
				b.cleanTempVC(e.GuildID, before)
			}
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildCreate) {
		go b.safe("temp voice cleanup", e.ID, func() {
			var ids []string
			_ = b.st.Each(vcPath(e.ID), func(k string, _ []byte) bool { ids = append(ids, k); return true })
			for _, id := range ids {
				b.cleanTempVC(e.ID, id)
			}
		})
	})
}

func (b *Bot) makeTempVC(guild, user string, vc VoiceConfig) {
	hub, err := b.S.State.Channel(vc.Hub)
	if err != nil {
		return
	}
	parent := orStr(vc.Category, hub.ParentID)
	name := "Voice"
	if m, err := b.S.State.Member(guild, user); err == nil && m.User != nil {
		name = trunc(fillTemplate(orStr(vc.Name, "{user}'s channel"), map[string]string{"user": orStr(m.Nick, orStr(m.User.GlobalName, m.User.Username))}), 100)
	}
	ch, err := b.S.GuildChannelCreateComplex(guild, discordgo.GuildChannelCreateData{Name: name, Type: discordgo.ChannelTypeGuildVoice, ParentID: parent, UserLimit: vc.Limit,
		PermissionOverwrites: []*discordgo.PermissionOverwrite{{ID: user, Type: discordgo.PermissionOverwriteTypeMember,
			Allow: discordgo.PermissionViewChannel | discordgo.PermissionVoiceConnect | discordgo.PermissionVoiceMoveMembers}}})
	if err != nil {
		b.botLog(guild, colLune, "Couldn't make a voice channel", friendlyErr(err).Error()+" (I need Manage Channels and Move Members.)")
		return
	}
	_ = b.st.Put(vcPath(guild), ch.ID, tempVC{Owner: user, Created: time.Now().UTC()})
	if err := b.S.GuildMemberMove(guild, user, &ch.ID); err != nil {
		b.cleanTempVC(guild, ch.ID) // they left before we could move them
	}
}

// cleanTempVC deletes a temp channel once nobody's in it.
func (b *Bot) cleanTempVC(guild, channel string) {
	var t tempVC
	if b.st.Get(vcPath(guild), channel, &t) != nil {
		return
	}
	if time.Since(t.Created) < 3*time.Second { // the owner is still being moved in
		time.Sleep(3 * time.Second)
	}
	if b.voiceCount(guild, channel) > 0 {
		return
	}
	if _, err := b.S.ChannelDelete(channel); err == nil || strings.Contains(err.Error(), "10003") {
		_ = b.st.Delete(vcPath(guild), channel)
	}
}

func (b *Bot) voiceCommand() *Command {
	user := func(desc string) *discordgo.ApplicationCommandOption { return optUser("user", desc, true) }
	return &Command{Name: "voice", Desc: "Control your temporary voice channel (lock, hide, rename, limit...)", Category: "Community",
		Options: []*discordgo.ApplicationCommandOption{
			sub("lock", "Stop new people joining"), sub("unlock", "Let anyone join again"),
			sub("hide", "Hide the channel"), sub("unhide", "Show the channel again"),
			sub("rename", "Rename it", optStr("name", "New name", true)),
			sub("limit", "Set the user limit (0 = none)", optInt("users", "Max people", true, 0, 99)),
			sub("permit", "Let someone join even when locked", user("Who")),
			sub("reject", "Stop someone joining (and remove them)", user("Who")),
			sub("kick", "Disconnect someone from your channel", user("Who")),
			sub("transfer", "Give your channel to someone else", user("Who")),
			sub("claim", "Take over a channel whose owner left"),
			sub("info", "Who owns the channel you're in"),
			sub("setup", "Admins: make or pick the Join to Create channel", optChan("channel", "An existing voice channel (leave out to make one)", false, discordgo.ChannelTypeGuildVoice),
				optStr("name", "New channel names: {user}'s channel", false), optInt("limit", "Default user limit", false, 0, 99)),
			sub("disable", "Admins: turn temporary channels off"),
		},
		Run: b.cmdVoice}
}

func (b *Bot) cmdVoice(c *Ctx) error {
	g := c.Cfg()
	switch c.Sub {
	case "setup", "disable":
		if !b.isAdminCtx(c) {
			return c.Fail("Only admins can set this up.")
		}
		if c.Sub == "disable" {
			if _, err := b.editConfig(c, "Turned temporary voice channels off", func(g *GuildConfig) error { g.Voice.Hub = ""; return nil }); err != nil {
				return err
			}
			return c.Ok("Temporary voice channels are off. Existing ones are still deleted when they empty.")
		}
		hub := c.ChannelOpt("channel")
		if hub == "" {
			cat, err := c.S.GuildChannelCreateComplex(c.Guild, discordgo.GuildChannelCreateData{Name: "Voice", Type: discordgo.ChannelTypeGuildCategory})
			if err != nil {
				return friendlyErr(err)
			}
			ch, err := c.S.GuildChannelCreateComplex(c.Guild, discordgo.GuildChannelCreateData{Name: "Join to Create", Type: discordgo.ChannelTypeGuildVoice, ParentID: cat.ID})
			if err != nil {
				return friendlyErr(err)
			}
			hub = ch.ID
		}
		_, err := b.editConfig(c, "Set up temporary voice channels", func(g *GuildConfig) error {
			g.Voice.Hub = hub
			if n := c.Str("name"); n != "" {
				g.Voice.Name = trunc(n, 90)
			}
			if c.Has("limit") {
				g.Voice.Limit = c.Int("limit", 0)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok(fmt.Sprintf("Joining <#%s> now makes a channel for that person. They control it with `/voice`.", hub))
	}
	// everything else works on the temp channel the person is in
	gd, err := c.S.State.Guild(c.Guild)
	if err != nil {
		return err
	}
	in := ""
	for _, vs := range gd.VoiceStates {
		if vs.UserID == c.User.ID {
			in = vs.ChannelID
		}
	}
	var t tempVC
	if in == "" || c.B.st.Get(vcPath(c.Guild), in, &t) != nil {
		if g.Voice.Hub == "" {
			return c.Fail("Temporary voice channels aren't set up here.")
		}
		return c.Fail(fmt.Sprintf("Join <#%s> to get your own channel first, then use this from inside it.", g.Voice.Hub))
	}
	staff := c.B.isStaff(c.Guild, c.Channel, c.Member)
	switch c.Sub {
	case "info":
		return c.Info(fmt.Sprintf("<#%s> belongs to <@%s>.", in, t.Owner))
	case "claim":
		if t.Owner == c.User.ID {
			return c.Info("It's already yours.")
		}
		if c.B.voiceCount(c.Guild, in) > 0 {
			for _, vs := range gd.VoiceStates {
				if vs.UserID == t.Owner && vs.ChannelID == in && !staff {
					return c.Fail("The owner is still here.")
				}
			}
		}
		t.Owner = c.User.ID
		_ = c.B.st.Put(vcPath(c.Guild), in, t)
		_ = c.S.ChannelPermissionSet(in, c.User.ID, discordgo.PermissionOverwriteTypeMember, discordgo.PermissionViewChannel|discordgo.PermissionVoiceConnect|discordgo.PermissionVoiceMoveMembers, 0)
		return c.Ok("The channel is yours now.")
	}
	if t.Owner != c.User.ID && !staff {
		return c.Fail("Only the channel's owner can do that.")
	}
	everyone := c.Guild
	setEveryone := func(allowBit, denyBit int64) error {
		ch, err := c.S.State.Channel(in)
		if err != nil {
			return err
		}
		var allow, deny int64
		for _, o := range ch.PermissionOverwrites {
			if o.ID == everyone {
				allow, deny = o.Allow, o.Deny
			}
		}
		allow, deny = (allow|allowBit)&^denyBit, (deny|denyBit)&^allowBit
		return c.S.ChannelPermissionSet(in, everyone, discordgo.PermissionOverwriteTypeRole, allow, deny)
	}
	var err2 error
	msg := ""
	switch c.Sub {
	case "lock":
		err2, msg = setEveryone(0, discordgo.PermissionVoiceConnect), "Locked: only people you permit can join."
	case "unlock":
		err2, msg = setEveryone(discordgo.PermissionVoiceConnect, 0), "Unlocked."
	case "hide":
		err2, msg = setEveryone(0, discordgo.PermissionViewChannel), "Hidden."
	case "unhide":
		err2, msg = setEveryone(discordgo.PermissionViewChannel, 0), "Visible again."
	case "rename":
		_, err2 = c.S.ChannelEdit(in, &discordgo.ChannelEdit{Name: trunc(c.Str("name"), 100)})
		msg = "Renamed (Discord allows 2 renames per 10 minutes)."
	case "limit":
		n := c.Int("users", 0)
		_, err2 = c.S.ChannelEdit(in, &discordgo.ChannelEdit{UserLimit: n})
		msg = fmt.Sprintf("Limit set to %d.", n)
		if n == 0 {
			msg = "No limit now."
		}
	case "permit", "reject", "kick", "transfer":
		u := c.UserOpt("user")
		if u == nil {
			return c.Fail("I couldn't find that member.")
		}
		if u.ID == c.User.ID {
			return c.Fail("That's you.")
		}
		switch c.Sub {
		case "permit":
			err2 = c.S.ChannelPermissionSet(in, u.ID, discordgo.PermissionOverwriteTypeMember, discordgo.PermissionViewChannel|discordgo.PermissionVoiceConnect, 0)
			msg = u.Mention() + " can join now."
		case "reject":
			err2 = c.S.ChannelPermissionSet(in, u.ID, discordgo.PermissionOverwriteTypeMember, 0, discordgo.PermissionVoiceConnect)
			b.disconnectIfIn(c.Guild, in, u.ID)
			msg = u.Mention() + " can't join anymore."
		case "kick":
			b.disconnectIfIn(c.Guild, in, u.ID)
			msg = "Disconnected " + u.Mention() + "."
		case "transfer":
			t.Owner = u.ID
			err2 = c.B.st.Put(vcPath(c.Guild), in, t)
			_ = c.S.ChannelPermissionSet(in, u.ID, discordgo.PermissionOverwriteTypeMember, discordgo.PermissionViewChannel|discordgo.PermissionVoiceConnect|discordgo.PermissionVoiceMoveMembers, 0)
			msg = u.Mention() + " owns the channel now."
		}
	}
	if err2 != nil {
		return friendlyErr(err2)
	}
	return c.Ok(msg)
}

func (b *Bot) disconnectIfIn(guild, channel, user string) {
	if g, err := b.S.State.Guild(guild); err == nil {
		for _, vs := range g.VoiceStates {
			if vs.UserID == user && vs.ChannelID == channel {
				_ = b.S.GuildMemberMove(guild, user, nil)
			}
		}
	}
}
