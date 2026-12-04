package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"github.com/gin-gonic/gin"
)

func TestVietnameseRequestLanguageAndStructuredError(t *testing.T) {
	r := gin.New()
	r.Use(requestLanguage())
	r.GET("/api/vi-test", func(c *gin.Context) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问项目", "code": "project_forbidden"})
	})
	for _, preference := range []struct{ name, header, accept string }{
		{"explicit", "vi", ""},
		{"browser", "", "vi-VN,vi;q=0.9,en;q=0.8"},
	} {
		t.Run(preference.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/vi-test", nil)
			req.Header.Set("X-LoopForge-Language", preference.header)
			req.Header.Set("Accept-Language", preference.accept)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("status = %d", w.Code)
			}
			if got := w.Header().Get("Content-Language"); got != "vi-VN" {
				t.Fatalf("Content-Language = %q, want vi-VN", got)
			}
			var result struct {
				Error string `json:"error"`
				Code  string `json:"code"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Code != "project_forbidden" || !strings.Contains(result.Error, "quyền") || locale.ContainsHan(result.Error) {
				t.Fatalf("Vietnamese error or structured code was lost: %+v", result)
			}
		})
	}
}

// A programmatic API integration with no locale headers must keep the legacy
// Chinese response, while the browser opts into Vietnamese with its cookie.
func TestLegacyUnspecifiedAPIRequestKeepsChineseCopy(t *testing.T) {
	r := gin.New()
	r.Use(requestLanguage())
	r.GET("/api/legacy-language", func(c *gin.Context) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问项目", "code": "project_forbidden"})
	})
	req := httptest.NewRequest(http.MethodGet, "/api/legacy-language", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden || w.Header().Get("Content-Language") != "zh-CN" {
		t.Fatalf("legacy API response status=%d language=%q", w.Code, w.Header().Get("Content-Language"))
	}
	var result struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Error != "无权访问项目" || result.Code != "project_forbidden" {
		t.Fatalf("legacy Chinese error contract was lost: %+v", result)
	}
}

func TestVietnameseAssistantFailureKeepsDiagnosticCode(t *testing.T) {
	in := domain.AssistantFailure{Code: "CLI_NOT_INSTALLED", Message: "执行器未安装", Suggestion: "请检查执行机器"}
	out := localizeAssistantFailure(locale.Vietnamese, in)
	if out.Code != in.Code || !strings.Contains(out.Message, "chưa được cài") ||
		!strings.Contains(out.Suggestion, "thử lại") || locale.ContainsHan(out.Message+out.Suggestion) {
		t.Fatalf("VI diagnostic = %+v", out)
	}
}
