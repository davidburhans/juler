package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Storage handles persistence of application data
type Storage struct {
	dataDir string
	state   *AppState
	mu      sync.RWMutex

	subscribers []func()
	subMu       sync.Mutex
}

// NewStorage creates a new storage instance
func NewStorage(dataDir string) (*Storage, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	s := &Storage{
		dataDir: dataDir,
		state: &AppState{
			Config:       DefaultConfig(),
			Repositories: []Repository{},
		},
	}

	// Try to load existing state
	if err := s.Load(); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to load state: %w", err)
	}

	return s, nil
}

func (s *Storage) stateFilePath() string {
	return filepath.Join(s.dataDir, "state.json")
}

// Load loads the state from disk
func (s *Storage) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.stateFilePath())
	if err != nil {
		return err
	}

	var state AppState
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("failed to parse state: %w", err)
	}

	s.state = &state
	return nil
}

// Save persists the state to disk
func (s *Storage) Save() error {
	err := func() error {
		s.mu.Lock()
		defer s.mu.Unlock()

		data, err := json.MarshalIndent(s.state, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal state: %w", err)
		}

		if err := os.WriteFile(s.stateFilePath(), data, 0644); err != nil {
			return fmt.Errorf("failed to write state: %w", err)
		}

		return nil
	}()

	if err == nil {
		s.Notify()
	}

	return err
}

// Subscribe registers a callback to be called when the state changes
func (s *Storage) Subscribe(cb func()) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	s.subscribers = append(s.subscribers, cb)
}

// Notify triggers all registered callbacks
func (s *Storage) Notify() {
	s.subMu.Lock()
	subs := make([]func(), len(s.subscribers))
	copy(subs, s.subscribers)
	s.subMu.Unlock()

	for _, cb := range subs {
		cb()
	}
}

// GetState returns a copy of the current state
func (s *Storage) GetState() AppState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return *s.state
}

// GetConfig returns the current configuration
func (s *Storage) GetConfig() AppConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Config
}

// SetConfig updates the configuration and saves
func (s *Storage) SetConfig(config AppConfig) error {
	s.mu.Lock()
	s.state.Config = config
	s.mu.Unlock()
	return s.Save()
}

// GetRepositories returns all repositories
func (s *Storage) GetRepositories() []Repository {
	s.mu.RLock()
	defer s.mu.RUnlock()
	repos := make([]Repository, len(s.state.Repositories))
	copy(repos, s.state.Repositories)
	return repos
}

// GetRepository returns a repository by index
func (s *Storage) GetRepository(index int) (*Repository, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if index < 0 || index >= len(s.state.Repositories) {
		return nil, fmt.Errorf("repository index out of range")
	}

	repo := s.state.Repositories[index]
	return &repo, nil
}

// AddRepository adds a new repository
func (s *Storage) AddRepository(repo Repository) error {
	s.mu.Lock()
	s.state.Repositories = append(s.state.Repositories, repo)
	s.mu.Unlock()
	return s.Save()
}

// UpdateRepository updates a repository at the given index
func (s *Storage) UpdateRepository(index int, repo Repository) error {
	s.mu.Lock()
	if index < 0 || index >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}
	s.state.Repositories[index] = repo
	s.mu.Unlock()
	return s.Save()
}

// FindRepositoryBySource finds a repository by its Jules source ID
func (s *Storage) FindRepositoryBySource(sourceID string) (int, *Repository) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for i, repo := range s.state.Repositories {
		if repo.SourceID == sourceID {
			return i, &repo
		}
	}
	return -1, nil
}

// SetActiveSession sets the currently active session for a repository
func (s *Storage) SetActiveSession(repoIndex int, sessionID string) error {
	s.mu.Lock()
	if s.state.ActiveSessions == nil {
		s.state.ActiveSessions = make(map[int]string)
	}
	if sessionID == "" {
		delete(s.state.ActiveSessions, repoIndex)
	} else {
		s.state.ActiveSessions[repoIndex] = sessionID
	}
	s.mu.Unlock()
	return s.Save()
}

