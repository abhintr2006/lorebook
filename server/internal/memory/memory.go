package memory

import (
	"encoding/json"
	"errors"
	"strings"
)

const (
	// MaxCharacters is the maximum number of structured characters retained in StoryMemory.
	MaxCharacters = 25
	// MaxLocations is the maximum number of locations retained in StoryMemory.
	MaxLocations = 15
	// MaxThreads is the maximum number of open plot threads retained in StoryMemory.
	MaxThreads = 12

	maxCharacterNameRunes = 60
)

// Character represents a named cast member tracked in persistent story memory.
type Character struct {
	Name       string `json:"name"`
	Role       string `json:"role"`
	Appearance string `json:"appearance"`
	Status     string `json:"status"`
}

// Location represents a persistent setting or world rule tracked in story memory.
type Location struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// StoryMemory holds structured cast, world locations/rules, and open plot threads.
type StoryMemory struct {
	Characters []Character `json:"characters"`
	Locations  []Location  `json:"locations"`
	Threads    []string    `json:"threads"`
}

// MemoryUpdate represents the JSON payload returned by the memory extraction model.
type MemoryUpdate struct {
	Summary string      `json:"summary"`
	Memory  StoryMemory `json:"memory"`
}

// Empty returns a StoryMemory initialized with non-nil empty slices so JSON encodes [] rather than null.
func Empty() StoryMemory {
	return StoryMemory{
		Characters: []Character{},
		Locations:  []Location{},
		Threads:    []string{},
	}
}

// IsEmpty reports whether all structured memory slices are empty.
func (m StoryMemory) IsEmpty() bool {
	return len(m.Characters) == 0 && len(m.Locations) == 0 && len(m.Threads) == 0
}

// StripCodeFences removes optional surrounding markdown code fences (e.g. ```json ... ```).
func StripCodeFences(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "```") {
		return s
	}

	if idx := strings.IndexByte(s, '\n'); idx != -1 {
		s = s[idx+1:]
	} else {
		s = strings.TrimPrefix(s, "```")
		if len(s) >= 4 && strings.EqualFold(s[:4], "json") {
			s = s[4:]
		}
	}

	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

// ParseMemoryUpdate parses and normalizes a JSON MemoryUpdate payload from raw model output.
func ParseMemoryUpdate(raw string) (MemoryUpdate, error) {
	cleaned := StripCodeFences(raw)
	if !strings.HasPrefix(cleaned, "{") {
		return MemoryUpdate{}, errors.New("memory update must be a JSON object")
	}

	var out MemoryUpdate
	if err := json.Unmarshal([]byte(cleaned), &out); err != nil {
		return MemoryUpdate{}, err
	}

	out.Summary = strings.TrimSpace(out.Summary)
	out.Memory = StoryMemory{
		Characters: mergeCharacterLists(nil, out.Memory.Characters, 0),
		Locations:  cleanLocations(out.Memory.Locations, 0),
		Threads:    cleanThreads(out.Memory.Threads, 0),
	}
	return out, nil
}

// MergeMemory merges next into prev: characters merge non-destructively (keeping prior non-empty fields
// and retaining existing entries ahead of excess newcomers up to MaxCharacters), while locations and
// threads refresh authoritatively from next.
func MergeMemory(prev StoryMemory, next StoryMemory) StoryMemory {
	return StoryMemory{
		Characters: mergeCharacterLists(prev.Characters, next.Characters, MaxCharacters),
		Locations:  cleanLocations(next.Locations, MaxLocations),
		Threads:    cleanThreads(next.Threads, MaxThreads),
	}
}

// SyncCharacterNames returns a case-insensitively deduplicated union of existing character names
// and mem.Characters names, trimmed, capped at 60 runes per name, and capped at MaxCharacters.
func SyncCharacterNames(existing []string, mem StoryMemory) []string {
	out := make([]string, 0, MaxCharacters)
	seen := make(map[string]struct{}, len(existing)+len(mem.Characters))

	add := func(raw string) {
		name := cleanCharacterName(raw)
		if name == "" {
			return
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			return
		}
		if len(out) >= MaxCharacters {
			return
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}

	for _, name := range existing {
		add(name)
	}
	for _, c := range mem.Characters {
		add(c.Name)
	}
	return out
}

func mergeCharacterLists(prev, next []Character, limit int) []Character {
	merged := make([]Character, 0, len(prev)+len(next))
	indexByKey := make(map[string]int, len(prev)+len(next))

	upsert := func(c Character, enforceLimit bool) {
		name := cleanCharacterName(c.Name)
		if name == "" {
			return
		}
		role := strings.TrimSpace(c.Role)
		appearance := strings.TrimSpace(c.Appearance)
		status := strings.TrimSpace(c.Status)

		key := strings.ToLower(name)
		if idx, exists := indexByKey[key]; exists {
			if role != "" {
				merged[idx].Role = role
			}
			if appearance != "" {
				merged[idx].Appearance = appearance
			}
			if status != "" {
				merged[idx].Status = status
			}
			return
		}
		if enforceLimit && limit > 0 && len(merged) >= limit {
			return
		}
		indexByKey[key] = len(merged)
		merged = append(merged, Character{
			Name:       name,
			Role:       role,
			Appearance: appearance,
			Status:     status,
		})
	}

	for _, c := range prev {
		upsert(c, false)
	}
	for _, c := range next {
		upsert(c, true)
	}
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	return merged
}

func cleanLocations(locs []Location, limit int) []Location {
	out := make([]Location, 0, len(locs))
	seen := make(map[string]struct{}, len(locs))

	for _, loc := range locs {
		name := strings.TrimSpace(loc.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			continue
		}
		if limit > 0 && len(out) >= limit {
			break
		}
		seen[key] = struct{}{}
		out = append(out, Location{
			Name:        name,
			Description: strings.TrimSpace(loc.Description),
		})
	}
	return out
}

func cleanThreads(threads []string, limit int) []string {
	out := make([]string, 0, len(threads))
	seen := make(map[string]struct{}, len(threads))

	for _, t := range threads {
		trimmed := strings.TrimSpace(t)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; exists {
			continue
		}
		if limit > 0 && len(out) >= limit {
			break
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func cleanCharacterName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) > maxCharacterNameRunes {
		trimmed = strings.TrimSpace(string(runes[:maxCharacterNameRunes]))
	}
	return trimmed
}
