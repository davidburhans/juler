package automation

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"juler/internal/github"
	"juler/internal/jules"
	"juler/internal/storage"
)

// EventType represents the type of automation event
type EventType string

const (
	EventSessionCreated   EventType = "session_created"
	EventSessionUpdated   EventType = "session_updated"
	EventSessionCompleted EventType = "session_completed"
	EventSessionFailed    EventType = "session_failed"
	EventPRMerged         EventType = "pr_merged"
	EventBranchDeleted    EventType = "branch_deleted"
	EventTaskStarted      EventType = "task_started"
	EventError            EventType = "error"
	EventAutomationPaused EventType = "automation_paused"
	EventWaitingForJob    EventType = "waiting_for_job"
	EventStatus           EventType = "status" // General status updates
)

// Event represents an automation event
type Event struct {
	Type      EventType
	Message   string
	Session   *jules.Session
	Timestamp time.Time
}

// EventHandler is a callback for automation events
type EventHandler func(Event)

// Engine manages the automation workflow
type Engine struct {
	julesClient  *jules.Client
	githubClient *github.Client
	storage      *storage.Storage

	ctx          context.Context
	cancel       context.CancelFunc
	running      bool
	pollInterval time.Duration
	mu           sync.RWMutex

	eventHandlers []EventHandler
	handlersMu    sync.RWMutex

	quotaWaitUntil time.Time // Throttling for session creation
}

// NewEngine creates a new automation engine
func NewEngine(julesClient *jules.Client, githubClient *github.Client, store *storage.Storage) *Engine {
	return &Engine{
		julesClient:  julesClient,
		githubClient: githubClient,
		storage:      store,
		pollInterval: storage.DefaultPollIntervalSecs * time.Second,
	}
}

// SetPollInterval sets the polling interval
func (e *Engine) SetPollInterval(interval time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.pollInterval = interval
}

// OnEvent registers an event handler
func (e *Engine) OnEvent(handler EventHandler) {
	e.handlersMu.Lock()
	defer e.handlersMu.Unlock()
	e.eventHandlers = append(e.eventHandlers, handler)
}

func (e *Engine) emitEvent(event Event) {
	event.Timestamp = time.Now()
	e.handlersMu.RLock()
	handlers := make([]EventHandler, len(e.eventHandlers))
	copy(handlers, e.eventHandlers)
	e.handlersMu.RUnlock()

	for _, h := range handlers {
		go h(event)
	}
}

// IsRunning returns whether the engine is running
func (e *Engine) IsRunning() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.running
}

// Start starts the automation engine
func (e *Engine) Start() error {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return fmt.Errorf("engine already running")
	}

	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.running = true
	e.mu.Unlock()

	if err := e.storage.SetAutomationRunning(true); err != nil {
		log.Printf("Failed to persist automation state: %v", err)
	}

	go e.runLoop()
	return nil
}

// Stop stops the automation engine
func (e *Engine) Stop() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	e.cancel()
	e.running = false
	e.mu.Unlock()

	if err := e.storage.SetAutomationRunning(false); err != nil {
		log.Printf("Failed to persist automation state: %v", err)
	}

	e.emitEvent(Event{
		Type:    EventAutomationPaused,
		Message: "Automation stopped",
	})
}

func (e *Engine) runLoop() {
	ticker := time.NewTicker(e.pollInterval)
	defer ticker.Stop()

	e.emitEvent(Event{
		Type:    EventStatus,
		Message: "Automation started, running initial check...",
	})

	// Run immediately on start
	e.tick()

	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
			// Check if we're waiting for quota
			e.mu.RLock()
			waitingForQuota := time.Now().Before(e.quotaWaitUntil)
			waitTime := time.Until(e.quotaWaitUntil)
			e.mu.RUnlock()

			msg := "Checking for updates..."
			if waitingForQuota {
				msg = fmt.Sprintf("Waiting for session quota (resuming in %v)...", waitTime.Round(time.Second))
			}

			e.emitEvent(Event{
				Type:    EventStatus,
				Message: msg,
			})
			e.tick()
		}
	}
}

