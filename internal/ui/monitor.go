package ui

import (
	"fmt"
	"net/url"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"juler/internal/automation"
	"juler/internal/jules"
	"juler/internal/storage"
)

// MonitorView displays the current session status
type MonitorView struct {
	storage     *storage.Storage
	engine      *automation.Engine
	julesClient *jules.Client

	container      *fyne.Container
	stateLabel     *widget.Label
	titleLabel     *widget.Label
	promptLabel    *widget.Label
	urlLink        *widget.Hyperlink
	progressBar    *widget.ProgressBarInfinite
	refreshBtn     *widget.Button
	clearBtn       *widget.Button
	approveBtn     *widget.Button
	eventLog       *widget.List
	events         []automation.Event
	eventsMutex    sync.Mutex
	currentSession *jules.Session
}

// NewMonitorView creates a new monitor view
func NewMonitorView(store *storage.Storage, engine *automation.Engine, client *jules.Client) *MonitorView {
	v := &MonitorView{
		storage:     store,
		engine:      engine,
		julesClient: client,
		events:      make([]automation.Event, 0),
	}
	v.buildUI()
	v.setupEventHandler()
	return v
}

func (v *MonitorView) setupEventHandler() {
	v.engine.OnEvent(func(event automation.Event) {
		// Add to event log (keep last 50)
		v.eventsMutex.Lock()
		v.events = append(v.events, event)
		if len(v.events) > 50 {
			v.events = v.events[1:]
		}
		v.eventsMutex.Unlock()

		// Update UI if session changed and matches active repo
		if event.Session != nil {
			repoIndex := v.storage.GetActiveRepoIndex()
			repo, err := v.storage.GetRepository(repoIndex)
			if err == nil && (repo.SourceID == event.Session.SourceContext.Source ||
				strings.HasSuffix(event.Session.SourceContext.Source, repo.SourceID)) {
				fyne.Do(func() {
					v.currentSession = event.Session
					v.updateSessionDisplay()
				})
			}
		}

		if v.eventLog != nil {
			fyne.Do(func() {
				v.eventLog.Refresh()
			})
		}
	})
}

