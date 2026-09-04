package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"my-rag-backend/models"
	"my-rag-backend/repository"
	"my-rag-backend/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ChatRequest struct {
	UserID    string        `json:"user_id" binding:"required"`
	SessionID string        `json:"session_id"` // Requis pour associer les messages en BDD
	Message   string        `json:"message" binding:"required"`
	History   []ChatMessage `json:"history"`
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatHandler struct {
	repo             *repository.ChatRepository
	ingestionService *service.IngestionService
	ollamaURL        string
}

func NewChatHandler(repo *repository.ChatRepository, ingestionService *service.IngestionService, ollamaURL string) *ChatHandler {
	return &ChatHandler{
		repo:             repo,
		ingestionService: ingestionService,
		ollamaURL:        ollamaURL,
	}
}

func (h *ChatHandler) RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api")
	{
		api.POST("/chat", h.HandleChat)
		api.POST("/chats/session", h.CreateSession)
		api.GET("/chats", h.GetUserSessions)
		api.GET("/chats/session/:id/messages", h.GetSessionMessages)
		api.PATCH("/chats/session/:id", h.RenameSession)
		api.DELETE("/chats/session/:id", h.DeleteSession)
	}
}

func (h *ChatHandler) HandleChat(c *gin.Context) {
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payload invalide"})
		return
	}

	// 1. Sauvegarder le message utilisateur si session_id est fourni

	var err error
	if req.UserID != "" {

		if err == nil {
			_, _ = h.repo.SaveMessage(c.Request.Context(), req.UserID, "user", req.Message, nil)
		}
	}

	topK := 3
	chunks, err := h.ingestionService.SearchSimilarChunks(c.Request.Context(), req.UserID, req.Message, topK)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Erreur de recherche vectorielle: %v", err)})
		return
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("Access-Control-Allow-Origin", "*")

	if len(chunks) == 0 {
		noDocMsg := "Je n'ai trouvé aucun document correspondant à votre compte pour répondre à votre question."
		c.SSEvent("message", gin.H{"content": noDocMsg})
		c.Writer.Flush()

		return
	}

	var contextBuilder strings.Builder
	var citations []models.SourceCitation

	for _, chunk := range chunks {
		contextBuilder.WriteString(fmt.Sprintf("\n--- Extrait du document (%s) ---\n%s\n", chunk.Filename, chunk.Content))
		citations = append(citations, models.SourceCitation{
			Filename: chunk.Filename,
			ChunkID:  chunk.ChunkID,
			Content:  chunk.Content,
		})

	}

	var historyBuilder strings.Builder
	if len(req.History) > 0 {
		historyBuilder.WriteString("\n--- Historique récent ---\n")
		for _, msg := range req.History {
			historyBuilder.WriteString(fmt.Sprintf("%s: %s\n", msg.Role, msg.Content))
		}
	}

	systemPrompt := fmt.Sprintf(`Tu es un assistant IA d'entreprise. Réponds à la question de l'utilisateur en vous basant UNIQUEMENT sur les extraits ci-dessous.
Si l'information n'est pas dans le contexte, réponds honnêtement que tu ne trouves pas l'information dans les documents uploadés.

Contextes extraits :
%s
%s`, contextBuilder.String(), historyBuilder.String())

	c.SSEvent("sources", citations)
	c.Writer.Flush()

	// 2. Transmettre le flux Ollama et accumuler la réponse pour sauvegarde finale
	fullAssistantResponse, err := h.streamOllamaResponse(c.Request.Context(), c, systemPrompt, req.Message)
	if err != nil {
		c.SSEvent("error", gin.H{"error": err.Error()})
		c.Writer.Flush()
		return
	}

	// 3. Sauvegarder la réponse complète de l'assistant en BDD
	if req.UserID != "" && fullAssistantResponse != "" {
		msg, _ := h.repo.CreateSession(c.Request.Context(), req.UserID, req.Message) // Crée une session si elle n'existe pas
		fmt.Printf("Donne recu apres insertion%v :", msg.ID)

		_, err := h.repo.SaveMessage(c.Request.Context(), msg.ID, "assistant", fullAssistantResponse, citations)
		if err != nil {
			log.Printf("[ERROR] Échec enregistrement message user: %v", err)
		}
	}
}

func (h *ChatHandler) streamOllamaResponse(ctx context.Context, c *gin.Context, systemPrompt, userMessage string) (string, error) {
	payload := map[string]interface{}{
		"model":  "qwen2.5:1.5b",
		"system": systemPrompt,
		"prompt": userMessage,
		"stream": true,
	}

	bodyBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", h.ollamaURL+"/api/generate", bytes.NewBuffer(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var fullResponse strings.Builder
	decoder := json.NewDecoder(resp.Body)

	for {
		var ollamaResp struct {
			Response string `json:"response"`
			Done     bool   `json:"done"`
		}

		if err := decoder.Decode(&ollamaResp); err != nil {
			if err == io.EOF {
				break
			}
			return fullResponse.String(), err
		}

		if ollamaResp.Response != "" {
			fullResponse.WriteString(ollamaResp.Response)
			c.SSEvent("message", gin.H{
				"content": ollamaResp.Response,
			})
			c.Writer.Flush()
		}

		if ollamaResp.Done {
			c.SSEvent("done", "[DONE]")
			c.Writer.Flush()
			break
		}
	}

	return fullResponse.String(), nil
}

// POST /api/chats/session - Créer une session
func (h *ChatHandler) CreateSession(c *gin.Context) {
	var session models.ChatSession
	if err := c.ShouldBindJSON(&session); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Données invalides: " + err.Error()})
		return
	}

	createdSession, err := h.repo.CreateSession(c.Request.Context(), session.UserID, session.Title)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, createdSession)
}

// GET /api/chats?user_id=UUID - Lister les sessions d'un utilisateur
func (h *ChatHandler) GetUserSessions(c *gin.Context) {
	userID := c.Query("user_id")

	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id UUID invalide"})
		return
	}

	sessions, err := h.repo.GetUserSessions(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if sessions == nil {
		sessions = []models.ChatSession{}
	}

	c.JSON(http.StatusOK, sessions)
}

// GET /api/chats/session/:id/messages - Récupérer l'historique d'une session
func (h *ChatHandler) GetSessionMessages(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id UUID invalide"})
		return
	}

	userID := c.Query("user_id")

	messages, err := h.repo.GetSessionMessages(c.Request.Context(), sessionID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	if messages == nil {
		messages = []models.ChatMessage{}
	}

	c.JSON(http.StatusOK, messages)
}

// PATCH /api/chats/session/:id - Renommer la session
func (h *ChatHandler) RenameSession(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id invalide"})
		return
	}

	var session models.ChatSession
	if err := c.ShouldBindJSON(&session); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	session.ID = sessionID

	if err := h.repo.RenameSession(c.Request.Context(), sessionID, session.UserID, session.Title); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Titre mis à jour avec succès"})
}

// DELETE /api/chats/session/:id?user_id=UUID - Supprimer une session
func (h *ChatHandler) DeleteSession(c *gin.Context) {
	sessionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id invalide"})
		return
	}

	userID := c.Query("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id invalide"})
		return
	}

	if err := h.repo.DeleteSession(c.Request.Context(), sessionID, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Session supprimée avec succès"})
}
