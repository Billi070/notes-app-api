package main
import "testing"
func TestValidateNote(t *testing.T) {
	tests := []struct {
		name        string
		title       string
		content     string
		wantErr     bool
		wantMessage string
	}{
		{
			name:        "valid note",
			title:       "Printer issue",
			content:     "The printer is offline",
			wantErr:     false,
			wantMessage: "",
		},
		{
			name:        "missing title",
			title:       "",
			content:     "The printer is offline",
			wantErr:     true,
			wantMessage: "Title is required",
		},
		{
			name:        "missing content",
			title:       "Printer issue",
			content:     "",
			wantErr:     true,
			wantMessage: "Content is required",
		},
        {
    name:        "title contains only spaces",
    title:       "   ",
    content:     "The printer is offline",
    wantErr:     true,
    wantMessage: "Title is required",
},
{
    name:        "content contains only spaces",
    title:       "Printer issue",
    content:     "   ",
    wantErr:     true,
    wantMessage: "Content is required",
},
{
    name:        "title has spaces around text",
    title:       "  Printer issue  ",
    content:     "The printer is offline",
    wantErr:     false,
    wantMessage: "",
},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			note := Note{
				Title:   tt.title,
				Content: tt.content,
			}
			err := validateNote(note)
			if (err != "") != tt.wantErr {
				t.Errorf("validateNote() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != tt.wantMessage {
				t.Errorf("validateNote() error = %q, wantMessage %q", err, tt.wantMessage)
			}
		})
	}
}

func TestTrimNote(t *testing.T) {
    note := Note{
        Title:   "  Printer issue  ",
        Content: "  The printer is offline  ",
    }
    got := trimNote(note)
    if got.Title != "Printer issue" {
        t.Errorf("trimNote() title = %q, want %q", got.Title, "Printer issue")
    }
    if got.Content != "The printer is offline" {
        t.Errorf("trimNote() content = %q, want %q", got.Content, "The printer is offline")
    }
}

func TestTrimNoteWithWhitespaceOnlyTitle(t *testing.T) {
    note := Note{
        Title:   "   ",
        Content: "The printer is offline",
    }
    got := trimNote(note)
    err := validateNote(got)
    if got.Title != "" {
        t.Errorf("trimNote() title = %q, want empty string", got.Title)
    }
    if err != "Title is required" {
        t.Errorf("validateNote() error = %q, want %q", err, "Title is required")
    }
}

func TestTrimNoteWithWhitespaceOnlyContent(t *testing.T) {
    note := Note{
        Title:   "Printer issue",
        Content: "   ",
    }
    got := trimNote(note)
    err := validateNote(got)
    if got.Content != "" {
        t.Errorf("trimNote() content = %q, want empty string", got.Content)
    }
    if err != "Content is required" {
        t.Errorf("validateNote() error = %q, want %q", err, "Content is required")
    }
}