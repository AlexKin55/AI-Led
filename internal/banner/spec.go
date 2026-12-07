package banner

import (
	"encoding/json"
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"unicode"
)

// Spec is the structured banner description returned by the LLM.
type Spec struct {
	Headline  string `json:"headline"`
	Subline   string `json:"subline"`
	AccentHex string `json:"accent_hex"`
	ArtPrompt string `json:"art_prompt"`
}

// ParseSpec extracts and validates a Spec from a possibly chatty LLM answer.
func ParseSpec(raw, source string, settings Settings) (Spec, error) {
	payload := extractJSONObject(raw)
	if payload == "" {
		return Spec{}, fmt.Errorf("LLM response does not contain a JSON object: %q", truncate(raw, 400))
	}

	var spec Spec
	if err := json.Unmarshal([]byte(payload), &spec); err != nil {
		return Spec{}, fmt.Errorf("parse LLM JSON: %w (payload: %s)", err, truncate(payload, 400))
	}

	fallback := FallbackSpec(source, settings)
	spec.Headline = normalizeLine(spec.Headline)
	spec.Subline = normalizeLine(spec.Subline)
	spec.ArtPrompt = strings.TrimSpace(spec.ArtPrompt)

	if spec.Headline == "" {
		spec.Headline = fallback.Headline
	}
	if spec.Subline == "" {
		spec.Subline = fallback.Subline
	}
	if spec.ArtPrompt == "" {
		spec.ArtPrompt = settings.DefaultArtPrompt
	}
	accent, ok := ParseHexColor(spec.AccentHex)
	if !ok || maxChannel(accent.R, accent.G, accent.B) < settings.MinAccentBrightness {
		spec.AccentHex = settings.DefaultAccent
	}
	spec.AccentHex = strings.ToUpper(spec.AccentHex)
	if !strings.HasPrefix(spec.AccentHex, "#") {
		spec.AccentHex = "#" + spec.AccentHex
	}
	if spec.Headline == "" {
		return Spec{}, fmt.Errorf("LLM returned an empty headline")
	}
	return spec, nil
}

// ParseHexColor accepts #RRGGBB, RRGGBB, #RGB and RGB.
func ParseHexColor(value string) (color.RGBA, bool) {
	h := strings.TrimSpace(value)
	h = strings.TrimPrefix(h, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return color.RGBA{}, false
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return color.RGBA{}, false
	}
	return color.RGBA{
		R: uint8(n >> 16),
		G: uint8(n >> 8),
		B: uint8(n),
		A: 255,
	}, true
}

// FallbackSpec builds a deterministic, sensible banner from free text. It is
// used by the offline mode and as a partial fallback when the LLM omits fields.
func FallbackSpec(source string, settings Settings) Spec {
	clean := strings.Join(strings.Fields(source), " ")
	if clean == "" {
		clean = "НЕОНОВАЯ ВИТРИНА"
	}
	words := strings.Fields(clean)
	headlineLimit := settings.Offline.HeadlineWords
	if headlineLimit < 1 {
		headlineLimit = 1
	}
	sublineLimit := settings.Offline.SublineWords
	if sublineLimit < 1 {
		sublineLimit = 1
	}
	skipWords := wordSet(settings.Offline.SkipWords)
	stopWords := wordSet(settings.Offline.StopWords)

	var headlineWords []string
	for _, w := range words {
		w = trimWord(w)
		if w == "" {
			continue
		}
		if len(headlineWords) == 0 && skipWords[strings.ToLower(w)] {
			continue
		}
		headlineWords = append(headlineWords, w)
		if len(headlineWords) == headlineLimit {
			break
		}
	}
	if len(headlineWords) == 0 {
		for _, w := range words {
			w = trimWord(w)
			if w == "" {
				continue
			}
			headlineWords = append(headlineWords, w)
			if len(headlineWords) == headlineLimit {
				break
			}
		}
	}
	if len(headlineWords) == 0 {
		headlineWords = []string{"НЕОНОВАЯ", "ВИТРИНА"}
	}

	var sublineWords []string
	for i, w := range words {
		cleanWord := trimWord(w)
		if cleanWord == "" || !strings.ContainsFunc(cleanWord, unicode.IsDigit) {
			continue
		}
		sublineWords = append(sublineWords, cleanWord)
		for j := i + 1; j < len(words) && len(sublineWords) < sublineLimit; j++ {
			next := trimWord(words[j])
			if next == "" || stopWords[strings.ToLower(next)] {
				continue
			}
			sublineWords = append(sublineWords, next)
		}
		break
	}
	if len(sublineWords) == 0 {
		start := len(words) - sublineLimit
		if start < 0 {
			start = 0
		}
		for _, w := range words[start:] {
			w = trimWord(w)
			if w != "" {
				sublineWords = append(sublineWords, w)
			}
		}
	}
	if len(sublineWords) > sublineLimit {
		sublineWords = sublineWords[:sublineLimit]
	}

	headline := strings.ToUpper(strings.Join(headlineWords, " "))
	subline := strings.ToUpper(strings.Join(sublineWords, " "))
	if subline == headline {
		subline = ""
	}

	palette := settings.Offline.AccentPalette
	if len(palette) == 0 {
		palette = []string{settings.DefaultAccent}
	}
	var hash int
	for _, r := range clean {
		hash += int(r)
	}
	accent := palette[hash%len(palette)]
	if _, ok := ParseHexColor(accent); !ok {
		accent = settings.DefaultAccent
	}

	return Spec{
		Headline:  headline,
		Subline:   subline,
		AccentHex: accent,
		ArtPrompt: settings.DefaultArtPrompt,
	}
}

func normalizeLine(s string) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	return strings.ToUpper(s)
}

func trimWord(s string) string {
	return strings.Trim(s, `,.;:!?()[]{}"'«»—–-`)
}

func wordSet(words []string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, w := range words {
		w = strings.ToLower(strings.TrimSpace(w))
		if w != "" {
			set[w] = true
		}
	}
	return set
}

func extractJSONObject(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```JSON")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start == -1 || end == -1 || end <= start {
		return ""
	}
	return s[start : end+1]
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
