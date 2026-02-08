package storage

import (
	"os"
	"testing"
	"time"
)

func TestLastViewPersistence(t *testing.T) {
	// Create temp dir
	tmpDir, err := os.MkdirTemp("", "juler-storage-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create storage
	s, err := NewStorage(tmpDir)
	if err != nil {
		t.Fatalf("failed to create storage: %v", err)
	}

	// Set last view
	view := 2 // History view
	if err := s.SetLastView(view); err != nil {
		t.Fatalf("failed to set last view: %v", err)
	}

	// Verify in memory
	if got := s.GetLastView(); got != view {
		t.Errorf("GetLastView() = %d, want %d", got, view)
	}

	// Create new storage instance to verify persistence
	s2, err := NewStorage(tmpDir)
	if err != nil {
		t.Fatalf("failed to create storage 2: %v", err)
	}

	// Verify loaded from disk
	if got := s2.GetLastView(); got != view {
		t.Errorf("loaded GetLastView() = %d, want %d", got, view)
	}
}

func TestUpsertTaskToHistory(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "juler-storage-test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	s, err := NewStorage(tempDir)
	if err != nil {
		t.Fatalf("Failed to create storage: %v", err)
	}

	repo := Repository{
		Owner:    "test",
		Name:     "repo",
		SourceID: "src1",
	}
	if err := s.AddRepository(repo); err != nil {
		t.Fatalf("Failed to add repo: %v", err)
	}

	task1 := Task{
		ID:        "t1",
		SessionID: "s1",
		Prompt:    "prompt 1",
		CreatedAt: time.Now(),
		Status:    "active",
	}

	// 1. Initial add
	if err := s.UpsertTaskToHistory(0, task1); err != nil {
		t.Fatalf("Failed to upsert task 1: %v", err)
	}

	repos := s.GetRepositories()
	if len(repos[0].TaskHistory) != 1 {
		t.Errorf("Expected 1 task in history, got %d", len(repos[0].TaskHistory))
	}

	// 2. Update existing
	task1Updated := task1
	task1Updated.Status = "completed"
	if err := s.UpsertTaskToHistory(0, task1Updated); err != nil {
		t.Fatalf("Failed to update task 1: %v", err)
	}

	repos = s.GetRepositories()
	if len(repos[0].TaskHistory) != 1 {
		t.Errorf("Expected still 1 task in history, got %d", len(repos[0].TaskHistory))
	}
	if repos[0].TaskHistory[0].Status != "completed" {
		t.Errorf("Expected status 'completed', got %s", repos[0].TaskHistory[0].Status)
	}

	// 3. Add second task
	task2 := Task{
		ID:        "t2",
		SessionID: "s2",
		Prompt:    "prompt 2",
		CreatedAt: time.Now(),
		Status:    "active",
	}
	if err := s.UpsertTaskToHistory(0, task2); err != nil {
		t.Fatalf("Failed to upsert task 2: %v", err)
	}

	repos = s.GetRepositories()
	if len(repos[0].TaskHistory) != 2 {
		t.Errorf("Expected 2 tasks in history, got %d", len(repos[0].TaskHistory))
	}

	// 4. Test match by SourceSessionID
	task3 := Task{
		ID:              "t3",
		SessionID:       "s3_id",
		SourceSessionID: "s3_name",
		Prompt:          "prompt 3",
		CreatedAt:       time.Now(),
		Status:          "active",
	}
	if err := s.UpsertTaskToHistory(0, task3); err != nil {
		t.Fatalf("Failed to add task 3: %v", err)
	}

	task3Update := task3
	task3Update.Status = "completed"
	// Match by SourceSessionID
	if err := s.UpsertTaskToHistory(0, task3Update); err != nil {
		t.Fatalf("Failed to update task 3: %v", err)
	}

	repos = s.GetRepositories()
	if len(repos[0].TaskHistory) != 3 {
		t.Errorf("Expected 3 tasks in history, got %d", len(repos[0].TaskHistory))
	}
	
	found := false
	for _, t := range repos[0].TaskHistory {
		if t.SessionID == "s3_id" && t.Status == "completed" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Task 3 was not updated correctly")
	}
}
