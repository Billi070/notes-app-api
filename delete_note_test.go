package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestDeleteNoteHandler(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	req := httptest.NewRequest(
		http.MethodDelete,
		"/notes/15",
		nil,
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	mock.ExpectExec(regexp.QuoteMeta(
		"DELETE FROM notes WHERE id = $1 AND user_id = $2",
	)).
		WithArgs(15, 7).
		WillReturnResult(sqlmock.NewResult(0, 1))
	recorder := httptest.NewRecorder()
	deleteNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusNoContent {
		t.Errorf("expected status %d, got %d",
			http.StatusNoContent, recorder.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled database expectations: %v", err)
	}
}

func TestDeleteNoteHandlerNotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	req := httptest.NewRequest(
		http.MethodDelete,
		"/notes/15",
		nil,
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	mock.ExpectExec(regexp.QuoteMeta(
		"DELETE FROM notes WHERE id = $1 AND user_id = $2",
	)).
		WithArgs(15, 7).
		WillReturnResult(sqlmock.NewResult(0, 0))
	recorder := httptest.NewRecorder()
	deleteNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d",
			http.StatusNotFound, recorder.Code)
	}
	if recorder.Body.String() != "Note not found\n" {
		t.Errorf("expected body %q, got %q",
			"Note not found\n", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled database expectations: %v", err)
	}
}

func TestDeleteNoteHandlerDatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	req := httptest.NewRequest(
		http.MethodDelete,
		"/notes/15",
		nil,
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	mock.ExpectExec(regexp.QuoteMeta(
		"DELETE FROM notes WHERE id = $1 AND user_id = $2",
	)).
		WithArgs(15, 7).
		WillReturnError(errors.New("database connection failed"))
	recorder := httptest.NewRecorder()
	deleteNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d",
			http.StatusInternalServerError, recorder.Code)
	}
	if recorder.Body.String() != "Failed to delete note\n" {
		t.Errorf("expected body %q, got %q",
			"Failed to delete note\n", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled database expectations: %v", err)
	}
}

func TestDeleteNoteHandlerRowsAffectedError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	req := httptest.NewRequest(
		http.MethodDelete,
		"/notes/15",
		nil,
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	mock.ExpectExec(regexp.QuoteMeta(
		"DELETE FROM notes WHERE id = $1 AND user_id = $2",
	)).
		WithArgs(15, 7).
		WillReturnResult(sqlmock.NewErrorResult(
			errors.New("failed to retrieve rows affected"),
		))
	recorder := httptest.NewRecorder()
	deleteNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d",
			http.StatusInternalServerError, recorder.Code)
	}
	if recorder.Body.String() != "Failed to check deleted note\n" {
		t.Errorf("expected body %q, got %q",
			"Failed to check deleted note\n", recorder.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled database expectations: %v", err)
	}
}

func TestDeleteNoteHandlerInvalidID(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock database: %v", err)
	}
	defer db.Close()
	req := httptest.NewRequest(
		http.MethodDelete,
		"/notes/abc",
		nil,
	)
	ctx := context.WithValue(req.Context(), userIDKey, 7)
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	deleteNoteHandler(db, recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
	if recorder.Body.String() != "Invalid note ID\n" {
		t.Errorf("expected body %q, got %q",
			"Invalid note ID\n", recorder.Body.String())
	}
}
