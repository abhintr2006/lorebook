package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/toxicbishop/lorebook/server/internal/ai"
	"github.com/toxicbishop/lorebook/server/internal/memory"
)

// StorySummaryRow represents a story list entry for the authenticated user's sidebar.
type StorySummaryRow struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	UpdatedAt  time.Time `json:"updated_at"`
	IsPublic   bool      `json:"is_public"`
	Characters []string  `json:"characters"`
}

// StoryRecord holds the private story state returned to its owner.
type StoryRecord struct {
	ID                 string             `json:"id"`
	Title              string             `json:"title"`
	IsPublic           bool               `json:"is_public"`
	Characters         []string           `json:"characters"`
	Summary            string             `json:"summary"`
	SummaryThroughPart int                `json:"summaryThroughPart"`
	Memory             memory.StoryMemory `json:"memory"`
}

// PartRecord holds a full chapter row returned to the story owner.
type PartRecord struct {
	ID            string    `json:"id"`
	PartIndex     int       `json:"part_index"`
	UserInput     string    `json:"user_input"`
	AIText        string    `json:"ai_text"`
	CreatedAt     time.Time `json:"created_at"`
	VideoURL      *string   `json:"video_url"`
	VideoStatus   string    `json:"video_status"`
	VideoError    *string   `json:"video_error"`
	RecalledParts []int     `json:"recalled_parts"`
}

// PublicStoryRecord holds the strict column allowlist exposed on public share routes.
type PublicStoryRecord struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	IsPublic   bool     `json:"is_public"`
	Characters []string `json:"characters"`
}

// PublicPartRecord holds the strict column allowlist exposed for chapters on public share routes.
type PublicPartRecord struct {
	ID          string    `json:"id"`
	PartIndex   int       `json:"part_index"`
	UserInput   string    `json:"user_input"`
	AIText      string    `json:"ai_text"`
	CreatedAt   time.Time `json:"created_at"`
	VideoURL    *string   `json:"video_url"`
	VideoStatus string    `json:"video_status"`
}

// VideoStatusRecord reports the current rendering status for a chapter video.
type VideoStatusRecord struct {
	PartID      string  `json:"partId"`
	VideoStatus string  `json:"videoStatus"`
	VideoURL    *string `json:"videoUrl"`
	VideoError  *string `json:"videoError"`
}

// VideoPartInput supplies chapter prose and character context to the background video renderer.
type VideoPartInput struct {
	PartID     string
	AIText     string
	Memory     memory.StoryMemory
	Characters []string
	VideoURL   *string
}

// ListStories returns all stories owned by userID ordered by most recently updated first.
func (s *Store) ListStories(ctx context.Context, userID string) ([]StorySummaryRow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, title, updated_at, is_public, COALESCE(characters, '[]'::jsonb)
		FROM public.stories
		WHERE user_id = $1
		ORDER BY updated_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list stories: %w", err)
	}
	defer rows.Close()

	out := []StorySummaryRow{}
	for rows.Next() {
		var row StorySummaryRow
		var charsRaw []byte
		if err := rows.Scan(&row.ID, &row.Title, &row.UpdatedAt, &row.IsPublic, &charsRaw); err != nil {
			return nil, fmt.Errorf("scan story summary: %w", err)
		}
		chars, err := unmarshalCharacters(charsRaw)
		if err != nil {
			return nil, err
		}
		row.Characters = chars
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate story summaries: %w", err)
	}
	return out, nil
}

