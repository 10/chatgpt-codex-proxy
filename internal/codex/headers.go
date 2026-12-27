package codex

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"chatgpt-codex-proxy/internal/clientidentity"
	"chatgpt-codex-proxy/internal/turn"
)

const (
	desktopOriginator = "Codex Desktop"
	openAIBeta        = "responses_websockets=2026-02-06"
	codexResidency    = "us"
	chromiumMajor     = 159
	// httpcloak has no chrome-159 preset; Chrome 159 sends the same ClientHello as 158.
	chromiumPreset     = "chrome-158"
	clientHintPlatform = "Windows"
	acceptLanguage     = "en-US,en;q=0.9"
)

type headerOptions struct {
	AccountID      string
	Cookies        map[string]string
	ContentType    string
	TurnState      string
	SessionID      string
	RequestID      string
	Accept         string
	AcceptEncoding string
	IncludeBeta    bool
}

func buildHeaders(token string, opts headerOptions) http.Header {
	headers := make(http.Header)
	headers.Set("Authorization", "Bearer "+token)
	if opts.AccountID != "" {
		headers.Set("ChatGPT-Account-Id", opts.AccountID)
	}
	headers.Set("originator", desktopOriginator)
	headers.Set("x-openai-internal-codex-residency", codexResidency)
	if opts.RequestID != "" {
		headers.Set("x-client-request-id", opts.RequestID)
	}
	if opts.TurnState != "" {
		headers.Set("x-codex-turn-state", opts.TurnState)
	}
	if opts.SessionID != "" {
		headers.Set("session-id", opts.SessionID)
	}
	if opts.IncludeBeta {
		headers.Set("OpenAI-Beta", openAIBeta)
	}
	headers.Set("User-Agent", clientidentity.UserAgent)
	headers.Set("sec-ch-ua", chromiumSecCHUA(chromiumMajor))
	headers.Set("sec-ch-ua-mobile", "?0")
	headers.Set("sec-ch-ua-platform", fmt.Sprintf(`"%s"`, clientHintPlatform))
	if opts.AcceptEncoding != "" {
		headers.Set("Accept-Encoding", opts.AcceptEncoding)
	} else {
		headers.Set("Accept-Encoding", "gzip, deflate, br, zstd")
	}
	headers.Set("Accept-Language", acceptLanguage)
	headers.Set("sec-fetch-site", "same-origin")
	headers.Set("sec-fetch-mode", "cors")
	headers.Set("sec-fetch-dest", "empty")
	if opts.ContentType != "" {
		headers.Set("Content-Type", opts.ContentType)
	}
	if opts.Accept != "" {
		headers.Set("Accept", opts.Accept)
	}
	if len(opts.Cookies) > 0 {
		headers.Set("Cookie", cookieHeader(opts.Cookies))
	}
	return headers
}

// chromiumSecCHUA returns the sec-ch-ua an unbranded Chromium build such as Electron
// sends: its own brand and a GREASE brand, both chosen and ordered by the major
// version (Chromium's components/embedder_support/user_agent_utils.cc).
func chromiumSecCHUA(major int) string {
	const greaseChars = " (:-./);=?_"
	greaseVersions := [...]string{"8", "99", "24"}
	brands := []string{
		fmt.Sprintf(`"Not%cA%cBrand";v="%s"`, greaseChars[major%len(greaseChars)], greaseChars[(major+1)%len(greaseChars)], greaseVersions[major%len(greaseVersions)]),
		fmt.Sprintf(`"Chromium";v="%d"`, major),
	}
	if major%2 == 1 {
		brands[0], brands[1] = brands[1], brands[0]
	}
	return strings.Join(brands, ", ")
}

// Codex serves repeated prefixes from its prompt cache only to requests that
// share a session-id header, which Codex CLI sends once per conversation. The
// conversation's opening, before any model output, keeps that id stable as a
// chat grows, whether or not the client sends a prompt_cache_key. A WebSocket
// warm-up has no input yet, so its prompt_cache_key names the conversation.
// The account is part of the seed so rotated accounts never share an id.
func sessionID(accountID string, req turn.Request) string {
	opening := req.Input
	for index, item := range req.Input {
		if item.Role != "user" && item.Role != "developer" && item.Role != "system" {
			opening = req.Input[:index]
			break
		}
	}
	cacheKey := ""
	if len(opening) == 0 {
		opening = nil
		if cacheKey = strings.TrimSpace(req.PromptCacheKey); cacheKey == "" {
			return ""
		}
	}
	seed, err := json.Marshal(struct {
		Account      string
		Model        string
		Instructions string
		Opening      []turn.InputItem
		CacheKey     string
	}{accountID, req.Model, req.Instructions, opening, cacheKey})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(seed)
	sum[6] = sum[6]&0x0f | 0x40
	sum[8] = sum[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func cookieHeader(cookies map[string]string) string {
	pairs := make([]string, 0, len(cookies))
	for _, key := range slices.Sorted(maps.Keys(cookies)) {
		pairs = append(pairs, fmt.Sprintf("%s=%s", key, cookies[key]))
	}
	return strings.Join(pairs, "; ")
}
