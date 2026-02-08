package ui

import (
	"bufio"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"juler/internal/automation"
	localstorage "juler/internal/storage"
)

// TasksView displays and manages the task queue
type TasksView struct {
	storage *localstorage.Storage
	engine  *automation.Engine

	container   *fyne.Container
	repoLabel   *widget.Label
	list        *widget.List
	emptyLabel  *widget.Label
	promptEntry *widget.Entry
	titleEntry  *widget.Entry
}

// NewTasksView creates a new tasks view
func NewTasksView(store *localstorage.Storage, engine *automation.Engine) *TasksView {
	v := &TasksView{
		storage: store,
		engine:  engine,
	}
	v.buildUI()
	return v
}

func (v *TasksView) buildUI() {
	// Header with repo name
	title := widget.NewLabelWithStyle("Task Queue", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	v.repoLabel = widget.NewLabel("")

	header := container.NewHBox(title, v.repoLabel, layout.NewSpacer())

	// Task input form
	v.titleEntry = widget.NewEntry()
	v.titleEntry.SetPlaceHolder("Task title (optional)")

	v.promptEntry = widget.NewMultiLineEntry()
	v.promptEntry.SetPlaceHolder("Enter task prompt for Jules...\n\nExample: Fix the bug in login.js where the form doesn't validate email addresses properly")
	v.promptEntry.SetMinRowsVisible(4)

	addBtn := widget.NewButtonWithIcon("Add to Queue", theme.ContentAddIcon(), v.addTask)
	addBtn.Importance = widget.HighImportance

	importBtn := widget.NewButtonWithIcon("Import from File", theme.FileIcon(), v.importTasks)

	importHelp := widget.NewLabelWithStyle("File format: one task per line, no subject.", fyne.TextAlignTrailing, fyne.TextStyle{Italic: true})
	importHelp.Hide() // Show when hovering or similar? Let's just show it for now.

	inputForm := container.NewVBox(
		widget.NewLabel("New Task"),
		v.titleEntry,
		v.promptEntry,
		container.NewHBox(
			widget.NewLabelWithStyle("Markdown format: # Title for new task", fyne.TextAlignLeading, fyne.TextStyle{Italic: true}),
			layout.NewSpacer(),
			importBtn,
			addBtn,
		),
	)

	// Task list
	v.list = widget.NewList(
		func() int {
			repo := v.getActiveRepo()
			if repo == nil {
				return 0
			}
			return len(repo.TaskQueue)
		},
		func() fyne.CanvasObject {
			titleLabel := widget.NewLabelWithStyle("Title", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			titleLabel.Truncation = fyne.TextTruncateEllipsis
			promptLabel := widget.NewLabel("Prompt preview...")
			promptLabel.Truncation = fyne.TextTruncateEllipsis

			return container.NewBorder(
				nil, nil,
				widget.NewIcon(theme.DocumentIcon()),
				container.NewHBox(
					widget.NewButtonWithIcon("", theme.MoveUpIcon(), nil),
					widget.NewButtonWithIcon("", theme.MoveDownIcon(), nil),
					widget.NewButtonWithIcon("", theme.DeleteIcon(), nil),
				),
				container.NewVBox(
					titleLabel,
					promptLabel,
				),
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			repo := v.getActiveRepo()
			if repo == nil || id >= len(repo.TaskQueue) {
				return
			}
			task := repo.TaskQueue[id]

			c := obj.(*fyne.Container)
			labels := c.Objects[0].(*fyne.Container)
			buttons := c.Objects[2].(*fyne.Container)

			title := task.Title
			if title == "" {
				title = truncateString(task.Prompt, 50)
			}
			labels.Objects[0].(*widget.Label).SetText(title)
			labels.Objects[1].(*widget.Label).SetText(task.Prompt)

			// Move up button
			buttons.Objects[0].(*widget.Button).OnTapped = func() { v.moveTask(id, -1) }
			// Move down button
			buttons.Objects[1].(*widget.Button).OnTapped = func() { v.moveTask(id, 1) }
			// Delete button
			buttons.Objects[2].(*widget.Button).OnTapped = func() { v.deleteTask(id) }
		},
	)

	// Task history section
	historyBtn := widget.NewButtonWithIcon("Task History", theme.HistoryIcon(), v.showHistory)

	// Default tasks section
	defaultsBtn := widget.NewButtonWithIcon("Default Tasks", theme.MediaReplayIcon(), v.showDefaultTasks)

	// Sync external sessions
	syncBtn := widget.NewButtonWithIcon("Sync External", theme.DownloadIcon(), v.syncExternalSessions)

	// Empty state
	v.emptyLabel = widget.NewLabel("No tasks in queue. Add a task above to get started.")
	v.emptyLabel.Wrapping = fyne.TextWrapWord
	v.emptyLabel.Alignment = fyne.TextAlignCenter

	v.container = container.NewBorder(
		container.NewVBox(header, widget.NewSeparator(), inputForm, widget.NewSeparator()),
		container.NewVBox(widget.NewSeparator(), container.NewHBox(historyBtn, defaultsBtn, syncBtn)),
		nil, nil,
		container.NewStack(v.list, v.emptyLabel),
	)

	v.updateEmptyState()
}

func (v *TasksView) getActiveRepo() *localstorage.Repository {
	repoIndex := v.storage.GetActiveRepoIndex()
	repo, _ := v.storage.GetRepository(repoIndex)
	return repo
}

func (v *TasksView) addTask() {
	prompt := strings.TrimSpace(v.promptEntry.Text)
	if prompt == "" {
		return
	}

	title := strings.TrimSpace(v.titleEntry.Text)
	repoIndex := v.storage.GetActiveRepoIndex()

	task := localstorage.Task{
		ID:        fmt.Sprintf("task_%d", time.Now().UnixNano()),
		Prompt:    prompt,
		Title:     title,
		CreatedAt: time.Now(),
		Status:    "pending",
	}

	if err := v.storage.AddTaskToQueue(repoIndex, task); err != nil {
		// Show error
		return
	}

	v.promptEntry.SetText("")
	v.titleEntry.SetText("")
}

func (v *TasksView) moveTask(index, direction int) {
	repoIndex := v.storage.GetActiveRepoIndex()
	repo, err := v.storage.GetRepository(repoIndex)
	if err != nil || repo == nil {
		return
	}

	newIndex := index + direction
	if newIndex < 0 || newIndex >= len(repo.TaskQueue) {
		return
	}

	// Swap tasks
	repo.TaskQueue[index], repo.TaskQueue[newIndex] = repo.TaskQueue[newIndex], repo.TaskQueue[index]
	if err := v.storage.UpdateRepository(repoIndex, *repo); err != nil {
		return
	}
}

func (v *TasksView) deleteTask(index int) {
	repoIndex := v.storage.GetActiveRepoIndex()
	if err := v.storage.RemoveTaskFromQueue(repoIndex, index); err != nil {
		return
	}
}

func (v *TasksView) showHistory() {
	repo := v.getActiveRepo()
	if repo == nil {
		return
	}
	repoIndex := v.storage.GetActiveRepoIndex()

	// Create a dialog showing task history
	items := make([]fyne.CanvasObject, 0, len(repo.TaskHistory))
	for _, task := range repo.TaskHistory {
		taskCopy := task // Capture for closures
		prompt := task.Prompt
		title := task.Title

		// Create indicator for external tasks
		var icon fyne.CanvasObject
		if task.IsExternal {
			icon = widget.NewIcon(theme.ComputerIcon()) // External indicator
		} else {
			icon = widget.NewIcon(theme.DocumentIcon())
		}

		// Task description
		displayTitle := title
		if displayTitle == "" {
			displayTitle = truncateString(prompt, 40)
		}

		// Button: Reuse - loads into editor
		reuseBtn := widget.NewButtonWithIcon("Edit", theme.DocumentCreateIcon(), func() {
			v.titleEntry.SetText(taskCopy.Title)
			v.promptEntry.SetText(taskCopy.Prompt)
		})

		// Button: Quick Queue - adds directly to queue
		queueBtn := widget.NewButtonWithIcon("Queue", theme.ContentAddIcon(), func() {
			newTask := localstorage.Task{
				ID:        fmt.Sprintf("task_%d", time.Now().UnixNano()),
				Prompt:    taskCopy.Prompt,
				Title:     taskCopy.Title,
				CreatedAt: time.Now(),
				Status:    "pending",
			}
			if err := v.storage.AddTaskToQueue(repoIndex, newTask); err == nil {
			}
		})

		// Button: Promote to Default
		promoteBtn := widget.NewButtonWithIcon("Default", theme.MediaReplayIcon(), func() {
			defaultTask := localstorage.DefaultTask{
				ID:     fmt.Sprintf("default_%d", time.Now().UnixNano()),
				Title:  taskCopy.Title,
				Prompt: taskCopy.Prompt,
			}
			v.storage.AddDefaultTask(repoIndex, defaultTask)
		})

		row := container.NewBorder(
			nil, nil,
			icon,
			container.NewHBox(reuseBtn, queueBtn, promoteBtn),
			widget.NewLabel(displayTitle),
		)
		items = append(items, row)
	}

	if len(items) == 0 {
		items = append(items, widget.NewLabel("No task history yet. Sync external sessions or run some tasks."))
	}

	content := container.NewVScroll(container.NewVBox(items...))
	content.SetMinSize(fyne.NewSize(600, 350))

	d := dialog.NewCustom("Task History", "Close", content, fyne.CurrentApp().Driver().AllWindows()[0])
	d.Show()
}

// Content returns the view content
func (v *TasksView) Content() fyne.CanvasObject {
	return v.container
}

// Refresh refreshes the view
func (v *TasksView) Refresh() {
	repo := v.getActiveRepo()
	if repo != nil {
		v.repoLabel.SetText(fmt.Sprintf("for %s/%s", repo.Owner, repo.Name))
	} else {
		v.repoLabel.SetText("(no repo selected)")
	}
	if v.list != nil {
		v.list.Refresh()
		v.updateEmptyState()
	}
}

func (v *TasksView) updateEmptyState() {
	repo := v.getActiveRepo()
	hasTasks := repo != nil && len(repo.TaskQueue) > 0

	if hasTasks {
		v.emptyLabel.Hide()
	} else {
		v.emptyLabel.Show()
	}
	v.emptyLabel.Refresh()
}

func (v *TasksView) showDefaultTasks() {
	v.showDefaultTasksDialog(nil)
}

func (v *TasksView) showDefaultTasksDialog(existingDialog dialog.Dialog) {
	// Close existing dialog if provided
	if existingDialog != nil {
		existingDialog.Hide()
	}

	repo := v.getActiveRepo()
	if repo == nil {
		return
	}
	repoIndex := v.storage.GetActiveRepoIndex()

	items := make([]fyne.CanvasObject, 0, len(repo.DefaultTasks)+1)

	// We'll set this after creating the dialog
	var d dialog.Dialog

	// Add new default task form
	newTitleEntry := widget.NewEntry()
	newTitleEntry.SetPlaceHolder("Title (optional)")
	newPromptEntry := widget.NewMultiLineEntry()
	newPromptEntry.SetPlaceHolder("Default task prompt...")
	newPromptEntry.SetMinRowsVisible(2)

	addBtn := widget.NewButtonWithIcon("Add Default Task", theme.ContentAddIcon(), func() {
		prompt := strings.TrimSpace(newPromptEntry.Text)
		if prompt == "" {
			return
		}
		defaultTask := localstorage.DefaultTask{
			ID:     fmt.Sprintf("default_%d", time.Now().UnixNano()),
			Title:  strings.TrimSpace(newTitleEntry.Text),
			Prompt: prompt,
		}
		v.storage.AddDefaultTask(repoIndex, defaultTask)
		// Refresh dialog
		v.showDefaultTasksDialog(d)
	})

	newForm := container.NewVBox(
		widget.NewLabelWithStyle("Add New Default Task", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		newTitleEntry,
		newPromptEntry,
		addBtn,
		widget.NewSeparator(),
	)
	items = append(items, newForm)

	// List existing default tasks
	if len(repo.DefaultTasks) > 0 {
		items = append(items, widget.NewLabelWithStyle("Default Tasks (cycles automatically)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	}

	for i, dt := range repo.DefaultTasks {
		idx := i // Capture for closures
		dtCopy := dt

		displayTitle := dt.Title
		if displayTitle == "" {
			displayTitle = truncateString(dt.Prompt, 40)
		}

		// Pause/resume toggle button with prominent styling
		var pauseBtn *widget.Button
		if dt.Paused {
			pauseBtn = widget.NewButtonWithIcon("Resume", theme.MediaPlayIcon(), func() {
				v.storage.SetDefaultTaskPaused(repoIndex, idx, false)
				// Refresh dialog
				v.showDefaultTasksDialog(d)
			})
			pauseBtn.Importance = widget.SuccessImportance
		} else {
			pauseBtn = widget.NewButtonWithIcon("Pause", theme.MediaPauseIcon(), func() {
				v.storage.SetDefaultTaskPaused(repoIndex, idx, true)
				// Refresh dialog
				v.showDefaultTasksDialog(d)
			})
			pauseBtn.Importance = widget.LowImportance
		}

		// Edit button
		editBtn := widget.NewButtonWithIcon("", theme.DocumentCreateIcon(), func() {
			v.titleEntry.SetText(dtCopy.Title)
			v.promptEntry.SetText(dtCopy.Prompt)
		})

		// Delete button
		deleteBtn := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			v.storage.RemoveDefaultTask(repoIndex, idx)
			// Refresh dialog
			v.showDefaultTasksDialog(d)
		})

		// Create title label with status indicator
		var titleLabel *widget.Label
		var statusLabel *widget.Label
		if dt.Paused {
			titleLabel = widget.NewLabelWithStyle(displayTitle, fyne.TextAlignLeading, fyne.TextStyle{Italic: true})
			statusLabel = widget.NewLabelWithStyle("⏸ PAUSED", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		} else {
			titleLabel = widget.NewLabel(displayTitle)
			statusLabel = widget.NewLabelWithStyle("● Active", fyne.TextAlignLeading, fyne.TextStyle{})
		}

		// Icon based on paused state
		var icon fyne.CanvasObject
		if dt.Paused {
			icon = widget.NewIcon(theme.MediaPauseIcon())
		} else {
			icon = widget.NewIcon(theme.MediaReplayIcon())
		}

		row := container.NewBorder(
			nil, nil,
			icon,
			container.NewHBox(pauseBtn, editBtn, deleteBtn),
			container.NewHBox(statusLabel, titleLabel),
		)
		items = append(items, row)
	}

	if len(repo.DefaultTasks) == 0 {
		items = append(items, widget.NewLabel("No default tasks. Add one above or promote from history."))
	}

	content := container.NewVScroll(container.NewVBox(items...))
	content.SetMinSize(fyne.NewSize(550, 400))

	d = dialog.NewCustom("Default Tasks", "Close", content, fyne.CurrentApp().Driver().AllWindows()[0])
	d.Show()
}

func (v *TasksView) syncExternalSessions() {
	repoIndex := v.storage.GetActiveRepoIndex()

	go func() {
		imported, err := v.engine.SyncExternalSessions(repoIndex)
		if err != nil {
			fyne.Do(func() {
				dialog.ShowError(err, fyne.CurrentApp().Driver().AllWindows()[0])
			})
			return
		}
		fyne.Do(func() {
			dialog.ShowInformation("Sync Complete",
				fmt.Sprintf("Imported %d external sessions to history.", imported),
				fyne.CurrentApp().Driver().AllWindows()[0])
		})
	}()
}

func (v *TasksView) importTasks() {
	win := fyne.CurrentApp().Driver().AllWindows()[0]
	d := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, win)
			return
		}
		if reader == nil {
			return
		}
		defer reader.Close()
		v.importTasksFromFile(reader)
	}, win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".txt"}))
	d.Show()
}

