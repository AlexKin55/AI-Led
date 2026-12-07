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
	"net/http"
	"net/url"
	"strings"
	"time"

	"ledgen/internal/config"
)

// Client talks to Yandex SpeechKit, YandexGPT and YandexART.
type Client struct {
	FolderID string
	APIKey   string

	HTTP              *http.Client
	STTEndpoint       string
	Language          string
	GPTEndpoint       string
	GPTModel          string
	GPTTemperature    float64
	GPTMaxTokens      string
	ArtEndpoint       string
	ArtModel          string
	OperationEndpoint string
	ArtAspectWidth    int
	ArtAspectHeight   int
	PollInterval      time.Duration
	ArtTimeout        time.Duration
}

// New creates a client from the JSON configuration.
func New(cfg config.Yandex) *Client {
	return &Client{
		FolderID:          cfg.FolderID,
		APIKey:            cfg.APIKey,
		HTTP:              &http.Client{Timeout: cfg.HTTPTimeout.Std()},
		STTEndpoint:       cfg.STT.Endpoint,
		Language:          cfg.STT.Language,
		GPTEndpoint:       cfg.GPT.Endpoint,
		GPTModel:          cfg.GPTModelURI(),
		GPTTemperature:    cfg.GPT.Temperature,
		GPTMaxTokens:      cfg.GPT.MaxTokens,
		ArtEndpoint:       cfg.ART.Endpoint,
		ArtModel:          cfg.ARTModelURI(),
		OperationEndpoint: cfg.ART.OperationEndpoint,
		ArtAspectWidth:    cfg.ART.AspectWidth,
		ArtAspectHeight:   cfg.ART.AspectHeight,
		PollInterval:      cfg.ART.PollInterval.Std(),
		ArtTimeout:        cfg.ART.Timeout.Std(),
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

	body, err := c.request(ctx, http.MethodPost, u.String(), bytes.NewReader(audio), "application/octet-stream")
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
	body, err := c.postJSON(ctx, c.GPTEndpoint, payload)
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

// GenerateIcon starts a YandexART generation operation and waits for the image.
func (c *Client) GenerateIcon(ctx context.Context, prompt string) (image.Image, error) {
	payload := artRequest{
		ModelURI: c.ArtModel,
		GenerationOptions: artGenerationOptions{
			AspectRatio: aspectRatio{WidthRatio: c.ArtAspectWidth, HeightRatio: c.ArtAspectHeight},
		},
		Messages: []artMessage{{Weight: 1, Text: prompt}},
	}
	body, err := c.postJSON(ctx, c.ArtEndpoint, payload)
	if err != nil {
		return nil, err
	}
	var started struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &started); err != nil {
		return nil, fmt.Errorf("decode YandexART start response: %w", err)
	}
	if started.ID == "" {
		return nil, fmt.Errorf("YandexART returned no operation id: %s", truncate(body, 600))
	}

	pollCtx, cancel := context.WithTimeout(ctx, c.ArtTimeout)
	defer cancel()

	for {
		op, err := c.operation(pollCtx, started.ID)
		if err != nil {
			return nil, err
		}
		if op.Error != nil {
			return nil, fmt.Errorf("YandexART operation failed (%d): %s", op.Error.Code, op.Error.Message)
		}
		if op.Done {
			encoded := ""
			if op.Response != nil {
				encoded = op.Response.Image
				if encoded == "" && len(op.Response.Images) > 0 {
					encoded = op.Response.Images[0]
				}
			}
			if encoded == "" {
				return nil, fmt.Errorf("YandexART operation is done but returned no image")
			}
			return decodeImage(encoded)
		}

		select {
		case <-pollCtx.Done():
			return nil, fmt.Errorf("YandexART timed out after %s", c.ArtTimeout)
		case <-time.After(c.PollInterval):
		}
	}
}

func (c *Client) operation(ctx context.Context, id string) (operationResponse, error) {
	endpoint := strings.ReplaceAll(c.OperationEndpoint, "{operation_id}", url.PathEscape(id))
	body, err := c.request(ctx, http.MethodGet, endpoint, nil, "")
	if err != nil {
		return operationResponse{}, err
	}
	var response operationResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return operationResponse{}, fmt.Errorf("decode Yandex operation: %w", err)
	}
	return response, nil
}

func (c *Client) postJSON(ctx context.Context, endpoint string, payload any) ([]byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	return c.request(ctx, http.MethodPost, endpoint, bytes.NewReader(data), "application/json")
}

func (c *Client) request(ctx context.Context, method, endpoint string, body io.Reader, contentType string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Api-Key "+c.APIKey)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, endpoint, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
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

type artRequest struct {
	ModelURI          string               `json:"modelUri"`
	GenerationOptions artGenerationOptions `json:"generationOptions"`
	Messages          []artMessage         `json:"messages"`
}

type artGenerationOptions struct {
	AspectRatio aspectRatio `json:"aspectRatio"`
}

type aspectRatio struct {
	WidthRatio  int `json:"widthRatio"`
	HeightRatio int `json:"heightRatio"`
}

type artMessage struct {
	Weight float64 `json:"weight"`
	Text   string  `json:"text"`
}

type operationResponse struct {
	Done     bool             `json:"done"`
	Error    *operationError  `json:"error"`
	Response *operationResult `json:"response"`
}

type operationError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type operationResult struct {
	Image  string   `json:"image"`
	Images []string `json:"images"`
}
