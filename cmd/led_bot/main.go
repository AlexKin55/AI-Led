// Command led_bot runs a MAX messenger bot that turns client text or voice
// messages into LED banners for the sign. It uses long polling, so it needs no
// domain or public server: the process runs on the PC that drives the sign.
//
// The flow is an approval workflow:
//
//  1. the client sends text or a voice message;
//  2. the bot generates a draft and sends a preview photo with buttons;
//  3. only after the client confirms does the bot publish the banner to the
//     live directory the LED player reads from.
//
// All settings live in config.json under the "bot" section.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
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

	maxbot "github.com/max-messenger/max-bot-api-client-go/v2"
	"github.com/max-messenger/max-bot-api-client-go/v2/model"

	"ledgen/assets"
	"ledgen/internal/config"
	"ledgen/internal/pipeline"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ошибка:", err)
		os.Exit(1)
	}
}

func run() error {
	var configPath string
	flag.StringVar(&configPath, "config", config.DefaultPath, "путь к JSON-файлу со всеми параметрами")
	flag.Parse()
	if flag.NArg() == 1 {
		configPath = flag.Arg(0)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("%s: %w", configPath, err)
	}
	if strings.TrimSpace(cfg.Bot.Token) == "" {
		return errors.New("bot.token is empty in the config")
	}

	logger := log.New(os.Stderr, "", log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fontData := assets.MontserratExtraBold
	if cfg.Render.FontPath != "" {
		fontData, err = os.ReadFile(cfg.Render.FontPath)
		if err != nil {
			return fmt.Errorf("read font: %w", err)
		}
	}

	b, err := newBot(cfg, fontData, logger)
	if err != nil {
		return err
	}

	api, err := maxbot.NewApi(cfg.Bot.Token,
		maxbot.WithHTTPClient(&http.Client{Timeout: 60 * time.Second}))
	if err != nil {
		return fmt.Errorf("max bot api: %w", err)
	}
	info, err := api.Bots.GetMyInfo(ctx)
	if err != nil {
		return fmt.Errorf("get bot info: %w", err)
	}
	logger.Printf("Бот запущен: %s (@%s), id=%d", info.FirstName, info.Username, info.UserID)
	logger.Printf("Long polling. draft_dir=%s publish_dir=%s", cfg.Bot.DraftDir, cfg.Bot.PublishDir)
	if n := len(cfg.Bot.AllowedUsers); n > 0 {
		logger.Printf("Whitelist: доступ разрешён %v", cfg.Bot.AllowedUsers)
	} else {
		logger.Printf("Whitelist пуст: доступ разрешён всем, кто пишет боту")
	}

	if _, err := api.Bots.PatchCommands(ctx, model.BotPatchCommands{Commands: botCommands()}); err != nil {
		logger.Printf("Не удалось установить список команд бота: %v", err)
	} else {
		logger.Printf("Список команд бота обновлён")
	}

	var marker int64
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		updates, m, err := api.Subscriptions.GetUpdates(ctx, marker)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			logger.Printf("GetUpdates: %v", err)
			time.Sleep(2 * time.Second)
			continue
		}
		marker = m
		for _, u := range updates {
			b.handle(ctx, api, u)
		}
	}
}

type bot struct {
	cfg      config.Config
	fontData []byte
	logger   *log.Logger

	mu     sync.Mutex
	seq    int64
	drafts map[string]*draft
	styles map[int64]string
}

// draft is a generated banner waiting for the client's confirmation.
type draft struct {
	id        string
	dir       string
	owner     int64
	text      string
	audioPath string
	audioName string
	style     string
	banner    string
	preview   string
	video     string
}

// botInput is the resolved client input for one generation.
type botInput struct {
	text      string
	audioURL  string // remote voice attachment to download
	audioPath string // already downloaded voice file to reuse (regeneration)
	audioName string
}

func newBot(cfg config.Config, fontData []byte, logger *log.Logger) (*bot, error) {
	if err := os.MkdirAll(cfg.Bot.DraftDir, 0o755); err != nil {
		return nil, fmt.Errorf("create draft dir: %w", err)
	}
	b := &bot{
		cfg:      cfg,
		fontData: fontData,
		logger:   logger,
		drafts:   make(map[string]*draft),
		styles:   make(map[int64]string),
	}
	b.loadStyles()
	return b, nil
}

