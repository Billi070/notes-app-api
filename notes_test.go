package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNotesHandler(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	createdAt := time.Date(
		2026, 10, 30, 12, 0, 0, 0, time.UTC,
	)
	req := httptest.NewRequest(
		http.MethodGet,
		"/notes",
		nil,
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, title, content, category, created_at
     FROM notes
     WHERE user_id = $1
     ORDER BY created_at DESC, id DESC
     LIMIT $2 OFFSET $3`,
	)).
		WithArgs(7, 10, 0).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"title",
				"content",
				"category",
				"created_at",
			}).
				AddRow(1, "First note", "First content", "Work", createdAt).
				AddRow(2, "Second note", "Second content", "Personal", createdAt),
		)
	recorder := httptest.NewRecorder()
	notesHandler(db, recorder, req)
	if recorder.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d",
			http.StatusOK, recorder.Code)
	}
	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q",
			recorder.Header().Get("Content-Type"))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled database expectations: %v", err)
	}
}

func TestNotesHandlerPagination(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()

	req := httptest.NewRequest(
		http.MethodGet,
		"/notes?page=2&limit=5",
		nil,
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, title, content, category, created_at
     FROM notes
     WHERE user_id = $1
     ORDER BY created_at DESC, id DESC
     LIMIT $2 OFFSET $3`,
	)).
		WithArgs(7, 5, 5).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"title",
				"content",
				"category",
				"created_at",
			}),
		)
	recorder := httptest.NewRecorder()
	notesHandler(db, recorder, req)
	if recorder.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d",
			http.StatusOK, recorder.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled database expectations: %v", err)
	}
}

func TestNotesHandlerInvalidPage(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    req := httptest.NewRequest(http.MethodGet, "/notes?page=abc", nil)
    ctx := context.WithValue(req.Context(), userIDKey, 7)
    req = req.WithContext(ctx)
    recorder := httptest.NewRecorder()
    notesHandler(db, recorder, req)
    if recorder.Code != http.StatusBadRequest {
        t.Errorf("expected status %d, got %d",
            http.StatusBadRequest, recorder.Code)
    }
    if recorder.Body.String() != "Invalid page\n" {
        t.Errorf("unexpected response body: %q", recorder.Body.String())
    }
    if err := mock.ExpectationsWereMet(); err != nil {
        t.Errorf("unmet expectations: %v", err)
    }
}

func TestNotesHandlerPageZero(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    req := httptest.NewRequest(http.MethodGet, "/notes?page=0", nil)
    ctx := context.WithValue(req.Context(), userIDKey, 7)
    req = req.WithContext(ctx)
    recorder := httptest.NewRecorder()
    notesHandler(db, recorder, req)
    if recorder.Code != http.StatusBadRequest {
        t.Errorf("expected status %d, got %d",
            http.StatusBadRequest, recorder.Code)
    }
    if recorder.Body.String() != "Invalid page\n" {
        t.Errorf("unexpected response body: %q", recorder.Body.String())
    }
    if err := mock.ExpectationsWereMet(); err != nil {
        t.Errorf("unmet expectations: %v", err)
    }
}

func TestNotesHandlerNegativePage(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    req := httptest.NewRequest(http.MethodGet, "/notes?page=-1", nil)
    ctx := context.WithValue(req.Context(), userIDKey, 7)
    req = req.WithContext(ctx)
    recorder := httptest.NewRecorder()
    notesHandler(db, recorder, req)
    if recorder.Code != http.StatusBadRequest {
        t.Errorf("expected status %d, got %d",
            http.StatusBadRequest, recorder.Code)
    }
    if recorder.Body.String() != "Invalid page\n" {
        t.Errorf("unexpected response body: %q", recorder.Body.String())
    }
    if err := mock.ExpectationsWereMet(); err != nil {
        t.Errorf("unmet expectations: %v", err)
    }
}

func TestNotesHandlerInvalidLimit(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    req := httptest.NewRequest(http.MethodGet, "/notes?limit=abc", nil)
    ctx := context.WithValue(req.Context(), userIDKey, 7)
    req = req.WithContext(ctx)
    recorder := httptest.NewRecorder()
    notesHandler(db, recorder, req)
    if recorder.Code != http.StatusBadRequest {
        t.Errorf("expected status %d, got %d",
            http.StatusBadRequest, recorder.Code)
    }
    if recorder.Body.String() != "Limit must be between 1 and 100\n" {
        t.Errorf("unexpected response body: %q", recorder.Body.String())
    }
    if err := mock.ExpectationsWereMet(); err != nil {
        t.Errorf("unmet expectations: %v", err)
    }
}

