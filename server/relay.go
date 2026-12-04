package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"
)

const (
	bodyLimit  = 16 * 1024
	rateWindow = time.Minute
)

type relay struct {
	allowedOrigins []string
	limiter        rateLimiter
	telegramURL    string
	chatID         string
	client         *http.Client
}

func (h *relay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	switch {
	case len(h.allowedOrigins) == 0 || slices.Contains(h.allowedOrigins, "*"):
		origin = "*"
	case !slices.Contains(h.allowedOrigins, origin):
		origin = h.allowedOrigins[0]
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.Header().Set("Vary", "Origin")

	switch {
	case r.Method == http.MethodOptions:
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && r.URL.EscapedPath() == "/health":
		writeJSON(w, http.StatusOK, "")
	case r.Method == http.MethodPost && r.URL.EscapedPath() == "/api/contact":
		h.contact(w, r)
	default:
		writeJSON(w, http.StatusNotFound, "not_found")
	}
}

func (h *relay) contact(w http.ResponseWriter, r *http.Request) {
	if h.limiter.blocked(clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, "rate_limited")
		return
	}

	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, bodyLimit))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	var input any
	if len(raw) != 0 && json.Unmarshal(raw, &input) != nil {
		writeJSON(w, http.StatusBadRequest, "invalid_json")
		return
	}
	fields, _ := input.(map[string]any)
	message, _ := fields["message"].(string)
	contact, _ := fields["contact"].(string)
	message = truncateUTF16(trimFormField(message), 4000)
	contact = truncateUTF16(trimFormField(contact), 200)
	if message == "" {
		writeJSON(w, http.StatusBadRequest, "message_required")
		return
	}

	if err := h.sendToTelegram(r.Context(), telegramText(message, contact)); err != nil {
		log.Printf("Failed to relay message to Telegram: %v", err)
		writeJSON(w, http.StatusBadGateway, "relay_failed")
		return
	}
	writeJSON(w, http.StatusOK, "")
}

func trimFormField(value string) string {
	// JavaScript's String.trim() removes the BOM and preserves NEXT LINE.
	return strings.TrimFunc(value, func(r rune) bool {
		return r == '\uFEFF' || (r != '\u0085' && unicode.IsSpace(r))
	})
}

func writeJSON(w http.ResponseWriter, status int, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		OK    bool   `json:"ok"`
		Error string `json:"error,omitempty"`
	}{OK: reason == "", Error: reason})
}

func clientIP(r *http.Request) string {
	address, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	if net.ParseIP(address).IsLoopback() {
		// nginx appends the verified peer to any forwarded addresses it received.
		forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
		forwarded = strings.TrimSpace(forwarded[strings.LastIndexByte(forwarded, ',')+1:])
		if ip := net.ParseIP(forwarded); ip != nil {
			return ip.String()
		}
	}
	return address
}

type rateLimiter struct {
	mu        sync.Mutex
	max       int
	hits      map[string][]time.Time
	lastSweep time.Time
}

func (l *rateLimiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-rateWindow)
	if now.Sub(l.lastSweep) >= rateWindow {
		for address, hits := range l.hits {
			if !hits[len(hits)-1].After(cutoff) {
				delete(l.hits, address)
			}
		}
		l.lastSweep = now
	}
	recent := l.hits[ip]
	for len(recent) > 0 && !recent[0].After(cutoff) {
		recent = recent[1:]
	}
	if len(recent) >= l.max {
		return true
	}
	l.hits[ip] = append(recent, now)
	return false
}

var escapeTelegramHTML = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func telegramText(message, contact string) string {
	if contact == "" {
		return escapeTelegramHTML.Replace(message)
	}
	// The message limit applies to visible text after Telegram parses the tags and entities.
	const headerLength = len("From: ") + len("\n\n")
	message = truncateUTF16(message, 4096-headerLength-len(utf16.Encode([]rune(contact))))
	return "<b>From:</b> " + escapeTelegramHTML.Replace(contact) + "\n\n" + escapeTelegramHTML.Replace(message)
}

func truncateUTF16(text string, limit int) string {
	for offset, character := range text {
		limit -= utf16.RuneLen(character)
		if limit < 0 {
			return text[:offset]
		}
	}
	return text
}

func (h *relay) sendToTelegram(ctx context.Context, text string) error {
	body, err := json.Marshal(struct {
		ChatID                string `json:"chat_id"`
		Text                  string `json:"text"`
		ParseMode             string `json:"parse_mode"`
		DisableWebPagePreview bool   `json:"disable_web_page_preview"`
	}{ChatID: h.chatID, Text: text, ParseMode: "HTML", DisableWebPagePreview: true})
	if err != nil {
		return fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.telegramURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("invalid Telegram endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := h.client.Do(req)
	if err != nil {
		// HTTP client errors include the URL, which contains the bot token.
		return fmt.Errorf("Telegram request failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Telegram returned HTTP %d", res.StatusCode)
	}
	var response struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64*1024)).Decode(&response); err != nil || !response.OK {
		return fmt.Errorf("Telegram did not confirm delivery")
	}
	return nil
}