func (b *bot) handle(ctx context.Context, api *maxbot.Api, u model.Update) {
	switch u.UpdateType {
	case model.UpdateBotStarted:
		b.send(ctx, api, u.UserID, b.helpText())
	case model.UpdateMessageCreated:
		b.onMessage(ctx, api, u)
	case model.UpdateMessageCallback:
		b.onCallback(ctx, api, u)
	}
}

func (b *bot) onMessage(ctx context.Context, api *maxbot.Api, u model.Update) {
	userID := u.UserID
	if !b.allowed(userID) {
		b.logger.Printf("Отказ в доступе пользователю %d", userID)
		b.send(ctx, api, userID, "Извините, у вас нет доступа к управлению этой вывеской.")
		return
	}

	msg := u.GetMessage()
	text := strings.TrimSpace(msg.Body.Text)
	if cmd, arg := splitCommand(text); cmd != "" {
		switch cmd {
		case "style":
			b.onStyle(ctx, api, userID, arg)
			return
		case "start", "help":
			b.send(ctx, api, userID, b.helpText())
			return
		}
	}
	audioURL, audioName := findAudio(msg.Body.Attachments)
	if text == "" && audioURL == "" {
		b.send(ctx, api, userID, "Пришлите текст или голосовое сообщение, и я сгенерирую вывеску.")
		return
	}
	b.logger.Printf("Заявка от %d: text=%q audio=%q", userID, text, audioName)

	b.send(ctx, api, userID, "Генерирую вывеску, это займёт несколько секунд…")
	d, err := b.generate(ctx, userID, botInput{text: text, audioURL: audioURL, audioName: audioName})
	if err != nil {
		b.logger.Printf("generate для %d: %v", userID, err)
		b.send(ctx, api, userID, "Не удалось сгенерировать: "+err.Error())
		return
	}
	if err := b.sendPreview(ctx, api, userID, d); err != nil {
		b.logger.Printf("send preview для %d: %v", userID, err)
		b.send(ctx, api, userID, "Вывеска готова, но превью не отправилось: "+err.Error())
	}
}

func (b *bot) onCallback(ctx context.Context, api *maxbot.Api, u model.Update) {
	if u.Callback == nil {
		return
	}
	userID := u.Callback.User.UserID
	if userID == 0 {
		userID = u.UserID
	}
	if !b.allowed(userID) {
		return
	}

	action, id, _ := strings.Cut(u.Callback.Payload, ":")
	note := ""
	switch action {
	case "publish":
		note = "Публикую…"
	case "regen":
		note = "Готовлю новый вариант…"
	}
	if _, err := api.Messages.AnswerOnCallback(ctx, u.Callback.CallbackID,
		model.CallbackAnswer{Notification: &note}); err != nil {
		b.logger.Printf("answer callback: %v", err)
	}

	d := b.getDraft(id)
	if d == nil {
		b.send(ctx, api, userID, "Этот черновик устарел, пришлите текст заново.")
		return
	}

	switch action {
	case "publish":
		if err := b.publish(d); err != nil {
			b.logger.Printf("publish %s: %v", d.id, err)
			b.send(ctx, api, userID, "Не удалось опубликовать: "+err.Error())
			return
		}
		b.send(ctx, api, userID, "✅ Вывеска обновлена.")
	case "regen":
		b.send(ctx, api, userID, "Генерирую новый вариант…")
		nd, err := b.regenerate(ctx, userID, d)
		if err != nil {
			b.logger.Printf("regen %s: %v", d.id, err)
			b.send(ctx, api, userID, "Не удалось переделать: "+err.Error())
			return
		}
		if err := b.sendPreview(ctx, api, userID, nd); err != nil {
			b.logger.Printf("send preview: %v", err)
		}
	}
}