// GetActiveSession returns the currently active session ID for a repository
func (s *Storage) GetActiveSession(repoIndex int) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.state.ActiveSessions == nil {
		return ""
	}
	return s.state.ActiveSessions[repoIndex]
}

// ClearActiveSession clears the currently active session for a repository
func (s *Storage) ClearActiveSession(repoIndex int) error {
	return s.SetActiveSession(repoIndex, "")
}

// SetActiveRepoIndex sets the currently selected repository
func (s *Storage) SetActiveRepoIndex(index int) error {
	s.mu.Lock()
	s.state.ActiveRepoIndex = index
	s.mu.Unlock()
	return s.Save()
}

// GetActiveRepoIndex returns the currently selected repository index
func (s *Storage) GetActiveRepoIndex() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.ActiveRepoIndex
}

// SetLastView sets the last active view
func (s *Storage) SetLastView(view int) error {
	s.mu.Lock()
	s.state.LastView = view
	s.mu.Unlock()
	return s.Save()
}

// GetLastView returns the last active view
func (s *Storage) GetLastView() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.LastView
}

// SetAutomationRunning sets whether automation is running
func (s *Storage) SetAutomationRunning(running bool) error {
	s.mu.Lock()
	s.state.AutomationRunning = running
	s.mu.Unlock()
	return s.Save()
}

// IsAutomationRunning returns whether automation is running
func (s *Storage) IsAutomationRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.AutomationRunning
}

// SetRepoPaused sets the paused state for a repository
func (s *Storage) SetRepoPaused(repoIndex int, paused bool) error {
	s.mu.Lock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}
	s.state.Repositories[repoIndex].Paused = paused
	s.mu.Unlock()
	return s.Save()
}

// IsRepoPaused returns whether a repository is paused
func (s *Storage) IsRepoPaused(repoIndex int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		return false
	}
	return s.state.Repositories[repoIndex].Paused
}

// AddTaskToQueue adds a task to a repository's queue
func (s *Storage) AddTaskToQueue(repoIndex int, task Task) error {
	s.mu.Lock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}
	s.state.Repositories[repoIndex].TaskQueue = append(
		s.state.Repositories[repoIndex].TaskQueue,
		task,
	)
	s.mu.Unlock()
	return s.Save()
}

// RemoveTaskFromQueue removes a task from a repository's queue
func (s *Storage) RemoveTaskFromQueue(repoIndex, taskIndex int) error {
	s.mu.Lock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}
	repo := &s.state.Repositories[repoIndex]
	if taskIndex < 0 || taskIndex >= len(repo.TaskQueue) {
		s.mu.Unlock()
		return fmt.Errorf("task index out of range")
	}
	repo.TaskQueue = append(repo.TaskQueue[:taskIndex], repo.TaskQueue[taskIndex+1:]...)
	s.mu.Unlock()
	return s.Save()
}

// AddMergedPR adds a merged PR record to a repository
func (s *Storage) AddMergedPR(repoIndex int, pr MergedPR) error {
	s.mu.Lock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}
	s.state.Repositories[repoIndex].MergedPRs = append(
		s.state.Repositories[repoIndex].MergedPRs,
		pr,
	)
	s.mu.Unlock()
	return s.Save()
}

// AddDefaultTask adds a default task template to a repository
func (s *Storage) AddDefaultTask(repoIndex int, task DefaultTask) error {
	s.mu.Lock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}
	s.state.Repositories[repoIndex].DefaultTasks = append(
		s.state.Repositories[repoIndex].DefaultTasks,
		task,
	)
	s.mu.Unlock()
	return s.Save()
}

