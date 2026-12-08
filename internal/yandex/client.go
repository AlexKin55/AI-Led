package yandex

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ledgen/internal/config"
)

// Client talks to Yandex SpeechKit, YandexGPT and Alice AI ART.
type Client struct {
	FolderID string
	APIKey   string

	// Logger receives detailed HTTP diagnostics. It may be nil.
	Logger *log.Logger

	HTTP           *http.Client
	STTEndpoint    string
	Language       string
	GPTEndpoint    string
	GPTModel       string
	GPTTemperature float64
	GPTMaxTokens   string
	ArtEndpoint    string
	ArtModel       string
	ArtSize        string
}

// logf writes a diagnostic line when a logger is configured.
func (c *Client) logf(format string, args ...any) {
	if c.Logger != nil {
		c.Logger.Printf(format, args...)
	}
}

// New creates a client from the JSON configuration.
func New(cfg config.Yandex) *Client {
	return &Client{
		FolderID:       cfg.FolderID,
		APIKey:         cfg.APIKey,
		HTTP:           &http.Client{Timeout: cfg.HTTPTimeout.Std()},
		STTEndpoint:    cfg.STT.Endpoint,
		Language:       cfg.STT.Language,
		GPTEndpoint:    cfg.GPT.Endpoint,
		GPTModel:       cfg.GPTModelURI(),
		GPTTemperature: cfg.GPT.Temperature,
		GPTMaxTokens:   cfg.GPT.MaxTokens,
		ArtEndpoint:    cfg.ART.Endpoint,
		ArtModel:       cfg.ARTModelURI(),
		ArtSize:        cfg.ART.Size,
	}
}

// Recognize transcribes a voice message with the synchronous SpeechKit API.
func (c *Client) Recognize(ctx context.Context, audio []byte, lang string) (string, error) {
	if len(audio) == 0 {
		return "", fmt.Errorf("audio file is empty")
	}
	if lang == "" {
		lang = c.Language
	}

	u, err := url.Parse(c.STTEndpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("folderId", c.FolderID)
	q.Set("lang", lang)
	u.RawQuery = q.Encode()

	body, err := c.request(ctx, http.MethodPost, u.String(), bytes.NewReader(audio), "application/octet-stream", nil)
	if err != nil {
		return "", err
	}
	var response struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return "", fmt.Errorf("decode SpeechKit response: %w", err)
	}
	text := strings.TrimSpace(response.Result)
	if text == "" {
		return "", fmt.Errorf("SpeechKit returned an empty transcription")
	}
	return text, nil
}

// Complete asks YandexGPT for the structured banner JSON.
func (c *Client) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	c.logf("YandexGPT: model=%s temperature=%v maxTokens=%s", c.GPTModel, c.GPTTemperature, c.GPTMaxTokens)
	payload := completionRequest{
		ModelURI: c.GPTModel,
		CompletionOptions: completionOptions{
			Stream:      false,
			Temperature: c.GPTTemperature,
			MaxTokens:   c.GPTMaxTokens,
		},
		Messages: []message{
			{Role: "system", Text: systemPrompt},
			{Role: "user", Text: userPrompt},
		},
	}
	body, err := c.postJSON(ctx, c.GPTEndpoint, payload, nil)
	if err != nil {
		return "", err
	}
	var response struct {
		Result struct {
			Alternatives []struct {
				Message struct {
					Text string `json:"text"`
				} `json:"message"`
			} `json:"alternatives"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return "", fmt.Errorf("decode YandexGPT response: %w", err)
	}
	if len(response.Result.Alternatives) == 0 {
		return "", fmt.Errorf("YandexGPT returned no alternatives: %s", truncate(body, 600))
	}
	text := strings.TrimSpace(response.Result.Alternatives[0].Message.Text)
	if text == "" {
		return "", fmt.Errorf("YandexGPT returned empty text")
	}
	return text, nil
}

// MaxArtPromptRunes is the documented limit of the Alice AI ART Images API.
const MaxArtPromptRunes = 500

// GenerateImage asks Alice AI ART for an image of the requested size. An empty
// size falls back to yandex.art.size from the config.
func (c *Client) GenerateImage(ctx context.Context, prompt, size string) (image.Image, error) {
	if n := len([]rune(prompt)); n > MaxArtPromptRunes {
		return nil, fmt.Errorf("Alice AI ART prompt is %d characters, the API limit is %d", n, MaxArtPromptRunes)
	}
	if strings.TrimSpace(size) == "" {
		size = c.ArtSize
	}
	c.logf("Alice AI ART: model=%s size=%s, промпт %d символов", c.ArtModel, size, len([]rune(prompt)))
	payload := imageRequest{
		Model:  c.ArtModel,
		Prompt: prompt,
		Size:   size,
	}
	body, err := c.postJSON(ctx, c.ArtEndpoint, payload, map[string]string{
		"OpenAI-Project": c.FolderID,
	})
	if err != nil {
		return nil, err
	}
	var response struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decode Alice AI ART response: %w", err)
	}
	if len(response.Data) == 0 || strings.TrimSpace(response.Data[0].B64JSON) == "" {
		return nil, fmt.Errorf("Alice AI ART returned no image: %s", truncate(body, 600))
	}
	return decodeImage(response.Data[0].B64JSON)
}

func (c *Client) postJSON(ctx context.Context, endpoint string, payload any, headers map[string]string) ([]byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	return c.request(ctx, http.MethodPost, endpoint, bytes.NewReader(data), "application/json", headers)
}

func (c *Client) request(ctx context.Context, method, endpoint string, body io.Reader, contentType string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Api-Key "+c.APIKey)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}

	c.logf("HTTP → %s %s", method, endpoint)
	started := time.Now()
	resp, err := c.HTTP.Do(req)
	if err != nil {
		c.logf("HTTP ✗ %s %s: %v", method, endpoint, err)
		return nil, fmt.Errorf("%s %s: %w", method, endpoint, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		c.logf("HTTP ✗ %s %s: чтение ответа: %v", method, endpoint, err)
		return nil, fmt.Errorf("read response: %w", err)
	}
	c.logf("HTTP ← %s %s: статус %d за %s (%d Б)", method, endpoint, resp.StatusCode,
		time.Since(started).Round(time.Millisecond), len(data))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.logf("HTTP тело ошибки: %s", truncate(data, 900))
		return nil, fmt.Errorf("%s %s: HTTP %d: %s", method, endpoint, resp.StatusCode, truncate(data, 900))
	}
	return data, nil
}

func decodeImage(encoded string) (image.Image, error) {
	encoded = strings.TrimSpace(encoded)
	if strings.HasPrefix(encoded, "data:") {
		if comma := strings.IndexByte(encoded, ','); comma >= 0 {
			encoded = encoded[comma+1:]
		}
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode image base64: %w", err)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode generated image: %w", err)
	}
	return img, nil
}

func truncate(data []byte, n int) string {
	runes := []rune(string(data))
	if len(runes) <= n {
		return string(runes)
	}
	return string(runes[:n]) + "..."
}

type completionRequest struct {
	ModelURI          string            `json:"modelUri"`
	CompletionOptions completionOptions `json:"completionOptions"`
	Messages          []message         `json:"messages"`
}

type completionOptions struct {
	Stream      bool    `json:"stream"`
	Temperature float64 `json:"temperature"`
	MaxTokens   string  `json:"maxTokens"`
}

type message struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type imageRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Size   string `json:"size"`
}