// generate runs the full pipeline into a fresh draft directory.
func (b *bot) generate(ctx context.Context, owner int64, in botInput) (*draft, error) {
	b.mu.Lock()
	b.seq++
	id := fmt.Sprintf("%d-%d", owner, b.seq)
	b.mu.Unlock()

	dir := filepath.Join(b.cfg.Bot.DraftDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	cfg := b.cfg
	cfg.Render.OutDir = dir
	cfg.Render.BannerFilename = "banner.png"
	cfg.Render.PreviewFilename = "preview_4x.png"

	style := b.cfg.Prompts.EffectiveStyle(b.styleFor(owner))
	d := &draft{id: id, dir: dir, owner: owner, text: in.text, audioName: in.audioName, style: style.Title}

	switch {
	case in.audioURL != "":
		data, err := download(ctx, in.audioURL)
		if err != nil {
			return nil, fmt.Errorf("download voice: %w", err)
		}
		path := filepath.Join(dir, audioFileName(in.audioName))
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return nil, err
		}
		cfg.TextFile, cfg.Audio = "", path
		d.audioPath = path
	case in.audioPath != "":
		path := filepath.Join(dir, audioFileName(in.audioName))
		if err := copyFile(in.audioPath, path); err != nil {
			return nil, err
		}
		cfg.TextFile, cfg.Audio = "", path
		d.audioPath = path
	default:
		path := filepath.Join(dir, "input.txt")
		if err := os.WriteFile(path, []byte(in.text), 0o644); err != nil {
			return nil, err
		}
		cfg.TextFile, cfg.Audio = path, ""
	}

	res, err := pipeline.Run(ctx, pipeline.Options{Config: cfg, FontData: b.fontData, Logger: b.logger, Style: style.ID})
	if err != nil {
		return nil, err
	}
	d.banner, d.preview, d.video = res.BannerPath, res.PreviewPath, res.VideoPath

	b.mu.Lock()
	b.drafts[id] = d
	b.mu.Unlock()
	return d, nil
}

func (b *bot) regenerate(ctx context.Context, owner int64, d *draft) (*draft, error) {
	return b.generate(ctx, owner, botInput{text: d.text, audioPath: d.audioPath, audioName: d.audioName})
}

// publish copies the confirmed draft files into the live directory.
func (b *bot) publish(d *draft) error {
	if err := os.MkdirAll(b.cfg.Bot.PublishDir, 0o755); err != nil {
		return err
	}
	for _, src := range []string{d.banner, d.video} {
		if src == "" {
			continue
		}
		dst := filepath.Join(b.cfg.Bot.PublishDir, filepath.Base(src))
		if err := copyFile(src, dst); err != nil {
			return err
		}
		b.logger.Printf("Опубликовано: %s", dst)
	}
	return nil
}

func (b *bot) sendPreview(ctx context.Context, api *maxbot.Api, userID int64, d *draft) error {
	f, err := os.Open(d.preview)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	token, err := api.Upload.Upload(ctx, model.UploadImage, f, filepath.Base(d.preview), info.Size())
	if err != nil {
		return err
	}
	kb := model.NewKeyboard()
	kb.AddRow().
		AddCallBack("✅ Отправить на вывеску", "publish:"+d.id).
		AddCallBack("🔁 Переделать", "regen:"+d.id)
	caption := "Так будет выглядеть на вывеске. Отправить?"
	if d.style != "" {
		caption = "Стиль: " + d.style + ". Так будет выглядеть на вывеске. Отправить?"
	}
	msg := maxbot.NewMessage().
		SetUser(userID).
		SetText(caption).
		AddAttachByToken(token, model.AttachImage).
		AddKeyboard(kb)
	_, err = api.Messages.Send(ctx, msg)
	return err
}

func (b *bot) send(ctx context.Context, api *maxbot.Api, userID int64, text string) {
	if userID == 0 {
		return
	}
	if _, err := api.Messages.Send(ctx, maxbot.NewMessage().SetUser(userID).SetText(text)); err != nil {
		b.logger.Printf("send to %d: %v", userID, err)
	}
}

func (b *bot) getDraft(id string) *draft {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.drafts[id]
}

func (b *bot) allowed(userID int64) bool {
	if len(b.cfg.Bot.AllowedUsers) == 0 {
		return true
	}
	for _, id := range b.cfg.Bot.AllowedUsers {
		if id == userID {
			return true
		}
	}
	return false
}

// helpText is the welcome and help message.
func (b *bot) helpText() string {
	return "Пришлите текст или голосовое сообщение — я сгенерирую вывеску. " +
		"Сначала вы увидите превью и сможете отправить её на экран. " +
		"Стиль выбирается командой /style: " + b.styleList() + "."
}

