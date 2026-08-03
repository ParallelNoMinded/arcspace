package plantuml

import (
	"context"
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
)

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
