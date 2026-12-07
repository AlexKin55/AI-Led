package banner

import (
	"image/color"
	"testing"
)

func TestParseHexColor(t *testing.T) {
	tests := []struct {
		in     string
		want   color.RGBA
		wantOK bool
	}{
		{"#00FFFF", color.RGBA{0, 255, 255, 255}, true},
		{"ff2a85", color.RGBA{255, 42, 133, 255}, true},
		{"#0f0", color.RGBA{0, 255, 0, 255}, true},
		{"nope", color.RGBA{}, false},
		{"#12345", color.RGBA{}, false},
	}
	for _, tt := range tests {
		got, ok := ParseHexColor(tt.in)
		if ok != tt.wantOK || got != tt.want {
			t.Fatalf("ParseHexColor(%q) = %#v, %v; want %#v, %v", tt.in, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestParseSpecFromFencedJSON(t *testing.T) {
	settings := testSettings()
	raw := "```json\n" +
		`{"headline":"кофе + круассан","subline":"350 рублей","accent_hex":"not-a-color","art_prompt":""}` +
		"\n```"
	spec, err := ParseSpec(raw, "кофе и круассан за 350 рублей", settings)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Headline != "КОФЕ + КРУАССАН" {
		t.Fatalf("headline = %q", spec.Headline)
	}
	if spec.Subline != "350 РУБЛЕЙ" {
		t.Fatalf("subline = %q", spec.Subline)
	}
	if spec.AccentHex != settings.DefaultAccent {
		t.Fatalf("accent = %q, want %q", spec.AccentHex, settings.DefaultAccent)
	}
	if spec.ArtPrompt != settings.DefaultArtPrompt {
		t.Fatalf("art prompt was not defaulted: %q", spec.ArtPrompt)
	}
}

func TestParseSpecRejectsDarkAccent(t *testing.T) {
	settings := testSettings()
	raw := `{"headline":"ТЕСТ","subline":"ЦЕНА","accent_hex":"#010101","art_prompt":"иконка"}`
	spec, err := ParseSpec(raw, "тест", settings)
	if err != nil {
		t.Fatal(err)
	}
	if spec.AccentHex != settings.DefaultAccent {
		t.Fatalf("dark accent was not replaced: %q", spec.AccentHex)
	}
}

func TestFallbackSpec(t *testing.T) {
	settings := testSettings()
	spec := FallbackSpec("Сделай акцию: кофе и круассан за 350 рублей", settings)
	if spec.Headline != "КОФЕ И КРУАССАН" {
		t.Fatalf("headline = %q", spec.Headline)
	}
	if spec.Subline != "350 РУБЛЕЙ" {
		t.Fatalf("subline = %q", spec.Subline)
	}
	if _, ok := ParseHexColor(spec.AccentHex); !ok {
		t.Fatalf("invalid accent: %q", spec.AccentHex)
	}
}
