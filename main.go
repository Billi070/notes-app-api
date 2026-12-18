package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
)

type Note struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Category  string `json:"category"`
	CreatedAt string `json:"created_at"`
}
type User struct {
	ID           int    `json:"id"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
	CreatedAt    string `json:"created_at"`
}
type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type Claims struct {
	UserID int    `json:"user_id"`
	Email  string `json:"email"`
	jwt.RegisteredClaims
}
type contextKey string

const userIDKey contextKey = "userID"

func validateNote(note Note) string {
	note.Title = strings.TrimSpace(note.Title)
	note.Content = strings.TrimSpace(note.Content)
	if strings.TrimSpace(note.Title) == "" {
		return "Title is required"
	}
	if strings.TrimSpace(note.Content) == "" {
		return "Content is required"
	}
	return ""
}

func trimNote(note Note) Note {
	note.Title = strings.TrimSpace(note.Title)
	note.Content = strings.TrimSpace(note.Content)
	return note
}

func notesHandler(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(int)
	page := 1
	limit := 10
	if value := r.URL.Query().Get("page"); value != "" {
		parsedPage, err := strconv.Atoi(value)
		if err != nil || parsedPage < 1 {
			http.Error(w, "Invalid page", http.StatusBadRequest)
			return
		}
		page = parsedPage
	}
	if value := r.URL.Query().Get("limit"); value != "" {
		parsedLimit, err := strconv.Atoi(value)
		if err != nil || parsedLimit < 1 || parsedLimit > 100 {
			http.Error(w, "Limit must be between 1 and 100", http.StatusBadRequest)
			return
		}
		limit = parsedLimit
	}
	offset := (page - 1) * limit
	// rows, err := db.Query("SELECT id, title, content, category, created_at FROM notes WHERE user_id = $1", userID,)
	rows, err := db.Query(
		`SELECT id, title, content, category, created_at
     FROM notes
     WHERE user_id = $1
     ORDER BY created_at DESC, id DESC
     LIMIT $2 OFFSET $3`,
		userID, limit, offset,
	)
	if err != nil {
		http.Error(w, "Failed to get notes", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	// var notes []Note
	notes := []Note{}
	for rows.Next() {
		var note Note
		err := rows.Scan(
			&note.ID,
			&note.Title,
			&note.Content,
			&note.Category,
			&note.CreatedAt,
		)
		if err != nil {
			http.Error(w, "Failed to read note", http.StatusInternalServerError)
			return
		}
		notes = append(notes, note)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Failed to read notes", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(notes)
}

func createNoteHandler(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(int)
	var note Note
	contentType := r.Header.Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "application/json" {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&note)
	if err == io.EOF {
		http.Error(w, "Request body is required", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if err = decoder.Decode(&struct{}{}); err != io.EOF {
		http.Error(w, "Request body must contain a single JSON object", http.StatusBadRequest)
		return
	}
	// var extra json.RawMessage
	// if err = decoder.Decode(&extra); err != io.EOF {
	// 	http.Error(w, "Request body must contain a single JSON object", http.StatusBadRequest)
	// 	return
	// }
	note = trimNote(note)
	validationError := validateNote(note)
	if validationError != "" {
		http.Error(w, validationError, http.StatusBadRequest)
		return
	}
	err = db.QueryRow(
		"INSERT INTO notes (title, content, category, user_id) VALUES ($1, $2, $3, $4) RETURNING id, created_at",
		note.Title,
		note.Content,
		note.Category,
		userID,
	).Scan(&note.ID, &note.CreatedAt)
	if err != nil {
		http.Error(w, "Failed to create note", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(note)
}

func deleteNoteHandler(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.URL.Path, "/")
	id, err := strconv.Atoi(parts[2])
	if err != nil {
		http.Error(w, "Invalid note ID", http.StatusBadRequest)
		return
	}
	userID := r.Context().Value(userIDKey).(int)
	result, err := db.Exec(
		"DELETE FROM notes WHERE id = $1 AND user_id = $2",
		id, userID,
	)
	if err != nil {
		http.Error(w, "Failed to delete note", http.StatusInternalServerError)
		return
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "Failed to check deleted note", http.StatusInternalServerError)
		return
	}
	if rowsAffected == 0 {
		http.Error(w, "Note not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func updateNoteHandler(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.URL.Path, "/")
	id, err := strconv.Atoi(parts[2])
	if err != nil {
		http.Error(w, "Invalid note ID", http.StatusBadRequest)
		return
	}
	userID := r.Context().Value(userIDKey).(int)
	var note Note
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&note)
	if err == io.EOF {
		http.Error(w, "Request body is required", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if err = decoder.Decode(&struct{}{}); err != io.EOF {
		http.Error(w, "Request body must contain a single JSON object", http.StatusBadRequest)
		return
	}
	note = trimNote(note)
	validationError := validateNote(note)
	if validationError != "" {
		http.Error(w, validationError, http.StatusBadRequest)
		return
	}
	result, err := db.Exec(
		"UPDATE notes SET title = $1, content = $2, category = $3 WHERE id = $4 AND user_id = $5",
		note.Title,
		note.Content,
		note.Category,
		id,
		userID,
	)
	if err != nil {
		http.Error(w, "Failed to update note", http.StatusInternalServerError)
		return
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "Failed to check updated note", http.StatusInternalServerError)
		return
	}
	if rowsAffected == 0 {
		http.Error(w, "Note not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func registerHandler(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	var request RegisterRequest
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&request)
	if err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if err = decoder.Decode(&struct{}{}); err != io.EOF {
		http.Error(w, "Request body must contain a single JSON object", http.StatusBadRequest)
		return
	}
	// if strings.TrimSpace(request.Email) == "" {
	// 	http.Error(w, "Email is required", http.StatusBadRequest)
	// 	return
	// }
	request.Email = strings.TrimSpace(request.Email)
	request.Email = strings.ToLower(request.Email)
	if request.Email == "" {
		http.Error(w, "Email is required", http.StatusBadRequest)
		return
	}
	address, err := mail.ParseAddress(request.Email)
	if err != nil || address.Address != request.Email {
		http.Error(w, "Invalid email address", http.StatusBadRequest)
		return
	}
	if request.Password == "" {
		http.Error(w, "Password is required", http.StatusBadRequest)
		return
	}
	if len(request.Password) < 8 {
		http.Error(w, "Password must be at least 8 characters long", http.StatusBadRequest)
		return
	}
	hashedPassword, err := bcrypt.GenerateFromPassword(
		[]byte(request.Password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		http.Error(w, "Failed to hash password", http.StatusInternalServerError)
		return
	}
	var user User
	err = db.QueryRow(
		"INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id, email, created_at",
		request.Email, string(hashedPassword),
	).Scan(&user.ID, &user.Email, &user.CreatedAt)
	if err != nil {
		// fmt.Println("Create user error:", err)
		// http.Error(w, "Failed to create user", http.StatusInternalServerError)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			http.Error(w, "Email already registered", http.StatusConflict)
			return
		}
		http.Error(w, "Failed to create user", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(user)
}

func loginHandler(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	var request LoginRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&request)
	if err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if err = decoder.Decode(&struct{}{}); err != io.EOF {
		http.Error(w, "Request body must contain a single JSON object", http.StatusBadRequest)
		return
	}
	request.Email = strings.TrimSpace(request.Email)
	request.Email = strings.ToLower(request.Email)
	if strings.TrimSpace(request.Email) == "" {
		http.Error(w, "Email is required", http.StatusBadRequest)
		return
	}
	if request.Password == "" {
		http.Error(w, "Password is required", http.StatusBadRequest)
		return
	}
	var user User
	err = db.QueryRow(
		"SELECT id, email, password_hash, created_at FROM users WHERE email = $1",
		request.Email,
	).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.CreatedAt,
	)
	if err != nil {
		http.Error(w, "Invalid email or password", http.StatusUnauthorized)
		return
	}
	err = bcrypt.CompareHashAndPassword(
		[]byte(user.PasswordHash),
		[]byte(request.Password),
	)
	if err != nil {
		http.Error(w, "Invalid email or password", http.StatusUnauthorized)
		return
	}
	jwtSecret := os.Getenv("JWT_SECRET")
	claims := Claims{
		UserID: user.ID,
		Email:  user.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(jwtSecret))
	if err != nil {
		http.Error(w, "Failed to create token", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"token": tokenString,
	})
}

func authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "Authorization header is required", http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, "Authorization header must use Bearer token", http.StatusUnauthorized)
			return
		}
		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		jwtSecret := os.Getenv("JWT_SECRET")
		claims := &Claims{}
		token, err := jwt.ParseWithClaims(
			tokenString,
			claims,
			func(token *jwt.Token) (interface{}, error) {
				return []byte(jwtSecret), nil
			},
		)
		if err != nil {
			http.Error(w, "Invalid or expired token", http.StatusUnauthorized)
			return
		}
		if !token.Valid {
			http.Error(w, "Invalid or expired token", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), userIDKey, claims.UserID)
		r = r.WithContext(ctx)
		next.ServeHTTP(w, r)
	})
}

func searchNotesHandler(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(int)
	page := 1
	limit := 10
	if value := r.URL.Query().Get("page"); value != "" {
		parsedPage, err := strconv.Atoi(value)
		if err != nil || parsedPage < 1 {
			http.Error(w, "Invalid page", http.StatusBadRequest)
			return
		}
		page = parsedPage
	}
	if value := r.URL.Query().Get("limit"); value != "" {
		parsedLimit, err := strconv.Atoi(value)
		if err != nil || parsedLimit < 1 || parsedLimit > 100 {
			http.Error(w, "Limit must be between 1 and 100", http.StatusBadRequest)
			return
		}
		limit = parsedLimit
	}
	offset := (page - 1) * limit
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		http.Error(w, "Search query is required", http.StatusBadRequest)
		return
	}
	searchPattern := "%" + query + "%"
	rows, err := db.Query(`
		SELECT id, title, content, category, created_at
		FROM notes
		WHERE user_id = $1
		  AND (
			title ILIKE $2
			OR content ILIKE $2
			OR category ILIKE $2
		  )
		ORDER BY created_at DESC, id DESC
		 LIMIT $3 OFFSET $4
	`, userID, searchPattern, limit, offset)
	if err != nil {
		http.Error(w, "Failed to search notes", http.StatusInternalServerError)
		log.Printf("Search query error: %v", err)
		return
	}
	defer rows.Close()
	notes := []Note{}
	for rows.Next() {
		var note Note
		err := rows.Scan(
			&note.ID,
			&note.Title,
			&note.Content,
			&note.Category,
			&note.CreatedAt,
		)
		if err != nil {
			http.Error(w, "Failed to read note", http.StatusInternalServerError)
			return
		}
		notes = append(notes, note)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Failed to read notes", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(notes)
}

func notesCountHandler(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(int)
	var count int
	err := db.QueryRow(
		"SELECT COUNT(*) FROM notes WHERE user_id = $1",
		userID,
	).Scan(&count)
	if err != nil {
		log.Printf("Notes count query error: %v", err)
		http.Error(w, "Failed to count notes", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]int{
		"count": count,
	})
}

func registerNotesRoute(mux *http.ServeMux, db *sql.DB) {
	mux.Handle("/notes", authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			createNoteHandler(db, w, r)
			return
		}
		if r.Method == http.MethodGet {
			notesHandler(db, w, r)
			return
		}
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})))
}

func verifyWebhookSignature(payload []byte, signature string) bool {
	secret := os.Getenv("WEBHOOK_SECRET")
	if secret == "" || signature == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expectedSignature := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare(
		[]byte(expectedSignature),
		[]byte(signature),
	) == 1
}

func isValidWebhookEvent(eventType string) bool {
	switch eventType {
	case "payment.completed", "payment.failed":
		return true
	default:
		return false
	}
}

func webhookHandler(db *sql.DB, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Read the original request body
	// Limit the request body to 1 MiB
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	// Read the original request body
	payload, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			http.Error(w, "Request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Could not read request body", http.StatusBadRequest)
		return
	}
	// Verify the sender's signature
	timestampHeader := r.Header.Get("X-Webhook-Timestamp")
	// Convert the timestamp header into an integer
	timestamp, err := strconv.ParseInt(timestampHeader, 10, 64)
	if err != nil {
		http.Error(w, "Invalid timestamp", http.StatusBadRequest)
		return
	}
	// Allow timestamps within five minutes of the current time
	currentTime := time.Now().Unix()
	const tolerance int64 = 5 * 60
	if timestamp < currentTime-tolerance ||
		timestamp > currentTime+tolerance {
		http.Error(w, "Webhook timestamp outside allowed window", http.StatusUnauthorized)
		return
	}
	// Combine the original timestamp and request body
	signedPayload := []byte(timestampHeader + "." + string(payload))
	// Verify the signature against the combined data
	signature := r.Header.Get("X-Webhook-Signature")
	if !verifyWebhookSignature(signedPayload, signature) {
		http.Error(w, "Invalid signature", http.StatusUnauthorized)
		return
	}
	// Decode JSON only after signature verification
	var event struct {
		ID       string `json:"id"`
		Event    string `json:"event"`
		Amount   int    `json:"amount"`
		Customer string `json:"customer"`
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&event); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	eventID := strings.TrimSpace(event.ID)
	eventType := strings.TrimSpace(event.Event)
	customer := strings.TrimSpace(event.Customer)
	if eventID == "" || eventType == "" ||
		event.Amount <= 0 || customer == "" ||
		!isValidWebhookEvent(eventType) {
		http.Error(w, "Invalid webhook payload", http.StatusBadRequest)
		return
	}
	// Reject additional JSON values or unexpected trailing data
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	// Start database transaction
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("Could not start transaction: %v", err)
		http.Error(w, "Could not process webhook", http.StatusInternalServerError)
		return
	}
	// Roll back automatically if the transaction is not committed
	defer tx.Rollback()
	// Insert webhook event
	result, err := tx.ExecContext(
		r.Context(),
		`INSERT INTO webhook_events (event_id, event_type, amount, customer)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (event_id) DO NOTHING`,
		eventID,
		eventType,
		event.Amount,
		customer,
	)
	if err != nil {
		log.Printf("Could not save webhook event: %v", err)
		http.Error(w, "Could not process webhook", http.StatusInternalServerError)
		return
	}
	// Check whether the webhook was already received
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		log.Printf("Could not check affected rows: %v", err)
		http.Error(w, "Could not verify webhook processing", http.StatusInternalServerError)
		return
	}
	if rowsAffected == 0 {
		var existingEvent struct {
			EventType string
			Amount    int
			Customer  string
		}
		err := tx.QueryRowContext(
			r.Context(),
			`SELECT event_type, amount, customer
         FROM webhook_events
         WHERE event_id = $1`,
			eventID,
		).Scan(
			&existingEvent.EventType,
			&existingEvent.Amount,
			&existingEvent.Customer,
		)
		if err != nil {
			log.Printf("Could not retrieve existing webhook: %v", err)
			http.Error(w, "Could not verify existing webhook", http.StatusInternalServerError)
			return
		}
		if existingEvent.EventType != eventType ||
			existingEvent.Amount != event.Amount ||
			existingEvent.Customer != customer {
			log.Printf("Webhook payload mismatch for event ID: %s", eventID)
			http.Error(w, "Event ID conflict: payload does not match existing event",
				http.StatusConflict)
			return
		}
		log.Printf("Duplicate webhook ignored: %s", eventID)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Webhook already received"))
		return
	}
	// Insert corresponding payment record
	_, err = tx.ExecContext(
		r.Context(),
		`INSERT INTO payment_records (event_id, amount, customer)
		 VALUES ($1, $2, $3)`,
		eventID,
		event.Amount,
		customer,
	)
	if err != nil {
		log.Printf("Could not save payment record: %v", err)
		http.Error(w, "Could not process payment", http.StatusInternalServerError)
		return
	}
	// Commit both database operations
	err = tx.Commit()
	if err != nil {
		log.Printf("Could not commit transaction: %v", err)
		http.Error(w, "Could not complete transaction", http.StatusInternalServerError)
		return
	}
	log.Printf("Webhook and payment record saved: %s", eventID)
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("Webhook received and payment recorded"))
}

var user User

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env")
	}
	db, err := sql.Open("pgx", "postgres://apple@localhost:5432/notes_app?sslmode=disable")
	if err != nil {
		panic(err)
	}
	err = db.Ping()
	if err != nil {
		panic(err)
	}
	fmt.Println("Connected to PostgreSQL!")
	registerNotesRoute(http.DefaultServeMux, db)
	http.Handle("/notes/search", authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		searchNotesHandler(db, w, r)
	})))
	http.Handle("/notes/", authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deleteNoteHandler(db, w, r)
			return
		}
		if r.Method == http.MethodPut {
			updateNoteHandler(db, w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET, PUT, DELETE")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		parts := strings.Split(r.URL.Path, "/")
		id, err := strconv.Atoi(parts[2])
		if err != nil {
			http.Error(w, "Invalid note ID", http.StatusBadRequest)
			return
		}
		userID := r.Context().Value(userIDKey).(int)
		var note Note
		err = db.QueryRow(
			"SELECT id, title, content, category, created_at FROM notes WHERE id = $1 AND user_id = $2",
			id, userID,
		).Scan(
			&note.ID,
			&note.Title,
			&note.Content,
			&note.Category,
			&note.CreatedAt,
		)
		if err != nil {
			http.Error(w, "Note not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(note)
	})))
	http.Handle("/notes/count", authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		notesCountHandler(db, w, r)
	})))
	http.HandleFunc("/register", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		registerHandler(db, w, r)
	})
	http.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		loginHandler(db, w, r)
	})
	http.HandleFunc("/webhook", func(w http.ResponseWriter, r *http.Request) {
		webhookHandler(db, w, r)
	})
	http.ListenAndServe(":8080", nil)
}