func (v *TasksView) importTasksFromFile(reader fyne.URIReadCloser) {
	repoIndex := v.storage.GetActiveRepoIndex()
	scanner := bufio.NewScanner(reader)
	count := 0

	var currentTitle string
	var currentPrompt strings.Builder

	addTask := func() {
		prompt := strings.TrimSpace(currentPrompt.String())
		if prompt == "" && currentTitle == "" {
			return
		}

		task := localstorage.Task{
			ID:        fmt.Sprintf("task_%d", time.Now().UnixNano()+int64(count)),
			Title:     currentTitle,
			Prompt:    prompt,
			CreatedAt: time.Now(),
			Status:    "pending",
		}

		if err := v.storage.AddTaskToQueue(repoIndex, task); err == nil {
			count++
		}
		currentTitle = ""
		currentPrompt.Reset()
	}

	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "# ") || line == "#" {
			// New task starting
			addTask()
			currentTitle = strings.TrimSpace(strings.TrimPrefix(line, "#"))
		} else {
			if currentPrompt.Len() > 0 {
				currentPrompt.WriteString("\n")
			}
			currentPrompt.WriteString(line)
		}
	}
	// Add the last task
	addTask()

	if err := scanner.Err(); err != nil {
		dialog.ShowError(err, fyne.CurrentApp().Driver().AllWindows()[0])
	}

	if count > 0 {
		dialog.ShowInformation("Import Complete", fmt.Sprintf("Imported %d tasks from file.", count), fyne.CurrentApp().Driver().AllWindows()[0])
	}
}

func truncateString(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// SetInput sets the title and prompt input fields
func (v *TasksView) SetInput(title, prompt string) {
	v.titleEntry.SetText(title)
	v.promptEntry.SetText(prompt)
}
