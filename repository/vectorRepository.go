package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgvector "github.com/pgvector/pgvector-go"
)

type VectorSearchResult struct {
	ChunkID  string  `json:"chunk_id"`
	Content  string  `json:"content"`
	Filename string  `json:"filename"`
	Score    float64 `json:"score"`
}

type VectorRepository struct {
	pool *pgxpool.Pool
}

func NewVectorRepository(pool *pgxpool.Pool) *VectorRepository {
	return &VectorRepository{pool: pool}
}

func (r *VectorRepository) SaveDocumentAndChunks(ctx context.Context, docID, userID, filename, filePath string, chunks []string, embeddings [][]float32) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("échec début transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx,
		"INSERT INTO documents (id, user_id, filename, file_path) VALUES ($1, $2, $3, $4)",
		docID, userID, filename, filePath,
	)
	if err != nil {
		return fmt.Errorf("échec insertion document: %w", err)
	}

	for i, chunkContent := range chunks {
		chunkID := fmt.Sprintf("%s-chunk-%d", docID, i+1)
		vec := pgvector.NewVector(embeddings[i])

		_, err = tx.Exec(ctx,
			`INSERT INTO document_chunks (id, document_id, user_id, content, embedding) 
			 VALUES ($1, $2, $3, $4, $5)`,
			chunkID, docID, userID, chunkContent, vec,
		)
		if err != nil {
			return fmt.Errorf("échec insertion chunk %s: %w", chunkID, err)
		}
	}

	return tx.Commit(ctx)
}

func (r *VectorRepository) SearchSimilarChunks(ctx context.Context, userID string, queryEmbedding []float32, topK int) ([]VectorSearchResult, error) {
	vec := pgvector.NewVector(queryEmbedding)

	query := `
		SELECT 
			c.id, 
			c.content, 
			d.filename,
			1 - (c.embedding <=> $1) AS similarity_score
		FROM document_chunks c
		JOIN documents d ON c.document_id = d.id
		WHERE c.user_id = $2
		ORDER BY c.embedding <=> $1 ASC
		LIMIT $3
	`

	rows, err := r.pool.Query(ctx, query, vec, userID, topK)
	if err != nil {
		return nil, fmt.Errorf("échec recherche vectorielle: %w", err)
	}
	defer rows.Close()

	var results []VectorSearchResult
	for rows.Next() {
		var res VectorSearchResult
		if err := rows.Scan(&res.ChunkID, &res.Content, &res.Filename, &res.Score); err != nil {
			return nil, err
		}
		results = append(results, res)
	}

	return results, nil
}

func (r *VectorRepository) GetFilenamesByUserID(ctx context.Context, userID string) ([]string, error) {
	query := `
		SELECT filename 
		FROM documents 
		WHERE user_id = $1 
		ORDER BY created_at DESC;
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("erreur lors de la récupération des fichiers: %w", err)
	}
	defer rows.Close()

	filenames := []string{}
	for rows.Next() {
		var filename string
		if err := rows.Scan(&filename); err != nil {
			return nil, fmt.Errorf("erreur lors du scan du fichier: %w", err)
		}
		filenames = append(filenames, filename)
	}

	return filenames, rows.Err()
}

func (r *VectorRepository) DeleteDocumentByFilename(ctx context.Context, userID, filename string) (string, error) {
	query := `
		DELETE FROM documents 
		WHERE user_id = $1 AND filename = $2
		RETURNING file_path;
	`

	var filePath string
	err := r.pool.QueryRow(ctx, query, userID, filename).Scan(&filePath)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", fmt.Errorf("aucun document trouvé avec le nom '%s' pour cet utilisateur", filename)
		}
		return "", fmt.Errorf("erreur lors de la suppression du document: %w", err)
	}

	return filePath, nil
}