func (v *MonitorView) buildUI() {
	// Header
	title := widget.NewLabelWithStyle("Session Monitor", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})

	v.refreshBtn = widget.NewButtonWithIcon("Refresh", theme.ViewRefreshIcon(), v.refreshSession)
	v.clearBtn = widget.NewButtonWithIcon("Clear", theme.ContentClearIcon(), v.clearSession)
	v.clearBtn.Importance = widget.LowImportance

	header := container.NewHBox(title, layout.NewSpacer(), v.refreshBtn, v.clearBtn)

	// Session info panel
	v.stateLabel = widget.NewLabelWithStyle("No active session", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	v.titleLabel = widget.NewLabel("")
	v.promptLabel = widget.NewLabel("")
	v.promptLabel.Wrapping = fyne.TextWrapOff // Disable wrapping to allow horizontal scrolling

	v.urlLink = widget.NewHyperlink("Open in Jules", nil)
	v.urlLink.Hidden = true

	v.progressBar = widget.NewProgressBarInfinite()
	v.progressBar.Stop()
	v.progressBar.Hidden = true

	v.approveBtn = widget.NewButtonWithIcon("Approve Plan", theme.ConfirmIcon(), v.approvePlan)
	v.approveBtn.Hidden = true
	v.approveBtn.Importance = widget.HighImportance

	sessionPanelContent := container.NewVBox(
		widget.NewCard("Current Session", "", container.NewVBox(
			v.stateLabel,
			container.NewHScroll(container.NewVBox(
				v.titleLabel,
				v.promptLabel,
			)),
			container.NewHBox(v.urlLink, layout.NewSpacer(), v.approveBtn),
		)),
	)

	sessionPanel := container.NewVScroll(sessionPanelContent)

	// Event log
	v.eventLog = widget.NewList(
		func() int {
			v.eventsMutex.Lock()
			defer v.eventsMutex.Unlock()
			return len(v.events)
		},
		func() fyne.CanvasObject {
			return container.NewHBox(
				widget.NewIcon(theme.InfoIcon()),
				widget.NewLabel("Event message..."),
				layout.NewSpacer(),
				widget.NewLabel("00:00:00"),
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			// Show events in reverse order (newest first)
			v.eventsMutex.Lock()
			idx := len(v.events) - 1 - id
			if idx < 0 || idx >= len(v.events) {
				v.eventsMutex.Unlock()
				return
			}
			event := v.events[idx]
			v.eventsMutex.Unlock()

			c := obj.(*fyne.Container)
			icon := c.Objects[0].(*widget.Icon)
			msg := c.Objects[1].(*widget.Label)
			ts := c.Objects[3].(*widget.Label)

			switch event.Type {
			case automation.EventError:
				icon.SetResource(theme.ErrorIcon())
			case automation.EventSessionCompleted, automation.EventPRMerged:
				icon.SetResource(theme.ConfirmIcon())
			case automation.EventSessionFailed:
				icon.SetResource(theme.WarningIcon())
			default:
				icon.SetResource(theme.InfoIcon())
			}

			msg.SetText(event.Message)
			ts.SetText(event.Timestamp.Format("15:04:05"))
		},
	)

	logCard := widget.NewCard("Event Log", "", v.eventLog)

	v.container = container.NewBorder(
		container.NewVBox(header, v.progressBar, widget.NewSeparator()),
		nil, nil, nil,
		container.NewVSplit(sessionPanel, logCard),
	)
}

func (v *MonitorView) updateSessionDisplay() {
	// Ensure we are on UI thread for reading/writing UI and v.currentSession if called from elsewhere
	// But since we are calling this from fyne.Do usually, it might be redundant but safe.
	// Actually, easier to assumption callers use fyne.Do or we wrap the whole thing.
	// Since we are fixing callers, let's just make sure this function assumes UI thread.
	// But wait, I modified this function before to have fyne.Do inside.
	// I should remove the internal fyne.Do and ensure callers use it?
	// Or wrap the WHOLE thing in fyne.Do.
	// Let's wrap the whole thing in fyne.Do.

	fyne.Do(func() {
		if v.currentSession == nil {
			v.stateLabel.SetText("No active session")
			v.titleLabel.SetText("")
			v.promptLabel.SetText("")
			v.urlLink.Hidden = true
			v.progressBar.Stop()
			v.progressBar.Hidden = true
			v.approveBtn.Hidden = true
			v.approveBtn.Hidden = true
			v.clearBtn.Hidden = true
			return
		}

		v.clearBtn.Hidden = false

		s := v.currentSession

		// State with color indicator
		stateText := string(s.State)
		switch s.State {
		case jules.StateCompleted:
			stateText = "✅ " + stateText
		case jules.StateFailed:
			stateText = "❌ " + stateText
		case jules.StateInProgress:
			stateText = "🔄 " + stateText
		case jules.StateAwaitingPlanApproval:
			stateText = "⏳ " + stateText
		case jules.StatePlanning:
			stateText = "📝 " + stateText
		case jules.StateQueued:
			stateText = "📋 " + stateText
		}
		v.stateLabel.SetText(stateText)

		v.titleLabel.SetText(s.Title)
		v.promptLabel.SetText(truncateString(s.Prompt, 1000))

		if s.URL != "" {
			u, _ := url.Parse(s.URL)
			v.urlLink.SetURL(u)
			v.urlLink.Hidden = false
		}

		// Show/hide progress bar based on state
		if s.State == jules.StateInProgress || s.State == jules.StatePlanning || s.State == jules.StateQueued {
			v.progressBar.Hidden = false
			v.progressBar.Start()
		} else {
			v.progressBar.Stop()
			v.progressBar.Hidden = true
		}

		// Show approve button if awaiting approval
		v.approveBtn.Hidden = s.State != jules.StateAwaitingPlanApproval
	})
}

func (v *MonitorView) refreshSession() {
	repoIndex := v.storage.GetActiveRepoIndex()
	sessionID := v.storage.GetActiveSession(repoIndex)
	if sessionID == "" {
		v.currentSession = nil
		v.updateSessionDisplay()
		return
	}

	go func() {
		session, err := v.julesClient.GetSession(sessionID)
		if err != nil {
			v.eventsMutex.Lock()
			v.events = append(v.events, automation.Event{
				Type:    automation.EventError,
				Message: fmt.Sprintf("Failed to refresh: %v", err),
			})
			v.eventsMutex.Unlock()
			if v.eventLog != nil {
				fyne.Do(func() {
					v.eventLog.Refresh()
				})
			}
			return
		}
		fyne.Do(func() {
			v.currentSession = session
			v.updateSessionDisplay()
		})
	}()
}

func (v *MonitorView) clearSession() {
	if v.currentSession == nil {
		return
	}

	var dialog *widget.PopUp
	dialog = widget.NewModalPopUp(
		container.NewVBox(
			widget.NewLabel("Are you sure you want to DELETE the active session?"),
			widget.NewLabel("This will PERMANENTLY DELETE the session from the server."),
			container.NewHBox(
				layout.NewSpacer(),
				widget.NewButton("Cancel", func() {
					dialog.Hide()
				}),
				widget.NewButtonWithIcon("Delete Session", theme.DeleteIcon(), func() {
					// Delete from backend
					if err := v.julesClient.DeleteSession(v.currentSession.Name); err != nil {
						v.eventsMutex.Lock()
						v.events = append(v.events, automation.Event{
							Type:    automation.EventError,
							Message: fmt.Sprintf("Failed to delete session: %v", err),
						})
						v.eventsMutex.Unlock()
					} else {
						v.eventsMutex.Lock()
						v.events = append(v.events, automation.Event{
							Type:    automation.EventSessionUpdated,
							Message: "Session deleted from server",
						})
						v.eventsMutex.Unlock()
					}

					// Clear locally regardless of remote error (to unstuck)
					// Storage notification will trigger Refresh() -> updateSessionDisplay()
					repoIndex := v.storage.GetActiveRepoIndex()
					if err := v.storage.ClearActiveSession(repoIndex); err != nil {
						v.eventsMutex.Lock()
						v.events = append(v.events, automation.Event{
							Type:    automation.EventError,
							Message: fmt.Sprintf("Failed to clear local session: %v", err),
						})
						v.eventsMutex.Unlock()
					}
					
					dialog.Hide()
				}),
			),
		),
		fyne.CurrentApp().Driver().CanvasForObject(v.container),
	)
	dialog.Show()
}

func (v *MonitorView) approvePlan() {
	// Capture session for use in goroutine
	session := v.currentSession
	if session == nil {
		return
	}

	go func() {
		_, err := v.julesClient.ApprovePlan(session.Name)
		if err != nil {
			v.eventsMutex.Lock()
			v.events = append(v.events, automation.Event{
				Type:    automation.EventError,
				Message: fmt.Sprintf("Failed to approve plan: %v", err),
			})
			v.eventsMutex.Unlock()
		} else {
			v.eventsMutex.Lock()
			v.events = append(v.events, automation.Event{
				Type:    automation.EventSessionUpdated,
				Message: "Plan approved",
			})
			v.eventsMutex.Unlock()
		}
		// Refresh session (it launches its own goroutine, but we want to ensure order or just call it)
		// refreshSession starts a goroutine, so it's non-blocking.
		fyne.Do(func() {
			v.refreshSession()
		})
		
		if v.eventLog != nil {
			fyne.Do(func() {
				v.eventLog.Refresh()
			})
		}
	}()
}

// Content returns the view content
func (v *MonitorView) Content() fyne.CanvasObject {
	return v.container
}

// Refresh refreshes the view
func (v *MonitorView) Refresh() {
	v.refreshSession()
	if v.eventLog != nil {
		fyne.Do(func() {
			v.eventLog.Refresh()
		})
	}
}
