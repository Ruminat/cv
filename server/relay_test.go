package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"
)

func newTestRelay() *relay {
	return &relay{
		allowedOrigins: []string{"https://first.example", "https://second.example"},
		limiter:        rateLimiter{max: 5, hits: make(map[string][]time.Time)},
	}
}

func TestContactRoutes(t *testing.T) {
	handler := newTestRelay()
	cases := []struct {
		method, path, body, origin string
		status                     int
		allowed, reason            string
	}{
		{"GET", "/health?probe=1", "", "", 200, "https://first.example", ""},
		{"OPTIONS", "/api/contact", "", "https://second.example", 204, "https://second.example", ""},
		{"GET", "/api/contact", "", "https://other.example", 404, "https://first.example", "not_found"},
		{"POST", "/api/contact", `{"message":" "`, "", 400, "https://first.example", "invalid_json"},
		{"POST", "/api/contact", "", "", 400, "https://first.example", "message_required"},
		{"POST", "/api/contact", `{"message":42}`, "", 400, "https://first.example", "message_required"},
		{"POST", "/api/contact", `{"message":"\ufeff"}`, "", 400, "https://first.example", "message_required"},
		{"POST", "/api/contact", `{"message":"` + strings.Repeat("a", bodyLimit) + `"}`, "", 413, "https://first.example", "payload_too_large"},
	}
	for _, tc := range cases {
		request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		request.Header.Set("Origin", tc.origin)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != tc.status || response.Header().Get("Access-Control-Allow-Origin") != tc.allowed {
			t.Fatalf("%s %s: got status %d and CORS %q", tc.method, tc.path, response.Code, response.Header().Get("Access-Control-Allow-Origin"))
		}
		if response.Code == 204 {
			if response.Body.Len() != 0 {
				t.Fatal("OPTIONS response has a body")
			}
			continue
		}
		var payload struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || payload.Error != tc.reason || payload.OK != (tc.status == 200) {
			t.Fatalf("%s %s: unexpected response body %q", tc.method, tc.path, response.Body.String())
		}
	}
}

func TestContactForwardsToTelegram(t *testing.T) {
	requests := make(chan map[string]any, 2)
	var upstreamCode atomic.Int32
	upstreamCode.Store(http.StatusOK)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/botfixture/sendMessage" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected Telegram request: %s %s", r.Method, r.URL.Path)
		}
		var requestBody map[string]any
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Error(err)
		}
		requests <- requestBody
		w.WriteHeader(int(upstreamCode.Load()))
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer upstream.Close()
	handler := newTestRelay()
	handler.telegramURL = upstream.URL + "/botfixture/sendMessage"
	handler.chatID = "-1234"
	handler.client = upstream.Client()

	post := func(body string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("POST", "/api/contact", strings.NewReader(body)))
		return response
	}
	if response := post(`{"message":" <Hello> & see you ","contact":" <CV> "}`); response.Code != 200 {
		t.Fatalf("contact POST: unexpected status %d: %s", response.Code, response.Body)
	}
	requestBody := <-requests
	if requestBody["chat_id"] != "-1234" || requestBody["text"] != "<b>From:</b> &lt;CV&gt;\n\n&lt;Hello&gt; &amp; see you" ||
		requestBody["parse_mode"] != "HTML" || requestBody["disable_web_page_preview"] != true {
		t.Fatalf("unexpected Telegram payload: %v", requestBody)
	}
	if response := post(`{"message":"\ufeff \u0085 \ufeff","contact":"\ufeff \u0085 \ufeff"}`); response.Code != 200 {
		t.Fatalf("Unicode whitespace: unexpected status %d: %s", response.Code, response.Body)
	}
	if text := (<-requests)["text"]; text != "<b>From:</b> \u0085\n\n\u0085" {
		t.Fatalf("Unicode whitespace: unexpected Telegram text %q", text)
	}
	upstreamCode.Store(http.StatusServiceUnavailable)
	if response := post(`{"message":"hello"}`); response.Code != 502 || !strings.Contains(response.Body.String(), "relay_failed") {
		t.Fatalf("upstream failure: unexpected status %d and response %q", response.Code, response.Body)
	}
}

func TestRateLimitUsesNginxPeerAndExpires(t *testing.T) {
	handler := newTestRelay()
	spam := func(claimedIP, actualIP string) int {
		request := httptest.NewRequest("POST", "/api/contact", nil)
		request.RemoteAddr = "127.0.0.1:30872"
		request.Header.Set("X-Forwarded-For", claimedIP+", "+actualIP)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	for i := 0; i < handler.limiter.max; i++ {
		if status := spam("198.51.100.40", "192.0.2.1"); status != 400 {
			t.Fatalf("submission %d: unexpected status %d", i, status)
		}
	}
	if status := spam("198.51.100.41", "192.0.2.1"); status != 429 {
		t.Fatalf("spoofed prefix bypassed rate limit: %d", status)
	}
	if status := spam("198.51.100.40", "192.0.2.2"); status != 400 {
		t.Fatalf("independent peer blocked: %d", status)
	}
	for i := range handler.limiter.hits["192.0.2.1"] {
		handler.limiter.hits["192.0.2.1"][i] = time.Now().Add(-rateWindow)
	}
	if status := spam("198.51.100.41", "192.0.2.1"); status != 400 {
		t.Fatalf("expired requests counted against rate limit: %d", status)
	}
}

func TestTelegramTextDoesNotSplitEmojiOrEntities(t *testing.T) {
	if value := truncateUTF16("a🙂b", 2); value != "a" {
		t.Fatalf("partial emoji: %q", value)
	}
	msg := strings.Repeat("<&", 2000)
	contact := strings.Repeat(">", 200)
	text := telegramText(msg, contact)
	text = strings.NewReplacer("<b>", "", "</b>", "", "&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(text)
	if len(utf16.Encode([]rune(text))) != 4096 || !strings.HasPrefix(text, "From: "+contact+"\n\n") {
		t.Fatal("message was clipped inside a tag or entity")
	}
}
