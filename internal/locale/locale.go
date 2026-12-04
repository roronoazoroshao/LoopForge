package locale

import (
	"context"
	"net/http"
	"strings"
	"unicode"

	"golang.org/x/text/language"
)

// Language is the platform language, independent of the language of stored content.
type Language string

const (
	English    Language = "en"
	Chinese    Language = "zh"
	Vietnamese Language = "vi"
	Cookie              = "loopforge_lang"
)

type languageKey struct{}

// Request uses a browser's explicit preference before its negotiated language.
// The web app sends its default Vietnamese cookie; bare legacy integrations retain Chinese.
func Request(r *http.Request) Language {
	isSupported := func(lang Language) bool { return lang == Vietnamese || lang == English || lang == Chinese }
	if explicit := Language(r.Header.Get("X-LoopForge-Language")); isSupported(explicit) {
		return explicit
	}
	if cookie, err := r.Cookie(Cookie); err == nil {
		if explicit := Language(cookie.Value); isSupported(explicit) {
			return explicit
		}
	}
	tags, _, err := language.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
	if err != nil {
		return FromContext(r.Context())
	}
	for _, tag := range tags {
		base, _, _ := tag.Raw()
		switch base.String() {
		case "mul", "und": // Wildcards and unspecified languages carry no preference.
			continue
		case "vi":
			return Vietnamese
		case "zh":
			return Chinese
		default:
			return English
		}
	}
	return FromContext(r.Context())
}

func WithContext(ctx context.Context, lang Language) context.Context {
	return context.WithValue(ctx, languageKey{}, lang)
}

func FromContext(ctx context.Context) Language {
	switch lang, _ := ctx.Value(languageKey{}).(Language); lang {
	case English:
		return English
	case Vietnamese:
		return Vietnamese
	default:
		return Chinese
	}
}

// Text selects localized platform copy. English is the safe fallback for new
// translations not yet available in Vietnamese, rather than leaking Chinese
// strings into Vietnamese UI. Data and technical identifiers are not rewritten.
func (l Language) Text(zh, en string, vi ...string) string {
	if l == Vietnamese {
		if len(vi) > 0 && vi[0] != "" {
			return vi[0]
		}
		return en
	}
	if l == English {
		return en
	}
	return zh
}

// ForMessage is used for integrations such as chat bots which have no browser.
func ForMessage(text string) Language {
	if strings.TrimSpace(text) == "" || ContainsHan(text) {
		return Chinese
	}
	return English
}

func ContainsHan(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}
