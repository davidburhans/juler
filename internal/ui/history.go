package ui

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"juler/internal/storage"
)

// HistoryView displays merged PR history and all task history
type HistoryView struct {
	storage *storage.Storage
	onReuse func(title, prompt string)

	container *fyne.Container
	repoLabel *widget.Label
	prList    *widget.List
	taskList  *widget.List
	prEmpty   *widget.Label
	taskEmpty *widget.Label
}

// NewHistoryView creates a new history view
func NewHistoryView(store *storage.Storage, onReuse func(title, prompt string)) *HistoryView {
	v := &HistoryView{
		storage: store,
		onReuse: onReuse,
	}
	v.buildUI()
	return v
}

func (v *HistoryView) buildUI() {
	// Header
	header := v.buildHeader()

	// Merged PRs Tab
	prContent := v.buildPRTab()

	// All Tasks Tab
	taskContent := v.buildTaskTab()

	// Tabs
	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon("Merged PRs", theme.ConfirmIcon(), prContent),
		container.NewTabItemWithIcon("All Tasks", theme.ListIcon(), taskContent),
	)

	v.container = container.NewBorder(
		container.NewVBox(header, widget.NewSeparator()),
		nil, nil, nil,
		tabs,
	)

	v.updateEmptyState()
}

func (v *HistoryView) buildHeader() fyne.CanvasObject {
	title := widget.NewLabelWithStyle("History", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	v.repoLabel = widget.NewLabel("")
	return container.NewHBox(title, v.repoLabel, layout.NewSpacer())
}

func (v *HistoryView) buildPRTab() fyne.CanvasObject {
	v.prEmpty = widget.NewLabel("No merged PRs yet. Start automation to see your merged PRs here!")
	v.prEmpty.Wrapping = fyne.TextWrapWord
	v.prEmpty.Alignment = fyne.TextAlignCenter

	v.prList = widget.NewList(
		func() int { return len(v.getFilteredPRs()) },
		func() fyne.CanvasObject {
			titleLabel := widget.NewLabelWithStyle("PR Title", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			titleLabel.Truncation = fyne.TextTruncateEllipsis
			repoLabel := widget.NewLabel("owner/repo")
			repoLabel.Truncation = fyne.TextTruncateEllipsis
			promptLabel := widget.NewLabel("Task prompt preview...")
			promptLabel.Truncation = fyne.TextTruncateEllipsis
			
			return container.NewBorder(
				nil, nil,
				widget.NewIcon(theme.ConfirmIcon()),
				container.NewHBox(
					widget.NewButtonWithIcon("", theme.SearchIcon(), nil),
					widget.NewButtonWithIcon("", theme.DocumentCreateIcon(), nil),
					widget.NewButtonWithIcon("", theme.MediaReplayIcon(), nil),
				),
				container.NewVBox(
					titleLabel,
					repoLabel,
					promptLabel,
					widget.NewLabel("Merged: 2024-01-01 12:00:00"),
				),
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			prs := v.getFilteredPRs()
			if id >= len(prs) {
				return
			}
			pr := prs[id]

			c := obj.(*fyne.Container)
			labels := c.Objects[0].(*fyne.Container)
			buttons := c.Objects[2].(*fyne.Container)

			labels.Objects[0].(*widget.Label).SetText(cleanAndTruncate(pr.pr.Title, 60))
			labels.Objects[1].(*widget.Label).SetText(fmt.Sprintf("%s/%s", pr.owner, pr.repo))
			labels.Objects[2].(*widget.Label).SetText(cleanAndTruncate(pr.pr.Prompt, 100))
			labels.Objects[3].(*widget.Label).SetText("Merged: " + pr.pr.MergedAt.Format("2006-01-02 15:04"))

			// Open button
			buttons.Objects[0].(*widget.Button).OnTapped = func() {
				u, err := url.Parse(pr.pr.URL)
				if err == nil {
					fyne.CurrentApp().OpenURL(u)
				}
			}

			// Reuse button
			buttons.Objects[1].(*widget.Button).OnTapped = func() {
				if v.onReuse != nil {
					v.onReuse(pr.pr.Title, pr.pr.Prompt)
				}
			}

			// Promote to Default button
			buttons.Objects[2].(*widget.Button).OnTapped = func() {
				// Find the repo index
				repos := v.storage.GetRepositories()
				for i, r := range repos {
					if r.Owner == pr.owner && r.Name == pr.repo {
						defaultTask := storage.DefaultTask{
							ID:     fmt.Sprintf("default_%d", time.Now().UnixNano()),
							Title:  pr.pr.Title,
							Prompt: pr.pr.Prompt,
						}
						v.storage.AddDefaultTask(i, defaultTask)
						break
					}
				}
			}
		},
	)

	return container.NewStack(v.prList, v.prEmpty)
}

func (v *HistoryView) buildTaskTab() fyne.CanvasObject {
	v.taskEmpty = widget.NewLabel("No task history yet. Run some tasks or sync external sessions!")
	v.taskEmpty.Wrapping = fyne.TextWrapWord
	v.taskEmpty.Alignment = fyne.TextAlignCenter

	v.taskList = widget.NewList(
		func() int { return len(v.getFilteredTasks()) },
		func() fyne.CanvasObject {
			titleLabel := widget.NewLabelWithStyle("Task Title", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			titleLabel.Truncation = fyne.TextTruncateEllipsis
			repoLabel := widget.NewLabel("owner/repo")
			repoLabel.Truncation = fyne.TextTruncateEllipsis
			promptLabel := widget.NewLabel("Task prompt preview...")
			promptLabel.Truncation = fyne.TextTruncateEllipsis

			return container.NewBorder(
				nil, nil,
				widget.NewIcon(theme.DocumentIcon()),
				container.NewHBox(
					widget.NewButtonWithIcon("", theme.DocumentCreateIcon(), nil),
					widget.NewButtonWithIcon("", theme.MediaReplayIcon(), nil),
				),
				container.NewVBox(
					titleLabel,
					repoLabel,
					promptLabel,
					widget.NewLabel("Created: 2024-01-01 12:00:00"),
				),
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			tasks := v.getFilteredTasks()
			if id >= len(tasks) {
				return
			}
			t := tasks[id]

			c := obj.(*fyne.Container)
			icon := c.Objects[1].(*widget.Icon)
			buttons := c.Objects[2].(*fyne.Container)
			labels := c.Objects[0].(*fyne.Container)

			if t.task.IsExternal {
				icon.SetResource(theme.ComputerIcon())
			} else {
				icon.SetResource(theme.DocumentIcon())
			}

			title := t.task.Title
			if title == "" {
				title = truncateString(t.task.Prompt, 40)
			}
			labels.Objects[0].(*widget.Label).SetText(cleanAndTruncate(title, 60))
			labels.Objects[1].(*widget.Label).SetText(fmt.Sprintf("%s/%s", t.owner, t.repo))
			labels.Objects[2].(*widget.Label).SetText(cleanAndTruncate(t.task.Prompt, 100))
			labels.Objects[3].(*widget.Label).SetText("Created: " + t.task.CreatedAt.Format("2006-01-02 15:04"))

			// Reuse button
			buttons.Objects[0].(*widget.Button).OnTapped = func() {
				if v.onReuse != nil {
					v.onReuse(t.task.Title, t.task.Prompt)
				}
			}

			// Promote to Default button
			buttons.Objects[1].(*widget.Button).OnTapped = func() {
				// Find the repo index
				repos := v.storage.GetRepositories()
				for i, r := range repos {
					if r.Owner == t.owner && r.Name == t.repo {
						defaultTask := storage.DefaultTask{
							ID:     fmt.Sprintf("default_%d", time.Now().UnixNano()),
							Title:  t.task.Title,
							Prompt: t.task.Prompt,
						}
						v.storage.AddDefaultTask(i, defaultTask)
						break
					}
				}
			}
		},
	)

	return container.NewStack(v.taskList, v.taskEmpty)
}

func (v *HistoryView) updateEmptyState() {
	// PRs
	if v.prEmpty != nil {
		prs := v.getFilteredPRs()
		if len(prs) == 0 {
			v.prEmpty.Show()
		} else {
			v.prEmpty.Hide()
		}
		v.prEmpty.Refresh()
	}

	// Tasks
	if v.taskEmpty != nil {
		tasks := v.getFilteredTasks()
		if len(tasks) == 0 {
			v.taskEmpty.Show()
		} else {
			v.taskEmpty.Hide()
		}
		v.taskEmpty.Refresh()
	}
}

type prWithRepo struct {
	pr    storage.MergedPR
	owner string
	repo  string
}

type taskWithRepo struct {
	task  storage.Task
	owner string
	repo  string
}

func (v *HistoryView) getFilteredPRs() []prWithRepo {
	repoIndex := v.storage.GetActiveRepoIndex()
	repo, err := v.storage.GetRepository(repoIndex)
	if err != nil || repo == nil {
		return nil
	}

	var result []prWithRepo
	for _, pr := range repo.MergedPRs {
		result = append(result, prWithRepo{
			pr:    pr,
			owner: repo.Owner,
			repo:  repo.Name,
		})
	}

	// Sort by merged time (newest first)
	for i := 0; i < len(result)-1; i++ {
		for j := i + 1; j < len(result); j++ {
			if result[j].pr.MergedAt.After(result[i].pr.MergedAt) {
				result[i], result[j] = result[j], result[i]
			}
		}
	}

	return result
}

func (v *HistoryView) getFilteredTasks() []taskWithRepo {
	repoIndex := v.storage.GetActiveRepoIndex()
	repo, err := v.storage.GetRepository(repoIndex)
	if err != nil || repo == nil {
		return nil
	}

	var result []taskWithRepo
	for _, t := range repo.TaskHistory {
		result = append(result, taskWithRepo{
			task:  t,
			owner: repo.Owner,
			repo:  repo.Name,
		})
	}

	// Sort by created time (newest first)
	for i := 0; i < len(result)-1; i++ {
		for j := i + 1; j < len(result); j++ {
			if result[j].task.CreatedAt.After(result[i].task.CreatedAt) {
				result[i], result[j] = result[j], result[i]
			}
		}
	}

	return result
}

// Content returns the view content
func (v *HistoryView) Content() fyne.CanvasObject {
	return v.container
}

// Refresh refreshes the view
func (v *HistoryView) Refresh() {
	// Update repo label
	repoIndex := v.storage.GetActiveRepoIndex()
	repo, err := v.storage.GetRepository(repoIndex)
	if err == nil && repo != nil {
		v.repoLabel.SetText(fmt.Sprintf("for %s/%s", repo.Owner, repo.Name))
	} else {
		v.repoLabel.SetText("(no repo selected)")
	}

	if v.prList != nil {
		v.prList.Refresh()
	}
	if v.taskList != nil {
		v.taskList.Refresh()
	}
	v.updateEmptyState()
}

func cleanAndTruncate(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.TrimSpace(s)

	if len(s) <= maxLen {
		return s
	}
	// Use runes to avoid cutting multi-byte characters
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-3]) + "..."
}