func TestNotesHandlerLimitZero(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    req := httptest.NewRequest(http.MethodGet, "/notes?limit=0", nil)
    ctx := context.WithValue(req.Context(), userIDKey, 7)
    req = req.WithContext(ctx)
    recorder := httptest.NewRecorder()
    notesHandler(db, recorder, req)
    if recorder.Code != http.StatusBadRequest {
        t.Errorf("expected status %d, got %d",
            http.StatusBadRequest, recorder.Code)
    }
    if recorder.Body.String() != "Limit must be between 1 and 100\n" {
        t.Errorf("unexpected response body: %q", recorder.Body.String())
    }
    if err := mock.ExpectationsWereMet(); err != nil {
        t.Errorf("unmet expectations: %v", err)
    }
}

func TestNotesHandlerNegativeLimit(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    req := httptest.NewRequest(http.MethodGet, "/notes?limit=-5", nil)
    ctx := context.WithValue(req.Context(), userIDKey, 7)
    req = req.WithContext(ctx)
    recorder := httptest.NewRecorder()
    notesHandler(db, recorder, req)
    if recorder.Code != http.StatusBadRequest {
        t.Errorf("expected status %d, got %d",
            http.StatusBadRequest, recorder.Code)
    }
    if recorder.Body.String() != "Limit must be between 1 and 100\n" {
        t.Errorf("unexpected response body: %q", recorder.Body.String())
    }
    if err := mock.ExpectationsWereMet(); err != nil {
        t.Errorf("unmet expectations: %v", err)
    }
}

func TestNotesHandlerDatabaseError(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    req := httptest.NewRequest(http.MethodGet, "/notes", nil)
    ctx := context.WithValue(req.Context(), userIDKey, 7)
    req = req.WithContext(ctx)
    mock.ExpectQuery(regexp.QuoteMeta(
        `SELECT id, title, content, category, created_at
     FROM notes
     WHERE user_id = $1
     ORDER BY created_at DESC, id DESC
     LIMIT $2 OFFSET $3`,
    )).
        WithArgs(7, 10, 0).
        WillReturnError(fmt.Errorf("database connection failed"))
    recorder := httptest.NewRecorder()
    notesHandler(db, recorder, req)
    if recorder.Code != http.StatusInternalServerError {
        t.Errorf("expected status %d, got %d",
            http.StatusInternalServerError, recorder.Code)
    }
    if recorder.Body.String() != "Failed to get notes\n" {
        t.Errorf("unexpected response body: %q", recorder.Body.String())
    }
    if err := mock.ExpectationsWereMet(); err != nil {
        t.Errorf("unmet expectations: %v", err)
    }
}

func TestNotesHandlerScanError(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    req := httptest.NewRequest(http.MethodGet, "/notes", nil)
    ctx := context.WithValue(req.Context(), userIDKey, 7)
    req = req.WithContext(ctx)
    mock.ExpectQuery(regexp.QuoteMeta(
        `SELECT id, title, content, category, created_at
     FROM notes
     WHERE user_id = $1
     ORDER BY created_at DESC, id DESC
     LIMIT $2 OFFSET $3`,
    )).
        WithArgs(7, 10, 0).
        WillReturnRows(sqlmock.NewRows([]string{
            "id", "title", "content", "category", "created_at",
        }).AddRow("not-an-integer", "First note", "Content", "Work",
            time.Now()))
    recorder := httptest.NewRecorder()
    notesHandler(db, recorder, req)
    if recorder.Code != http.StatusInternalServerError {
        t.Errorf("expected status %d, got %d",
            http.StatusInternalServerError, recorder.Code)
    }
    if recorder.Body.String() != "Failed to read note\n" {
        t.Errorf("unexpected response body: %q", recorder.Body.String())
    }
    if err := mock.ExpectationsWereMet(); err != nil {
        t.Errorf("unmet expectations: %v", err)
    }
}

func TestNotesHandlerEmptyResult(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    req := httptest.NewRequest(http.MethodGet, "/notes", nil)
    ctx := context.WithValue(req.Context(), userIDKey, 7)
    req = req.WithContext(ctx)
    mock.ExpectQuery(regexp.QuoteMeta(
        `SELECT id, title, content, category, created_at
     FROM notes
     WHERE user_id = $1
     ORDER BY created_at DESC, id DESC
     LIMIT $2 OFFSET $3`,
    )).
        WithArgs(7, 10, 0).
        WillReturnRows(sqlmock.NewRows([]string{
            "id", "title", "content", "category", "created_at",
        }))
    recorder := httptest.NewRecorder()
    notesHandler(db, recorder, req)
    if recorder.Code != http.StatusOK {
        t.Errorf("expected status %d, got %d",
            http.StatusOK, recorder.Code)
    }
    if recorder.Body.String() != "[]\n" {
        t.Errorf("expected empty JSON array, got %q", recorder.Body.String())
    }
    if recorder.Header().Get("Content-Type") != "application/json" {
        t.Errorf("unexpected content type: %s",
            recorder.Header().Get("Content-Type"))
    }
    if err := mock.ExpectationsWereMet(); err != nil {
        t.Errorf("unmet expectations: %v", err)
    }
}