// RemoveDefaultTask removes a default task from a repository
func (s *Storage) RemoveDefaultTask(repoIndex, taskIndex int) error {
	s.mu.Lock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}
	repo := &s.state.Repositories[repoIndex]
	if taskIndex < 0 || taskIndex >= len(repo.DefaultTasks) {
		s.mu.Unlock()
		return fmt.Errorf("default task index out of range")
	}
	repo.DefaultTasks = append(repo.DefaultTasks[:taskIndex], repo.DefaultTasks[taskIndex+1:]...)
	// Adjust index if needed
	if repo.DefaultTaskIndex >= len(repo.DefaultTasks) && len(repo.DefaultTasks) > 0 {
		repo.DefaultTaskIndex = 0
	}
	s.mu.Unlock()
	return s.Save()
}

// UpdateDefaultTask updates a default task at the given index
func (s *Storage) UpdateDefaultTask(repoIndex, taskIndex int, task DefaultTask) error {
	s.mu.Lock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}
	repo := &s.state.Repositories[repoIndex]
	if taskIndex < 0 || taskIndex >= len(repo.DefaultTasks) {
		s.mu.Unlock()
		return fmt.Errorf("default task index out of range")
	}
	repo.DefaultTasks[taskIndex] = task
	s.mu.Unlock()
	return s.Save()
}

// ReorderDefaultTasks moves a default task from one position to another
func (s *Storage) ReorderDefaultTasks(repoIndex, from, to int) error {
	s.mu.Lock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}
	repo := &s.state.Repositories[repoIndex]
	if from < 0 || from >= len(repo.DefaultTasks) || to < 0 || to >= len(repo.DefaultTasks) {
		s.mu.Unlock()
		return fmt.Errorf("default task index out of range")
	}
	task := repo.DefaultTasks[from]
	repo.DefaultTasks = append(repo.DefaultTasks[:from], repo.DefaultTasks[from+1:]...)
	repo.DefaultTasks = append(repo.DefaultTasks[:to], append([]DefaultTask{task}, repo.DefaultTasks[to:]...)...)
	s.mu.Unlock()
	return s.Save()
}

// SetDefaultTaskPaused sets the paused state of a specific default task
func (s *Storage) SetDefaultTaskPaused(repoIndex, taskIndex int, paused bool) error {
	s.mu.Lock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}
	repo := &s.state.Repositories[repoIndex]
	if taskIndex < 0 || taskIndex >= len(repo.DefaultTasks) {
		s.mu.Unlock()
		return fmt.Errorf("default task index out of range")
	}
	repo.DefaultTasks[taskIndex].Paused = paused
	s.mu.Unlock()
	return s.Save()
}

// GetNextDefaultTask returns the next default task in rotation and advances the index.
// Returns nil if there are no default tasks or all are paused.
func (s *Storage) GetNextDefaultTask(repoIndex int) (*DefaultTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		return nil, fmt.Errorf("repository index out of range")
	}
	repo := &s.state.Repositories[repoIndex]
	if len(repo.DefaultTasks) == 0 {
		return nil, nil
	}

	// Get current task, skipping paused tasks
	if repo.DefaultTaskIndex >= len(repo.DefaultTasks) {
		repo.DefaultTaskIndex = 0
	}

	// Try to find an unpaused task, cycling through all tasks once
	startIndex := repo.DefaultTaskIndex
	for {
		task := repo.DefaultTasks[repo.DefaultTaskIndex]
		// Advance to next task (wrap around)
		repo.DefaultTaskIndex = (repo.DefaultTaskIndex + 1) % len(repo.DefaultTasks)

		if !task.Paused {
			return &task, nil
		}

		// If we've cycled through all tasks and they're all paused
		if repo.DefaultTaskIndex == startIndex {
			return nil, nil
		}
	}
}

// AddTaskToHistory adds a completed task to history
func (s *Storage) AddTaskToHistory(repoIndex int, task Task) error {
	return s.UpsertTaskToHistory(repoIndex, task)
}

