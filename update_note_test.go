package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestUpdateNoteHandler(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
		"title": "  Updated title  ",
		"content": "  Updated content  ",
		"category": "Work"
	}`
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	mock.ExpectExec(regexp.QuoteMeta(
		"UPDATE notes SET title = $1, content = $2, category = $3 WHERE id = $4 AND user_id = $5",
	)).
		WithArgs("Updated title", "Updated content", "Work", 15, 7).
		WillReturnResult(sqlmock.NewResult(0, 1))
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusNoContent {
		t.Errorf("expected status %d, got %d; body: %s",
			http.StatusNoContent, recorder.Code, recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled database expectations: %v", err)
	}
}

func TestUpdateNoteHandlerDatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
		"title": "Updated title",
		"content": "Updated content",
		"category": "Work"
	}`
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		bytes.NewBufferString(requestBody),
	)
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	mock.ExpectExec(regexp.QuoteMeta(
		"UPDATE notes SET title = $1, content = $2, category = $3 WHERE id = $4 AND user_id = $5",
	)).
		WithArgs("Updated title", "Updated content", "Work", 15, 7).
		WillReturnError(errors.New("database connection failed"))
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d",
			http.StatusInternalServerError, recorder.Code)
	}
	if recorder.Body.String() != "Failed to update note\n" {
		t.Errorf("expected body %q, got %q",
			"Failed to update note\n", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled database expectations: %v", err)
	}
}

func TestUpdateNoteHandlerInvalidID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/abc",
		bytes.NewBufferString(`{"title":"Updated title","content":"Updated content","category":"Work"}`),
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Invalid note ID\n" {
		t.Errorf("expected body %q, got %q",
			"Invalid note ID\n", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled database expectations: %v", err)
	}
}

func TestUpdateNoteHandlerEmptyBody(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		nil,
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Request body is required\n" {
		t.Errorf("expected body %q, got %q",
			"Request body is required\n", recorder.Body.String())
	}
}

func TestUpdateNoteHandlerInvalidJSON(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		bytes.NewBufferString(`{"title": "Updated title", "content": `),
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Invalid JSON\n" {
		t.Errorf("expected body %q, got %q",
			"Invalid JSON\n", recorder.Body.String())
	}
}

func TestUpdateNoteHandlerMissingTitle(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
		"title": "",
		"content": "Updated content",
		"category": "Work"
	}`
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		bytes.NewBufferString(requestBody),
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Title is required\n" {
		t.Errorf("expected body %q, got %q",
			"Title is required\n", recorder.Body.String())
	}
}

func TestUpdateNoteHandlerMissingContent(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
		"title": "Updated title",
		"content": "",
		"category": "Work"
	}`
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		bytes.NewBufferString(requestBody),
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Content is required\n" {
		t.Errorf("expected body %q, got %q",
			"Content is required\n", recorder.Body.String())
	}
}

func TestUpdateNoteHandlerRowsAffectedError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
		"title": "Updated title",
		"content": "Updated content",
		"category": "Work"
	}`
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		bytes.NewBufferString(requestBody),
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	mock.ExpectExec(regexp.QuoteMeta(
		"UPDATE notes SET title = $1, content = $2, category = $3 WHERE id = $4 AND user_id = $5",
	)).
		WithArgs("Updated title", "Updated content", "Work", 15, 7).
		WillReturnResult(sqlmock.NewErrorResult(
			errors.New("failed to retrieve rows affected"),
		))
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d",
			http.StatusInternalServerError, recorder.Code)
	}
	if recorder.Body.String() != "Failed to check updated note\n" {
		t.Errorf("expected body %q, got %q",
			"Failed to check updated note\n", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled database expectations: %v", err)
	}
}

func TestUpdateNoteHandlerUnknownField(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
		"title": "Updated title",
		"content": "Updated content",
		"category": "Work",
		"unexpected": "value"
	}`
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		bytes.NewBufferString(requestBody),
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Invalid JSON\n" {
		t.Errorf("expected body %q, got %q",
			"Invalid JSON\n", recorder.Body.String())
	}
}

func TestUpdateNoteHandlerMultipleJSONObjects(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{"title":"First title","content":"First content"} {"title":"Second title","content":"Second content"}`
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		bytes.NewBufferString(requestBody),
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Request body must contain a single JSON object\n" {
		t.Errorf("expected body %q, got %q",
			"Request body must contain a single JSON object\n",
			recorder.Body.String())
	}
}

func TestUpdateNoteHandlerWhitespaceOnlyTitle(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
		"title": "   ",
		"content": "Valid content",
		"category": "Work"
	}`
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		bytes.NewBufferString(requestBody),
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Title is required\n" {
		t.Errorf("expected body %q, got %q",
			"Title is required\n", recorder.Body.String())
	}
}


func TestUpdateNoteHandlerWhitespaceOnlyContent(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	requestBody := `{
		"title": "Valid title",
		"content": "   ",
		"category": "Work"
	}`
	req := httptest.NewRequest(
		http.MethodPut,
		"/notes/15",
		bytes.NewBufferString(requestBody),
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	updateNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Content is required\n" {
		t.Errorf("expected body %q, got %q",
			"Content is required\n", recorder.Body.String())
	}
}




