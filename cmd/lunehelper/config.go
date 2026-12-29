package main

import (
	"strings"
	"sync"
	"time"
)

// GuildConfig is everything an admin can set for one server. It's stored as one record, cached in
// memory, and changed only through Bot.EditConfig so changes are saved and logged.
type GuildConfig struct {
	Prefix     string   `json:"prefix"`      // for message commands ("," by default; "@Lune" always works)
	PrefixSet  bool     `json:"prefix_set"`  // an admin chose the prefix (older versions saved "!" as the default)
	StaffRoles []string `json:"staff_roles"` // roles that count as moderators, besides Discord's own permissions
	AdminRoles []string `json:"admin_roles"` // roles that can change the bot's settings, besides Manage Server

	// channels
	HelpChannel     string `json:"help_channel"`     // a text or forum channel
	GetLuneChannel  string `json:"getlune_channel"`  // where to download / install
	SuggestChannel  string `json:"suggest_channel"`  // public suggestions
	BugChannel      string `json:"bug_channel"`      // staff-only bug reports
	FeedbackChannel string `json:"feedback_channel"` // staff-only feedback
	AnnounceChannel string `json:"announce_channel"` // announcements and new Lune versions
	StaffChannel    string `json:"staff_channel"`    // automod / raid alerts
	StarboardChan   string `json:"starboard_channel"`

	Logs LogConfig `json:"logs"`

	Help          HelpConfig        `json:"help"`
	Automod       AutomodConfig     `json:"automod"`
	Regex         []RegexRule       `json:"regex"`
	Aliases       []Alias           `json:"aliases"`
	Welcome       WelcomeConfig     `json:"welcome"`
	Mod           ModConfig         `json:"mod"`
	FAQ           []FAQEntry        `json:"faq"`
	Responses     []AutoResponder   `json:"autoresponders"`
	CustomCmds    []CustomCommand   `json:"custom_commands"`
	Starboard     StarConfig        `json:"starboard"`
	Stats         StatsConfig       `json:"stats"`
	CmdPerms      map[string]string `json:"command_perms"` // command -> "everyone" | "staff" | "admin" | "off"
	Cooldowns     map[string]int    `json:"cooldowns"`     // command -> seconds per user
	UpdatesRole   string            `json:"updates_role"`  // role pinged for new versions; /updates toggles it
	InviteURL     string            `json:"invite_url"`    // for /invite
	Security      SecurityConfig    `json:"security"`
	Levels        LevelConfig       `json:"levels"`
	Voice         VoiceConfig       `json:"voice"`
	Counters      []Counter         `json:"counters"`
	Milestones    MilestoneConfig   `json:"milestones"`
	ReactionRoles []ReactionRole    `json:"reaction_roles"`
	Ignored       Ignore            `json:"ignored"` // channels/roles the bot ignores entirely (no detection, no automod, no commands)
}

type Ignore struct {
	Channels []string `json:"channels"`
	Roles    []string `json:"roles"`
	Users    []string `json:"users"`
}

type LogConfig struct {
	Messages   string `json:"messages"`
	Members    string `json:"members"`
	Moderation string `json:"moderation"`
	Server     string `json:"server"`
	Voice      string `json:"voice"`
	Bot        string `json:"bot"`
	Security   string `json:"security"`
	Exclude    Ignore `json:"exclude"`
}

type HelpConfig struct {
	Enabled       bool       `json:"enabled"`
	CooldownMin   int        `json:"cooldown_min"`    // older versions: per-user cooldown in minutes (read once into CooldownS)
	CooldownS     int        `json:"cooldown_s"`      // per user, seconds
	ChannelQuietS int        `json:"channel_quiet_s"` // don't answer the same rule twice in a channel within this
	Rules         []HelpRule `json:"rules"`
	Ignore        Ignore     `json:"ignore"`
	GuideMessage  string     `json:"guide_message"` // pinned guide's message ID
	AnswerStaff   bool       `json:"answer_staff"`  // also answer staff (handy for testing)

	Version     int               `json:"version"`     // 2 = phrase database (older configs had per-server regex rules)
	Sensitivity string            `json:"sensitivity"` // low | normal | high
	Custom      []HelpPhrase      `json:"custom"`      // the server's own phrases, on top of the built-in ones
	Disabled    []string          `json:"disabled"`    // built-in phrases turned off, and "cat:<category>" for whole categories
	Responses   map[string]string `json:"responses"`   // category -> response template
}

