package service

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"my-rag-backend/repository"

	"github.com/google/uuid"
)

type EmbeddingClient interface {
	GetEmbedding(ctx context.Context, text string) ([]float32, error)
}

type IngestionService struct {
	vectorRepo      *repository.VectorRepository
	embeddingClient EmbeddingClient
	uploadDir       string
}

func NewIngestionService(vectorRepo *repository.VectorRepository, embeddingClient EmbeddingClient, uploadDir string) *IngestionService {
	return &IngestionService{
		vectorRepo:      vectorRepo,
		embeddingClient: embeddingClient,
		uploadDir:       uploadDir,
	}
}

func (s *IngestionService) ListUserDocuments(ctx context.Context, userID string) ([]string, error) {
	return s.vectorRepo.GetFilenamesByUserID(ctx, userID)
}

func (s *IngestionService) DeleteDocument(ctx context.Context, userID, filename string) error {
	// 1. Suppression BDD
	filepaths, err := s.vectorRepo.DeleteDocumentByFilename(ctx, userID, filename)
	if err != nil {
		return err
	}
	// 2. Construction du chemin sécurisé (évite les failles de traversal)
	//safeFilename := filepath.Base(filename)
	// 3. Suppression physique
	if err := os.Remove(filepaths); err != nil && !os.IsNotExist(err) {
		log.Printf("Erreur nettoyage disque (%s): %v", filepaths, err)
	}

	return nil
}

func (s *IngestionService) SearchSimilarChunks(ctx context.Context, userID, queryText string, topK int) ([]repository.VectorSearchResult, error) {
	queryEmb, err := s.embeddingClient.GetEmbedding(ctx, queryText)
	if err != nil {
		return nil, fmt.Errorf("échec génération embedding requête: %w", err)
	}
	return s.vectorRepo.SearchSimilarChunks(ctx, userID, queryEmb, topK)
}

func (s *IngestionService) IngestDocument(ctx context.Context, userID, filename string, fileReader io.Reader, chunks []string) (string, error) {
	docID := uuid.New().String()

	savedFileName := fmt.Sprintf("%s_%s", docID, filename)
	filePath := filepath.Join(s.uploadDir, savedFileName)

	out, err := os.Create(filePath)
	if err != nil {
		return "", fmt.Errorf("échec création fichier: %w", err)
	}

	var success bool
	defer func() {
		out.Close()
		if !success {
			os.Remove(filePath)
		}
	}()

	if _, err := io.Copy(out, fileReader); err != nil {
		return "", fmt.Errorf("échec écriture fichier: %w", err)
	}

	if err := out.Sync(); err != nil {
		return "", fmt.Errorf("échec synchronisation disque: %w", err)
	}

	embeddings := make([][]float32, len(chunks))
	for i, chunkText := range chunks {
		emb, err := s.embeddingClient.GetEmbedding(ctx, chunkText)
		if err != nil {
			return "", fmt.Errorf("échec génération embedding (chunk %d): %w", i+1, err)
		}
		embeddings[i] = emb
	}

	err = s.vectorRepo.SaveDocumentAndChunks(ctx, docID, userID, filename, filePath, chunks, embeddings)
	if err != nil {
		return "", fmt.Errorf("échec enregistrement PostgreSQL / pgvector: %w", err)
	}

	success = true
	return docID, nil
}