func (e *Engine) tick() {
	repos := e.storage.GetRepositories()
	if len(repos) == 0 {
		e.emitEvent(Event{
			Type:    EventStatus,
			Message: "No repositories configured",
		})
		return
	}

	e.emitEvent(Event{
		Type:    EventStatus,
		Message: fmt.Sprintf("Checking %d repositories...", len(repos)),
	})

	for i, repo := range repos {
		e.tickRepo(i, repo)
	}
}

func (e *Engine) tickRepo(repoIndex int, repo storage.Repository) {
	// Sync external sessions to find any that completed (handling offline completions)
	// or new ones started manually. Run this regardless of pause state.
	if _, err := e.SyncExternalSessions(repoIndex); err != nil {
		log.Printf("Failed to sync external sessions: %v", err)
	}

	// Check if there's an active session for this repo
	activeSessionID := e.storage.GetActiveSession(repoIndex)

	if activeSessionID != "" {
		// Always poll active sessions regardless of pause state
		e.emitEvent(Event{
			Type:    EventStatus,
			Message: fmt.Sprintf("Polling session for %s...", repo.Name),
		})
		if e.pollSession(activeSessionID, repoIndex) {
			// Session completed or failed. If not paused, immediately start the next task.
			if !repo.Paused {
				// Refresh active repo state to ensure we have the current queue
				if updatedRepo, err := e.storage.GetRepository(repoIndex); err == nil {
					e.startNextTaskForRepo(repoIndex, *updatedRepo)
				}
			}
		}
	} else if !repo.Paused {
		// Only start new tasks if not paused
		e.startNextTaskForRepo(repoIndex, repo)
	}
}

func (e *Engine) pollSession(sessionID string, repoIndex int) bool {
	session, err := e.julesClient.GetSession(sessionID)
	if err != nil {
		e.emitEvent(Event{
			Type:    EventError,
			Message: fmt.Sprintf("Failed to get session: %v", err),
		})
		return false
	}

	e.emitEvent(Event{
		Type:    EventSessionUpdated,
		Message: fmt.Sprintf("Session state: %s", session.State),
		Session: session,
	})

	// Update history with latest state
	task := storage.Task{
		ID:          session.ID,
		Prompt:      session.Prompt,
		Title:       session.Title,
		CreatedAt:   session.CreateTime,
		CompletedAt: session.UpdateTime,
		Status:      strings.ToLower(string(session.State)),
		SessionID:   session.ID,
		SessionURL:  session.URL,
	}
	if err := e.storage.UpsertTaskToHistory(repoIndex, task); err != nil {
		log.Printf("Failed to update task in history: %v", err)
	}

	switch session.State {
	case jules.StateCompleted:
		e.handleSessionCompleted(session, repoIndex)
		return true
	case jules.StateFailed:
		e.handleSessionFailed(session, repoIndex)
		return true
	case jules.StateInProgress, jules.StatePlanning, jules.StateQueued:
		// Normal states, just update history
	case jules.StateAwaitingPlanApproval:
		e.handlePlanApproval(session)
	case jules.StateAwaitingUserFeedback:
		e.handleUserFeedback(session, repoIndex)
	}
	return false
}

func (e *Engine) handlePlanApproval(session *jules.Session) {
	config := e.storage.GetConfig()
	if config.AutoApprove {
		_, err := e.julesClient.ApprovePlan(session.Name)
		if err != nil {
			e.emitEvent(Event{
				Type:    EventError,
				Message: fmt.Sprintf("Failed to approve plan: %v", err),
			})
			return
		}
		e.emitEvent(Event{
			Type:    EventStatus,
			Message: "Plan auto-approved",
			Session: session,
		})
	}
}

func (e *Engine) handleUserFeedback(session *jules.Session, repoIndex int) {
	// Check previous status in history to avoid spamming the same session
	prevTask := e.storage.GetTaskFromHistory(repoIndex, session.ID)
	if prevTask != nil && prevTask.Status == strings.ToLower(string(jules.StateAwaitingUserFeedback)) {
		// Already in this state, don't reply again
		return
	}

	message := "Please continue and use your best judgement to make the product as good as possible, no short-cuts."
	_, err := e.julesClient.SendMessage(session.Name, message)
	if err != nil {
		e.emitEvent(Event{
			Type:    EventError,
			Message: fmt.Sprintf("Failed to send auto-reply: %v", err),
		})
		return
	}

	e.emitEvent(Event{
		Type:    EventStatus,
		Message: "Auto-replied to user feedback request",
		Session: session,
	})
}

