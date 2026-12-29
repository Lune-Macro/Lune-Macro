package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// /nickname and /massrole.

func (b *Bot) modExtraCommands() []*Command {
	return []*Command{
		{Name: "nickname", Desc: "Change or reset someone's nickname", Category: "Moderation", Perm: PermStaff,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who", true), optStr("nickname", "The new nickname (leave out to reset)", false)},
			Run:     b.cmdNickname},
		{Name: "massrole", Desc: "Give or take a role from many members at once", Category: "Moderation", Perm: PermAdmin,
			Options: []*discordgo.ApplicationCommandOption{
				optStr("action", "Give or take", true, "add=Give", "remove=Take away"),
				optRole("role", "Which role", true),
				optStr("who", "Which members", false, "all=Everyone", "humans=Humans only", "bots=Bots only"),
				optRole("with_role", "Only members who have this role", false),
			},
			Run: b.cmdMassRole},
	}
}

func (b *Bot) cmdNickname(c *Ctx) error {
	u := c.UserOpt("user")
	if u == nil {
		return c.Fail("I couldn't find that member.")
	}
	if !c.B.isAdminCtx(c) && c.B.memberPerms(c.Guild, "", c.Member)&discordgo.PermissionManageNicknames == 0 {
		return c.Fail("You need the Manage Nicknames permission.")
	}
	if u.ID != c.User.ID {
		if why := c.B.hierarchy(c.Guild, c.Member, u.ID); why != "" {
			return c.Fail(why)
		}
	}
	nick := c.Str("nickname")
	if len([]rune(nick)) > 32 {
		return c.Fail("Nicknames can be at most 32 characters.")
	}
	if err := c.S.GuildMemberNickname(c.Guild, u.ID, nick, discordgo.WithAuditLogReason("By "+userTag(c.User))); err != nil {
		return friendlyErr(err)
	}
	c.B.logTo(c.Guild, "moderation", Embed(colLune, "Nickname changed", fmt.Sprintf("%s's nickname set to **%s** by %s", u.Mention(), orStr(nick, "(reset)"), userTag(c.User))))
	if nick == "" {
		return c.Ok("Reset " + u.Mention() + "'s nickname.")
	}
	return c.Ok(fmt.Sprintf("%s is now **%s**.", u.Mention(), nick))
}

// mass role jobs: one per server at a time, cancellable.
type massJob struct {
	cancel chan struct{}
	done   int
	total  int
}

var (
	massMu   sync.Mutex
	massJobs = map[string]*massJob{}
)

// canManageRole: the bot and the person both outrank the role, it isn't managed, and roles with
// moderator/admin permissions need an admin.
func (b *Bot) canManageRole(c *Ctx, r *discordgo.Role) string {
	g, err := c.S.State.Guild(c.Guild)
	if err != nil {
		return "I couldn't load the server."
	}
	owner := c.Member != nil && c.Member.User != nil && c.Member.User.ID == g.OwnerID
	switch {
	case r.ID == c.Guild:
		return "That's @everyone."
	case r.Managed:
		return "That role belongs to a bot or integration, so Discord doesn't let anyone give it out."
	case !owner && r.Position >= topPosition(g, c.Member):
		return "That role is the same as or above your highest role."
	case r.Permissions&dangerousPerms != 0 && !owner && !c.B.isAdminCtx(c):
		return "That role has moderator or admin permissions, so only admins can give it."
	}
	if me, err := c.S.State.Member(c.Guild, c.S.State.User.ID); err == nil && r.Position >= topPosition(g, me) {
		return "That role is above mine: move my role up in Server Settings → Roles."
	}
	return ""
}

