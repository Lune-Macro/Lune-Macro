// Command lunebot is the bot for the Lune Discord server: /download, /changelog, /faq, /links and
// /help, plus an announcement in a channel whenever a new version goes up on the website.
//
// It reads lunebot.json from the folder it runs in:
//
//	{
//	  "token": "the bot's token",
//	  "announce_channel": "channel ID for new-version posts (optional)",
//	  "guild": "server ID, to register commands there instantly (optional)",
//	  "check_minutes": 10
//	}
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/bwmarrin/discordgo"
)

const releasesURL = "https://lune-macro.github.io/releases.json"

type botConfig struct {
	Token           string `json:"token"`
	AnnounceChannel string `json:"announce_channel"`
	Guild           string `json:"guild"`
	CheckMinutes    int    `json:"check_minutes"`
}

type botState struct {
	Announced string `json:"announced"` // last version posted (or seen at first start)
}

var (
	dir      string
	feedMu   sync.Mutex
	feed     *Feed
	feedTime time.Time
)

func main() {
	exe, _ := os.Executable()
	dir = filepath.Dir(exe)
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	logf, _ := os.OpenFile(filepath.Join(dir, "lunebot.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if logf != nil {
		log.SetOutput(io.MultiWriter(os.Stderr, logf))
	}
	cfg, err := loadConfig()
	if err != nil {
		log.Println(err)
		fmt.Println("\nPress Enter to close.")
		fmt.Scanln()
		os.Exit(1)
	}
	s, err := discordgo.New("Bot " + strings.TrimPrefix(strings.TrimSpace(cfg.Token), "Bot "))
	if err != nil {
		log.Fatal(err)
	}
	s.Identify.Intents = discordgo.IntentsGuilds
	s.AddHandler(func(s *discordgo.Session, i *discordgo.InteractionCreate) { handle(s, i) })
	if err := s.Open(); err != nil {
		log.Fatalf("couldn't connect (is the token right?): %v", err)
	}
	defer s.Close()
	if _, err := s.ApplicationCommandBulkOverwrite(s.State.User.ID, cfg.Guild, Commands()); err != nil {
		log.Printf("couldn't register commands: %v", err)
	}
	log.Printf("Lune server bot running as %s", s.State.User.Username)
	_ = s.UpdateGameStatus(0, "/download · /faq")

	if cfg.AnnounceChannel != "" {
		go announceLoop(s, cfg)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Println("stopping")
}

func loadConfig() (botConfig, error) {
	var c botConfig
	p := filepath.Join(dir, "lunebot.json")
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		sample, _ := json.MarshalIndent(botConfig{Token: "", AnnounceChannel: "", Guild: "", CheckMinutes: 10}, "", "  ")
		_ = os.WriteFile(p, sample, 0o600)
		return c, fmt.Errorf("made %s: put the bot's token in it (and optionally the announcement channel and server IDs), then run this again", p)
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s isn't valid JSON: %v", p, err)
	}
	if strings.TrimSpace(c.Token) == "" {
		return c, fmt.Errorf("no token in %s", p)
	}
	if c.CheckMinutes < 2 {
		c.CheckMinutes = 10
	}
	return c, nil
}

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

func statePath() string { return filepath.Join(dir, "lunebot_state.json") }

func announceLoop(s *discordgo.Session, cfg botConfig) {
	var st botState
	if b, err := os.ReadFile(statePath()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	for {
		if f, err := getFeed(); err != nil {
			log.Printf("couldn't check for a new version: %v", err)
		} else if v := f.DownloadVersion; v != "" && v != st.Announced {
			if st.Announced == "" {
				log.Printf("first start: version %s is current, not announcing it", v)
			} else if r := f.Release(v); r != nil {
				if _, err := s.ChannelMessageSendEmbed(cfg.AnnounceChannel, ReleaseEmbed(f, *r, true)); err != nil {
					log.Printf("couldn't post the announcement: %v", err)
					time.Sleep(time.Duration(cfg.CheckMinutes) * time.Minute)
					continue
				}
				log.Printf("announced v%s", v)
			}
			st.Announced = v
			b, _ := json.Marshal(st)
			_ = os.WriteFile(statePath(), b, 0o644)
		}
		time.Sleep(time.Duration(cfg.CheckMinutes) * time.Minute)
	}
}

func handle(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("command crashed: %v", r)
		}
	}()
	d := i.ApplicationCommandData()
	opt := map[string]string{}
	for _, o := range d.Options {
		opt[o.Name] = fmt.Sprint(o.Value)
	}
	var e *discordgo.MessageEmbed
	private := false
	switch d.Name {
	case "download", "changelog":
		f, err := getFeed()
		if f == nil {
			e = Embed(colRed, "Couldn't reach the website", fmt.Sprint(err))
			private = true
			break
		}
		if d.Name == "download" {
			e = DownloadEmbed(f)
			break
		}
		v := strings.TrimPrefix(strings.TrimSpace(opt["version"]), "v")
		if v == "" && len(f.Releases) > 0 {
			v = f.Releases[0].Version
		}
		if r := f.Release(v); r != nil {
			e = ReleaseEmbed(f, *r, false)
		} else {
			e = Embed(colGrey, "No version "+v, "See every version at "+f.Site+"/changelog/")
			private = true
		}
	case "faq":
		e = FAQEmbed(opt["topic"])
	case "links":
		e = LinksEmbed()
	case "help":
		e = HelpEmbed()
	}
	if e == nil {
		return
	}
	data := &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{e}}
	if private {
		data.Flags = discordgo.MessageFlagsEphemeral
	}
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource, Data: data}); err != nil {
		log.Printf("couldn't reply to /%s: %v", d.Name, err)
	}
}
