package ui

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	_ "image/jpeg"
	_ "image/png"

	"juler/internal/automation"
	"juler/internal/github"
	"juler/internal/jules"
	"juler/internal/storage"
)

// ViewType represents the currently active view
type ViewType int

const (
	ViewTasks ViewType = iota
	ViewMonitor
	ViewHistory
	ViewSettings
)

// MainUI is the main application UI
type MainUI struct {
	window       fyne.Window
	storage      *storage.Storage
	engine       *automation.Engine
	julesClient  *jules.Client
	githubClient *github.Client

	currentView ViewType
	navButtons  []*widget.Button
	content     *fyne.Container
	statusLabel *widget.Label

	// Header controls
	repoSelect       *widget.Select
	pauseBtn         *widget.Button
	busyRatioLabel   *widget.Label
	sessions24hLabel *widget.Label
	sessionsChart    *SessionsChart
	syncBtn          *widget.Button
	automationBtn    *widget.Button
	settingsBtn      *widget.Button

	// View instances
	tasksView    *TasksView
	monitorView  *MonitorView
	historyView  *HistoryView
	settingsView *SettingsView
}

// NewMainUI creates a new main UI
func NewMainUI(window fyne.Window, store *storage.Storage, engine *automation.Engine, julesClient *jules.Client, githubClient *github.Client) *MainUI {
	ui := &MainUI{
		window:       window,
		storage:      store,
		engine:       engine,
		julesClient:  julesClient,
		githubClient: githubClient,
		currentView:  ViewType(store.GetLastView()), // Load last view from storage
	}

	ui.setupEventHandlers()
	
	// Subscribe to storage changes to refresh UI automatically
	ui.storage.Subscribe(func() {
		fyne.Do(func() {
			ui.refreshRepoSelector()
			ui.refreshCurrentView()
		})
	})
	
	// Set up rate limiter callback to update status bar
	// We use a shorter interval to update the queue size even if not waiting
	julesClient.SetOnRateLimitWait(func(reason string, duration time.Duration) {
		fyne.Do(func() {
			if ui.statusLabel != nil {
				queueSize := ui.julesClient.GetRequestQueueSize()
				queueText := ""
				if queueSize > 0 {
					queueText = fmt.Sprintf(" (Queue: %d)", queueSize)
				}
				ui.statusLabel.SetText(fmt.Sprintf("⏳ %s%s (%.0fs)...", reason, queueText, duration.Seconds()))
			}
		})
	})
	
	// Create a separate ticker for queue updates when NOT rate limiting
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		
		lastQueueSize := 0
		
		for range ticker.C {
			queueSize := ui.julesClient.GetRequestQueueSize()
			
			fyne.Do(func() {
				if ui.statusLabel == nil {
					return
				}
				
				// unexpected active queue
				if queueSize > 0 {
					if !strings.Contains(ui.statusLabel.Text, "⏳") {
						ui.statusLabel.SetText(fmt.Sprintf("Processing requests... (Queue: %d)", queueSize))
					}
				} else if lastQueueSize > 0 && queueSize == 0 {
					// Queue just cleared
					ui.statusLabel.SetText("All requests processed (Queue cleared)")
					
					// Revert to ready after a short delay
					go func() {
						time.Sleep(3 * time.Second)
						fyne.Do(func() {
							if ui.statusLabel != nil && ui.statusLabel.Text == "All requests processed (Queue cleared)" {
								ui.statusLabel.SetText("Ready")
							}
						})
					}()
				}
			})
			
			lastQueueSize = queueSize
		}
	}()
	
	return ui
}

func (m *MainUI) setupEventHandlers() {
	m.engine.OnEvent(func(event automation.Event) {
		// Update UI on relevant events
		// NOTE: We intentionally do NOT call m.monitorView.Refresh() here
		// because refesh triggers an API call, and the engine already sends
		// session data in the events. The MonitorView updates itself via
		// its own event handler using the session data from the event.
		fyne.Do(func() {
			if m.statusLabel != nil {
				m.statusLabel.SetText(event.Message)
			}
			// Update repo selector to reflect busy/idle changes (no API call)
			m.refreshRepoSelector()
		})
	})
}

// Content returns the main content container
func (m *MainUI) Content() fyne.CanvasObject {
	// Create status bar early to avoid nil access
	m.statusLabel = widget.NewLabel("Ready")

	// Create navigation sidebar
	sidebar := m.createSidebar()

	// Create repo selector header
	header := m.createHeader()

	// Create main content area
	m.content = container.NewStack()

	// Switch to the saved view (or default if 0/Tasks)
	m.switchToView(m.currentView)

	statusBar := container.NewHBox(
		widget.NewIcon(theme.InfoIcon()),
		m.statusLabel,
		layout.NewSpacer(),
		m.sessionsChart.Content(),
	)

	// Layout: header at top, sidebar on left, content on right, status at bottom
	mainContent := container.NewBorder(
		container.NewPadded(header),
		container.NewPadded(statusBar),
		container.NewPadded(sidebar),
		nil,
		container.NewPadded(m.content),
	)

	// Trigger initial sync now that UI is fully initialized
	go m.syncFromJules()

	return mainContent
}

