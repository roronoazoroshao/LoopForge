package httpapi

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"github.com/gin-gonic/gin"
)

func requestLanguage() gin.HandlerFunc {
	return func(c *gin.Context) {
		lang := locale.Request(c.Request)
		c.Request = c.Request.WithContext(locale.WithContext(c.Request.Context(), lang))
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Header("Content-Language", lang.Text("zh-CN", "en", "vi-VN"))
			for _, header := range []string{"Accept-Language", "Cookie", "X-LoopForge-Language"} {
				c.Writer.Header().Add("Vary", header)
			}
			if lang == locale.English || lang == locale.Vietnamese {
				c.Writer = localizedErrorWriter{ResponseWriter: c.Writer, lang: lang}
			}
		}
		c.Next()
	}
}

// Keep JSON error codes and extra fields intact. The middleware never inspects
// successful responses, streamed events, files, or proxy response bodies.
type localizedErrorWriter struct {
	gin.ResponseWriter
	lang locale.Language
}

func (w localizedErrorWriter) Write(p []byte) (int, error) {
	status := w.Status()
	if status < 400 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		return w.ResponseWriter.Write(p)
	}
	var body map[string]json.RawMessage
	var message string
	if json.Unmarshal(p, &body) != nil || json.Unmarshal(body["error"], &message) != nil || !locale.ContainsHan(message) {
		return w.ResponseWriter.Write(p)
	}
	if w.lang == locale.Vietnamese {
		body["error"], _ = json.Marshal(vietnameseErrorMessage(message, status))
	} else {
		body["error"], _ = json.Marshal(englishErrorMessage(message, status))
	}
	out, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	w.Header().Del("Content-Length")
	_, err = w.ResponseWriter.Write(out)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

var missingCredentialMessage = regexp.MustCompile(`^请先在个人配置中配置 (.+?) API Key 后再使用 .+ 模型$`)

func vietnameseErrorMessage(message string, status int) string {
	if message != "" && !locale.ContainsHan(message) {
		return message
	}
	if match := missingCredentialMessage.FindStringSubmatch(message); match != nil {
		return "Hãy cấu hình API Key " + match[1] + " trong Cấu hình cá nhân trước khi dùng mô hình."
	}
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return "Không thể xử lý yêu cầu. Hãy kiểm tra thông tin và thử lại."
	case http.StatusUnauthorized:
		return "Vui lòng đăng nhập để tiếp tục."
	case http.StatusForbidden:
		return "Bạn không có quyền thực hiện thao tác này."
	case http.StatusNotFound:
		return "Không tìm thấy mục được yêu cầu."
	case http.StatusConflict:
		return "Mục hoặc tài nguyên liên quan đã thay đổi. Hãy tải lại rồi thử lại."
	case http.StatusTooManyRequests:
		return "Quá nhiều yêu cầu. Vui lòng thử lại sau."
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return "Dịch vụ cần thiết đang không khả dụng. Vui lòng thử lại sau."
	default:
		return "Không thể hoàn thành thao tác. Hãy thử lại hoặc liên hệ quản trị viên."
	}
}

func englishErrorMessage(message string, status int) string {
	if message != "" && !locale.ContainsHan(message) {
		return message
	}
	if match := missingCredentialMessage.FindStringSubmatch(message); match != nil {
		return "Configure your " + match[1] + " API Key in personal settings to use this model."
	}
	if translated, ok := locale.EnglishMessage(message); ok {
		return translated
	}
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return "The request could not be accepted. Check the form and try again."
	case http.StatusUnauthorized:
		return "Sign in to continue."
	case http.StatusForbidden:
		return "You do not have permission to perform this action."
	case http.StatusNotFound:
		return "The requested item could not be found."
	case http.StatusConflict:
		return "The item or its dependencies have changed. Refresh and try again."
	case http.StatusTooManyRequests:
		return "Too many requests. Try again in a moment."
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return "The required service is unavailable. Try again in a moment."
	default:
		return "The operation could not be completed. Try again or contact your administrator."
	}
}