// GetStory fetches a story, all of its chapters ordered ascending, and its indexed chapter count,
// strictly scoped to userID.
func (s *Store) GetStory(ctx context.Context, userID, storyID string) (StoryRecord, []PartRecord, int, error) {
	story, err := s.getOwnedStory(ctx, userID, storyID)
	if err != nil {
		return StoryRecord{}, nil, 0, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT
			sp.id,
			sp.part_index,
			sp.user_input,
			sp.ai_text,
			sp.created_at,
			sp.video_url,
			COALESCE(sp.video_status, 'pending'),
			sp.video_error,
			COALESCE(sp.recalled_parts, '{}'::integer[]),
			(sp.embedding IS NOT NULL)
		FROM public.story_parts sp
		JOIN public.stories s ON s.id = sp.story_id
		WHERE sp.story_id = $1 AND s.user_id = $2
		ORDER BY sp.part_index ASC
	`, storyID, userID)
	if err != nil {
		return StoryRecord{}, nil, 0, fmt.Errorf("list story parts: %w", err)
	}
	defer rows.Close()

	parts := []PartRecord{}
	indexedCount := 0
	for rows.Next() {
		var part PartRecord
		var recalled []int
		var isIndexed bool
		if err := rows.Scan(
			&part.ID,
			&part.PartIndex,
			&part.UserInput,
			&part.AIText,
			&part.CreatedAt,
			&part.VideoURL,
			&part.VideoStatus,
			&part.VideoError,
			&recalled,
			&isIndexed,
		); err != nil {
			return StoryRecord{}, nil, 0, fmt.Errorf("scan story part: %w", err)
		}
		part.RecalledParts = nonNilInts(recalled)
		if isIndexed {
			indexedCount++
		}
		parts = append(parts, part)
	}
	if err := rows.Err(); err != nil {
		return StoryRecord{}, nil, 0, fmt.Errorf("iterate story parts: %w", err)
	}

	return story, parts, indexedCount, nil
}

// GetStoryForGenerate loads a story owned by userID and its last 5 chapters in chronological order.
func (s *Store) GetStoryForGenerate(ctx context.Context, userID, storyID string) (StoryRecord, []ai.PartContext, error) {
	story, err := s.getOwnedStory(ctx, userID, storyID)
	if err != nil {
		return StoryRecord{}, nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT sp.part_index, sp.user_input, sp.ai_text
		FROM public.story_parts sp
		JOIN public.stories s ON s.id = sp.story_id
		WHERE sp.story_id = $1 AND s.user_id = $2
		ORDER BY sp.part_index DESC
		LIMIT 5
	`, storyID, userID)
	if err != nil {
		return StoryRecord{}, nil, fmt.Errorf("load recent parts: %w", err)
	}
	defer rows.Close()

	recent := []ai.PartContext{}
	for rows.Next() {
		var p ai.PartContext
		if err := rows.Scan(&p.PartIndex, &p.UserInput, &p.AIText); err != nil {
			return StoryRecord{}, nil, fmt.Errorf("scan recent part: %w", err)
		}
		recent = append(recent, p)
	}
	if err := rows.Err(); err != nil {
		return StoryRecord{}, nil, fmt.Errorf("iterate recent parts: %w", err)
	}

	slices.Reverse(recent)
	return story, recent, nil
}