// HelpPhrase is a server's own detection phrase (or regex, with Regex set).
type HelpPhrase struct {
	ID       int    `json:"id"`
	Text     string `json:"text"`
	Regex    bool   `json:"regex"`
	Category string `json:"category"`
	Enabled  bool   `json:"enabled"`
}

type ModConfig struct {
	Escalation     []Escalation `json:"escalation"`       // what happens at N active warnings
	WarnExpireDays int          `json:"warn_expire_days"` // 0 = warnings never expire
	DMOnAction     bool         `json:"dm_on_action"`
}

type Escalation struct {
	Warnings int    `json:"warnings"`
	Action   string `json:"action"`  // timeout | kick | ban
	Minutes  int    `json:"minutes"` // timeout length
}

type WelcomeConfig struct {
	Channel       string   `json:"channel"`
	Message       string   `json:"message"` // template; {user} {mention} {server} {count}
	Embed         bool     `json:"embed"`
	LeaveChannel  string   `json:"leave_channel"`
	LeaveMessage  string   `json:"leave_message"`
	AutoRoles     []string `json:"auto_roles"`
	VerifyRole    string   `json:"verify_role"` // given by the Verify button (empty = no verification)
	VerifyChannel string   `json:"verify_channel"`
	MinAgeDays    int      `json:"min_age_days"` // accounts younger than this...
	YoungAction   string   `json:"young_action"` // flag | kick
}

type StarConfig struct {
	Emoji     string `json:"emoji"`
	Threshold int    `json:"threshold"`
}

type StatsConfig struct {
	MembersChannel string `json:"members_channel"` // a voice channel renamed "Members: N"
}

type FAQEntry struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

type AutoResponder struct {
	ID       int      `json:"id"`
	Trigger  string   `json:"trigger"` // a word or phrase (or a regex with Match "regex")
	Match    string   `json:"match"`   // contains | exact | starts | regex
	Response string   `json:"response"`
	Enabled  bool     `json:"enabled"`
	Embed    bool     `json:"embed"`
	Channels []string `json:"channels"` // only in these channels (empty = anywhere)
	Cooldown int      `json:"cooldown"` // seconds per channel (0 = 30)
	Delete   bool     `json:"delete"`   // delete the triggering message
}

// DefaultConfig is what a new server starts with. Nothing that posts publicly is on until the
// channels it needs are set, except safe automod basics.
func DefaultConfig() GuildConfig {
	return GuildConfig{
		Prefix:   ",",
		Help:     HelpConfig{Enabled: true, CooldownS: 600, ChannelQuietS: 120, Version: 2, Sensitivity: sensNormal, Responses: map[string]string{}},
		Automod:  DefaultAutomod(),
		Security: DefaultSecurity(),
		Levels:   LevelConfig{CooldownS: 60},
		Regex:    []RegexRule{},
		Welcome: WelcomeConfig{
			Message:      "Welcome to **{server}**, {mention}! You're member #{count}.",
			LeaveMessage: "**{user}** left the server.",
			YoungAction:  "flag",
		},
		Mod: ModConfig{
			Escalation:     []Escalation{{Warnings: 3, Action: "timeout", Minutes: 60}, {Warnings: 5, Action: "kick"}},
			WarnExpireDays: 30,
			DMOnAction:     true,
		},
		FAQ:       DefaultFAQ(),
		Starboard: StarConfig{Emoji: "⭐", Threshold: 4},
		CmdPerms:  map[string]string{},
		Cooldowns: map[string]int{},
	}
}

// fill gives a config read from an older version the settings it didn't have yet.
func (c *GuildConfig) fill() {
	d := DefaultConfig()
	if c.Prefix == "" || (c.Prefix == "!" && !c.PrefixSet) {
		c.Prefix = d.Prefix // "!" was the old default: move servers that never changed it to ","
	}
	if c.CmdPerms == nil {
		c.CmdPerms = map[string]string{}
	}
	if c.Cooldowns == nil {
		c.Cooldowns = map[string]int{}
	}
	if c.Help.CooldownS == 0 {
		c.Help.CooldownS = d.Help.CooldownS
		if c.Help.CooldownMin > 0 {
			c.Help.CooldownS = c.Help.CooldownMin * 60
		}
	}
	if c.Help.ChannelQuietS == 0 {
		c.Help.ChannelQuietS = d.Help.ChannelQuietS
	}
	if len(c.Help.Rules) > 0 || c.Help.Version < 2 {
		// older versions stored regex rules per server; keep only ones an admin added
		for _, r := range c.Help.Rules {
			if legacyHelpRule[r.ID] {
				continue
			}
			for _, p := range r.Patterns {
				c.Help.Custom = append(c.Help.Custom, HelpPhrase{ID: len(c.Help.Custom) + 1, Text: p, Regex: true, Category: catGeneral, Enabled: r.Enabled})
			}
		}
		c.Help.Rules = nil
		c.Help.Version = 2
	}
	if c.Help.Sensitivity == "" {
		c.Help.Sensitivity = sensNormal
	}
	if c.Help.Responses == nil {
		c.Help.Responses = map[string]string{}
	}
	if c.Starboard.Emoji == "" {
		c.Starboard = d.Starboard
	}
	if c.Welcome.YoungAction == "" {
		c.Welcome.YoungAction = "flag"
	}
	c.Automod.fill()
	c.Security.fill()
	if c.Levels.CooldownS == 0 {
		c.Levels.CooldownS = 60
	}
}

