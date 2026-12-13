package keys

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// A model server on this laptop (plan "Modelle auf dem eigenen Laptop",
// part L2): kp asks it what it is, and its list of models without a key
// (CheckModels).

// ollamaVersion is a version as Ollama names it: 0.21.0, 0.14.0-rc1.
var ollamaVersion = regexp.MustCompile(`^[0-9A-Za-z.+-]{1,32}$`)

// AskOllama asks the model server at server (http://127.0.0.1:11434) for
// Ollama's version (GET /api/version, {"version": "0.21.0"}, its API
// docs): "" when another server answers there, such as LM Studio or
// llama.cpp; ErrOffline when none does.
func AskOllama(ctx context.Context, client *http.Client, server string) (string, error) {
	resp, err := get(ctx, client, server+"/api/version")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var v struct {
		Version string `json:"version"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&v) != nil || !ollamaVersion.MatchString(v.Version) {
		return "", nil
	}
	return v.Version, nil
}

// ollamaSince are the versions from which Ollama offers an API (its
// release notes): Anthropic's Messages API from 0.14.0 (January 2026),
// OpenAI's Responses API from 0.13.3. It has offered OpenAI's Chat
// Completions API for much longer.
var ollamaSince = map[provider.API][3]int{provider.Messages: {0, 14, 0}, provider.Responses: {0, 13, 3}}

// OllamaAPIs are the APIs that Ollama offers in its version v, in the
// order of provider.APIs: all three for a version kp cannot read, such as
// 0.0.0, which a build from Ollama's source names.
func OllamaAPIs(v string) []provider.API {
	have, ok := readVersion(v)
	var out []provider.API
	for _, a := range provider.APIs {
		if since, late := ollamaSince[a]; !ok || !late || slices.Compare(have[:], since[:]) >= 0 {
			out = append(out, a)
		}
	}
	return out
}

// readVersion reads v as three numbers, without what follows a - or a +;
// ok is false for anything else, and for 0.0.0.
func readVersion(v string) (out [3]int, ok bool) {
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, out != [3]int{}
}