func (m *MainUI) createSidebar() fyne.CanvasObject {
	// Navigation buttons only (Settings and Automation moved to header)
	m.navButtons = []*widget.Button{
		widget.NewButtonWithIcon("Monitor", theme.ViewRefreshIcon(), func() { m.switchToView(ViewMonitor) }),
		widget.NewButtonWithIcon("Task Queue", theme.ContentAddIcon(), func() { m.switchToView(ViewTasks) }),
		widget.NewButtonWithIcon("History", theme.HistoryIcon(), func() { m.switchToView(ViewHistory) }),
	}

	// Create nav button container with consistent styling
	navContainer := container.NewVBox()
	for _, btn := range m.navButtons {
		btn.Alignment = widget.ButtonAlignLeading
		navContainer.Add(btn)
	}

	sidebar := container.NewVBox(
		navContainer,
	)

	return sidebar
}

func (m *MainUI) switchToView(view ViewType) {
	m.currentView = view
	// Save current view to storage
	if err := m.storage.SetLastView(int(view)); err != nil {
		fmt.Printf("Error saving last view: %v\n", err)
	}

	// Update button styles (highlight active) - only for nav buttons (not Settings)
	// Nav buttons are now: 0=Monitor, 1=Tasks, 2=History
	viewToButtonIndex := map[ViewType]int{
		ViewMonitor: 0,
		ViewTasks:   1,
		ViewHistory: 2,
	}
	for i, btn := range m.navButtons {
		if viewToButtonIndex[view] == i && view != ViewSettings {
			btn.Importance = widget.HighImportance
		} else {
			btn.Importance = widget.MediumImportance
		}
		btn.Refresh()
	}

	// Get or create the view
	var viewContent fyne.CanvasObject
	switch view {
	case ViewTasks:
		if m.tasksView == nil {
			m.tasksView = NewTasksView(m.storage, m.engine)
		}
		m.tasksView.Refresh()
		viewContent = m.tasksView.Content()
	case ViewMonitor:
		if m.monitorView == nil {
			m.monitorView = NewMonitorView(m.storage, m.engine, m.julesClient)
		}
		m.monitorView.Refresh()
		viewContent = m.monitorView.Content()
	case ViewHistory:
		if m.historyView == nil {
			m.historyView = NewHistoryView(m.storage, func(title, prompt string) {
				m.switchToView(ViewTasks)
				if m.tasksView != nil {
					m.tasksView.SetInput(title, prompt)
				}
			})
		}
		m.historyView.Refresh()
		viewContent = m.historyView.Content()
	case ViewSettings:
		if m.settingsView == nil {
			m.settingsView = NewSettingsView(m.storage, m.julesClient, m.githubClient, m.engine)
		}
		viewContent = m.settingsView.Content()
	}

	m.content.Objects = []fyne.CanvasObject{viewContent}
	m.content.Refresh()
}

func (m *MainUI) onRepoSelected(repoIndex int) {
	if err := m.storage.SetActiveRepoIndex(repoIndex); err != nil {
		m.statusLabel.SetText("Error selecting repo: " + err.Error())
		return
	}
	m.refreshRepoSelector()
	m.refreshCurrentView()
}

