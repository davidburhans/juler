package storage

import "time"

// Task represents a task to be sent to Jules
type Task struct {
	ID              string    `json:"id"`
	Prompt          string    `json:"prompt"`
	Title           string    `json:"title,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	CompletedAt     time.Time `json:"completedAt,omitempty"`
	Status          string    `json:"status"` // pending, active, completed, failed
	SessionID       string    `json:"sessionId,omitempty"`
	SessionURL      string    `json:"sessionUrl,omitempty"`
	IsExternal      bool      `json:"isExternal,omitempty"`      // True if created outside the app
	SourceSessionID string    `json:"sourceSessionId,omitempty"` // Original Jules session ID
}

// SessionBucket represents a time-slice of session data for charts
type SessionBucket struct {
	StartTime  time.Time
	EndTime    time.Time
	RepoCounts map[string]int // Repo Name -> Session Count
	Total      int
}

// DefaultTask represents a reusable default task template
type DefaultTask struct {
	ID     string `json:"id"`
	Title  string `json:"title,omitempty"`
	Prompt string `json:"prompt"`
	Paused bool   `json:"paused,omitempty"` // Pause this specific default task
}

// MergedPR represents a record of a merged pull request
type MergedPR struct {
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	TaskID    string    `json:"taskId"`
	Prompt    string    `json:"prompt"`
	MergedAt  time.Time `json:"mergedAt"`
	Branch    string    `json:"branch"`
}

// Repository represents a repo with its task history
type Repository struct {
	SourceID         string        `json:"sourceId"`      // Jules source ID
	Owner            string        `json:"owner"`
	Name             string        `json:"name"`
	DefaultBranch    string        `json:"defaultBranch"`
	Paused           bool          `json:"paused,omitempty"` // Pause automatic task submission
	TaskQueue        []Task        `json:"taskQueue"`
	TaskHistory      []Task        `json:"taskHistory"`
	MergedPRs        []MergedPR    `json:"mergedPRs"`
	LastUsed         time.Time     `json:"lastUsed"`
	DefaultTasks     []DefaultTask `json:"defaultTasks,omitempty"`     // Template tasks to cycle through
	DefaultTaskIndex int           `json:"defaultTaskIndex,omitempty"` // Current position in rotation
}

// AppConfig holds application configuration
type AppConfig struct {
	JulesAPIKey      string `json:"julesApiKey"`
	GitHubToken      string `json:"githubToken"`
	AutoMerge        bool   `json:"autoMerge"`
	AutoApprove      bool   `json:"autoApprove"`      // Auto-approve Jules plans
	PollIntervalSecs int    `json:"pollIntervalSecs"` // How often to poll session status
	MaxTaskHistory   int    `json:"maxTaskHistory"`   // Max task history to keep per repo
	MinimizeToTray   bool   `json:"minimizeToTray"`   // Minimize to tray instead of closing
}

// AppState holds the complete application state
type AppState struct {
	Config            AppConfig    `json:"config"`
	Repositories      []Repository `json:"repositories"`
	ActiveSessions    map[int]string `json:"activeSessions,omitempty"`
	ActiveRepoIndex   int          `json:"activeRepoIndex"`
	LastView          int          `json:"lastView"`
	AutomationRunning bool         `json:"automationRunning"`
}

const DefaultPollIntervalSecs = 300

// DefaultConfig returns the default configuration
func DefaultConfig() AppConfig {
	return AppConfig{
		AutoMerge:        true,
		AutoApprove:      true,
		PollIntervalSecs: DefaultPollIntervalSecs,
		MaxTaskHistory:   500,
		MinimizeToTray:   true,
	}
}
