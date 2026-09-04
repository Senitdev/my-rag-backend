package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"my-rag-backend/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ChatRepository struct {
	db *pgxpool.Pool
}

func NewChatRepository(db *pgxpool.Pool) *ChatRepository {
	return &ChatRepository{db: db}
}

// CreateSession crée une nouvelle session de chat pour un utilisateur
func (r *ChatRepository) CreateSession(ctx context.Context, userID string, title string) (*models.ChatSession, error) {
	if title == "" {
		title = "Nouvelle discussion"
	}
	fmt.Printf("Création session: userID=%s, title=%s\n", userID, title)
	query := `
		INSERT INTO chat_sessions (user_id, title)
		VALUES ($1, $2)
		RETURNING id, user_id, title, created_at, updated_at;
	`

	session := &models.ChatSession{}
	err := r.db.QueryRow(ctx, query, userID, title).Scan(
		&session.ID,
		&session.UserID,
		&session.Title,
		&session.CreatedAt,
		&session.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erreur création session: %w", err)
	}

	return session, nil
}

// GetUserSessions récupère toutes les sessions d'un utilisateur triées par date récente
func (r *ChatRepository) GetUserSessions(ctx context.Context, userID string) ([]models.ChatSession, error) {
	query := `
		SELECT id, user_id, title, created_at, updated_at
		FROM chat_sessions
		WHERE user_id = $1
		ORDER BY updated_at DESC;
	`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("erreur récupération sessions: %w", err)
	}
	defer rows.Close()

	var sessions []models.ChatSession
	for rows.Next() {
		var s models.ChatSession
		if err := rows.Scan(&s.ID, &s.UserID, &s.Title, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		sessions = append(sessions, s)
	}
	return sessions, nil
}

// RenameSession met à jour le titre d'une session
func (r *ChatRepository) RenameSession(ctx context.Context, sessionID, userID string, title string) error {
	query := `
		UPDATE chat_sessions
		SET title = $1, updated_at = NOW()
		WHERE id = $2 AND user_id = $3;
	`
	cmd, err := r.db.Exec(ctx, query, title, sessionID, userID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return fmt.Errorf("session non trouvée ou non autorisée")
	}
	return nil
}

// DeleteSession supprime une session et tous ses messages (ON DELETE CASCADE)
func (r *ChatRepository) DeleteSession(ctx context.Context, sessionID uuid.UUID, userID string) error {
	query := `DELETE FROM chat_sessions WHERE id = $1 AND user_id = $2;`
	cmd, err := r.db.Exec(ctx, query, sessionID, userID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return fmt.Errorf("session non trouvée ou non autorisée")
	}
	return nil
}

// SaveMessage enregistre un message utilisateur ou assistant
func (r *ChatRepository) SaveMessage(ctx context.Context, sessionID string, role, content string, sources []models.SourceCitation) (*models.ChatMessage, error) {

	sourcesJSON, err := json.Marshal(sources)
	if err != nil {
		return nil, err
	}

	query := `
		INSERT INTO chat_messages (session_id, role, content, sources)
		VALUES ($1, $2, $3, $4)
		RETURNING id, session_id, role, content, sources, created_at;
	`

	var msg models.ChatMessage
	var rawSources []byte

	err = r.db.QueryRow(ctx, query, sessionID, role, content, sourcesJSON).Scan(
		&msg.ID,
		&msg.SessionID,
		&msg.Role,
		&msg.Content,
		&rawSources,
		&msg.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erreur sauvegarde message: %w", err)
	}

	if len(rawSources) > 0 {
		_ = json.Unmarshal(rawSources, &msg.Sources)
	}

	return &msg, nil
}

// GetSessionMessages charge tout l'historique d'une session
func (r *ChatRepository) GetSessionMessages(ctx context.Context, sessionID string, userID string) ([]models.ChatMessage, error) {
	// Vérification de sécurité d'appartenance de la session
	var exists bool
	checkQuery := `SELECT EXISTS(SELECT 1 FROM chat_sessions WHERE id = $1 AND user_id = $2);`
	if err := r.db.QueryRow(ctx, checkQuery, sessionID, userID).Scan(&exists); err != nil || !exists {
		return nil, fmt.Errorf("session introuvable ou accès refusé")
	}

	query := `
		SELECT id, session_id, role, content, sources, created_at
		FROM chat_messages
		WHERE session_id = $1
		ORDER BY created_at ASC;
	`

	rows, err := r.db.Query(ctx, query, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []models.ChatMessage
	for rows.Next() {
		var m models.ChatMessage
		var rawSources []byte
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Role, &m.Content, &rawSources, &m.CreatedAt); err != nil {
			return nil, err
		}
		if len(rawSources) > 0 {
			_ = json.Unmarshal(rawSources, &m.Sources)
		}
		messages = append(messages, m)
	}
	return messages, nil
}
