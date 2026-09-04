package handler

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"my-rag-backend/service"

	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/ledongthuc/pdf"
	"golang.org/x/text/encoding/charmap"
)

type DocumentHandler struct {
	ingestionService *service.IngestionService
}

func NewDocumentHandler(ingestionService *service.IngestionService) *DocumentHandler {
	return &DocumentHandler{
		ingestionService: ingestionService,
	}
}

func (h *DocumentHandler) RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api/documents")
	{
		api.POST("/upload", h.UploadDocument)
		api.GET("/list", h.ListDocuments)
		api.DELETE("/delete/:filename", h.DeleteDocument)
	}
}

func (h *DocumentHandler) UploadDocument(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 10<<20)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Aucun fichier fourni ou fichier trop volumineux (max 10Mo)"})
		return
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if ext != ".txt" && ext != ".md" && ext != ".pdf" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Format non supporté. Seuls les fichiers .txt, .md et .pdf sont acceptés"})
		return
	}

	userID := c.DefaultPostForm("user_id", "default_user")

	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Impossible de lire le fichier uploadé"})
		return
	}
	defer file.Close()

	var fileText string
	if ext == ".pdf" {
		pdfText, err := extractTextFromPDF(file, fileHeader.Size)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Échec de l'extraction du PDF: %v", err)})
			return
		}
		fileText = pdfText
	} else {
		buf, err := io.ReadAll(file)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Erreur lors de la lecture du contenu texte"})
			return
		}
		fileText = string(buf)
	}
	// NETTOYAGE ET CONVERSION UTF-8 ICI :
	fileText = sanitizeUTF8(fileText)
	chunks := ChunkTextByWords(fileText, 300, 50)
	if len(chunks) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Le fichier est vide ou n'a pas pu être découpé"})
		return
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erreur de réinitialisation du curseur de fichier"})
		return
	}

	docID, err := h.ingestionService.IngestDocument(c.Request.Context(), userID, fileHeader.Filename, file, chunks)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Échec de l'ingestion: %v", err)})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":      "Fichier indexé avec succès",
		"document_id":  docID,
		"filename":     fileHeader.Filename,
		"chunks_count": len(chunks),
	})
}

func (h *DocumentHandler) ListDocuments(c *gin.Context) {
	userID := c.Query("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Le paramètre user_id est requis"})
		return
	}

	filenames, err := h.ingestionService.ListUserDocuments(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Erreur lors de la récupération: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user_id":   userID,
		"documents": filenames,
		"count":     len(filenames),
	})
}

func (h *DocumentHandler) DeleteDocument(c *gin.Context) {
	filename := c.Param("filename")
	userID := c.Query("user_id")

	if userID == "" || filename == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Les paramètres user_id et filename sont requis"})
		return
	}

	err := h.ingestionService.DeleteDocument(c.Request.Context(), userID, filename)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Échec de la suppression: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Document supprimé avec succès"})
}

func extractTextFromPDF(file io.ReaderAt, size int64) (string, error) {
	r, err := pdf.NewReader(file, size)
	if err != nil {
		return "", err
	}

	var builder strings.Builder
	totalPages := r.NumPage()

	for pageIndex := 1; pageIndex <= totalPages; pageIndex++ {
		p := r.Page(pageIndex)
		if p.V.IsNull() {
			continue
		}
		text, err := p.GetPlainText(nil)
		if err != nil {
			continue
		}
		builder.WriteString(text)
		builder.WriteString("\n\n")
	}

	return builder.String(), nil
}

func ChunkTextByWords(text string, wordsPerChunk int, overlap int) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	step := wordsPerChunk - overlap
	if step <= 0 {
		step = 1
	}

	var chunks []string
	for i := 0; i < len(words); i += step {
		end := i + wordsPerChunk
		if end > len(words) {
			end = len(words)
		}

		chunk := strings.Join(words[i:end], " ")
		if chunk != "" {
			chunks = append(chunks, chunk)
		}

		if end == len(words) {
			break
		}
	}

	return chunks
}

// sanitizeUTF8 garantit que la chaîne est une suite d'octets UTF-8 valide.
// Si elle contient du Latin-1/Windows-1252, elle tente de la convertir,
// puis nettoie tout caractère résiduel invalide.
func sanitizeUTF8(input string) string {
	if utf8.ValidString(input) {
		return input
	}

	// Tentative de conversion depuis Windows-1252 / ISO-8859-1 vers UTF-8
	decoder := charmap.Windows1252.NewDecoder()
	converted, err := decoder.String(input)
	if err == nil && utf8.ValidString(converted) {
		return converted
	}

	// Si la conversion échoue, on remplace les octets invalides par le caractère de remplacement Unicode ()
	return strings.ToValidUTF8(input, "")
}