// botCommands is the command menu MAX shows when the user types "/".
func botCommands() []model.BotCommand {
	return []model.BotCommand{
		{Name: "start", Description: "Начать работу с ботом"},
		{Name: "help", Description: "Справка и список стилей"},
		{Name: "style", Description: "Выбрать стиль вывески"},
	}
}

// onStyle handles the /style command: list styles or switch the user's style.
func (b *bot) onStyle(ctx context.Context, api *maxbot.Api, userID int64, arg string) {
	if strings.TrimSpace(arg) == "" {
		current := b.cfg.Prompts.EffectiveStyle(b.styleFor(userID))
		b.send(ctx, api, userID, fmt.Sprintf(
			"Текущий стиль: %s.\nДоступные стили: %s.\nСменить: /style <название>",
			current.Title, b.styleList()))
		return
	}
	style, ok := b.matchStyle(arg)
	if !ok {
		b.send(ctx, api, userID, "Не знаю такой стиль. Доступные: "+b.styleList()+".")
		return
	}
	b.setStyle(userID, style.ID)
	b.send(ctx, api, userID, fmt.Sprintf(
		"Стиль выбран: %s. Пришлите текст или голосовое — сгенерирую в этом стиле.", style.Title))
}

// matchStyle finds a style by id or title, case-insensitively.
func (b *bot) matchStyle(arg string) (config.Style, bool) {
	want := normalizeStyle(arg)
	for _, s := range b.cfg.Prompts.Styles {
		if normalizeStyle(s.ID) == want || normalizeStyle(s.Title) == want {
			return s, true
		}
	}
	return config.Style{}, false
}

func (b *bot) styleList() string {
	titles := make([]string, 0, len(b.cfg.Prompts.Styles))
	for _, s := range b.cfg.Prompts.Styles {
		titles = append(titles, s.Title)
	}
	return strings.Join(titles, ", ")
}

func normalizeStyle(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.ReplaceAll(s, " ", "-")
}

// splitCommand parses "/cmd arg" and strips a trailing @botname.
func splitCommand(text string) (string, string) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return "", ""
	}
	rest := text[1:]
	cmd, arg := rest, ""
	if i := strings.IndexAny(rest, " \t\r\n"); i >= 0 {
		cmd, arg = rest[:i], strings.TrimSpace(rest[i+1:])
	}
	if at := strings.IndexByte(cmd, '@'); at >= 0 {
		cmd = cmd[:at]
	}
	return strings.ToLower(cmd), arg
}

// styleFor returns the user's chosen style id, or "" for the config default.
func (b *bot) styleFor(userID int64) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.styles[userID]
}

func (b *bot) setStyle(userID int64, id string) {
	b.mu.Lock()
	b.styles[userID] = id
	b.mu.Unlock()
	b.saveStyles()
}

// stylesPath stores the per-user style choices next to the drafts.
func (b *bot) stylesPath() string {
	return filepath.Join(b.cfg.Bot.DraftDir, "styles.json")
}

func (b *bot) loadStyles() {
	data, err := os.ReadFile(b.stylesPath())
	if err != nil {
		return
	}
	m := make(map[int64]string)
	if err := json.Unmarshal(data, &m); err != nil {
		b.logger.Printf("Не удалось прочитать %s: %v", b.stylesPath(), err)
		return
	}
	b.styles = m
}

func (b *bot) saveStyles() {
	b.mu.Lock()
	data, err := json.Marshal(b.styles)
	b.mu.Unlock()
	if err != nil {
		return
	}
	if err := os.WriteFile(b.stylesPath(), data, 0o644); err != nil {
		b.logger.Printf("Не удалось сохранить %s: %v", b.stylesPath(), err)
	}
}

// findAudio returns the URL and file name of the first audio attachment.
func findAudio(atts []model.Attachment) (string, string) {
	for _, a := range atts {
		if a.Type == model.AttachAudio || a.Type == model.AttachFile {
			if a.Payload.URL != "" {
				return a.Payload.URL, a.FileName
			}
		}
	}
	return "", ""
}

func audioFileName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." {
		return "voice.ogg"
	}
	return name
}

func download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 25<<20))
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
