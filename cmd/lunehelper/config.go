package main

import (
	"strings"
	"sync"
	"time"
)

// GuildConfig is everything an admin can set for one server. It's stored as one record, cached in
// memory, and changed only through Bot.EditConfig so changes are saved and logged.
type GuildConfig struct {
	Prefix     string   `json:"prefix"`      // for message commands ("!" by default; "@Lune" always works)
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

	Help        HelpConfig        `json:"help"`
	Automod     AutomodConfig     `json:"automod"`
	Regex       []RegexRule       `json:"regex"`
	Aliases     []Alias           `json:"aliases"`
	Welcome     WelcomeConfig     `json:"welcome"`
	Mod         ModConfig         `json:"mod"`
	FAQ         []FAQEntry        `json:"faq"`
	Responses   []AutoResponder   `json:"autoresponders"`
	Starboard   StarConfig        `json:"starboard"`
	Stats       StatsConfig       `json:"stats"`
	CmdPerms    map[string]string `json:"command_perms"` // command -> "everyone" | "staff" | "admin" | "off"
	Cooldowns   map[string]int    `json:"cooldowns"`     // command -> seconds per user
	UpdatesRole string            `json:"updates_role"`  // role pinged for new versions; /updates toggles it
	InviteURL   string            `json:"invite_url"`    // for /invite
	Ignored     Ignore            `json:"ignored"`       // channels/roles the bot ignores entirely (no detection, no automod, no commands)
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
	Exclude    Ignore `json:"exclude"`
}

type HelpConfig struct {
	Enabled       bool       `json:"enabled"`
	CooldownMin   int        `json:"cooldown_min"`    // per user
	ChannelQuietS int        `json:"channel_quiet_s"` // don't answer the same rule twice in a channel within this
	Rules         []HelpRule `json:"rules"`
	Ignore        Ignore     `json:"ignore"`
	GuideMessage  string     `json:"guide_message"` // pinned guide's message ID
	AnswerStaff   bool       `json:"answer_staff"`  // also answer staff (handy for testing)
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
	ID       int    `json:"id"`
	Trigger  string `json:"trigger"` // a word or phrase
	Match    string `json:"match"`   // contains | exact | starts
	Response string `json:"response"`
	Enabled  bool   `json:"enabled"`
}

// DefaultConfig is what a new server starts with. Nothing that posts publicly is on until the
// channels it needs are set, except safe automod basics.
func DefaultConfig() GuildConfig {
	return GuildConfig{
		Prefix:  "!",
		Help:    HelpConfig{Enabled: true, CooldownMin: 10, ChannelQuietS: 120, Rules: DefaultHelpRules()},
		Automod: DefaultAutomod(),
		Regex:   []RegexRule{},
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
	if c.Prefix == "" {
		c.Prefix = d.Prefix
	}
	if c.CmdPerms == nil {
		c.CmdPerms = map[string]string{}
	}
	if c.Cooldowns == nil {
		c.Cooldowns = map[string]int{}
	}
	if c.Help.CooldownMin == 0 {
		c.Help.CooldownMin = d.Help.CooldownMin
	}
	if c.Help.ChannelQuietS == 0 {
		c.Help.ChannelQuietS = d.Help.ChannelQuietS
	}
	if c.Starboard.Emoji == "" {
		c.Starboard = d.Starboard
	}
	if c.Welcome.YoungAction == "" {
		c.Welcome.YoungAction = "flag"
	}
	c.Automod.fill()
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
	g.Help.Rules = append([]HelpRule(nil), g.Help.Rules...)
	g.Automod.Rules = cloneRules(g.Automod.Rules)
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
