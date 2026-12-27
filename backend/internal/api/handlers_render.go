package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	plantumlLib "arcspace/backend/internal/plantuml"
)

func RenderHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req RenderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Code == "" {
			JSONError(w, "code required", http.StatusBadRequest)
			return
		}
		code := PreparePumlForRender(req.Code)
		svg, err := plantumlLib.Render(r.Context(), code)
		if err != nil {
			json.NewEncoder(w).Encode(RenderResp{Error: err.Error()})
			return
		}
		json.NewEncoder(w).Encode(RenderResp{SVG: svg})
	}
}

// PreparePumlForRender applies the same layout to ArcSpace previews and external diagrams.
func PreparePumlForRender(code string) string {
	if !strings.Contains(code, "@startuml") {
		code = "@startuml\n" + code + "\n@enduml"
	}
	code = injectAfterStartuml(code, "\nskinparam linetype ortho\n")

	if isSequenceDiagram(code) {
		code = postProcessSequencePuml(code)
	}

	if isDeployDiagram(code) {
		ids := extractTopLevelDeployNodeIDs(code)
		if len(ids) >= 2 {
			var hidden strings.Builder
			for i := 0; i < len(ids)-1; i++ {
				hidden.WriteString(fmt.Sprintf("\n%s -[hidden]D-> %s", ids[i], ids[i+1]))
			}
			code = injectAfterStartuml(code, hidden.String())
		}
		code = normalizeRelDirections(code, ids)
		code = shortenArrowLabels(code)
	}

	if strings.Contains(code, "@startuml") && !strings.Contains(code, "@enduml") {
		code += "\n@enduml"
	}
	return code
}

var layoutTopDownRe = regexp.MustCompile(`(?m)^!define\s+LAYOUT_TOP_DOWN\b.*$`)

func isSequenceDiagram(code string) bool {
	return strings.Contains(code, "actor ") || strings.Contains(code, "participant ")
}

func postProcessSequencePuml(code string) string {
	code = layoutTopDownRe.ReplaceAllString(code, "")
	code = strings.ReplaceAll(code, "LAYOUT_TOP_DOWN()\n", "")
	code = strings.ReplaceAll(code, "LAYOUT_TOP_DOWN()", "")
	return code
}

func isDeployDiagram(code string) bool {
	return strings.Contains(code, "!include <C4/C4_Deployment>")
}

func injectAfterStartuml(code, block string) string {
	return strings.Replace(code, "@startuml", "@startuml"+block, 1)
}

var deployNodeRe = regexp.MustCompile(`Deployment_Node\((\w+)`)

func extractTopLevelDeployNodeIDs(code string) []string {
	var ids []string
	var depth int
	for _, line := range strings.Split(code, "\n") {
		trimmed := strings.TrimSpace(line)
		if depth == 0 {
			if m := deployNodeRe.FindStringSubmatch(trimmed); m != nil {
				ids = append(ids, m[1])
			}
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
	}
	return ids
}

var relRe = regexp.MustCompile(`\bRel\(`)

var systemExtRe = regexp.MustCompile(`System_Ext\((\w+)`)

func normalizeRelDirections(code string, deployIDs []string) string {
	extIDs := extractSystemExtIDs(code)
	deploySet := make(map[string]bool, len(deployIDs))
	for _, id := range deployIDs {
		deploySet[id] = true
	}

	lines := strings.Split(code, "\n")
	var result []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !relRe.MatchString(trimmed) {
			result = append(result, line)
			continue
		}
		// Rel(from, to, ...) — extract from and to
		parts := extractRelArgs(trimmed)
		if len(parts) >= 2 {
			from, to := parts[0], parts[1]
			if extIDs[to] {
				// System_Ext on right
				line = strings.Replace(line, "Rel(", "Rel_R(", 1)
			} else if extIDs[from] {
				line = strings.Replace(line, "Rel(", "Rel_L(", 1)
			} else if deploySet[from] || deploySet[to] {
				line = strings.Replace(line, "Rel(", "Rel_D(", 1)
			}
		}
		result = append(result, line)
	}
	return strings.Join(result, "\n")
}

func extractSystemExtIDs(code string) map[string]bool {
	ids := make(map[string]bool)
	m := systemExtRe.FindAllStringSubmatch(code, -1)
	for _, match := range m {
		if len(match) >= 2 {
			ids[match[1]] = true
		}
	}
	return ids
}

func extractRelArgs(line string) []string {
	// Rel(from, to, ...)
	re := regexp.MustCompile(`Rel[DLR]?\((\w+),\s*(\w+)`)
	m := re.FindStringSubmatch(line)
	if len(m) >= 3 {
		return []string{m[1], m[2]}
	}
	return nil
}

var portLabelRe = regexp.MustCompile(`(port|Port|PORT)\s*(\d+)`)

func shortenArrowLabels(code string) string {
	lines := strings.Split(code, "\n")
	var result []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !relRe.MatchString(trimmed) {
			result = append(result, line)
			continue
		}
		// "Redis — port 6379" → "Redis:6379"
		// "gRPC — port 50051" → "gRPC:50051"
		line = portLabelRe.ReplaceAllString(line, ":$2")
		line = strings.ReplaceAll(line, " — ", ":")
		result = append(result, line)
	}
	return strings.Join(result, "\n")
}
