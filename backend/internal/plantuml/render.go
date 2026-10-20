package plantuml

import (
	"container/list"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

var (
	javaCmd     string
	plantUmlJar string
	once        sync.Once

	// PlantUML starts a JVM for every invocation.  A diagram is commonly
	// requested several times while opening a project (and by concurrent
	// browser requests), so retain completed renders in-process and merge
	// identical work that is already in progress.
	renderCache = newRenderCache(128, 64<<20)
)

type renderCacheEntry struct {
	key   string
	value []byte
}

type renderCall struct {
	done  chan struct{}
	value []byte
	err   error
}

type renderCacheStore struct {
	mu         sync.Mutex
	entries    map[string]*list.Element
	lru        *list.List
	inFlight   map[string]*renderCall
	maxEntries int
	maxBytes   int
	bytes      int
}

func newRenderCache(maxEntries, maxBytes int) *renderCacheStore {
	return &renderCacheStore{
		entries:    make(map[string]*list.Element),
		lru:        list.New(),
		inFlight:   make(map[string]*renderCall),
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
	}
}

func renderCacheKey(pumlCode, format string) string {
	sum := sha256.Sum256([]byte(format + "\x00" + pumlCode))
	return fmt.Sprintf("%x", sum[:])
}

func cloneBytes(value []byte) []byte {
	return append([]byte(nil), value...)
}

func (c *renderCacheStore) get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	c.lru.MoveToFront(element)
	return cloneBytes(element.Value.(renderCacheEntry).value), true
}

func (c *renderCacheStore) start(key string) (*renderCall, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if call, ok := c.inFlight[key]; ok {
		return call, false
	}
	call := &renderCall{done: make(chan struct{})}
	c.inFlight[key] = call
	return call, true
}

func (c *renderCacheStore) finish(key string, call *renderCall, value []byte, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	call.value = cloneBytes(value)
	call.err = err
	delete(c.inFlight, key)
	if err == nil && len(value) <= c.maxBytes {
		if existing, ok := c.entries[key]; ok {
			old := existing.Value.(renderCacheEntry)
			c.bytes -= len(old.value)
			existing.Value = renderCacheEntry{key: key, value: cloneBytes(value)}
			c.bytes += len(value)
			c.lru.MoveToFront(existing)
		} else {
			c.entries[key] = c.lru.PushFront(renderCacheEntry{key: key, value: cloneBytes(value)})
			c.bytes += len(value)
		}
		for c.lru.Len() > c.maxEntries || c.bytes > c.maxBytes {
			last := c.lru.Back()
			entry := last.Value.(renderCacheEntry)
			delete(c.entries, entry.key)
			c.bytes -= len(entry.value)
			c.lru.Remove(last)
		}
	}
	close(call.done)
}

func findJava() string {
	if p, err := exec.LookPath("java"); err == nil {
		return p
	}
	if jh := os.Getenv("JAVA_HOME"); jh != "" {
		c := filepath.Join(jh, "bin", "java")
		if runtime.GOOS == "windows" {
			c += ".exe"
		}
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	exe, err := os.Executable()
	if err == nil {
		base := filepath.Dir(exe)
		c := filepath.Join(base, "..", "scripts", "java", "bin", "java")
		if runtime.GOOS == "windows" {
			c += ".exe"
		}
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	if runtime.GOOS == "windows" {
		for _, dir := range []string{
			"C:\\Program Files\\Archi\\jre\\bin",
			"C:\\Program Files\\Java\\jre*\\bin",
			"C:\\Program Files (x86)\\Java\\jre*\\bin",
			"C:\\Program Files\\Eclipse Adoptium\\jre*\\bin",
			"C:\\Program Files\\OpenJDK\\jdk*\\bin",
		} {
			matches, err := filepath.Glob(filepath.Join(dir, "java.exe"))
			if err == nil && len(matches) > 0 {
				return matches[0]
			}
		}
	}
	return ""
}

func findPlantUmlJar() string {
	if j := os.Getenv("PLANTUML_JAR"); j != "" {
		if _, err := os.Stat(j); err == nil {
			return j
		}
	}
	exe, err := os.Executable()
	if err == nil {
		base := filepath.Dir(exe)
		matches, err := filepath.Glob(filepath.Join(base, "..", "scripts", "plantuml", "*.jar"))
		if err == nil && len(matches) > 0 {
			return matches[0]
		}
	}
	return "/usr/local/lib/plantuml.jar"
}

func init() {
	once.Do(func() {
		javaCmd = findJava()
		plantUmlJar = findPlantUmlJar()
	})
}

func Render(ctx context.Context, pumlCode string) (string, error) {
	out, err := renderToFile(ctx, pumlCode, "svg")
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// RenderPNG рендерит PUML в PNG (используется при экспорте архитектуры в GitLab).
func RenderPNG(ctx context.Context, pumlCode string) ([]byte, error) {
	return renderToFile(ctx, pumlCode, "png")
}

func renderToFile(ctx context.Context, pumlCode, format string) ([]byte, error) {
	return renderWithCache(ctx, renderCache, pumlCode, format, renderToFileUncached)
}

func renderWithCache(ctx context.Context, cache *renderCacheStore, pumlCode, format string, render func(context.Context, string, string) ([]byte, error)) ([]byte, error) {
	key := renderCacheKey(pumlCode, format)
	if value, ok := cache.get(key); ok {
		return value, nil
	}

	call, leader := cache.start(key)
	if !leader {
		select {
		case <-call.done:
			return cloneBytes(call.value), call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	value, err := render(ctx, pumlCode, format)
	cache.finish(key, call, value, err)
	return value, err
}

func renderToFileUncached(ctx context.Context, pumlCode, format string) ([]byte, error) {
	if javaCmd == "" {
		return nil, fmt.Errorf("java not found in PATH")
	}
	if _, err := os.Stat(plantUmlJar); err != nil {
		return nil, fmt.Errorf("plantuml.jar not found at %s: %w", plantUmlJar, err)
	}

	tmpDir, err := os.MkdirTemp("", "plantuml-render-*")
	if err != nil {
		return nil, fmt.Errorf("creating temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	pumlFile := filepath.Join(tmpDir, "diagram.puml")
	outFile := filepath.Join(tmpDir, "diagram."+format)

	if err := os.WriteFile(pumlFile, []byte(pumlCode), 0600); err != nil {
		return nil, fmt.Errorf("writing PUML file: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, javaCmd, "-Djava.awt.headless=true", "-jar", plantUmlJar, "-t"+format, "-o", tmpDir, pumlFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("PlantUML render error: %w, output: %s", err, string(out))
	}

	content, err := os.ReadFile(outFile)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", format, err)
	}

	return content, nil
}
