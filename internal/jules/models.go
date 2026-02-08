package jules

import "time"

// SessionState represents the state of a Jules session
type SessionState string

const (
	StateUnspecified         SessionState = "STATE_UNSPECIFIED"
	StateQueued              SessionState = "QUEUED"
	StatePlanning            SessionState = "PLANNING"
	StateAwaitingPlanApproval SessionState = "AWAITING_PLAN_APPROVAL"
	StateAwaitingUserFeedback SessionState = "AWAITING_USER_FEEDBACK"
	StateInProgress          SessionState = "IN_PROGRESS"
	StatePaused              SessionState = "PAUSED"
	StateFailed              SessionState = "FAILED"
	StateCompleted           SessionState = "COMPLETED"
)

// AutomationMode represents the automation mode of a session
type AutomationMode string

const (
	AutomationModeUnspecified AutomationMode = "AUTOMATION_MODE_UNSPECIFIED"
	AutomationModeAutoCreatePR AutomationMode = "AUTO_CREATE_PR"
)

// PullRequest represents a PR created by Jules
type PullRequest struct {
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// SessionOutput represents an output from a session
type SessionOutput struct {
	PullRequest *PullRequest `json:"pullRequest,omitempty"`
}

// GitHubRepoContext provides context for using a GitHub repo in a session
type GitHubRepoContext struct {
	StartingBranch string `json:"startingBranch"`
}

// SourceContext provides source context for a session
type SourceContext struct {
	Source            string             `json:"source"`
	GitHubRepoContext *GitHubRepoContext `json:"githubRepoContext,omitempty"`
}

// Session represents a Jules session
type Session struct {
	Name                string          `json:"name"`
	ID                  string          `json:"id"`
	Prompt              string          `json:"prompt"`
	SourceContext       SourceContext   `json:"sourceContext"`
	Title               string          `json:"title,omitempty"`
	RequirePlanApproval bool            `json:"requirePlanApproval,omitempty"`
	AutomationMode      AutomationMode  `json:"automationMode,omitempty"`
	CreateTime          time.Time       `json:"createTime"`
	UpdateTime          time.Time       `json:"updateTime"`
	State               SessionState    `json:"state"`
	URL                 string          `json:"url"`
	Outputs             []SessionOutput `json:"outputs,omitempty"`
}

// CreateSessionRequest is the request body for creating a session
type CreateSessionRequest struct {
	Prompt              string         `json:"prompt"`
	SourceContext       SourceContext  `json:"sourceContext"`
	Title               string         `json:"title,omitempty"`
	RequirePlanApproval bool           `json:"requirePlanApproval,omitempty"`
	AutomationMode      AutomationMode `json:"automationMode,omitempty"`
}

// GitHubBranch represents a GitHub branch
type GitHubBranch struct {
	DisplayName string `json:"displayName"`
}

// GitHubRepo represents a GitHub repository in Jules
type GitHubRepo struct {
	Owner         string         `json:"owner"`
	Repo          string         `json:"repo"`
	IsPrivate     bool           `json:"isPrivate"`
	DefaultBranch *GitHubBranch  `json:"defaultBranch,omitempty"`
	Branches      []GitHubBranch `json:"branches,omitempty"`
}

// Source represents an input source for Jules sessions
type Source struct {
	Name       string      `json:"name"`
	ID         string      `json:"id"`
	GitHubRepo *GitHubRepo `json:"githubRepo,omitempty"`
}

// ListSessionsResponse is the response from listing sessions
type ListSessionsResponse struct {
	Sessions      []Session `json:"sessions"`
	NextPageToken string    `json:"nextPageToken,omitempty"`
}

// ListSourcesResponse is the response from listing sources
type ListSourcesResponse struct {
	Sources       []Source `json:"sources"`
	NextPageToken string   `json:"nextPageToken,omitempty"`
}
