// Temporary diagnostic: pings MODEL / MODEL_HAIKU / MODEL_SONNET / MODEL_OPUS
// and analysis presets through the same router the server uses.
// Never prints keys. Not for commit.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/config"
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/vault"

	"github.com/joho/godotenv"
)

func main() {
	godotenv.Load("../.env")
	godotenv.Load(".env")
	cfg := config.Load()
	ctx := ai.WithSessionID(context.Background(), "arcspace-modelping")

	dbConn, err := db.NewClient(ctx)
	if err != nil {
		fmt.Println("DB: offline:", short(err.Error()))
	} else {
		fmt.Println("DB: connected")
	}
	skillsDir := "../skills"
	if _, err := os.Stat("skills"); err == nil {
		skillsDir = "skills"
	}
	providers := mcp.LoadProviders(skillsDir)
	var vlt *vault.Vault
	if dbConn != nil {
		vlt = vault.Load(dbConn.Pool)
	} else {
		vlt = vault.Load(nil)
	}
	router := ai.NewRouter(providers)
	vN, eN := router.HydrateKeys(ctx, vlt)
	fmt.Printf("keys: vault=%d env=%d providers=%v\n\n", vN, eN, router.ListProviders())

	for _, p := range providers.List() {
		fmt.Printf("provider %-14s enabled=%-5v hasKey=%-5v model=%s base=%s\n", p.Name, p.Enabled, p.APIKey != "", p.Model, p.BaseURL)
	}
	fmt.Println()

	if lp := os.Getenv("RAW_MODELS"); lp != "" {
		if p := providers.Get(lp); p != nil {
			base := strings.TrimRight(p.BaseURL, "/"); if o := os.Getenv("BASE_OVERRIDE"); o != "" { base = o }
			req, _ := http.NewRequest(http.MethodGet, base+"/models", nil)
			req.Header.Set("Authorization", "Bearer "+p.APIKey); req.Header.Set("x-api-key", p.APIKey); req.Header.Set("anthropic-version", "2023-06-01")
			req.Header.Set("x-opencode-session", "arcspace-modelping")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				fmt.Println("raw models:", short(err.Error()))
			} else {
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				var parsed struct {
					Data []struct {
						ID string `json:"id"`
					} `json:"data"`
				}
				if json.Unmarshal(body, &parsed) == nil && len(parsed.Data) > 0 {
					ids := make([]string, 0, len(parsed.Data))
					for _, d := range parsed.Data {
						ids = append(ids, d.ID)
					}
					fmt.Printf("raw models %s HTTP %d (%d): %s\n\n", base, resp.StatusCode, len(ids), strings.Join(ids, ", "))
				} else {
					fmt.Printf("raw models %s HTTP %d: %s\n\n", base, resp.StatusCode, short(string(body)))
				}
			}
		}
	}
	if lp := os.Getenv("RAW_CHAT"); lp != "" {
		if p := providers.Get(lp); p != nil {
			base := strings.TrimRight(p.BaseURL, "/"); if o := os.Getenv("BASE_OVERRIDE"); o != "" { base = o }
			payload := `{"model":"` + os.Getenv("RAW_MODEL") + `","max_tokens":8,"messages":[{"role":"user","content":"ping"}]}`
			req, _ := http.NewRequest(http.MethodPost, base+os.Getenv("RAW_PATH"), strings.NewReader(payload))
			req.Header.Set("Authorization", "Bearer "+p.APIKey); req.Header.Set("x-api-key", p.APIKey); req.Header.Set("anthropic-version", "2023-06-01")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("x-opencode-session", "arcspace-modelping")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				fmt.Println("raw chat:", short(err.Error()))
			} else {
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				fmt.Printf("raw chat HTTP %d\n", resp.StatusCode)
				for k, v := range resp.Header {
					lk := strings.ToLower(k)
					if strings.Contains(lk, "auth") || strings.Contains(lk, "cookie") {
						continue
					}
					fmt.Printf("  hdr %s: %s\n", k, strings.Join(v, "; "))
				}
				fmt.Printf("  body: %s\n\n", string(body))
			}
		}
	}
	if lp := os.Getenv("LIST_PROVIDER"); lp != "" {
		models, err := router.ListModels(lp)
		if err != nil {
			fmt.Println("list models:", short(err.Error()))
		} else {
			fmt.Printf("models on %s (%d): %s\n\n", lp, len(models), strings.Join(models, ", "))
		}
	}

	mr := ai.NewModelRouter(cfg.FCCModelDefault, cfg.FCCModelOpus, cfg.FCCModelSonnet, cfg.FCCModelHaiku)
	type target struct{ label, ref string }
	targets := []target{
		{"MODEL", cfg.FCCModelDefault},
		{"MODEL_HAIKU", cfg.FCCModelHaiku},
		{"MODEL_SONNET", cfg.FCCModelSonnet},
		{"MODEL_OPUS", cfg.FCCModelOpus},
	}
	for _, a := range os.Args[1:] {
		targets = append(targets, target{"arg", a})
	}
	if dbConn != nil {
		rows, err := dbConn.Pool.Query(ctx, `SELECT slot, provider, model FROM analysis_presets ORDER BY slot`)
		if err != nil {
			fmt.Println("presets query:", short(err.Error()))
		} else {
			for rows.Next() {
				var slot, prov, model string
				if rows.Scan(&slot, &prov, &model) == nil {
					targets = append(targets, target{"preset:" + slot, prov + "/" + model})
				}
			}
			rows.Close()
		}
	}

	for _, t := range targets {
		prov, model := mr.Resolve(t.ref)
		start := time.Now()
		status := "OK"
		r, ok := router.CloneWithKeysAndModel(nil, prov, model)
		if !ok {
			status = "NO PROVIDER"
		} else {
			c, cancel := context.WithTimeout(ctx, 60*time.Second)
			resp, err := r.Complete(c, prov, ai.CompletionRequest{
				Messages:  []ai.Message{{Role: "user", Content: "Reply with the single word: pong"}},
				MaxTokens: 16,
				Purpose:   "diag.ping",
			})
			cancel()
			if err != nil {
				status = "FAIL " + short(err.Error())
			} else if resp != nil {
				status = "OK " + short(strings.TrimSpace(resp.Content))
			}
		}
		fmt.Printf("%-16s %-45s %6dms  %s\n", t.label, prov+"/"+model, time.Since(start).Milliseconds(), status)
	}
}

func short(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}
