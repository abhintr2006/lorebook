package ai

import (
	"fmt"
	"strings"

	"github.com/toxicbishop/lorebook/server/internal/memory"
)

const maxVideoPassageRunes = 1500

// PartContext represents a story chapter's direction and generated prose for prompt construction.
type PartContext struct {
	PartIndex int
	UserInput string
	AIText    string
}

// BuildStoryPrompts builds the system and 4-layer user prompts for generating the next story chapter.
// Empty layers are omitted gracefully while preserving layer order:
// Rolling Recap -> Story Memory -> Recalled Earlier Chapters -> Recent Chapters -> New Direction.
func BuildStoryPrompts(summary string, mem memory.StoryMemory, recalled []PartContext, recent []PartContext, userInput string) (system, user string) {
	system = `You are a master storyteller who writes vivid, immersive, multi-paragraph fiction.
You MUST maintain strict continuity with the rolling recap, story memory, recalled earlier chapters, and recent chapters: keep characters, appearances, names, settings, world rules, tone, and plot threads consistent.
Never restart or contradict the established story. Continue naturally from where the last chapter ended.
Write 2-4 rich paragraphs. Do not include meta commentary, headings, or "Part X" labels.`

	var sections []string

	if trimmedSummary := strings.TrimSpace(summary); trimmedSummary != "" {
		sections = append(sections, "Rolling Recap:\n"+trimmedSummary)
	}

	if !mem.IsEmpty() {
		if memBlock := formatStoryMemory(mem); memBlock != "" {
			sections = append(sections, "Story Memory:\n"+memBlock)
		}
	}

	if len(recalled) > 0 {
		sections = append(sections, "Recalled Earlier Chapters:\n"+formatPartList("Recalled Part", recalled))
	}

	if len(recent) > 0 {
		sections = append(sections, "Recent Chapters (oldest first):\n"+formatPartList("Recent Part", recent))
	}

	if len(sections) == 0 {
		sections = append(sections, "(This is the beginning of the story.)")
	}

	sections = append(sections, "New Direction:\n"+strings.TrimSpace(userInput)+"\n\nContinue the story now.")
	return system, strings.Join(sections, "\n\n")
}

// BuildMemoryUpdatePrompt builds the system and user prompts for updating rolling summary and structured memory.
func BuildMemoryUpdatePrompt(prevSummary string, prevMem memory.StoryMemory, aged []PartContext, legacyRecent []PartContext, legacyNames []string, newPart PartContext) (system, user string) {
	system = `You maintain persistent narrative continuity for an ongoing story.
Return ONLY a single raw JSON object with NO markdown fences, NO code blocks, and NO commentary, matching this exact schema:
{"summary": "...", "memory": {"characters": [{"name":"","role":"","appearance":"","status":""}], "locations": [{"name":"","description":""}], "threads": [""]}}

Rules:
- If newly aged-out chapters are provided, fold them concisely into "summary" while preserving essential prior events and timeline from the previous summary.
- If NO newly aged-out chapters are provided, keep "summary" unchanged (return the previous summary verbatim, or "" if none).
- Update "memory.characters" (max 25), "memory.locations" (max 15), and "memory.threads" (max 12) based on the latest chapter and any initialization context.
- Preserve existing character appearances and roles unless the story changes them; remove resolved threads and transient locations.`

	var sections []string

	trimmedPrevSummary := strings.TrimSpace(prevSummary)
	if trimmedPrevSummary == "" {
		sections = append(sections, "Previous Summary:\n(none)")
	} else {
		sections = append(sections, "Previous Summary:\n"+trimmedPrevSummary)
	}

	if prevMem.IsEmpty() {
		sections = append(sections, "Previous Story Memory:\n(empty)")
	} else {
		sections = append(sections, "Previous Story Memory:\n"+formatStoryMemory(prevMem))
	}

	if prevMem.IsEmpty() && len(legacyNames) > 0 {
		cleanedNames := cleanNonEmpty(legacyNames)
		if len(cleanedNames) > 0 {
			sections = append(sections, "Prior Known Character Names:\n"+strings.Join(cleanedNames, ", "))
		}
	}

	if len(aged) > 0 {
		sections = append(sections, "Newly Aged-Out Chapters (fold into summary):\n"+formatPartList("Part", aged))
	} else {
		sections = append(sections, `Newly Aged-Out Chapters: (none — keep "summary" unchanged)`)
	}

	if prevMem.IsEmpty() && len(legacyRecent) > 0 {
		sections = append(sections, "Legacy Recent Chapters (include in initial memory extraction):\n"+formatPartList("Part", legacyRecent))
	}

	sections = append(sections, "Newest Chapter:\n"+formatSinglePart("Part", newPart))

	return system, strings.Join(sections, "\n\n")
}

