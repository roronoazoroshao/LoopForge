package locale

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestLanguage(t *testing.T) {
	tests := []struct {
		name, accept, preference, override string
		want                               Language
	}{
		{name: "international browser", accept: "en-US,en;q=0.9", want: English},
		{name: "other browser language", accept: "fr-CA,fr;q=0.9,zh;q=0.5", want: English},
		{name: "Chinese browser", accept: "en;q=0.5,zh-TW;q=0.9", want: Chinese},
		{name: "saved preference", accept: "zh-CN", preference: "en", want: English},
		{name: "API override", accept: "en-US", preference: "en", override: "zh", want: Chinese},
		{name: "Vietnamese browser", accept: "vi-VN,vi;q=0.9,en;q=0.6", want: Vietnamese},
		{name: "Vietnamese saved preference", accept: "en-US", preference: "vi", want: Vietnamese},
		{name: "Vietnamese API override", accept: "zh-CN", preference: "en", override: "vi", want: Vietnamese},
		{name: "legacy integration defaults Vietnamese", want: Vietnamese},
		{name: "fetch without a language preference", accept: "*", want: Vietnamese},
		{name: "wildcard before explicit English", accept: "*,en-US;q=0.8", want: English},
		{name: "wildcard before explicit Chinese", accept: "*,zh-TW;q=0.8", want: Chinese},
		{name: "unspecified language", accept: "und", want: Vietnamese},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil)
			req.Header.Set("Accept-Language", tt.accept)
			req.Header.Set("X-LoopForge-Language", tt.override)
			if tt.preference != "" {
				req.AddCookie(&http.Cookie{Name: Cookie, Value: tt.preference})
			}
			if got := Request(req); got != tt.want {
				t.Fatalf("locale = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestVietnameseTextFallbackAndExplicitTranslation(t *testing.T) {
	if got := Vietnamese.Text("正在调用模型", "Calling the model", "Đang gọi mô hình"); got != "Đang gọi mô hình" {
		t.Fatalf("explicit VI text = %q", got)
	}
	if got := Vietnamese.Text("正在调用模型", "Calling the model"); got != "Calling the model" {
		t.Fatalf("untranslated VI text should safely fall back to English, got %q", got)
	}
	if got := Chinese.Text("中文", "English", "Tiếng Việt"); got != "中文" {
		t.Fatalf("Chinese content changed unexpectedly: %q", got)
	}
	if got := English.Text("中文", "English", "Tiếng Việt"); got != "English" {
		t.Fatalf("English content changed unexpectedly: %q", got)
	}
}

func TestVietnameseMessageKeepsUserDataAndUsesKnownCopy(t *testing.T) {
	if got := Vietnamese.Message("下载诊断"); got != "Download diagnostics" {
		t.Fatalf("known message should use safe English fallback, got %q", got)
	}
	if got := Vietnamese.Message("Tên dự án do người dùng nhập"); got != "Tên dự án do người dùng nhập" {
		t.Fatalf("user content was modified: %q", got)
	}
}

func TestInternalRequestsCarryLocaleWithoutBrowserHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/assistant/chat", nil)
	req = req.WithContext(WithContext(req.Context(), English))
	if got := Request(req); got != English {
		t.Fatalf("locale = %q, want English", got)
	}
	req.Header.Set("Accept-Language", "*")
	if got := Request(req); got != English {
		t.Fatalf("locale with wildcard = %q, want English", got)
	}
}
