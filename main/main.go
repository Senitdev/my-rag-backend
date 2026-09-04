package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"my-rag-backend/handler"
	"my-rag-backend/repository"
	"my-rag-backend/service"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// OllamaEmbeddingClient implémente service.EmbeddingClient
type OllamaEmbeddingClient struct {
	baseURL    string
	modelName  string
	httpClient *http.Client
}

func NewOllamaEmbeddingClient(baseURL, modelName string) *OllamaEmbeddingClient {
	return &OllamaEmbeddingClient{
		baseURL:   baseURL,
		modelName: modelName,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *OllamaEmbeddingClient) GetEmbedding(ctx context.Context, text string) ([]float32, error) {
	payload := map[string]interface{}{
		"model":  c.modelName,
		"prompt": text,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("échec sérialisation JSON: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/embeddings", bytes.NewBuffer(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("impossible de joindre Ollama: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("statut d'erreur Ollama: %s", resp.Status)
	}

	var result struct {
		Embedding []float32 `json:"embedding"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("échec décodage réponse embedding: %w", err)
	}

	return result.Embedding, nil
}

func main() {
	// Charge le fichier .env si présent
	if err := godotenv.Load(); err != nil {
		log.Println("Note: aucun fichier .env trouvé, utilisation des variables d'environnement système")
	}

	uploadDir := "./storage/uploads"
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		log.Fatalf("erreur création dossier upload: %v", err)
	}

	// 1. Chargement des variables de configuration
	dbURL := os.Getenv("DATABASE_URL")
	urlOllama := os.Getenv("OLLAMA_URL")
	modelEmbed := os.Getenv("EMBEDDING_MODEL")

	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5436/bd_rag?sslmode=disable"
	}
	if urlOllama == "" {
		urlOllama = "http://localhost:11434"
	}
	if modelEmbed == "" {
		modelEmbed = "nomic-embed-text"
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("impossible de connecter à PostgreSQL: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("échec ping PostgreSQL: %v", err)
	}

	// 2. Instanciation des composants (Repositories -> Services -> Handlers)
	vectorRepo := repository.NewVectorRepository(pool)
	chatRepo := repository.NewChatRepository(pool) // ✅ Stocké dans chatRepo

	embeddingClient := NewOllamaEmbeddingClient(urlOllama, modelEmbed)
	ingestionService := service.NewIngestionService(vectorRepo, embeddingClient, uploadDir)

	docHandler := handler.NewDocumentHandler(ingestionService)
	// ✅ Injection correcte de chatRepo, ingestionService et urlOllama
	chatHandler := handler.NewChatHandler(chatRepo, ingestionService, urlOllama)

	// 3. Router Gin et Middlewares
	router := gin.Default()

	router.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "http://localhost:3000")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, DELETE, PATCH")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	// 4. Enregistrement des routes
	docHandler.RegisterRoutes(router)
	chatHandler.RegisterRoutes(router)

	log.Println("Serveur RAG démarré sur http://localhost:8080")
	if err := router.Run(":8080"); err != nil {
		log.Fatalf("échec démarrage serveur: %v", err)
	}
}
