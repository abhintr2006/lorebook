package memory

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestParseMemoryUpdate_StripsFences(t *testing.T) {
	raw := "```json\n" + `{
  "summary": "  Mara crossed the ash bridge.  ",
  "memory": {
    "characters": [
      {
        "name": "  Mara  ",
        "role": "  courier ",
        "appearance": " crimson coat ",
        "status": " alert "
      },
      {
        "name": "   ",
        "role": "ignored"
      }
    ],
    "locations": [
      {
        "name": " Ash Bridge ",
        "description": " Cracked basalt span "
      },
      {
        "name": "",
        "description": "blank name ignored"
      }
    ],
    "threads": [
      "  Deliver the sealed letter  ",
      "   "
    ]
  }
}` + "\n```"

	got, err := ParseMemoryUpdate(raw)
	if err != nil {
		t.Fatalf("ParseMemoryUpdate returned unexpected error: %v", err)
	}

	if got.Summary != "Mara crossed the ash bridge." {
		t.Fatalf("Summary = %q, want %q", got.Summary, "Mara crossed the ash bridge.")
	}
	if len(got.Memory.Characters) != 1 {
		t.Fatalf("len(Characters) = %d, want 1", len(got.Memory.Characters))
	}
	wantChar := Character{
		Name:       "Mara",
		Role:       "courier",
		Appearance: "crimson coat",
		Status:     "alert",
	}
	if got.Memory.Characters[0] != wantChar {
		t.Fatalf("Characters[0] = %+v, want %+v", got.Memory.Characters[0], wantChar)
	}
	if len(got.Memory.Locations) != 1 {
		t.Fatalf("len(Locations) = %d, want 1", len(got.Memory.Locations))
	}
	wantLoc := Location{
		Name:        "Ash Bridge",
		Description: "Cracked basalt span",
	}
	if got.Memory.Locations[0] != wantLoc {
		t.Fatalf("Locations[0] = %+v, want %+v", got.Memory.Locations[0], wantLoc)
	}
	if len(got.Memory.Threads) != 1 || got.Memory.Threads[0] != "Deliver the sealed letter" {
		t.Fatalf("Threads = %#v, want []string{\"Deliver the sealed letter\"}", got.Memory.Threads)
	}
}

func TestParseMemoryUpdate_RejectsInvalidJSON(t *testing.T) {
	cases := []string{
		"",
		"   ",
		"Here is the updated memory: Mara went north.",
		"```json\nnot valid json\n```",
		"null",
	}
	for _, raw := range cases {
		if _, err := ParseMemoryUpdate(raw); err == nil {
			t.Fatalf("ParseMemoryUpdate(%q) expected error, got nil", raw)
		}
	}
}

func TestParseMemoryUpdate_CapsCharacterNameAt60RunesAndNonNilSlices(t *testing.T) {
	longName := strings.Repeat("é", 75)
	raw := fmt.Sprintf(`{"summary":"","memory":{"characters":[{"name":%q,"role":"hero"}]}}`, longName)

	got, err := ParseMemoryUpdate(raw)
	if err != nil {
		t.Fatalf("ParseMemoryUpdate returned unexpected error: %v", err)
	}
	if len(got.Memory.Characters) != 1 {
		t.Fatalf("len(Characters) = %d, want 1", len(got.Memory.Characters))
	}
	if runeCount := len([]rune(got.Memory.Characters[0].Name)); runeCount != 60 {
		t.Fatalf("character name rune count = %d, want 60", runeCount)
	}
	if got.Memory.Locations == nil || got.Memory.Threads == nil {
		t.Fatalf("expected non-nil empty slices, got locations=%v threads=%v", got.Memory.Locations, got.Memory.Threads)
	}
}

func TestMergeMemory_KeepsNonEmptyFieldsOnBlankUpdate(t *testing.T) {
	prev := StoryMemory{
		Characters: []Character{
			{
				Name:       "Mara",
				Role:       "courier",
				Appearance: "crimson coat",
				Status:     "healthy",
			},
		},
		Locations: []Location{},
		Threads:   []string{},
	}
	next := StoryMemory{
		Characters: []Character{
			{
				Name:       "mara",
				Role:       "",
				Appearance: "   ",
				Status:     "wounded",
			},
		},
	}

	got := MergeMemory(prev, next)
	if len(got.Characters) != 1 {
		t.Fatalf("len(Characters) = %d, want 1", len(got.Characters))
	}
	want := Character{
		Name:       "Mara",
		Role:       "courier",
		Appearance: "crimson coat",
		Status:     "wounded",
	}
	if got.Characters[0] != want {
		t.Fatalf("Characters[0] = %+v, want %+v", got.Characters[0], want)
	}
}