func (e *Engine) handleSessionCompleted(session *jules.Session, repoIndex int) {
	e.emitEvent(Event{
		Type:    EventSessionCompleted,
		Message: "Session completed",
		Session: session,
	})

	// Check for PR in outputs
	var prURL string
	for _, output := range session.Outputs {
		if output.PullRequest != nil {
			prURL = output.PullRequest.URL
			break
		}
	}

	if prURL != "" {
		config := e.storage.GetConfig()
		if config.AutoMerge {
			e.mergePR(prURL, session)
		}
	}

	// Double check history is updated with final state
	task := storage.Task{
		ID:          session.ID,
		Prompt:      session.Prompt,
		Title:       session.Title,
		CreatedAt:   session.CreateTime,
		CompletedAt: session.UpdateTime,
		Status:      "completed",
		SessionID:   session.ID,
		SessionURL:  session.URL,
	}
	if err := e.storage.UpsertTaskToHistory(repoIndex, task); err != nil {
		log.Printf("Failed to update task in history: %v", err)
	}

	// Clear active session for this repo
	if err := e.storage.SetActiveSession(repoIndex, ""); err != nil {
		log.Printf("Failed to clear active session: %v", err)
	}
}

func (e *Engine) handleSessionFailed(session *jules.Session, repoIndex int) {
	e.emitEvent(Event{
		Type:    EventSessionFailed,
		Message: fmt.Sprintf("Session failed: %s", session.Title),
		Session: session,
	})

	// Clear active session for this repo to allow next task
	if err := e.storage.SetActiveSession(repoIndex, ""); err != nil {
		log.Printf("Failed to clear active session: %v", err)
	}
}

func (e *Engine) mergePR(prURL string, session *jules.Session) {
	owner, repo, number, err := github.ParsePRURL(prURL)
	if err != nil {
		e.emitEvent(Event{
			Type:    EventError,
			Message: fmt.Sprintf("Failed to parse PR URL: %v", err),
		})
		return
	}

	// Merge the PR
	result, err := e.githubClient.MergePullRequest(owner, repo, number, "", "")
	if err != nil {
		e.emitEvent(Event{
			Type:    EventError,
			Message: fmt.Sprintf("Failed to merge PR: %v", err),
		})
		return
	}

	if result.Merged {
		e.emitEvent(Event{
			Type:    EventPRMerged,
			Message: fmt.Sprintf("PR merged: %s", prURL),
		})

		// Get PR details to know the branch to delete
		pr, err := e.githubClient.GetPullRequest(owner, repo, number)
		if err != nil {
			log.Printf("Failed to get PR details: %v", err)
		} else {
			// Delete the branch
			if err := e.githubClient.DeleteBranch(owner, repo, pr.Head.Ref); err != nil {
				log.Printf("Failed to delete branch: %v", err)
			} else {
				e.emitEvent(Event{
					Type:    EventBranchDeleted,
					Message: fmt.Sprintf("Branch deleted: %s", pr.Head.Ref),
				})
			}

			// Record the merged PR
			e.recordMergedPR(owner, repo, prURL, session, pr.Head.Ref)
		}
	}
}

func (e *Engine) recordMergedPR(owner, repo, prURL string, session *jules.Session, branch string) {
	repos := e.storage.GetRepositories()
	for i, r := range repos {
		if r.Owner == owner && r.Name == repo {
			mergedPR := storage.MergedPR{
				URL:      prURL,
				Title:    session.Title,
				TaskID:   "", // We'd need to track this
				Prompt:   session.Prompt,
				MergedAt: time.Now(),
				Branch:   branch,
			}
			if err := e.storage.AddMergedPR(i, mergedPR); err != nil {
				log.Printf("Failed to record merged PR: %v", err)
			}
			break
		}
	}
}

