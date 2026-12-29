package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Server statistics: daily counters per server (messages, joins, leaves, commands, moderation,
// automod, help detection, suggestions, bug reports). Counts are kept in memory and written once a
// minute, so busy chat doesn't mean a database write per message.

var (
	statMu  sync.Mutex
	statBuf = map[string]map[string]int{} // guild -> counter -> n (not yet saved)
)

func (b *Bot) stat(guild, key string, n int) {
	if guild == "" {
		return
	}
	statMu.Lock()
	if statBuf[guild] == nil {
		statBuf[guild] = map[string]int{}
	}
	statBuf[guild][key] += n
	statMu.Unlock()
}

func today() string { return time.Now().UTC().Format("2006-01-02") }

// flushStats writes the buffered counters into today's record.
func (b *Bot) flushStats() {
	statMu.Lock()
	buf := statBuf
	statBuf = map[string]map[string]int{}
	statMu.Unlock()
	day := today()
	for guild, counts := range buf {
		rec := map[string]int{}
		_ = b.st.Update([]string{"stats", guild}, day, &rec, func() error {
			for k, v := range counts {
				rec[k] += v
			}
			return nil
		})
	}
}

// statSum adds up the last n days (including unsaved counts).
func (b *Bot) statSum(guild string, n int) map[string]int {
	tot := map[string]int{}
	from := time.Now().UTC().AddDate(0, 0, -n+1).Format("2006-01-02")
	_ = b.st.Each([]string{"stats", guild}, func(day string, raw []byte) bool {
		if day >= from {
			var rec map[string]int
			if json.Unmarshal(raw, &rec) == nil {
				for k, v := range rec {
					tot[k] += v
				}
			}
		}
		return true
	})
	statMu.Lock()
	for k, v := range statBuf[guild] {
		tot[k] += v
	}
	statMu.Unlock()
	return tot
}

// statDays is one counter per day for the last n days, oldest first.
func (b *Bot) statDays(guild, key string, n int) []int {
	out := make([]int, n)
	idx := map[string]int{}
	for i := 0; i < n; i++ {
		idx[time.Now().UTC().AddDate(0, 0, -(n-1-i)).Format("2006-01-02")] = i
	}
	_ = b.st.Each([]string{"stats", guild}, func(day string, raw []byte) bool {
		if i, ok := idx[day]; ok {
			var rec map[string]int
			if json.Unmarshal(raw, &rec) == nil {
				out[i] = rec[key]
			}
		}
		return true
	})
	statMu.Lock()
	out[n-1] += statBuf[guild][key]
	statMu.Unlock()
	return out
}

// sparkline draws a tiny bar chart in text.
func sparkline(v []int) string {
	bars := []rune("▁▂▃▄▅▆▇█")
	mx := 0
	for _, x := range v {
		if x > mx {
			mx = x
		}
	}
	var sb strings.Builder
	for _, x := range v {
		i := 0
		if mx > 0 {
			i = x * (len(bars) - 1) / mx
		}
		sb.WriteRune(bars[i])
	}
	return sb.String()
}

// updateStatChannels renames the member-count channel, at most every 10 minutes and only when the
// number changed (Discord allows 2 renames per 10 minutes).
var statChanLast sync.Map // guild -> int

func (b *Bot) updateStatChannels() {
	for _, g := range b.S.State.Guilds {
		cfg := b.cfg.get(g.ID)
		if cfg.Stats.MembersChannel == "" {
			continue
		}
		n := g.MemberCount
		if v, ok := statChanLast.Load(g.ID); ok && v.(int) == n {
			continue
		}
		if _, err := b.S.ChannelEdit(cfg.Stats.MembersChannel, &discordgo.ChannelEdit{Name: fmt.Sprintf("Members: %s", commas(n))}); err == nil {
			statChanLast.Store(g.ID, n)
		} else {
			b.botLog(g.ID, colWarn, "Couldn't update the member count channel", err.Error())
		}
	}
}

func commas(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (b *Bot) statsCommands() []*Command {
	return []*Command{
		{Name: "membercount", Desc: "How many members the server has", Category: "Info", Prefix: true, Cooldown: 3,
			Run: func(c *Ctx) error {
				g, err := c.S.State.Guild(c.Guild)
				if err != nil {
					return err
				}
				humans, bots := 0, 0
				for _, m := range g.Members {
					if m.User != nil && m.User.Bot {
						bots++
					} else {
						humans++
					}
				}
				e := Embed(colLune, commas(g.MemberCount)+" members", "")
				if len(g.Members) >= g.MemberCount-5 { // the member list is complete enough to split
					e.Description = fmt.Sprintf("%s people · %s bots", commas(humans), commas(bots))
				}
				return c.Reply(e, false)
			}},
		{Name: "serverstats", Desc: "Server activity over the last 7 or 30 days", Category: "Info", Prefix: true, Cooldown: 5,
			Options: []*discordgo.ApplicationCommandOption{optInt("days", "7 or 30 (default 7)", false, 1, 90)},
			Run: func(c *Ctx) error {
				n := c.Int("days", 7)
				tot := c.B.statSum(c.Guild, n)
				e := Embed(colLune, fmt.Sprintf("Last %d days", n), "")
				row := func(label, key string) {
					e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: label, Value: fmt.Sprintf("**%s**\n`%s`", commas(tot[key]), sparkline(c.B.statDays(c.Guild, key, n))), Inline: true})
				}
				row("Messages", "messages")
				row("Joins", "joins")
				row("Leaves", "leaves")
				row("Commands", "commands")
				if c.B.isStaff(c.Guild, c.Channel, c.Member) {
					row("Mod actions", "modactions")
					row("Automod", "automod")
					row("Help pointers", "help")
					row("Suggestions", "suggestions")
					row("Bug reports", "bugs")
				}
				if g, err := c.S.State.Guild(c.Guild); err == nil {
					e.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("%s members · bot up %s", commas(g.MemberCount), durText(time.Since(c.B.start)))}
				}
				return c.Reply(e, false)
			}},
		{Name: "topcommands", Desc: "Most used commands (last 30 days)", Category: "Info", Perm: PermStaff,
			Run: func(c *Ctx) error {
				tot := c.B.statSum(c.Guild, 30)
				type kv struct {
					k string
					v int
				}
				var list []kv
				for k, v := range tot {
					if strings.HasPrefix(k, "cmd_") {
						list = append(list, kv{strings.TrimPrefix(k, "cmd_"), v})
					}
				}
				if len(list) == 0 {
					return c.Info("No commands used yet.")
				}
				sort.Slice(list, func(i, j int) bool { return list[i].v > list[j].v })
				var lines []string
				for i, x := range list {
					if i == 15 {
						break
					}
					lines = append(lines, fmt.Sprintf("`/%s` %d", x.k, x.v))
				}
				return c.Reply(Embed(colDark, "Command usage, last 30 days", strings.Join(lines, "\n")), true)
			}},
	}
}