func TestMergeMemory_PreservesExistingAndLegacyNames(t *testing.T) {
	var prevChars []Character
	for i := 1; i <= 20; i++ {
		name := fmt.Sprintf("Existing-%02d", i)
		if i == 1 {
			name = "Bram"
		}
		prevChars = append(prevChars, Character{Name: name, Role: "ally"})
	}
	prev := StoryMemory{Characters: prevChars}

	var nextChars []Character
	for i := 1; i <= 10; i++ {
		nextChars = append(nextChars, Character{Name: fmt.Sprintf("Newcomer-%02d", i), Role: "stranger"})
	}
	next := StoryMemory{Characters: nextChars}

	merged := MergeMemory(prev, next)
	if len(merged.Characters) != MaxCharacters {
		t.Fatalf("len(merged.Characters) = %d, want %d", len(merged.Characters), MaxCharacters)
	}
	if merged.Characters[0].Name != "Bram" {
		t.Fatalf("merged.Characters[0].Name = %q, want %q", merged.Characters[0].Name, "Bram")
	}
	for i := 0; i < 20; i++ {
		if !strings.HasPrefix(merged.Characters[i].Name, "Existing-") && merged.Characters[i].Name != "Bram" {
			t.Fatalf("expected existing character at index %d, got %q", i, merged.Characters[i].Name)
		}
	}
	for i := 20; i < MaxCharacters; i++ {
		want := fmt.Sprintf("Newcomer-%02d", i-19)
		if merged.Characters[i].Name != want {
			t.Fatalf("merged.Characters[%d].Name = %q, want %q", i, merged.Characters[i].Name, want)
		}
	}

	// SyncCharacterNames unions prior ["Old Hero"] with mem.Characters case-insensitively and caps at 25.
	prior := []string{"Old Hero", "  bram  ", ""}
	synced := SyncCharacterNames(prior, merged)
	if len(synced) != MaxCharacters {
		t.Fatalf("len(synced) = %d, want %d", len(synced), MaxCharacters)
	}
	if synced[0] != "Old Hero" {
		t.Fatalf("synced[0] = %q, want %q", synced[0], "Old Hero")
	}
	if synced[1] != "bram" {
		t.Fatalf("synced[1] = %q, want %q", synced[1], "bram")
	}
	// Ensure "Bram" was not duplicated.
	bramCount := 0
	for _, n := range synced {
		if strings.EqualFold(n, "Bram") {
			bramCount++
		}
	}
	if bramCount != 1 {
		t.Fatalf("expected Bram once in synced, found %d times: %v", bramCount, synced)
	}
}

func TestMergeMemory_LocationsAndThreadsRefreshAuthoritatively(t *testing.T) {
	prev := StoryMemory{
		Locations: []Location{
			{Name: "Old Keep", Description: "Ruined tower"},
		},
		Threads: []string{
			"Resolved quest",
			"Find the key",
		},
	}

	var nextLocs []Location
	nextLocs = append(nextLocs,
		Location{Name: "Silver Spire", Description: "Tall observatory"},
		Location{Name: "silver spire", Description: "Duplicate casing"},
		Location{Name: "   ", Description: "Blank"},
	)
	for i := 2; i <= 20; i++ {
		nextLocs = append(nextLocs, Location{Name: fmt.Sprintf("Place-%02d", i), Description: "desc"})
	}

	var nextThreads []string
	nextThreads = append(nextThreads,
		"Find the key",
		"find the key",
		"   ",
	)
	for i := 2; i <= 16; i++ {
		nextThreads = append(nextThreads, fmt.Sprintf("Thread-%02d", i))
	}

	merged := MergeMemory(prev, StoryMemory{
		Locations: nextLocs,
		Threads:   nextThreads,
	})

	if len(merged.Locations) != MaxLocations {
		t.Fatalf("len(Locations) = %d, want %d", len(merged.Locations), MaxLocations)
	}
	if merged.Locations[0].Name != "Silver Spire" {
		t.Fatalf("Locations[0].Name = %q, want %q", merged.Locations[0].Name, "Silver Spire")
	}
	for _, loc := range merged.Locations {
		if strings.EqualFold(loc.Name, "Old Keep") {
			t.Fatalf("expected Old Keep to be replaced authoritatively, still present: %+v", merged.Locations)
		}
	}

	if len(merged.Threads) != MaxThreads {
		t.Fatalf("len(Threads) = %d, want %d", len(merged.Threads), MaxThreads)
	}
	for _, th := range merged.Threads {
		if th == "Resolved quest" {
			t.Fatalf("expected Resolved quest to disappear on authoritative refresh")
		}
	}
	if merged.Threads[0] != "Find the key" || merged.Threads[1] != "Thread-02" {
		t.Fatalf("unexpected Threads order/dedup: %v", merged.Threads)
	}
}

func TestIsEmpty(t *testing.T) {
	empty := Empty()
	if !empty.IsEmpty() {
		t.Fatalf("Empty().IsEmpty() = false, want true")
	}

	data, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("json.Marshal(Empty()) error: %v", err)
	}
	wantJSON := `{"characters":[],"locations":[],"threads":[]}`
	if string(data) != wantJSON {
		t.Fatalf("json.Marshal(Empty()) = %s, want %s", string(data), wantJSON)
	}

	withChar := Empty()
	withChar.Characters = append(withChar.Characters, Character{Name: "Mara"})
	if withChar.IsEmpty() {
		t.Fatalf("expected IsEmpty() = false when Characters non-empty")
	}

	withLoc := Empty()
	withLoc.Locations = append(withLoc.Locations, Location{Name: "Tower"})
	if withLoc.IsEmpty() {
		t.Fatalf("expected IsEmpty() = false when Locations non-empty")
	}

	withThread := Empty()
	withThread.Threads = append(withThread.Threads, "Open thread")
	if withThread.IsEmpty() {
		t.Fatalf("expected IsEmpty() = false when Threads non-empty")
	}
}