func (e *Engine) startNextTaskForRepo(repoIndex int, repo storage.Repository) {
	// Check if we're throttling session creation due to quota limits
	e.mu.RLock()
	waitTime := time.Until(e.quotaWaitUntil)
	e.mu.RUnlock()

	if waitTime > 0 {
		// Just log occasionally or silently skip?
		// We don't want to spam logs, but we do want to know why nothing is happening.
		// Since this is called on every tick, logging every time is too much.
		// Let's rely on the event emitted when we SET the wait time.
		return
	}

	// Check if there's already an active session for this repo (e.g., scheduled job)
	// This prevents merge conflicts by waiting for scheduled jobs to complete
	hasActive, existingSession, err := e.julesClient.HasActiveSessionForSource(repo.SourceID)
	if err != nil {
		e.emitEvent(Event{
			Type:    EventError,
			Message: fmt.Sprintf("Failed to check for active sessions: %v", err),
		})
		return
	}

	if hasActive {
		e.emitEvent(Event{
			Type:    EventWaitingForJob,
			Message: fmt.Sprintf("Waiting for existing session to complete: %s", existingSession.Title),
			Session: existingSession,
		})
		// Store the existing session so we can monitor it
		if err := e.storage.SetActiveSession(repoIndex, existingSession.Name); err != nil {
			log.Printf("Failed to set active session: %v", err)
		}
		return
	}

	var task storage.Task
	var isFromDefaultTask bool

	// Try to get task from queue first
	if len(repo.TaskQueue) > 0 {
		task = repo.TaskQueue[0]
	} else {
		// Queue empty, try default tasks
		defaultTask, err := e.storage.GetNextDefaultTask(repoIndex)
		if err != nil {
			e.emitEvent(Event{
				Type:    EventError,
				Message: fmt.Sprintf("Failed to get default task: %v", err),
			})
			return
		}
		if defaultTask == nil {
			// No default tasks either, nothing to do
			// Don't emit idle events for every repo to reduce noise
			return
		}

		// Create a new task from the default template
		task = storage.Task{
			ID:        fmt.Sprintf("task_%d", time.Now().UnixNano()),
			Prompt:    defaultTask.Prompt,
			Title:     defaultTask.Title,
			CreatedAt: time.Now(),
			Status:    "pending",
		}
		isFromDefaultTask = true

		e.emitEvent(Event{
			Type:    EventTaskStarted,
			Message: fmt.Sprintf("[%s] Using default task: %s", repo.Name, truncate(task.Prompt, 50)),
		})
	}

	// Create a Jules session
	req := &jules.CreateSessionRequest{
		Prompt: task.Prompt,
		SourceContext: jules.SourceContext{
			Source: repo.SourceID,
			GitHubRepoContext: &jules.GitHubRepoContext{
				StartingBranch: repo.DefaultBranch,
			},
		},
		Title:               task.Title,
		RequirePlanApproval: !e.storage.GetConfig().AutoApprove,
		AutomationMode:      jules.AutomationModeAutoCreatePR,
	}

	session, err := e.julesClient.CreateSession(req)
	if err != nil {
		if jules.IsQuotaExceeded(err) {
			backoff := 15 * time.Minute
			e.mu.Lock()
			e.quotaWaitUntil = time.Now().Add(backoff)
			e.mu.Unlock()
			
			e.emitEvent(Event{
				Type:    EventStatus,
				Message: fmt.Sprintf("Session quota reached. Pausing new session creation for %v.", backoff),
			})
			return
		}

		e.emitEvent(Event{
			Type:    EventError,
			Message: fmt.Sprintf("Failed to create session: %v", err),
		})
		return
	}

	// Update the task with session info
	task.Status = "active"
	task.SessionID = session.ID
	task.SessionURL = session.URL
	task.CreatedAt = session.CreateTime // Use the actual creation time from Jules

	// Record in history immediately so it shows up in 24h count
	if err := e.storage.UpsertTaskToHistory(repoIndex, task); err != nil {
		log.Printf("Failed to add task to history: %v", err)
	}

	// Remove from queue only if it came from the queue (not default tasks)
	if !isFromDefaultTask {
		if err := e.storage.RemoveTaskFromQueue(repoIndex, 0); err != nil {
			log.Printf("Failed to remove task from queue: %v", err)
		}
	}

	// Set active session
	if err := e.storage.SetActiveSession(repoIndex, session.Name); err != nil {
		log.Printf("Failed to set active session: %v", err)
	}

	e.emitEvent(Event{
		Type:    EventSessionCreated,
		Message: fmt.Sprintf("[%s] Session created: %s", repo.Name, session.Title),
		Session: session,
	})

	e.emitEvent(Event{
		Type:    EventTaskStarted,
		Message: fmt.Sprintf("[%s] Task started: %s", repo.Name, truncate(task.Prompt, 50)),
	})
}

