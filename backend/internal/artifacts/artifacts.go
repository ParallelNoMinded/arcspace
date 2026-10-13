// Package artifacts tracks which project artifacts are stale. Every artifact
// records the fingerprints of the inputs it was built from (its basis); when
// an input changes, the artifact and everything built from it are stale.
// Pure: no storage, no LLM — callers compute fingerprints and keep bases.
package artifacts

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

// Inputs and artifacts of a project.
const (
	Passport = "passport" // locked facts and decisions
	Stories  = "stories"  // WBS stories
	Model    = "model"    // architecture model
	API      = "api"      // OpenAPI contract
	Sequence = "sequence"
)

// ModelTabs are drawn from the architecture model: stale exactly when it is.
var ModelTabs = []string{"c1", "c2", "c3", "deploy", "er"}

// Deps: artifact → inputs it is built from.
var Deps = map[string][]string{
	Model:    {Passport, Stories}, // истории — если в модели есть операции
	API:      {Model, Stories, Passport},
	Sequence: {Model, API, Stories, Passport},
}

// Order of regeneration: inputs before dependants.
var Order = []string{Model, API, Sequence}

// Fingerprints: input → fingerprint of its current state.
type Fingerprints map[string]string

// Hash fingerprints text: empty text — empty fingerprint.
func Hash(parts ...string) string {
	s := strings.TrimSpace(strings.Join(parts, "\n"))
	if s == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

// BasisFor — the part of current fingerprints an artifact depends on: stored
// with the artifact when it is built.
func BasisFor(artifact string, current Fingerprints) map[string]string {
	out := map[string]string{}
	for _, d := range Deps[artifact] {
		out[d] = current[d]
	}
	return out
}

// Stale returns, per stale artifact, the inputs that changed since it was
// built; an input that is itself stale makes its dependants stale too. An
// artifact without a basis (built before tracking) is not reported.
func Stale(current Fingerprints, bases map[string]map[string]string) map[string][]string {
	out := map[string][]string{}
	for _, a := range Order {
		basis, ok := bases[a]
		if !ok {
			continue
		}
		var why []string
		for _, d := range Deps[a] {
			if _, upstreamStale := out[d]; upstreamStale {
				why = append(why, d)
				continue
			}
			if b, recorded := basis[d]; recorded && b != current[d] {
				why = append(why, d)
			}
		}
		if len(why) > 0 {
			sort.Strings(why)
			out[a] = why
		}
	}
	if why, ok := out[Model]; ok {
		for _, t := range ModelTabs {
			out[t] = why
		}
	}
	return out
}
