// Package i18n discovers language packs from JSON files. English source text is
// the fallback for missing translations, so incomplete packs remain usable.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
)

//go:embed locales/*.json
var embedded embed.FS

type Locale struct{ Code, Name, Direction string }
type pack struct {
	Name      string            `json:"name"`
	Direction string            `json:"direction"`
	Messages  map[string]string `json:"messages"`
}
type catalog map[string]pack

var codePattern = regexp.MustCompile(`^[a-z]{2,3}(?:-[A-Za-z0-9]{2,8})*$`)
var active atomic.Pointer[catalog]

func init() {
	sub, err := fs.Sub(embedded, "locales")
	if err != nil {
		panic(err)
	}
	values, err := readPacks(sub)
	if err != nil {
		panic(err)
	}
	active.Store(&values)
}

func readPacks(source fs.FS) (catalog, error) {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, err
	}
	values := catalog{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		code := strings.TrimSuffix(entry.Name(), ".json")
		if !codePattern.MatchString(code) || len(code) > 35 {
			return nil, fmt.Errorf("invalid locale code: %s", code)
		}
		data, err := fs.ReadFile(source, entry.Name())
		if err != nil {
			return nil, err
		}
		p, err := decodePack(code, data)
		if err != nil {
			return nil, err
		}
		values[code] = p
	}
	return values, nil
}

// LoadDirectory adds or overrides packs at startup, without recompiling the app.
// Call it before serving requests. Built-in packs are retained as fallbacks.
func LoadDirectory(dir string) error {
	values, err := readPacks(os.DirFS(dir))
	if err != nil {
		return err
	}
	merged := catalog{}
	maps.Copy(merged, *active.Load())
	maps.Copy(merged, values)
	active.Store(&merged)
	return nil
}
func Supported(code string) bool { _, ok := (*active.Load())[code]; return ok }
func Locales() []Locale {
	var out []Locale
	for code, p := range *active.Load() {
		out = append(out, Locale{code, p.Name, p.Direction})
	}
	sort.Slice(
		out, func(i, j int) bool {
			if out[i].Code == "en" {
				return true
			}
			if out[j].Code == "en" {
				return false
			}
			return out[i].Code < out[j].Code
		},
	)
	return out
}
func Language(code string) Locale {
	p, ok := (*active.Load())[code]
	if !ok {
		code = "en"
		p = (*active.Load())[code]
	}
	return Locale{code, p.Name, p.Direction}
}
func normalize(key string) string { return strings.Join(strings.Fields(html.UnescapeString(key)), " ") }

var patterns = []struct {
	pattern        *regexp.Regexp
	key, parameter string
}{
	{regexp.MustCompile(`^Use at most ([0-9]+) characters\.$`), "Use at most {max} characters.", "max"},
	{regexp.MustCompile(`^Enter a whole number of at least ([0-9]+)\.$`), "Enter a number of at least {min}.", "min"},
	{regexp.MustCompile(`^([0-9]+) balances need attention$`), "{count} balances need attention", "count"},
	{regexp.MustCompile(`^Order #([0-9]+)$`), "Order #{id}", "id"},
}

func Translate(locale, key string) string {
	key = normalize(key)
	values := *active.Load()
	p, ok := values[locale]
	if !ok {
		p = values["en"]
	}
	if value, ok := p.Messages[key]; ok {
		return value
	}
	for _, pattern := range patterns {
		if match := pattern.pattern.FindStringSubmatch(key); match != nil {
			value := p.Messages[pattern.key]
			if value == "" {
				return key
			}
			return strings.ReplaceAll(value, "{"+pattern.parameter+"}", match[1])
		}
	}
	if value, ok := values["en"].Messages[key]; ok {
		return value
	}
	return key
}

func decodePack(code string, data []byte) (pack, error) {
	var err error
	var p pack
	if err = json.Unmarshal(data, &p); err != nil {
		return pack{}, fmt.Errorf("locale %s: %w", code, err)
	}
	if strings.TrimSpace(p.Name) == "" {
		return pack{}, fmt.Errorf("locale %s needs a native name", code)
	}
	if p.Direction == "" {
		p.Direction = "ltr"
	}
	if p.Direction != "ltr" && p.Direction != "rtl" {
		return pack{}, fmt.Errorf("invalid direction for locale %s", code)
	}
	normalized := map[string]string{}
	for key, value := range p.Messages {
		if value != "" {
			normalized[normalize(key)] = value
		}
	}
	p.Messages = normalized
	return p, nil
}
