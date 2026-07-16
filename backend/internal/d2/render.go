package d2

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

var d2Cmd string
var once sync.Once

func init() {
	once.Do(func() {
		if _, err := exec.LookPath("d2"); err == nil {
			d2Cmd = "d2"
		}
	})
}

func RenderD2(ctx context.Context, d2Code string) (string, error) {
	if d2Cmd == "" {
		return "", fmt.Errorf("d2 CLI не найден в PATH. Установите d2 (https://d2lang.com)")
	}

	tmpDir, err := os.MkdirTemp("", "d2-render-*")
	if err != nil {
		return "", fmt.Errorf("создание временной директории: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	d2File := filepath.Join(tmpDir, "diagram.d2")
	svgFile := filepath.Join(tmpDir, "diagram.svg")

	if err := os.WriteFile(d2File, []byte(d2Code), 0600); err != nil {
		return "", fmt.Errorf("запись D2 файла: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second) // d2 CLI timeout
	defer cancel()

	cmd := exec.CommandContext(ctx, d2Cmd, "--layout=elk", d2File, svgFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("ошибка компиляции D2: %w, вывод: %s", err, string(out))
	}

	svgContent, err := os.ReadFile(svgFile)
	if err != nil {
		return "", fmt.Errorf("чтение SVG: %w", err)
	}

	return string(svgContent), nil
}