func (m *MainUI) createHeader() fyne.CanvasObject {
	// Brand/Logo on far left - clickable to show About modal
	brandBtn := widget.NewButtonWithIcon("Juler", AppIconResource, func() {
		m.showAboutModal()
	})
	brandBtn.Importance = widget.LowImportance

	// Create repo dropdown
	m.repoSelect = widget.NewSelect([]string{}, func(selected string) {
		// Find the index from the selection
		repos := m.storage.GetRepositories()
		for i, repo := range repos {
			label := m.formatRepoLabel(i, repo)
			if label == selected {
				m.onRepoSelected(i)
				break
			}
		}
	})
	m.repoSelect.PlaceHolder = "Select repository..."

	// Create sync button (compact)
	m.syncBtn = widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), m.syncFromJules)
	m.syncBtn.Importance = widget.LowImportance

	// Create pause/resume toggle button for selected repo
	m.pauseBtn = widget.NewButtonWithIcon("", theme.MediaPauseIcon(), m.toggleRepoPaused)
	m.pauseBtn.Importance = widget.LowImportance

	// Create busy ratio label with visual indicator
	m.busyRatioLabel = widget.NewLabelWithStyle("0/0 🔄", fyne.TextAlignCenter, fyne.TextStyle{})

	// Create 24h sessions count label
	m.sessions24hLabel = widget.NewLabelWithStyle("0 sessions/24h", fyne.TextAlignCenter, fyne.TextStyle{})

	// Create sessions per week chart
	m.sessionsChart = NewSessionsChart(m.storage)

	// Settings button (icon only) - opens settings view
	m.settingsBtn = widget.NewButtonWithIcon("", theme.SettingsIcon(), func() {
		m.switchToView(ViewSettings)
	})
	m.settingsBtn.Importance = widget.LowImportance

	// Automation toggle button - prominent with state
	m.automationBtn = widget.NewButtonWithIcon("Start", theme.MediaPlayIcon(), nil)
	m.automationBtn.Importance = widget.HighImportance
	m.automationBtn.OnTapped = func() {
		if m.engine.IsRunning() {
			m.engine.Stop()
			m.automationBtn.SetText("Start")
			m.automationBtn.SetIcon(theme.MediaPlayIcon())
			m.automationBtn.Importance = widget.HighImportance
		} else {
			if err := m.engine.Start(); err != nil {
				m.statusLabel.SetText("Error: " + err.Error())
			} else {
				m.automationBtn.SetText("Running")
				m.automationBtn.SetIcon(theme.MediaStopIcon())
				m.automationBtn.Importance = widget.SuccessImportance
			}
		}
		m.automationBtn.Refresh()
	}

	// Initialize the selector
	m.refreshRepoSelector()

	// Left group: brand + repo controls
	// Wrap repoSelect in a min-width container for better readability
	repoSelectContainer := container.New(layout.NewCustomPaddedLayout(0, 0, 0, 0),
		container.NewGridWrap(fyne.NewSize(350, 36), m.repoSelect),
	)
	leftGroup := container.NewHBox(
		brandBtn,
		widget.NewSeparator(),
		repoSelectContainer,
		m.syncBtn,
		m.pauseBtn,
	)

	// Right group: status + settings + automation
	rightGroup := container.NewHBox(
		m.sessions24hLabel,
		widget.NewSeparator(),
		m.busyRatioLabel,
		widget.NewSeparator(),
		m.settingsBtn,
		m.automationBtn,
	)

	// Full header with spacer between groups
	return container.NewHBox(
		leftGroup,
		layout.NewSpacer(),
		rightGroup,
	)
}

func (m *MainUI) formatRepoLabel(index int, repo storage.Repository) string {
	// Determine busy/idle/paused status with emoji
	var statusIcon string
	if m.storage.GetActiveSession(index) != "" {
		statusIcon = "🔄" // busy
	} else if repo.Paused {
		statusIcon = "⏸️" // paused
	} else {
		statusIcon = "💤" // idle
	}
	return fmt.Sprintf("%s %s/%s - %d tasks", statusIcon, repo.Owner, repo.Name, len(repo.TaskQueue))
}

func (m *MainUI) toggleRepoPaused() {
	repoIndex := m.storage.GetActiveRepoIndex()
	if repoIndex < 0 {
		return
	}

	currentPaused := m.storage.IsRepoPaused(repoIndex)
	if err := m.storage.SetRepoPaused(repoIndex, !currentPaused); err != nil {
		m.statusLabel.SetText("Error toggling pause: " + err.Error())
		return
	}

	if !currentPaused {
		m.statusLabel.SetText("Paused task submission for selected repo")
	} else {
		m.statusLabel.SetText("Resumed task submission for selected repo")
	}
	// Refresh is triggered by storage.Subscribe callback
}

func (m *MainUI) refreshRepoSelector() {
	if m.repoSelect == nil {
		return
	}

	repos := m.storage.GetRepositories()
	options := make([]string, len(repos))
	busyCount := 0

	for i, repo := range repos {
		options[i] = m.formatRepoLabel(i, repo)
		if m.storage.GetActiveSession(i) != "" {
			busyCount++
		}
	}

	m.repoSelect.Options = options

	// Set selected to current active repo
	activeIndex := m.storage.GetActiveRepoIndex()
	if activeIndex >= 0 && activeIndex < len(repos) {
		m.repoSelect.Selected = options[activeIndex]
	}

	// Update pause button appearance based on selected repo's pause state
	if m.pauseBtn != nil && activeIndex >= 0 && activeIndex < len(repos) {
		if repos[activeIndex].Paused {
			m.pauseBtn.SetIcon(theme.MediaPlayIcon())
			m.pauseBtn.Importance = widget.WarningImportance
		} else {
			m.pauseBtn.SetIcon(theme.MediaPauseIcon())
			m.pauseBtn.Importance = widget.LowImportance
		}
		m.pauseBtn.Refresh()
	}
	m.repoSelect.Refresh()

	// Update busy ratio label
	m.busyRatioLabel.SetText(fmt.Sprintf("%d/%d 🔄", busyCount, len(repos)))

	// Update 24h sessions count
	sessions24h := m.storage.GetSessionsLast24h()
	m.sessions24hLabel.SetText(fmt.Sprintf("%d sessions/24h", sessions24h))

	// Update sessions bar chart
	if m.sessionsChart != nil {
		m.sessionsChart.Refresh()
	}
}