// UpsertTaskToHistory adds a task to history or updates an existing one if SessionID matches
func (s *Storage) UpsertTaskToHistory(repoIndex int, task Task) error {
	s.mu.Lock()
	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		s.mu.Unlock()
		return fmt.Errorf("repository index out of range")
	}

	repo := &s.state.Repositories[repoIndex]

	// Check if this task already exists in history
	found := false
	for i, existing := range repo.TaskHistory {
		// Match by SessionID or SourceSessionID
		if (task.SessionID != "" && (existing.SessionID == task.SessionID || existing.SourceSessionID == task.SessionID)) ||
			(task.SourceSessionID != "" && (existing.SessionID == task.SourceSessionID || existing.SourceSessionID == task.SourceSessionID)) {
			// Update existing task
			repo.TaskHistory[i] = task
			found = true
			break
		}
	}

	if !found {
		// Prepend new task
		repo.TaskHistory = append([]Task{task}, repo.TaskHistory...)
	}

	// Trim history to max size
	maxHistory := s.state.Config.MaxTaskHistory
	if maxHistory > 0 && len(repo.TaskHistory) > maxHistory {
		repo.TaskHistory = repo.TaskHistory[:maxHistory]
	}
	s.mu.Unlock()
	return s.Save()
}

// HasTaskInHistory checks if a session ID already exists in task history
func (s *Storage) HasTaskInHistory(repoIndex int, sessionID string) bool {
	return s.GetTaskFromHistory(repoIndex, sessionID) != nil
}

// GetTaskFromHistory retrieves a task from history by session ID
func (s *Storage) GetTaskFromHistory(repoIndex int, sessionID string) *Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if repoIndex < 0 || repoIndex >= len(s.state.Repositories) {
		return nil
	}
	for _, task := range s.state.Repositories[repoIndex].TaskHistory {
		if task.SessionID == sessionID || task.SourceSessionID == sessionID {
			return &task
		}
	}
	return nil
}

// GetSessionsLast24h returns the count of sessions created in the last 24 hours across all repos
func (s *Storage) GetSessionsLast24h() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cutoff := time.Now().Add(-24 * time.Hour)
	count := 0

	for _, repo := range s.state.Repositories {
		for _, task := range repo.TaskHistory {
			if task.SessionID != "" && task.CreatedAt.After(cutoff) {
				count++
			}
		}
	}

	return count
}

// GetSessionBuckets returns session counts for the specified number of buckets over the total duration
func (s *Storage) GetSessionBuckets(numBuckets int, duration time.Duration) []SessionBucket {
	s.mu.RLock()
	defer s.mu.RUnlock()

	now := time.Now()
	buckets := make([]SessionBucket, numBuckets)
	bucketDuration := duration / time.Duration(numBuckets)

	for i := 0; i < numBuckets; i++ {
		// Oldest starts at index 0
		buckets[i].EndTime = now.Add(-time.Duration(numBuckets-1-i) * bucketDuration)
		buckets[i].StartTime = buckets[i].EndTime.Add(-bucketDuration)
		buckets[i].RepoCounts = make(map[string]int)
	}

	for _, repo := range s.state.Repositories {
		repoLabel := fmt.Sprintf("%s/%s", repo.Owner, repo.Name)
		for _, task := range repo.TaskHistory {
			if task.SessionID == "" {
				continue
			}
			for i := 0; i < numBuckets; i++ {
				if (task.CreatedAt.After(buckets[i].StartTime) || task.CreatedAt.Equal(buckets[i].StartTime)) &&
					task.CreatedAt.Before(buckets[i].EndTime) {
					buckets[i].RepoCounts[repoLabel]++
					buckets[i].Total++
					break
				}
			}
		}
	}

	return buckets
}

// SortHistory sorts task history for all repositories by date (newest first) and trims to max size
func (s *Storage) SortHistory() error {
	s.mu.Lock()
	maxHistory := s.state.Config.MaxTaskHistory
	for i := range s.state.Repositories {
		repo := &s.state.Repositories[i]
		sort.Slice(repo.TaskHistory, func(i, j int) bool {
			return repo.TaskHistory[i].CreatedAt.After(repo.TaskHistory[j].CreatedAt)
		})

		if maxHistory > 0 && len(repo.TaskHistory) > maxHistory {
			repo.TaskHistory = repo.TaskHistory[:maxHistory]
		}
	}
	s.mu.Unlock()

	return s.Save()
}