func localizeAssistantFailure(lang locale.Language, failure domain.AssistantFailure) domain.AssistantFailure {
	if lang == locale.Vietnamese {
		if locale.ContainsHan(failure.Message) {
			if translated := assistantFailureVietnameseMessages[failure.Code]; translated != "" {
				failure.Message = translated
			} else {
				failure.Message = "Trợ lý chưa thể hoàn thành lượt trả lời. Hãy xem báo cáo chẩn đoán để biết thêm chi tiết."
			}
		}
		if locale.ContainsHan(failure.Suggestion) {
			failure.Suggestion = "Kiểm tra các thao tác đã hoàn tất trước khi thử lại. Nếu lỗi còn xảy ra, hãy tải báo cáo chẩn đoán."
		}
		return failure
	}
	if lang != locale.English {
		return failure
	}
	if locale.ContainsHan(failure.Message) {
		if text, ok := locale.EnglishMessage(failure.Message); ok {
			failure.Message = text
		} else if text := assistantFailureEnglishMessages[failure.Code]; text != "" {
			failure.Message = text
		} else {
			failure.Message = "The assistant could not complete this reply. See the diagnostic report for details."
		}
	}
	if locale.ContainsHan(failure.Suggestion) {
		if text, ok := locale.EnglishMessage(failure.Suggestion); ok {
			failure.Suggestion = text
		} else {
			failure.Suggestion = "Check any operations already completed before retrying. Download the diagnostics if the problem persists."
		}
	}
	return failure
}

var assistantFailureVietnameseMessages = map[string]string{
	"CLI_EXIT_NONZERO":                 "CLI đã thoát trước khi hoàn thành câu trả lời.",
	"CLI_NOT_INSTALLED":                "CLI đã chọn chưa được cài trên máy thực thi.",
	"EXECUTION_TIMEOUT":                "Trợ lý đã quá thời gian thực thi.",
	"EXECUTION_CANCELLED":              "Lượt thực thi của trợ lý đã bị dừng.",
	"EXECUTION_LIMIT":                  "Trợ lý đã đạt giới hạn thực thi trước khi hoàn thành.",
	"AUTHENTICATION_FAILED":            "Nhà cung cấp từ chối thông tin xác thực đã cấu hình.",
	"PERMISSION_DENIED":                "Nhà cung cấp từ chối quyền thực hiện thao tác này.",
	"QUOTA_EXCEEDED":                   "Đã vượt hạn mức hoặc số dư của nhà cung cấp.",
	"CONTEXT_LIMIT_EXCEEDED":           "Cuộc trò chuyện vượt quá giới hạn ngữ cảnh của mô hình.",
	"SHARED_SESSION_BUSY":              "Một yêu cầu khác đang chạy trong cuộc trò chuyện dùng chung.",
	"CONVERSATION_STATE_ERROR":         "Trợ lý không thể tải trạng thái cuộc trò chuyện gốc.",
	"WORKSPACE_BOUND_ELSEWHERE":        "Workspace vẫn đang được gắn với một nền tảng khác.",
	"WORKSPACE_REBOUND":                "Workspace đã được gán lại. Hãy gửi lại tin nhắn gần nhất.",
	"EXECUTION_MACHINE_UNAVAILABLE":    "Máy thực thi của cuộc trò chuyện hiện không khả dụng.",
	"EXECUTION_MACHINE_ACCESS_REVOKED": "Tài khoản này không còn quyền dùng máy thực thi.",
}

var assistantFailureEnglishMessages = map[string]string{
	"CLI_EXIT_NONZERO":                 "The CLI exited before completing this reply.",
	"CLI_NOT_INSTALLED":                "The selected CLI is not installed on the execution machine.",
	"EXECUTION_TIMEOUT":                "The assistant timed out.",
	"EXECUTION_CANCELLED":              "The assistant was stopped.",
	"EXECUTION_LIMIT":                  "The assistant reached its execution limit before completing this reply.",
	"AUTHENTICATION_FAILED":            "The provider rejected the configured credentials.",
	"PERMISSION_DENIED":                "The provider denied permission for this operation.",
	"QUOTA_EXCEEDED":                   "The provider quota or balance was exceeded.",
	"CONTEXT_LIMIT_EXCEEDED":           "The conversation is too long for the selected model.",
	"SHARED_SESSION_BUSY":              "Another request is running in this shared conversation.",
	"CONVERSATION_STATE_ERROR":         "The assistant could not load the native conversation state.",
	"WORKSPACE_BOUND_ELSEWHERE":        "The workspace is still bound to another platform instance.",
	"WORKSPACE_REBOUND":                "The workspace was reassigned. Resend your last message.",
	"EXECUTION_MACHINE_UNAVAILABLE":    "The execution machine for this conversation is unavailable.",
	"EXECUTION_MACHINE_ACCESS_REVOKED": "The execution machine is no longer available to this account.",
}
