// Temporary diagnostic: checks the openrouter.ai key block from .env
// (credits, Claude models, ping). Never prints the key. Not for commit.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	f, err := os.Open("../.env")
	if err != nil {
		fmt.Println("open .env:", err)
		return
	}
	defer f.Close()
	var base, key string
	curBase := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(l, "=")
		if !ok || strings.HasPrefix(l, "#") {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch strings.TrimSpace(k) {
		case "OPENROUTER_BASE_URL":
			curBase = v
		case "OPENROUTER_API_KEY":
			if strings.Contains(curBase, "openrouter.ai") && key == "" {
				base, key = curBase, v
			}
		}
	}
	if key == "" {
		fmt.Println("no openrouter.ai key block found")
		return
	}
	fmt.Printf("base=%s key=%s…(len %d)\n\n", base, key[:min(9, len(key))], len(key))

	get := func(path string) (int, []byte) {
		req, _ := http.NewRequest(http.MethodGet, base+path, nil)
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, []byte(err.Error())
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}

	st, b := get("/key")
	fmt.Printf("GET /key HTTP %d: %s\n\n", st, trunc(string(b), 600))
	st, b = get("/credits")
	fmt.Printf("GET /credits HTTP %d: %s\n\n", st, trunc(string(b), 300))

	st, b = get("/models")
	var ms struct {
		Data []struct {
			ID      string `json:"id"`
			Pricing struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
		} `json:"data"`
	}
	_ = json.Unmarshal(b, &ms)
	var claude []string
	for _, m := range ms.Data {
		if strings.HasPrefix(m.ID, "anthropic/") {
			claude = append(claude, fmt.Sprintf("%s ($%s/$%s per tok)", m.ID, m.Pricing.Prompt, m.Pricing.Completion))
		}
	}
	fmt.Printf("GET /models HTTP %d, total %d, anthropic %d:\n  %s\n\n", st, len(ms.Data), len(claude), strings.Join(claude, "\n  "))

	for _, m := range os.Args[1:] {
		payload := `{"model":"` + m + `","max_tokens":16,"messages":[{"role":"user","content":"Reply with the single word: pong"}]}`
		req, _ := http.NewRequest(http.MethodPost, base+"/chat/completions", strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		start := time.Now()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			fmt.Printf("%-36s ERR %s\n", m, err)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Printf("%-36s HTTP %d %5dms %s\n", m, resp.StatusCode, time.Since(start).Milliseconds(), trunc(string(body), 260))
	}
}

func trunc(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