func truncate(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// SubmitTask manually submits a task for a repository
func (e *Engine) SubmitTask(repoIndex int, prompt, title string) error {
	task := storage.Task{
		ID:        fmt.Sprintf("task_%d", time.Now().UnixNano()),
		Prompt:    prompt,
		Title:     title,
		CreatedAt: time.Now(),
		Status:    "pending",
	}

	return e.storage.AddTaskToQueue(repoIndex, task)
}

// SyncExternalSessions discovers Jules sessions created outside the app and imports them to history
func (e *Engine) SyncExternalSessions(repoIndex int) (int, error) {
	repo, err := e.storage.GetRepository(repoIndex)
	if err != nil {
		return 0, err
	}

	sessions, err := e.julesClient.ListSessionsForSource(repo.SourceID)
	if err != nil {
		return 0, fmt.Errorf("failed to fetch sessions: %w", err)
	}

	// Sort sessions by creation time (Oldest -> Newest)
	// This ensures that when we prepend to history, the newest end up at the top
	// and older ones fall off the end if we exceed max history size.
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].CreateTime.Before(sessions[j].CreateTime)
	})

	config := e.storage.GetConfig()
	imported := 0

	for _, session := range sessions {
		// Create a task record for this external session
		task := storage.Task{
			ID:              session.ID,
			Prompt:          session.Prompt,
			Title:           session.Title,
			CreatedAt:       session.CreateTime,
			CompletedAt:     session.UpdateTime,
			Status:          strings.ToLower(string(session.State)),
			SessionID:       session.ID,
			SessionURL:      session.URL,
			IsExternal:      true,
			SourceSessionID: session.Name,
		}

		// Use Upsert to either add or update (if state changed)
		if err := e.storage.UpsertTaskToHistory(repoIndex, task); err != nil {
			log.Printf("Failed to add external session to history: %v", err)
			continue
		}
		imported++

		// Check for unhandled completed sessions (offline completions)
		if session.State == jules.StateCompleted {
			// Find PR URL
			var prURL string
			for _, output := range session.Outputs {
				if output.PullRequest != nil {
					prURL = output.PullRequest.URL
					break
				}
			}

			if prURL != "" {
				// Check if we already know about this merged PR
				alreadyRecorded := false
				for _, mPR := range repo.MergedPRs {
					if mPR.URL == prURL {
						alreadyRecorded = true
						break
					}
				}

				if !alreadyRecorded {
					// Check GitHub status to avoid trying to merge already merged PRs
					pr, err := e.githubClient.GetPullRequestByURL(prURL)
					if err != nil {
						log.Printf("Failed to check PR status for offline session: %v", err)
						continue
					}

					if pr.Merged {
						// Already merged externally (or by us previously but not recorded)
						e.recordMergedPR(repo.Owner, repo.Name, prURL, &session, pr.Head.Ref)
					} else if config.AutoMerge && pr.State == "open" {
						// Not merged yet, and AutoMerge is ON. Do it now.
						e.emitEvent(Event{
							Type:    EventStatus,
							Message: fmt.Sprintf("[%s] Found unmerged completed session, merging PR...", repo.Name),
						})
						e.mergePR(prURL, &session)
					}
				}
			}
		}
	}

	return imported, nil
}