// BuildVideoPrompt builds the system and user prompts for summarizing a chapter into a <=60-word video prompt.
func BuildVideoPrompt(aiText string, mem memory.StoryMemory, fallbackNames []string) (system, user string) {
	system = "You write ultra-vivid 1-2 sentence cinematic video prompts for a text-to-video AI. Describe a single concrete scene from the passage: setting, mood, lighting, camera angle. Cinematic 3D rendered look. No dialog. Max 60 words."

	charNotes := buildCharacterVisualNotes(mem.Characters, fallbackNames)
	passage := truncateRunes(strings.TrimSpace(aiText), maxVideoPassageRunes)

	var sections []string
	if len(charNotes) > 0 {
		sections = append(sections, "Characters: "+strings.Join(charNotes, "; "))
	}
	sections = append(sections, "PASSAGE:\n"+passage)

	return system, strings.Join(sections, "\n\n")
}

func formatStoryMemory(mem memory.StoryMemory) string {
	var blocks []string

	if len(mem.Characters) > 0 {
		lines := make([]string, 0, len(mem.Characters)+1)
		lines = append(lines, "Characters:")
		for _, c := range mem.Characters {
			name := strings.TrimSpace(c.Name)
			if name == "" {
				continue
			}
			line := "- " + name
			if role := strings.TrimSpace(c.Role); role != "" {
				line += " (" + role + ")"
			}
			var details []string
			if appearance := strings.TrimSpace(c.Appearance); appearance != "" {
				details = append(details, "Appearance: "+appearance)
			}
			if status := strings.TrimSpace(c.Status); status != "" {
				details = append(details, "Status: "+status)
			}
			if len(details) > 0 {
				line += " — " + strings.Join(details, " | ")
			}
			lines = append(lines, line)
		}
		if len(lines) > 1 {
			blocks = append(blocks, strings.Join(lines, "\n"))
		}
	}

	if len(mem.Locations) > 0 {
		lines := make([]string, 0, len(mem.Locations)+1)
		lines = append(lines, "Locations & Rules:")
		for _, loc := range mem.Locations {
			name := strings.TrimSpace(loc.Name)
			if name == "" {
				continue
			}
			line := "- " + name
			if desc := strings.TrimSpace(loc.Description); desc != "" {
				line += ": " + desc
			}
			lines = append(lines, line)
		}
		if len(lines) > 1 {
			blocks = append(blocks, strings.Join(lines, "\n"))
		}
	}

	if len(mem.Threads) > 0 {
		lines := make([]string, 0, len(mem.Threads)+1)
		lines = append(lines, "Open Threads:")
		for _, thread := range mem.Threads {
			if trimmed := strings.TrimSpace(thread); trimmed != "" {
				lines = append(lines, "- "+trimmed)
			}
		}
		if len(lines) > 1 {
			blocks = append(blocks, strings.Join(lines, "\n"))
		}
	}

	return strings.Join(blocks, "\n")
}

func formatPartList(label string, parts []PartContext) string {
	formatted := make([]string, 0, len(parts))
	for _, p := range parts {
		formatted = append(formatted, formatSinglePart(label, p))
	}
	return strings.Join(formatted, "\n\n")
}

func formatSinglePart(label string, p PartContext) string {
	return fmt.Sprintf("--- %s %d ---\nUser direction: %s\nStory: %s",
		label,
		p.PartIndex,
		strings.TrimSpace(p.UserInput),
		strings.TrimSpace(p.AIText),
	)
}

func buildCharacterVisualNotes(chars []memory.Character, fallbackNames []string) []string {
	notes := make([]string, 0, len(chars)+len(fallbackNames))
	seen := make(map[string]struct{}, len(chars)+len(fallbackNames))

	for _, c := range chars {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}

		if appearance := strings.TrimSpace(c.Appearance); appearance != "" {
			notes = append(notes, fmt.Sprintf("%s (%s)", name, appearance))
		} else {
			notes = append(notes, name)
		}
	}

	for _, raw := range fallbackNames {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		notes = append(notes, name)
	}

	return notes
}

func cleanNonEmpty(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
