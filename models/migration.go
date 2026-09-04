package models

import (
	"time"
)

type ChatSession struct {
	ID        string    `json:"id,omitempty"`
	UserID    string    `json:"user_id" binding:"required"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

type SourceCitation struct {
	Filename string `json:"filename"`
	ChunkID  string `json:"chunk_id"`
	Content  string `json:"content"`
}

type ChatMessage struct {
	ID        string           `json:"id" db:"id"`
	SessionID string           `json:"session_id" db:"session_id"`
	Role      string           `json:"role" db:"role"`
	Content   string           `json:"content" db:"content"`
	Sources   []SourceCitation `json:"sources" db:"sources"` // Converti vers/depuis JSONB
	CreatedAt time.Time        `json:"created_at" db:"created_at"`
}

// DTO Requests
type CreateSessionRequest struct {
	UserID string `json:"user_id" binding:"required"`
	Title  string `json:"title"`
}

type UpdateSessionTitleRequest struct {
	Title string `json:"title" binding:"required"`
}

type ChatStreamRequest struct {
	SessionID string           `json:"session_id" binding:"required"`
	UserID    string           `json:"user_id" binding:"required"`
	Message   string           `json:"message" binding:"required"`
	History   []HistoryMessage `json:"history"`
}

type HistoryMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
