package db

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/toxicbishop/lorebook/server/internal/memory"
)

func TestShouldUseSimpleProtocol(t *testing.T) {
	cases := []struct {
		name string
		url  string
		want bool
	}{
		{
			name: "supabase regional pooler port 6543",
			url:  "postgresql://u:p@aws-0-us.pooler.supabase.com:6543/postgres",
			want: true,
		},
		{
			name: "pgbouncer query param on port 5432",
			url:  "postgresql://u:p@host:5432/db?pgbouncer=true",
			want: true,
		},
		{
			name: "pgbouncer query param uppercase",
			url:  "postgresql://u:p@host:5432/db?pgbouncer=TRUE",
			want: true,
		},
		{
			name: "supabase pooler host port 6543",
			url:  "postgresql://u:p@pooler.supabase.com:6543/postgres",
			want: true,
		},
		{
			name: "supabase pooler host session mode port 5432",
			url:  "postgresql://u:p@aws-0-us.pooler.supabase.com:5432/postgres",
			want: false,
		},
		{
			name: "supabase direct connection port 5432",
			url:  "postgresql://u:p@db.xxx.supabase.co:5432/postgres",
			want: false,
		},
		{
			name: "localhost postgres",
			url:  "postgres://localhost:5432/lorebook",
			want: false,
		},
		{
			name: "custom host port 6543",
			url:  "postgres://u:p@db.internal:6543/lorebook",
			want: true,
		},
		{
			name: "invalid url",
			url:  "://bad-url",
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ShouldUseSimpleProtocol(tc.url); got != tc.want {
				t.Fatalf("ShouldUseSimpleProtocol(%q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

func TestParseUUID(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{
			in:   "550e8400-e29b-41d4-a716-446655440000",
			want: "550e8400-e29b-41d4-a716-446655440000",
		},
		{
			in:   "  550E8400-E29B-41D4-A716-446655440000  ",
			want: "550e8400-e29b-41d4-a716-446655440000",
		},
	}

	for _, tc := range valid {
		got, err := ParseUUID(tc.in)
		if err != nil {
			t.Fatalf("ParseUUID(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseUUID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"",
		"   ",
		"not-a-uuid",
		"550e8400e29b41d4a716446655440000",
		"550e8400-e29b-41d4-a716-44665544000g",
		"550e8400-e29b-41d4-a716-44665544000",
		"550e8400-e29b-41d4-a716-4466554400000",
		"550e8400_e29b_41d4_a716_446655440000",
		"00000000-0000-0000-0000-000000000000; DROP TABLE stories;",
	}

	for _, raw := range invalid {
		if got, err := ParseUUID(raw); err == nil {
			t.Fatalf("ParseUUID(%q) = %q, want error", raw, got)
		}
	}
}

func TestPublicRecordJSONAllowlist(t *testing.T) {
	story := PublicStoryRecord{
		ID:         "550e8400-e29b-41d4-a716-446655440000",
		Title:      "Ash Bridge",
		IsPublic:   true,
		Characters: []string{"Mara"},
	}
	part := PublicPartRecord{
		ID:          "660e8400-e29b-41d4-a716-446655440000",
		PartIndex:   1,
		UserInput:   "Begin.",
		AIText:      "Rain fell over the span.",
		CreatedAt:   time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		VideoStatus: "pending",
	}

	storyBytes, err := json.Marshal(story)
	if err != nil {
		t.Fatalf("marshal PublicStoryRecord: %v", err)
	}
	storyJSON := string(storyBytes)
	for _, forbidden := range []string{"summary", "summaryThroughPart", "memory"} {
		if strings.Contains(storyJSON, `"`+forbidden+`"`) {
			t.Fatalf("PublicStoryRecord JSON leaked forbidden field %q: %s", forbidden, storyJSON)
		}
	}

	partBytes, err := json.Marshal(part)
	if err != nil {
		t.Fatalf("marshal PublicPartRecord: %v", err)
	}
	partJSON := string(partBytes)
	for _, forbidden := range []string{"embedding", "recalled_parts", "video_error"} {
		if strings.Contains(partJSON, `"`+forbidden+`"`) {
			t.Fatalf("PublicPartRecord JSON leaked forbidden field %q: %s", forbidden, partJSON)
		}
	}
}

func TestJSONTagsMatchContract(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	summaryRow := StorySummaryRow{
		ID:         "s1",
		Title:      "Title",
		UpdatedAt:  now,
		IsPublic:   true,
		Characters: []string{"Mara"},
	}
	assertJSONKeys(t, summaryRow, []string{"id", "title", "updated_at", "is_public", "characters"})

	storyRec := StoryRecord{
		ID:                 "s1",
		Title:              "Title",
		IsPublic:           false,
		Characters:         []string{"Mara"},
		Summary:            "Recap",
		SummaryThroughPart: 2,
		Memory:             memory.Empty(),
	}
	assertJSONKeys(t, storyRec, []string{"id", "title", "is_public", "characters", "summary", "summaryThroughPart", "memory"})

	partRec := PartRecord{
		ID:            "p1",
		PartIndex:     1,
		UserInput:     "in",
		AIText:        "out",
		CreatedAt:     now,
		VideoStatus:   "pending",
		RecalledParts: []int{1},
	}
	assertJSONKeys(t, partRec, []string{"id", "part_index", "user_input", "ai_text", "created_at", "video_url", "video_status", "video_error", "recalled_parts"})

	videoRec := VideoStatusRecord{
		PartID:      "p1",
		VideoStatus: "ready",
	}
	assertJSONKeys(t, videoRec, []string{"partId", "videoStatus", "videoUrl", "videoError"})
}

func assertJSONKeys(t *testing.T, v any, want []string) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal(%T): %v", v, err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("json.Unmarshal(%T): %v", v, err)
	}
	if len(m) != len(want) {
		t.Fatalf("%T JSON keys = %v, want %v", v, m, want)
	}
	for _, k := range want {
		if _, ok := m[k]; !ok {
			t.Fatalf("%T missing expected JSON key %q (got %s)", v, k, string(b))
		}
	}
}
