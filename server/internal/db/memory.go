package db

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/pgvector/pgvector-go"
	"github.com/toxicbishop/lorebook/server/internal/ai"
)

// UnindexedPart represents a story chapter whose vector embedding has not been stored yet.
type UnindexedPart struct {
	ID        string
	UserInput string
	AIText    string
}

// MatchStoryParts performs cosine similarity recall over earlier chapters of an owned story,
// directly joining stories with s.user_id = $2 instead of calling the auth.uid()-dependent RPC.
// Returned chapters are re-sorted chronologically (ascending by PartIndex).
func (s *Store) MatchStoryParts(ctx context.Context, userID, storyID string, query []float32, maxPartIndex, limit int, minSimilarity float64) ([]ai.PartContext, error) {
	if len(query) == 0 || maxPartIndex < 1 {
		return []ai.PartContext{}, nil
	}
	if len(query) != VectorDimension {
		return nil, fmt.Errorf("query embedding dimension %d does not match vector(%d)", len(query), VectorDimension)
	}
	if limit < 1 {
		limit = 1
	} else if limit > 5 {
		limit = 5
	}

	vec := pgvector.NewVector(query)
	rows, err := s.pool.Query(ctx, `
		SELECT sp.part_index, sp.user_input, sp.ai_text
		FROM public.story_parts sp
		JOIN public.stories s ON s.id = sp.story_id
		WHERE sp.story_id = $1
			AND s.user_id = $2
			AND sp.part_index <= $3
			AND sp.embedding IS NOT NULL
			AND (1 - (sp.embedding <=> $4)) >= $5
		ORDER BY sp.embedding <=> $4 ASC
		LIMIT $6
	`, storyID, userID, maxPartIndex, vec, minSimilarity, limit)
	if err != nil {
		return nil, fmt.Errorf("match story parts: %w", err)
	}
	defer rows.Close()

	out := []ai.PartContext{}
	for rows.Next() {
		var p ai.PartContext
		if err := rows.Scan(&p.PartIndex, &p.UserInput, &p.AIText); err != nil {
			return nil, fmt.Errorf("scan matched story part: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate matched story parts: %w", err)
	}

	slices.SortFunc(out, func(a, b ai.PartContext) int {
		return cmp.Compare(a.PartIndex, b.PartIndex)
	})
	return out, nil
}

// SaveEmbedding stores a vector(1536) embedding for a chapter owned by userID.
func (s *Store) SaveEmbedding(ctx context.Context, userID, partID string, vec []float32) error {
	if len(vec) != VectorDimension {
		return fmt.Errorf("embedding dimension %d does not match vector(%d)", len(vec), VectorDimension)
	}

	tag, err := s.pool.Exec(ctx, `
		UPDATE public.story_parts sp
		SET embedding = $1
		FROM public.stories s
		WHERE sp.id = $2
			AND sp.story_id = s.id
			AND s.user_id = $3
	`, pgvector.NewVector(vec), partID, userID)
	if err != nil {
		return fmt.Errorf("save embedding: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListUnindexedParts returns up to limit oldest chapters missing embeddings for an owned story,
// optionally excluding excludePartID when non-empty.
func (s *Store) ListUnindexedParts(ctx context.Context, userID, storyID, excludePartID string, limit int) ([]UnindexedPart, error) {
	if limit <= 0 {
		return []UnindexedPart{}, nil
	}

	var (
		rows pgx.Rows
		err  error
	)
	if excludePartID != "" {
		rows, err = s.pool.Query(ctx, `
			SELECT sp.id, sp.user_input, sp.ai_text
			FROM public.story_parts sp
			JOIN public.stories s ON s.id = sp.story_id
			WHERE sp.story_id = $1
				AND s.user_id = $2
				AND sp.id <> $3
				AND sp.embedding IS NULL
			ORDER BY sp.part_index ASC
			LIMIT $4
		`, storyID, userID, excludePartID, limit)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT sp.id, sp.user_input, sp.ai_text
			FROM public.story_parts sp
			JOIN public.stories s ON s.id = sp.story_id
			WHERE sp.story_id = $1
				AND s.user_id = $2
				AND sp.embedding IS NULL
			ORDER BY sp.part_index ASC
			LIMIT $3
		`, storyID, userID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list unindexed parts: %w", err)
	}
	defer rows.Close()

	out := []UnindexedPart{}
	for rows.Next() {
		var p UnindexedPart
		if err := rows.Scan(&p.ID, &p.UserInput, &p.AIText); err != nil {
			return nil, fmt.Errorf("scan unindexed part: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate unindexed parts: %w", err)
	}
	return out, nil
}

// ListAgedParts returns chapters with part_index in (afterPart, throughPart] for an owned story,
// ordered ascending by part_index.
func (s *Store) ListAgedParts(ctx context.Context, userID, storyID string, afterPart, throughPart int) ([]ai.PartContext, error) {
	if throughPart <= afterPart {
		return []ai.PartContext{}, nil
	}

	rows, err := s.pool.Query(ctx, `
		SELECT sp.part_index, sp.user_input, sp.ai_text
		FROM public.story_parts sp
		JOIN public.stories s ON s.id = sp.story_id
		WHERE sp.story_id = $1
			AND s.user_id = $2
			AND sp.part_index > $3
			AND sp.part_index <= $4
		ORDER BY sp.part_index ASC
	`, storyID, userID, afterPart, throughPart)
	if err != nil {
		return nil, fmt.Errorf("list aged parts: %w", err)
	}
	defer rows.Close()

	out := []ai.PartContext{}
	for rows.Next() {
		var p ai.PartContext
		if err := rows.Scan(&p.PartIndex, &p.UserInput, &p.AIText); err != nil {
			return nil, fmt.Errorf("scan aged part: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate aged parts: %w", err)
	}
	return out, nil
}

// CountIndexedParts counts chapters with non-NULL embeddings for an owned story.
func (s *Store) CountIndexedParts(ctx context.Context, userID, storyID string) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM public.story_parts sp
		JOIN public.stories s ON s.id = sp.story_id
		WHERE sp.story_id = $1
			AND s.user_id = $2
			AND sp.embedding IS NOT NULL
	`, storyID, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count indexed parts: %w", err)
	}
	return count, nil
}