// configs caches every server's config; the database is the source of truth.
type configs struct {
	mu sync.Mutex
	m  map[string]*GuildConfig
	st *Store
}

func (c *configs) get(guild string) GuildConfig {
	c.mu.Lock()
	defer c.mu.Unlock()
	if g, ok := c.m[guild]; ok {
		return *g
	}
	g := DefaultConfig()
	if err := c.st.Get([]string{"config"}, guild, &g); err == nil {
		g.fill()
	} else if err == ErrNotFound {
		_ = c.st.Put([]string{"config"}, guild, g)
	}
	c.m[guild] = &g
	return g
}

// edit changes a server's config and saves it in one step.
func (c *configs) edit(guild string, fn func(*GuildConfig) error) (GuildConfig, error) {
	c.get(guild) // load it
	c.mu.Lock()
	defer c.mu.Unlock()
	g := *c.m[guild]
	// deep-enough copy of the slices/maps we change in place
	g.Regex = append([]RegexRule(nil), g.Regex...)
	g.Aliases = append([]Alias(nil), g.Aliases...)
	g.FAQ = append([]FAQEntry(nil), g.FAQ...)
	g.Responses = append([]AutoResponder(nil), g.Responses...)
	g.CustomCmds = append([]CustomCommand(nil), g.CustomCmds...)
	g.Counters = append([]Counter(nil), g.Counters...)
	g.ReactionRoles = append([]ReactionRole(nil), g.ReactionRoles...)
	g.Levels.Rewards = append([]LevelReward(nil), g.Levels.Rewards...)
	g.Levels.NoXP.Channels = append([]string(nil), g.Levels.NoXP.Channels...)
	g.Levels.NoXP.Roles = append([]string(nil), g.Levels.NoXP.Roles...)
	g.Help.Rules = append([]HelpRule(nil), g.Help.Rules...)
	g.Help.Custom = append([]HelpPhrase(nil), g.Help.Custom...)
	g.Help.Disabled = append([]string(nil), g.Help.Disabled...)
	g.Help.Ignore.Channels = append([]string(nil), g.Help.Ignore.Channels...)
	g.Help.Ignore.Roles = append([]string(nil), g.Help.Ignore.Roles...)
	hr := map[string]string{}
	for k, v := range g.Help.Responses {
		hr[k] = v
	}
	g.Help.Responses = hr
	g.Automod.Rules = cloneRules(g.Automod.Rules)
	g.Security.Trusted = append([]string(nil), g.Security.Trusted...)
	g.Security.TrustedRoles = append([]string(nil), g.Security.TrustedRoles...)
	sl := map[string]SecLimit{}
	for k, v := range g.Security.Limits {
		sl[k] = v
	}
	g.Security.Limits = sl
	cp := map[string]string{}
	for k, v := range g.CmdPerms {
		cp[k] = v
	}
	g.CmdPerms = cp
	cd := map[string]int{}
	for k, v := range g.Cooldowns {
		cd[k] = v
	}
	g.Cooldowns = cd
	if err := fn(&g); err != nil {
		return *c.m[guild], err
	}
	if err := c.st.Put([]string{"config"}, guild, g); err != nil {
		return *c.m[guild], err
	}
	c.m[guild] = &g
	return g, nil
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func remove(s []string, v string) []string {
	out := s[:0:0]
	for _, x := range s {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func toggle(s []string, v string) []string {
	if contains(s, v) {
		return remove(s, v)
	}
	return append(s, v)
}

// fillTemplate swaps {placeholders} in an admin's message template.
func fillTemplate(t string, vars map[string]string) string {
	for k, v := range vars {
		t = strings.ReplaceAll(t, "{"+k+"}", v)
	}
	return t
}

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }
