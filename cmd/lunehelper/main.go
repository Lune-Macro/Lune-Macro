// Command lunehelper (Lune Helper) is the Lune Discord server's bot: public help detection, logging, automod,
// regex rules, moderation, suggestions, bug reports, announcements and community commands.
// It's separate from Lune Remote (the bot inside the Lune app that controls the macro).
//
// The token comes from the LUNEHELPER_TOKEN environment variable, or from lunehelper.json next to the
// program:
//
//	{
//	  "token": "the bot's token",
//	  "data_dir": "optional folder for the database, backups and log (default: next to the program)"
//	}
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/bwmarrin/discordgo"
)

const BotVersion = "3.0.0"

type fileConfig struct {
	Token           string `json:"token"`
	DataDir         string `json:"data_dir"`
	AnnounceChannel string `json:"announce_channel"` // older setting: also post new versions here
}

func main() {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	cfg, err := loadFileConfig(dir)
	if err != nil {
		fmt.Println(err)
		fmt.Println("\nPress Enter to close.")
		fmt.Scanln()
		os.Exit(3)
	}
	data := dir
	if cfg.DataDir != "" {
		data = cfg.DataDir
	}
	_ = os.MkdirAll(data, 0o700)
	logf, _ := os.OpenFile(filepath.Join(data, "lunehelper.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if logf != nil {
		log.SetOutput(io.MultiWriter(os.Stderr, logf))
	}
	log.Printf("Lune Helper %s starting", BotVersion)

	st, err := OpenStore(filepath.Join(data, "lunehelper.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	s, err := discordgo.New("Bot " + cfg.Token)
	if err != nil {
		log.Fatal(err)
	}
	// Server Members and Message Content are privileged: turn them on in the Developer Portal
	// (Bot → Privileged Gateway Intents) or Discord refuses the connection.
	s.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMembers | discordgo.IntentsGuildBans |
		discordgo.IntentsGuildWebhooks | discordgo.IntentsGuildInvites | discordgo.IntentsGuildVoiceStates |
		discordgo.IntentsGuildMessages | discordgo.IntentsGuildMessageReactions | discordgo.IntentsMessageContent
	s.State.TrackMembers, s.State.TrackRoles, s.State.TrackChannels, s.State.TrackVoice = true, true, true, true
	s.State.MaxMessageCount = 0 // the bot keeps its own message cache
	s.ShouldReconnectOnError = true
	s.ShouldRetryOnRateLimit = true // discordgo waits out rate limits per route
	s.MaxRestRetries = 3

	b := NewBot(s, st, data)
	b.feedChannel = cfg.AnnounceChannel
	b.Wire()
	s.AddHandler(func(s *discordgo.Session, r *discordgo.Ready) {
		// commands are registered per server (instant updates, per-server aliases), so clear any
		// global ones an older version of the bot registered
		go func() {
			if old, err := s.ApplicationCommands(s.State.User.ID, ""); err == nil && len(old) > 0 {
				_, _ = s.ApplicationCommandBulkOverwrite(s.State.User.ID, "", nil)
			}
		}()
	})

	// connect, retrying with backoff (network down, Discord outage)
	for attempt := 1; ; attempt++ {
		err := s.Open()
		if err == nil {
			break
		}
		if strings.Contains(err.Error(), "4014") {
			log.Print("Discord refused the connection: turn on the Server Members and Message Content intents in the Developer Portal (Bot → Privileged Gateway Intents).")
			os.Exit(3) // a setup problem: run-lunehelper.bat stops instead of retrying
		}
		if strings.Contains(err.Error(), "4004") || strings.Contains(strings.ToLower(err.Error()), "authentication") {
			log.Print("Discord rejected the token. Reset it in the Developer Portal and put the new one in lunehelper.json (or LUNEHELPER_TOKEN).")
			os.Exit(3) // a setup problem: run-lunehelper.bat stops instead of retrying
		}
		wait := time.Duration(min(attempt*attempt, 60)) * time.Second
		log.Printf("couldn't connect (%v), trying again in %s", err, wait)
		time.Sleep(wait)
	}
	defer s.Close()

	stop := make(chan struct{})
	go b.background(stop)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	close(stop)
	b.flushStats()
	log.Println("stopped")
}

func loadFileConfig(dir string) (fileConfig, error) {
	var c fileConfig
	p := filepath.Join(dir, "lunehelper.json")
	migrateOldNames(dir)
	raw, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return c, err
	}
	if err == nil {
		if err := json.Unmarshal(raw, &c); err != nil {
			return c, fmt.Errorf("%s isn't valid JSON: %v", p, err)
		}
	}
	if t := os.Getenv("LUNEHELPER_TOKEN"); t != "" {
		c.Token = t
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bot "))
	if c.Token == "" {
		if errors.Is(err, os.ErrNotExist) {
			sample, _ := json.MarshalIndent(fileConfig{}, "", "  ")
			_ = os.WriteFile(p, sample, 0o600)
			return c, fmt.Errorf("made %s: put the bot's token in it (or set LUNEHELPER_TOKEN), then run this again", p)
		}
		return c, fmt.Errorf("no token: put it in %s or set LUNEHELPER_TOKEN", p)
	}
	return c, nil
}

// background runs the timed jobs: reminders, scheduled announcements, poll endings, temporary bans,
// stats, the member count channel, new-version announcements and daily backups.
func (b *Bot) background(stop chan struct{}) {
	fast := time.NewTicker(20 * time.Second)
	minute := time.NewTicker(time.Minute)
	slow := time.NewTicker(10 * time.Minute)
	defer fast.Stop()
	defer minute.Stop()
	defer slow.Stop()
	backups := filepath.Join(b.dir, "backups")
	run := func(name string, fn func()) { b.safe(name, "", fn) }
	run("the release check", b.checkReleases)
	for {
		select {
		case <-stop:
			return
		case <-fast.C:
			run("reminders", b.sendReminders)
			run("scheduled announcements", b.sendScheduled)
			run("scheduled messages", b.sendSchedules)
		case <-minute.C:
			run("stats", b.flushStats)
			run("polls", b.closePolls)
			run("temporary bans", b.liftTempbans)
			run("giveaways", b.endGiveaways)
		case <-slow.C:
			run("the release check", b.checkReleases)
			run("stat channels", b.updateStatChannels)
			run("counters", b.updateCounters)
			if time.Since(LastBackup(backups)) > 24*time.Hour {
				if p, err := b.st.Backup(backups, 7); err != nil {
					log.Printf("backup failed: %v", err)
				} else {
					log.Printf("backed up the database to %s", p)
				}
			}
		}
	}
}

// addCommands puts every command in the registry.
func (b *Bot) addCommands() {
	b.reg.Add(b.helpCommands()...)
	b.reg.Add(b.modCommands()...)
	b.reg.Add(b.utilityCommands()...)
	b.reg.Add(b.communityCommands()...)
	b.reg.Add(b.feedbackCommands()...)
	b.reg.Add(b.announceCommands()...)
	b.reg.Add(b.statsCommands()...)
	b.reg.Add(b.extraCommands()...)
	b.reg.Add(b.setupCommands()...)
	b.reg.Add(b.regexCommand(), b.automodCommand(), b.welcomeCommand(), b.securityCommand())
	b.reg.Add(b.modExtraCommands()...)
	b.reg.Add(b.customCommand(), b.giveawayCommand(), b.counterCommand(), b.scheduleCommand(), b.reactionRoleCommand(), b.voiceCommand())
	b.reg.Add(b.levelCommands()...)
	b.reg.Add(b.luneCommands()...)
	b.reg.Add(b.emojiCommand(), b.translateCommand(), b.settingsCommand())
	b.helpForms()
	b.comps["pick"] = b.pickChosen
	b.comps["masscancel"] = b.massCancel
	b.confirmButtons()
}

// migrateOldNames renames files from when the bot was called LuneBot, so an existing token,
// database and backups carry over.
func migrateOldNames(dir string) {
	for _, n := range [][2]string{{"lunebot.json", "lunehelper.json"}, {"lunebot.db", "lunehelper.db"}, {"lunebot.log", "lunehelper.log"}} {
		old, cur := filepath.Join(dir, n[0]), filepath.Join(dir, n[1])
		if _, err := os.Stat(cur); err == nil {
			continue
		}
		_ = os.Rename(old, cur)
	}
	olds, _ := filepath.Glob(filepath.Join(dir, "backups", "lunebot-*.db"))
	for _, o := range olds {
		_ = os.Rename(o, filepath.Join(filepath.Dir(o), "lunehelper-"+strings.TrimPrefix(filepath.Base(o), "lunebot-")))
	}
}