func (m *MainUI) refreshCurrentView() {
	switch m.currentView {
	case ViewTasks:
		if m.tasksView != nil {
			m.tasksView.Refresh()
		}
	case ViewMonitor:
		if m.monitorView != nil {
			m.monitorView.Refresh()
		}
	case ViewHistory:
		if m.historyView != nil {
			m.historyView.Refresh()
		}
	}
}

func (m *MainUI) syncFromJules() {
	m.syncBtn.Disable()
	m.statusLabel.SetText("Syncing repositories from Jules...")

	go func() {
		defer func() {
			fyne.Do(func() {
				m.syncBtn.Enable()
			})
		}()

		sources, err := m.julesClient.ListSources()
		if err != nil {
			fyne.Do(func() {
				m.statusLabel.SetText(fmt.Sprintf("Error: %v", err))
			})
			return
		}

		// Update storage with new sources
		for _, source := range sources {
			if source.GitHubRepo == nil {
				continue
			}

			// Check if repo already exists
			repoIndex, existing := m.storage.FindRepositoryBySource(source.Name)
			if existing == nil {
				// Add new repo
				defaultBranch := "main"
				if source.GitHubRepo.DefaultBranch != nil {
					defaultBranch = source.GitHubRepo.DefaultBranch.DisplayName
				}
				repo := storage.Repository{
					SourceID:      source.Name,
					Owner:         source.GitHubRepo.Owner,
					Name:          source.GitHubRepo.Repo,
					DefaultBranch: defaultBranch,
					TaskQueue:     []storage.Task{},
					TaskHistory:   []storage.Task{},
					MergedPRs:     []storage.MergedPR{},
					LastUsed:      time.Now(),
				}
				if err := m.storage.AddRepository(repo); err != nil {
					fyne.Do(func() {
						m.statusLabel.SetText(fmt.Sprintf("Error adding repo: %v", err))
					})
					continue
				}
				// Get the index of the newly added repo
				repoIndex, _ = m.storage.FindRepositoryBySource(source.Name)
			}

			// Sync history for this repo (pull sessions from Jules)
			m.syncHistoryForRepo(repoIndex, source.Name)
		}

		// Sort all histories by date and save
		if err := m.storage.SortHistory(); err != nil {
			fmt.Printf("Error sorting history: %v\n", err)
		}

		// Update UI on main thread
		fyne.Do(func() {
			m.statusLabel.SetText(fmt.Sprintf("Synced %d repositories", len(sources)))
			m.refreshRepoSelector()
		})
	}()
}

// syncHistoryForRepo pulls all historical sessions for a repository from Jules
func (m *MainUI) syncHistoryForRepo(repoIndex int, sourceID string) {
	sessions, err := m.julesClient.ListSessionsForSource(sourceID)
	if err != nil {
		fmt.Printf("Error listing sessions for %s: %v\n", sourceID, err)
		return
	}

	for _, s := range sessions {
		status := strings.ToLower(string(s.State))
		// We import everything now to ensure counts are correct
		task := storage.Task{
			ID:          s.ID,
			Prompt:      s.Prompt,
			Title:       s.Title,
			CreatedAt:   s.CreateTime,
			CompletedAt: s.UpdateTime,
			Status:      status,
			SessionID:   s.ID,
			SessionURL:  s.URL,
		}
		if err := m.storage.UpsertTaskToHistory(repoIndex, task); err != nil {
			fmt.Printf("Error adding task to history: %v\n", err)
		}
	}
}

func (m *MainUI) showAboutModal() {
	logo := canvas.NewImageFromResource(MascotResource)
	logo.FillMode = canvas.ImageFillContain
	logo.SetMinSize(fyne.NewSize(300, 300))

	title := widget.NewLabelWithStyle("Juler", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	credit := widget.NewLabelWithStyle("by David Burhans", fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	julesURL, _ := url.Parse("https://jules.google")
	link := widget.NewHyperlink("jules.google", julesURL)
	link.Alignment = fyne.TextAlignCenter

	content := container.NewVBox(
		title,
		layout.NewSpacer(),
		container.NewCenter(logo),
		credit,
		link,
		layout.NewSpacer(),
	)

	d := dialog.NewCustom("About Juler", "Close", content, m.window)
	d.Resize(fyne.NewSize(500, 550))
	d.Show()
}

