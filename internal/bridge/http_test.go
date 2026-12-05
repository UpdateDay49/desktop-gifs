package bridge

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPHandlerHealthAuthValidationAndCORS(t *testing.T) {
	const key = "test-api-key-with-at-least-24-chars"
	handler := NewHTTPHandler(key, NewController(Config{}, nil))

	t.Run("root status route", func(t *testing.T) {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
		if response.Code != http.StatusOK ||
			!strings.Contains(response.Body.String(), `"message":"YouTube GIF bridge is running"`) {
			t.Fatalf("root response = %d %q", response.Code, response.Body.String())
		}
	})

	t.Run("unknown paths remain not found", func(t *testing.T) {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/unknown", nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("unknown path status = %d, want 404", response.Code)
		}
	})

	t.Run("health", func(t *testing.T) {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"ok"`) {
			t.Fatalf("health response = %d %q", response.Code, response.Body.String())
		}
	})

	t.Run("auth required", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/post", strings.NewReader(`{}`))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", response.Code)
		}
	})

	t.Run("validate video before automation", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/post",
			strings.NewReader(`{"videoId":"short","gifQuery":"cats","commentText":""}`))
		request.Header.Set("X-API-Key", key)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "videoId") {
			t.Fatalf("validation response = %d %q", response.Code, response.Body.String())
		}
	})

	t.Run("reject website origin", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		request.Header.Set("Origin", "https://attacker.example")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", response.Code)
		}
	})

	t.Run("allow extension preflight", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodOptions, "/api/v1/post", nil)
		request.Header.Set("Origin", extensionOrigin)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", response.Code)
		}
		if got := response.Header().Get("Access-Control-Allow-Origin"); got != extensionOrigin {
			t.Fatalf("allow-origin = %q", got)
		}
	})

	t.Run("reject other extension origins", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		request.Header.Set("Origin", "chrome-extension://anotherextensionid")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", response.Code)
		}
	})

	t.Run("default config only accepts extension requests", func(t *testing.T) {
		defaultHandler := NewHTTPHandler("", NewController(Config{}, nil))

		request := httptest.NewRequest(http.MethodPost, "/api/v1/picker/start",
			strings.NewReader(`{"videoId":"invalid"}`))
		response := httptest.NewRecorder()
		defaultHandler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Fatalf("request without extension origin: status = %d, want 403", response.Code)
		}

		request = httptest.NewRequest(http.MethodPost, "/api/v1/picker/start",
			strings.NewReader(`{"videoId":"invalid"}`))
		request.Header.Set("Origin", extensionOrigin)
		response = httptest.NewRecorder()
		defaultHandler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "videoId") {
			t.Fatalf("extension request validation = %d %q", response.Code, response.Body.String())
		}
	})

	t.Run("extension works when optional CLI API key is configured", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/picker/start",
			strings.NewReader(`{"videoId":"invalid"}`))
		request.Header.Set("Origin", extensionOrigin)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "videoId") {
			t.Fatalf("extension request validation = %d %q", response.Code, response.Body.String())
		}
	})

	t.Run("picker routes require API key", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/picker/start",
			strings.NewReader(`{"videoId":"dQw4w9WgXcQ"}`))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", response.Code)
		}
	})

	t.Run("picker validates video before connecting ADB", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/picker/start",
			strings.NewReader(`{"videoId":"invalid"}`))
		request.Header.Set("X-API-Key", key)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "videoId") {
			t.Fatalf("validation response = %d %q", response.Code, response.Body.String())
		}
	})

	t.Run("picker expired session is explicit", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/picker/refresh",
			strings.NewReader(`{"sessionId":"missing"}`))
		request.Header.Set("X-API-Key", key)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusGone || !strings.Contains(response.Body.String(), `"code":"picker_expired"`) {
			t.Fatalf("expired session response = %d %q", response.Code, response.Body.String())
		}
	})

	t.Run("search rejects empty query", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/picker/search",
			strings.NewReader(`{"sessionId":"missing","query":" "}`))
		request.Header.Set("X-API-Key", key)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "query") {
			t.Fatalf("search validation response = %d %q", response.Code, response.Body.String())
		}
	})

	t.Run("all session actions reject unknown session", func(t *testing.T) {
		requests := []struct {
			path string
			body string
		}{
			{path: "/api/v1/picker/tap", body: `{"sessionId":"missing","x":10,"y":10}`},
			{path: "/api/v1/picker/scroll", body: `{"sessionId":"missing"}`},
			{path: "/api/v1/picker/post", body: `{"sessionId":"missing","commentText":""}`},
			{path: "/api/v1/picker/cancel", body: `{"sessionId":"missing"}`},
		}
		for _, test := range requests {
			request := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body))
			request.Header.Set("X-API-Key", key)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusGone {
				t.Errorf("%s status = %d, want 410 (%s)", test.path, response.Code, response.Body.String())
			}
		}
	})
}