func (b *Bot) cmdMassRole(c *Ctx) error {
	add := c.Str("action") != "remove"
	r, err := c.S.State.Role(c.Guild, c.RoleOpt("role"))
	if err != nil {
		return c.Fail("I couldn't find that role.")
	}
	if why := b.canManageRole(c, r); why != "" {
		return c.Fail(why)
	}
	who, with := orStr(c.Str("who"), "all"), c.RoleOpt("with_role")
	g, err := c.S.State.Guild(c.Guild)
	if err != nil {
		return err
	}
	var targets []string
	for _, m := range g.Members {
		if m.User == nil || (who == "humans" && m.User.Bot) || (who == "bots" && !m.User.Bot) || (with != "" && !contains(m.Roles, with)) {
			continue
		}
		if contains(m.Roles, r.ID) != add {
			targets = append(targets, m.User.ID)
		}
	}
	if len(targets) == 0 {
		return c.Info("Nobody to change: everyone matching already " + map[bool]string{true: "has", false: "doesn't have"}[add] + " that role.")
	}
	massMu.Lock()
	busy := massJobs[c.Guild] != nil
	massMu.Unlock()
	if busy {
		return c.Fail("A mass role change is already running here. Wait for it to finish or cancel it.")
	}
	verb := map[bool]string{true: "Give", false: "Take"}[add]
	q := fmt.Sprintf("%s <@&%s> %s **%d** members? It goes at about 2 per second, so this takes around %s.",
		verb, r.ID, map[bool]string{true: "to", false: "from"}[add], len(targets), durText(time.Duration(len(targets)/2+1)*time.Second))
	return c.ask(q, verb, !add, func(c *Ctx) error {
		job := &massJob{cancel: make(chan struct{}), total: len(targets)}
		massMu.Lock()
		massJobs[c.Guild] = job
		massMu.Unlock()
		_ = c.Update(Embed(colLune, "", fmt.Sprintf("Working: 0/%d. I'll post here when it's done.", len(targets))),
			discordgo.ActionsRow{Components: []discordgo.MessageComponent{discordgo.Button{Label: "Cancel", Style: discordgo.SecondaryButton, CustomID: "masscancel:" + c.Guild}}})
		go b.runMassRole(c.Guild, c.Channel, c.User, r.ID, add, targets, job)
		return nil
	})
}

func (b *Bot) runMassRole(guild, channel string, by *discordgo.User, role string, add bool, targets []string, job *massJob) {
	defer func() {
		massMu.Lock()
		delete(massJobs, guild)
		massMu.Unlock()
	}()
	reason := discordgo.WithAuditLogReason("Mass role by " + userTag(by))
	failed := 0
	cancelled := false
	for _, id := range targets {
		select {
		case <-job.cancel:
			cancelled = true
		default:
		}
		if cancelled {
			break
		}
		var err error
		if add {
			err = b.S.GuildMemberRoleAdd(guild, id, role, reason)
		} else {
			err = b.S.GuildMemberRoleRemove(guild, id, role, reason)
		}
		if err != nil {
			failed++
		}
		massMu.Lock()
		job.done++
		massMu.Unlock()
		time.Sleep(massDelay)
	}
	state := "Done"
	if cancelled {
		state = "Cancelled"
	}
	text := fmt.Sprintf("%s: %s <@&%s> %s %d of %d members.", state, map[bool]string{true: "gave", false: "took"}[add], role,
		map[bool]string{true: "to", false: "from"}[add], job.done-failed, len(targets))
	if failed > 0 {
		text += fmt.Sprintf(" %d failed (left the server, or above my role).", failed)
	}
	_, _ = b.S.ChannelMessageSendComplex(channel, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{Embed(colLune, "", text)}, AllowedMentions: &discordgo.MessageAllowedMentions{}})
	b.logTo(guild, "moderation", Embed(colLune, "Mass role", text+"\nBy "+userTag(by)))
}

// massDelay between role changes (Discord's limit is about 10 per 10 seconds per server).
var massDelay = 500 * time.Millisecond

func (b *Bot) massCancel(c *Ctx, args []string) error {
	if !b.isAdminCtx(c) {
		return c.Fail("Only admins can cancel it.")
	}
	massMu.Lock()
	job := massJobs[c.Guild]
	if job != nil {
		select {
		case <-job.cancel:
		default:
			close(job.cancel)
		}
	}
	massMu.Unlock()
	if job == nil {
		return c.Update(Embed(colLune, "", "It already finished."))
	}
	return c.Update(Embed(colLune, "", "Cancelling..."))
}