// CreateStoryAndPart atomically inserts a new chapter (and creates the parent story when storyID is nil).
// When storyID is non-nil, ownership by userID is verified and the story row is locked while computing nextIndex.
func (s *Store) CreateStoryAndPart(ctx context.Context, userID string, storyID *string, title, userInput, aiText string, recalledParts []int) (string, PartRecord, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", PartRecord{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var targetStoryID string
	if storyID == nil {
		err = tx.QueryRow(ctx, `
			INSERT INTO public.stories (user_id, title)
			VALUES ($1, $2)
			RETURNING id
		`, userID, title).Scan(&targetStoryID)
		if err != nil {
			return "", PartRecord{}, fmt.Errorf("create story: %w", err)
		}
	} else {
		err = tx.QueryRow(ctx, `
			SELECT id
			FROM public.stories
			WHERE id = $1 AND user_id = $2
			FOR UPDATE
		`, *storyID, userID).Scan(&targetStoryID)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", PartRecord{}, ErrNotFound
		}
		if err != nil {
			return "", PartRecord{}, fmt.Errorf("verify story ownership: %w", err)
		}
	}

	var nextIndex int
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(sp.part_index), 0) + 1
		FROM public.story_parts sp
		JOIN public.stories s ON s.id = sp.story_id
		WHERE sp.story_id = $1 AND s.user_id = $2
	`, targetStoryID, userID).Scan(&nextIndex)
	if err != nil {
		return "", PartRecord{}, fmt.Errorf("compute next part index: %w", err)
	}

	var part PartRecord
	var recalled []int
	err = tx.QueryRow(ctx, `
		INSERT INTO public.story_parts (story_id, part_index, user_input, ai_text, recalled_parts, video_status)
		VALUES ($1, $2, $3, $4, $5, 'pending')
		RETURNING id, part_index, user_input, ai_text, created_at, video_url, video_status, video_error, COALESCE(recalled_parts, '{}'::integer[])
	`, targetStoryID, nextIndex, userInput, aiText, nonNilInts(recalledParts)).Scan(
		&part.ID,
		&part.PartIndex,
		&part.UserInput,
		&part.AIText,
		&part.CreatedAt,
		&part.VideoURL,
		&part.VideoStatus,
		&part.VideoError,
		&recalled,
	)
	if err != nil {
		return "", PartRecord{}, fmt.Errorf("insert story part: %w", err)
	}
	part.RecalledParts = nonNilInts(recalled)

	if err := tx.Commit(ctx); err != nil {
		return "", PartRecord{}, fmt.Errorf("commit story part: %w", err)
	}
	return targetStoryID, part, nil
}

// UpdateStoryMemory persists the rolling summary, structured memory, and synced character names.
func (s *Store) UpdateStoryMemory(ctx context.Context, userID, storyID, summary string, summaryThroughPart int, mem memory.StoryMemory, characters []string) error {
	memJSON, err := json.Marshal(normalizeMemory(mem))
	if err != nil {
		return fmt.Errorf("marshal memory json: %w", err)
	}
	charsJSON, err := json.Marshal(nonNilStrings(characters))
	if err != nil {
		return fmt.Errorf("marshal characters json: %w", err)
	}

	tag, err := s.pool.Exec(ctx, `
		UPDATE public.stories
		SET summary = $1,
			summary_through_part = $2,
			memory = $3::jsonb,
			characters = $4::jsonb,
			updated_at = now()
		WHERE id = $5 AND user_id = $6
	`, summary, summaryThroughPart, string(memJSON), string(charsJSON), storyID, userID)
	if err != nil {
		return fmt.Errorf("update story memory: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// TouchStoryUpdatedAt bumps updated_at for a story owned by userID.
func (s *Store) TouchStoryUpdatedAt(ctx context.Context, userID, storyID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE public.stories
		SET updated_at = now()
		WHERE id = $1 AND user_id = $2
	`, storyID, userID)
	if err != nil {
		return fmt.Errorf("touch story updated_at: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetStoryPublic updates the public visibility flag for a story owned by userID.
func (s *Store) SetStoryPublic(ctx context.Context, userID, storyID string, isPublic bool) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE public.stories
		SET is_public = $1
		WHERE id = $2 AND user_id = $3
	`, isPublic, storyID, userID)
	if err != nil {
		return fmt.Errorf("set story visibility: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteStory removes a story owned by userID (and cascades to its parts).
func (s *Store) DeleteStory(ctx context.Context, userID, storyID string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM public.stories
		WHERE id = $1 AND user_id = $2
	`, storyID, userID)
	if err != nil {
		return fmt.Errorf("delete story: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetPublicStory returns a publicly shared story and its parts using an explicit column allowlist
// that omits summary, memory, embedding, recalled_parts, and video_error.
func (s *Store) GetPublicStory(ctx context.Context, storyID string) (PublicStoryRecord, []PublicPartRecord, error) {
	var story PublicStoryRecord
	var charsRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, title, is_public, COALESCE(characters, '[]'::jsonb)
		FROM public.stories
		WHERE id = $1 AND is_public = true
	`, storyID).Scan(&story.ID, &story.Title, &story.IsPublic, &charsRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublicStoryRecord{}, nil, ErrNotFound
	}
	if err != nil {
		return PublicStoryRecord{}, nil, fmt.Errorf("get public story: %w", err)
	}
	chars, err := unmarshalCharacters(charsRaw)
	if err != nil {
		return PublicStoryRecord{}, nil, err
	}
	story.Characters = chars

	rows, err := s.pool.Query(ctx, `
		SELECT
			sp.id,
			sp.part_index,
			sp.user_input,
			sp.ai_text,
			sp.created_at,
			sp.video_url,
			COALESCE(sp.video_status, 'pending')
		FROM public.story_parts sp
		JOIN public.stories s ON s.id = sp.story_id
		WHERE sp.story_id = $1 AND s.is_public = true
		ORDER BY sp.part_index ASC
	`, storyID)
	if err != nil {
		return PublicStoryRecord{}, nil, fmt.Errorf("list public story parts: %w", err)
	}
	defer rows.Close()

	parts := []PublicPartRecord{}
	for rows.Next() {
		var part PublicPartRecord
		if err := rows.Scan(
			&part.ID,
			&part.PartIndex,
			&part.UserInput,
			&part.AIText,
			&part.CreatedAt,
			&part.VideoURL,
			&part.VideoStatus,
		); err != nil {
			return PublicStoryRecord{}, nil, fmt.Errorf("scan public story part: %w", err)
		}
		parts = append(parts, part)
	}
	if err := rows.Err(); err != nil {
		return PublicStoryRecord{}, nil, fmt.Errorf("iterate public story parts: %w", err)
	}

	return story, parts, nil
}

// ClaimVideoJob atomically transitions an owned chapter video to processing when it is not
// already ready or processing.
func (s *Store) ClaimVideoJob(ctx context.Context, userID, partID string) (part VideoPartInput, started bool, alreadyReady bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return VideoPartInput{}, false, false, fmt.Errorf("begin video claim tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var videoStatus string
	var videoURL *string
	var memRaw []byte
	var charsRaw []byte
	err = tx.QueryRow(ctx, `
		SELECT
			sp.id,
			sp.ai_text,
			COALESCE(sp.video_status, 'pending'),
			sp.video_url,
			COALESCE(s.memory, '{"characters":[],"locations":[],"threads":[]}'::jsonb),
			COALESCE(s.characters, '[]'::jsonb)
		FROM public.story_parts sp
		JOIN public.stories s ON s.id = sp.story_id
		WHERE sp.id = $1 AND s.user_id = $2
		FOR UPDATE OF sp
	`, partID, userID).Scan(
		&part.PartID,
		&part.AIText,
		&videoStatus,
		&videoURL,
		&memRaw,
		&charsRaw,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return VideoPartInput{}, false, false, ErrNotFound
	}
	if err != nil {
		return VideoPartInput{}, false, false, fmt.Errorf("load part for video claim: %w", err)
	}

	part.Memory, err = unmarshalMemory(memRaw)
	if err != nil {
		return VideoPartInput{}, false, false, err
	}
	part.Characters, err = unmarshalCharacters(charsRaw)
	if err != nil {
		return VideoPartInput{}, false, false, err
	}

	if videoStatus == "ready" && videoURL != nil && *videoURL != "" {
		part.VideoURL = videoURL
		return part, false, true, nil
	}
	if videoStatus == "processing" {
		return part, false, false, nil
	}

	tag, err := tx.Exec(ctx, `
		UPDATE public.story_parts sp
		SET video_status = 'processing',
			video_error = NULL
		FROM public.stories s
		WHERE sp.id = $1
			AND sp.story_id = s.id
			AND s.user_id = $2
			AND COALESCE(sp.video_status, 'pending') <> 'processing'
			AND NOT (COALESCE(sp.video_status, 'pending') = 'ready' AND COALESCE(sp.video_url, '') <> '')
	`, partID, userID)
	if err != nil {
		return VideoPartInput{}, false, false, fmt.Errorf("claim video job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return part, false, false, nil
	}

	if err := tx.Commit(ctx); err != nil {
		return VideoPartInput{}, false, false, fmt.Errorf("commit video claim tx: %w", err)
	}
	return part, true, false, nil
}

// GetVideoStatus returns the video status fields for a chapter owned by userID.
func (s *Store) GetVideoStatus(ctx context.Context, userID, partID string) (VideoStatusRecord, error) {
	var rec VideoStatusRecord
	err := s.pool.QueryRow(ctx, `
		SELECT
			sp.id,
			COALESCE(sp.video_status, 'pending'),
			sp.video_url,
			sp.video_error
		FROM public.story_parts sp
		JOIN public.stories s ON s.id = sp.story_id
		WHERE sp.id = $1 AND s.user_id = $2
	`, partID, userID).Scan(&rec.PartID, &rec.VideoStatus, &rec.VideoURL, &rec.VideoError)
	if errors.Is(err, pgx.ErrNoRows) {
		return VideoStatusRecord{}, ErrNotFound
	}
	if err != nil {
		return VideoStatusRecord{}, fmt.Errorf("get video status: %w", err)
	}
	return rec, nil
}

// CompleteVideoJob marks a chapter video job ready with the final video URL.
func (s *Store) CompleteVideoJob(ctx context.Context, partID, videoURL string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE public.story_parts
		SET video_url = $1,
			video_status = 'ready',
			video_error = NULL
		WHERE id = $2
	`, videoURL, partID)
	if err != nil {
		return fmt.Errorf("complete video job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// FailVideoJob marks a chapter video job failed with an error message.
func (s *Store) FailVideoJob(ctx context.Context, partID, errMsg string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE public.story_parts
		SET video_status = 'failed',
			video_error = $1
		WHERE id = $2
	`, errMsg, partID)
	if err != nil {
		return fmt.Errorf("fail video job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) getOwnedStory(ctx context.Context, userID, storyID string) (StoryRecord, error) {
	var story StoryRecord
	var charsRaw []byte
	var memRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT
			id,
			title,
			is_public,
			COALESCE(characters, '[]'::jsonb),
			COALESCE(summary, ''),
			COALESCE(summary_through_part, 0),
			COALESCE(memory, '{"characters":[],"locations":[],"threads":[]}'::jsonb)
		FROM public.stories
		WHERE id = $1 AND user_id = $2
	`, storyID, userID).Scan(
		&story.ID,
		&story.Title,
		&story.IsPublic,
		&charsRaw,
		&story.Summary,
		&story.SummaryThroughPart,
		&memRaw,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoryRecord{}, ErrNotFound
	}
	if err != nil {
		return StoryRecord{}, fmt.Errorf("get story: %w", err)
	}

	story.Characters, err = unmarshalCharacters(charsRaw)
	if err != nil {
		return StoryRecord{}, err
	}
	story.Memory, err = unmarshalMemory(memRaw)
	if err != nil {
		return StoryRecord{}, err
	}
	return story, nil
}
