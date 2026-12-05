package bridge

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
)

var videoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

const extensionOrigin = "chrome-extension://gpahomcaiienihogdehmhogapcheadha"

type postRequest struct {
	VideoID     string `json:"videoId"`
	CommentText string `json:"commentText"`
	GIFQuery    string `json:"gifQuery"`
}

type postResponse struct {
	Status  string `json:"status"`
	Account string `json:"account,omitempty"`
	Message string `json:"message,omitempty"`
}

type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

type videoRequest struct {
	VideoID string `json:"videoId"`
}

type pickerSessionRequest struct {
	SessionID string `json:"sessionId"`
}

type pickerSearchRequest struct {
	SessionID string `json:"sessionId"`
	Query     string `json:"query"`
}

type pickerTapRequest struct {
	SessionID string `json:"sessionId"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
}

type pickerPostRequest struct {
	SessionID   string `json:"sessionId"`
	CommentText string `json:"commentText"`
}

func NewHTTPHandler(apiKey string, controller *Controller) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"message": "YouTube GIF bridge is running",
		})
	})
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("POST /api/v1/post", requireAPIKey(apiKey, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request postRequest
		if !decodeRequest(w, r, &request) {
			return
		}
		request.GIFQuery = strings.TrimSpace(request.GIFQuery)
		if !validVideoID(request.VideoID) {
			writeError(w, http.StatusBadRequest, "videoId must be an 11-character YouTube video ID")
			return
		}
		if request.GIFQuery == "" || len(request.GIFQuery) > 200 {
			writeError(w, http.StatusBadRequest, "gifQuery must contain 1 to 200 characters")
			return
		}
		if len(request.CommentText) > 2000 {
			writeError(w, http.StatusBadRequest, "commentText must be at most 2000 characters")
			return
		}
		if err := controller.Post(r.Context(), request); err != nil {
			writeControllerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, postResponse{Status: "posted"})
	})))
	mux.Handle("POST /api/v1/picker/start", requireAPIKey(apiKey, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request videoRequest
		if !decodeRequest(w, r, &request) {
			return
		}
		if !validVideoID(request.VideoID) {
			writeError(w, http.StatusBadRequest, "videoId must be an 11-character YouTube video ID")
			return
		}
		snapshot, err := controller.StartPicker(r.Context(), request.VideoID)
		if err != nil {
			writeControllerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, snapshot)
	})))
	mux.Handle("POST /api/v1/picker/refresh", requireAPIKey(apiKey, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request pickerSessionRequest
		if !decodeRequest(w, r, &request) {
			return
		}
		snapshot, err := controller.RefreshPicker(r.Context(), request.SessionID)
		if err != nil {
			writeControllerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, snapshot)
	})))
	mux.Handle("POST /api/v1/picker/search", requireAPIKey(apiKey, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request pickerSearchRequest
		if !decodeRequest(w, r, &request) {
			return
		}
		request.Query = strings.TrimSpace(request.Query)
		if request.Query == "" || len(request.Query) > 200 {
			writeError(w, http.StatusBadRequest, "query must contain 1 to 200 characters")
			return
		}
		snapshot, err := controller.SearchPicker(r.Context(), request.SessionID, request.Query)
		if err != nil {
			writeControllerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, snapshot)
	})))
	mux.Handle("POST /api/v1/picker/tap", requireAPIKey(apiKey, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request pickerTapRequest
		if !decodeRequest(w, r, &request) {
			return
		}
		snapshot, err := controller.TapPicker(r.Context(), request.SessionID, request.X, request.Y)
		if err != nil {
			writeControllerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, snapshot)
	})))
	mux.Handle("POST /api/v1/picker/scroll", requireAPIKey(apiKey, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request pickerSessionRequest
		if !decodeRequest(w, r, &request) {
			return
		}
		snapshot, err := controller.ScrollPicker(r.Context(), request.SessionID)
		if err != nil {
			writeControllerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, snapshot)
	})))
	mux.Handle("POST /api/v1/picker/post", requireAPIKey(apiKey, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request pickerPostRequest
		if !decodeRequest(w, r, &request) {
			return
		}
		if len(request.CommentText) > 2000 {
			writeError(w, http.StatusBadRequest, "commentText must be at most 2000 characters")
			return
		}
		if err := controller.PostPicker(r.Context(), request.SessionID, request.CommentText); err != nil {
			writeControllerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, postResponse{Status: "posted"})
	})))
	mux.Handle("POST /api/v1/picker/cancel", requireAPIKey(apiKey, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request pickerSessionRequest
		if !decodeRequest(w, r, &request) {
			return
		}
		if err := controller.CancelPicker(r.Context(), request.SessionID); err != nil {
			writeControllerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
	})))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if origin != extensionOrigin {
				writeError(w, http.StatusForbidden, "request origin is not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key")
		}
		if r.Method == http.MethodOptions {
			if origin != extensionOrigin {
				writeError(w, http.StatusForbidden, "request origin is not allowed")
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func requireAPIKey(apiKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") == extensionOrigin {
			next.ServeHTTP(w, r)
			return
		}
		if apiKey == "" {
			writeError(w, http.StatusForbidden, "request must come from the YouTube GIF extension")
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-API-Key")), []byte(apiKey)) != 1 {
			writeError(w, http.StatusUnauthorized, "invalid API key")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func decodeRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return false
	}
	return true
}

func writeControllerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNoGIFAccess):
		writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error(), Code: "no_gif_access"})
	case errors.Is(err, ErrPickerInProgress):
		writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error(), Code: "picker_in_progress"})
	case errors.Is(err, ErrPickerExpired):
		writeJSON(w, http.StatusGone, errorResponse{Error: err.Error(), Code: "picker_expired"})
	case errors.Is(err, ErrGIFNotSelected):
		writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error(), Code: "gif_not_selected"})
	default:
		writeError(w, http.StatusBadGateway, err.Error())
	}
}

func validVideoID(videoID string) bool {
	return videoIDPattern.MatchString(videoID)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write HTTP response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}
