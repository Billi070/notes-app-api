package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/golang-jwt/jwt/v5"
)

func TestCreateNoteHandler(t *testing.T) {
	// Create a mock database.
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	// Prepare the request body.
	requestBody := `{
		"title": "  Printer issue  ",
		"content": "  The printer is offline  ",
		"category": "IT Support"
	}`
	req := httptest.NewRequest(
		http.MethodPost,
		"/notes",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")
	// Simulate an authenticated user.
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	// Tell the mock what SQL query and parameters to expect.
	createdAt := time.Date(2026, 10, 21, 10, 0, 0, 0, time.UTC)

	mock.ExpectQuery(regexp.QuoteMeta(
		"INSERT INTO notes (title, content, category, user_id) VALUES ($1, $2, $3, $4) RETURNING id, created_at",
	)).
		WithArgs("Printer issue", "The printer is offline", "IT Support", 7).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "created_at"}).
				AddRow(1, createdAt),
		)
	// Capture the HTTP response.
	recorder := httptest.NewRecorder()
	// Run the handler.
	createNoteHandler(db, recorder, req)
	// Check the HTTP status.
	if recorder.Code != http.StatusCreated {
		t.Fatalf(
			"expected status %d, got %d; body: %s",
			http.StatusCreated,
			recorder.Code,
			recorder.Body.String(),
		)
	}

	// Decode the response JSON.
	var note Note
	if err := json.NewDecoder(recorder.Body).Decode(&note); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	// Check the returned note.
	if note.ID != 1 {
		t.Errorf("expected ID 1, got %d", note.ID)
	}
	if note.Title != "Printer issue" {
		t.Errorf("expected trimmed title, got %q", note.Title)
	}
	if note.Content != "The printer is offline" {
		t.Errorf("expected trimmed content, got %q", note.Content)
	}
	if note.Category != "IT Support" {
		t.Errorf("expected category IT Support, got %q", note.Category)
	}
	// Check that the handler fulfilled the database expectation.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

func TestCreateNoteHandlerMissingTitle(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
		"title": "  ",
		"content": "The printer is offline",
		"category": "IT Support"
	}`
	req := httptest.NewRequest(
		http.MethodPost,
		"/notes",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)

	recorder := httptest.NewRecorder()
	createNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d; body: %s",
			http.StatusBadRequest,
			recorder.Code,
			recorder.Body.String(),
		)
	}
	if recorder.Body.String() != "Title is required\n" {
		t.Errorf(
			"expected error message %q, got %q",
			"Title is required\n",
			recorder.Body.String(),
		)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

func TestCreateNoteHandlerUnsupportedContentType(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
		"title": " my man  ",
		"content": "The printer is offline",
		"category": "IT Support"
	}`
	req := httptest.NewRequest(
		http.MethodPost,
		"/notes",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "text/plain")

	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)

	recorder := httptest.NewRecorder()
	createNoteHandler(db, recorder, req)

	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Errorf("expected status %d, got %d", http.StatusUnsupportedMediaType, recorder.Code)
	}
	if recorder.Body.String() != "Content-Type must be application/json\n" {
		t.Errorf("unexpected response body: %q", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

func TestCreateNoteHandlerEmptyBody(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := ""
	req := httptest.NewRequest(
		http.MethodPost,
		"/notes",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)

	recorder := httptest.NewRecorder()
	createNoteHandler(db, recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Request body is required\n" {
		t.Errorf("unexpected response body: %q", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

func TestCreateNoteHandlerInvalidJSON(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
	{"title": "Printer issue", 
	"content":
	}`
	req := httptest.NewRequest(
		http.MethodPost,
		"/notes",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)

	recorder := httptest.NewRecorder()
	createNoteHandler(db, recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Invalid JSON\n" {
		t.Errorf("unexpected response body: %q", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

func TestCreateNoteHandlerUnknownField(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
	{
	 "title": "Printer issue",
    "content": "The printer is offline",
    "category": "IT Support",
    "colour": "blue"
	}`
	req := httptest.NewRequest(
		http.MethodPost,
		"/notes",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)

	recorder := httptest.NewRecorder()
	createNoteHandler(db, recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Invalid JSON\n" {
		t.Errorf("unexpected response body: %q", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

func TestCreateNoteHandlerMultipleJSONObjects(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{"title": "Printer issue",
    "content": "The printer is offline",
    "category": "IT Support"}
	{"title": "Printer",
    "content": "The printer is litt",
    "category": "IT Support"}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/notes",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)

	recorder := httptest.NewRecorder()
	createNoteHandler(db, recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Request body must contain a single JSON object\n" {
		t.Errorf("unexpected response body: %q", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

func TestCreateNoteHandlerMissingContent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{"title": "Printer issue",
    "content": " ",
    "category": "IT Support"}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/notes",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)

	recorder := httptest.NewRecorder()
	createNoteHandler(db, recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Content is required\n" {
		t.Errorf("unexpected response body: %q", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

func TestCreateNoteHandlerDatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{"title":"Printer issue","content":"The printer is offline","category":"IT Support"}`
	req := httptest.NewRequest(
		http.MethodPost,
		"/notes",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	mock.ExpectQuery(regexp.QuoteMeta(
		"INSERT INTO notes (title, content, category, user_id) VALUES ($1, $2, $3, $4) RETURNING id, created_at",
	)).
		WithArgs("Printer issue", "The printer is offline", "IT Support", 7).
		WillReturnError(errors.New("database connection failed"))
	createNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d",
			http.StatusInternalServerError, recorder.Code)
	}
	if recorder.Body.String() != "Failed to create note\n" {
		t.Errorf("expected error message %q, got %q",
			"Failed to create note\n", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet database expectations: %v", err)
	}
}

func TestCreateNoteHandlerJSONWrongType(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{"hello"}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/notes",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)

	recorder := httptest.NewRecorder()
	createNoteHandler(db, recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Invalid JSON\n" {
		t.Errorf("unexpected response body: %q", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

func TestNotesRouteMethodNotAllowed(t *testing.T) {
	secret := "test-secret"
	t.Setenv("JWT_SECRET", secret)
	claims := Claims{
		UserID: 7,
		Email:  "test@example.com",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}
	req := httptest.NewRequest(http.MethodPut, "/notes", nil)
	req.Header.Set("Authorization", "Bearer "+tokenString)
	recorder := httptest.NewRecorder()
	mockDB, _, dbErr := sqlmock.New()
	if dbErr != nil {
		t.Fatalf("failed to create mock database: %v", dbErr)
	}
	defer mockDB.Close()
	mux := http.NewServeMux()
	registerNotesRoute(mux, mockDB)
	mux.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status %d, got %d",
			http.StatusMethodNotAllowed, recorder.Code)
	}
	if recorder.Body.String() != "Method not allowed\n" {
		t.Errorf("expected error message %q, got %q",
			"Method not allowed\n", recorder.Body.String())
	}
	if recorder.Header().Get("Allow") != "GET, POST" {
		t.Errorf("expected Allow header %q, got %q",
			"GET, POST", recorder.Header().Get("Allow"))
	}
}
