package yandex

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ledgen/internal/config"
)

func TestClientAgainstMockAPI(t *testing.T) {
	var basePNG bytes.Buffer
	if err := png.Encode(&basePNG, solidImage(3, 3)); err != nil {
		t.Fatal(err)
	}
	imageB64 := base64.StdEncoding.EncodeToString(basePNG.Bytes())

	mux := http.NewServeMux()
	mux.HandleFunc("/speech/v1/stt:recognize", func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		if got := r.URL.Query().Get("folderId"); got != "folder" {
			t.Fatalf("folderId = %q", got)
		}
		if got := r.URL.Query().Get("lang"); got != "ru-RU" {
			t.Fatalf("lang = %q", got)
		}
		body := new(bytes.Buffer)
		_, _ = body.ReadFrom(r.Body)
		if body.String() != "audio-bytes" {
			t.Fatalf("audio body = %q", body.String())
		}
		_, _ = w.Write([]byte(`{"result":" кофе и круассан "}`))
	})
	mux.HandleFunc("/foundationModels/v1/completion", func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		var payload completionRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.ModelURI != "gpt://folder/yandexgpt/latest" {
			t.Fatalf("modelUri = %q", payload.ModelURI)
		}
		if payload.CompletionOptions.Temperature != 0.3 {
			t.Fatalf("temperature = %v", payload.CompletionOptions.Temperature)
		}
		_, _ = w.Write([]byte(`{"result":{"alternatives":[{"message":{"text":"` +
			"{\\\"headline\\\":\\\"КОФЕ\\\",\\\"subline\\\":\\\"350 РУБЛЕЙ\\\",\\\"accent_hex\\\":\\\"#FFD700\\\",\\\"art_prompt\\\":\\\"кофе\\\"}" +
			`"}}]}}`))
	})
	mux.HandleFunc("/foundationModels/v1/imageGenerationAsync", func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		var payload artRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.ModelURI != "art://folder/yandex-art/latest" {
			t.Fatalf("modelUri = %q", payload.ModelURI)
		}
		_, _ = w.Write([]byte(`{"id":"op1"}`))
	})
	mux.HandleFunc("/operations/op1", func(w http.ResponseWriter, r *http.Request) {
		requireAuth(t, r)
		_, _ = w.Write([]byte(`{"done":true,"response":{"image":"` + imageB64 + `"}}`))
	})

	server := httptest.NewServer(mux)
	defer server.Close()

	client := New(config.Yandex{
		FolderID:    "folder",
		APIKey:      "secret",
		HTTPTimeout: config.Duration(5 * time.Second),
		STT: config.STT{
			Endpoint: server.URL + "/speech/v1/stt:recognize",
			Language: "ru-RU",
		},
		GPT: config.GPT{
			Endpoint:    server.URL + "/foundationModels/v1/completion",
			Model:       "gpt://{folder_id}/yandexgpt/latest",
			Temperature: 0.3,
			MaxTokens:   "1000",
		},
		ART: config.ART{
			Endpoint:          server.URL + "/foundationModels/v1/imageGenerationAsync",
			Model:             "art://{folder_id}/yandex-art/latest",
			OperationEndpoint: server.URL + "/operations/{operation_id}",
			AspectWidth:       1,
			AspectHeight:      1,
			PollInterval:      config.Duration(time.Millisecond),
			Timeout:           config.Duration(2 * time.Second),
		},
	})
	ctx := context.Background()

	text, err := client.Recognize(ctx, []byte("audio-bytes"), "ru-RU")
	if err != nil {
		t.Fatal(err)
	}
	if text != "кофе и круассан" {
		t.Fatalf("transcription = %q", text)
	}

	completion, err := client.Complete(ctx, "system", "user")
	if err != nil {
		t.Fatal(err)
	}
	if completion == "" {
		t.Fatal("empty completion")
	}

	icon, err := client.GenerateIcon(ctx, "кофе")
	if err != nil {
		t.Fatal(err)
	}
	if icon.Bounds().Dx() != 3 || icon.Bounds().Dy() != 3 {
		t.Fatalf("icon size = %v", icon.Bounds())
	}
}

func requireAuth(t *testing.T, r *http.Request) {
	t.Helper()
	if got := r.Header.Get("Authorization"); got != "Api-Key secret" {
		t.Fatalf("Authorization = %q", got)
	}
}

func solidImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	return img
}
