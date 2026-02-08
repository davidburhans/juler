package ui

import (
	"net/url"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"juler/internal/automation"
	"juler/internal/github"
	"juler/internal/jules"
	"juler/internal/storage"
)

// SettingsView displays app settings
type SettingsView struct {
	storage      *storage.Storage
	julesClient  *jules.Client
	githubClient *github.Client
	engine       *automation.Engine

	container *fyne.Container

	julesKeyEntry    *widget.Entry
	githubTokenEntry *widget.Entry
	autoMergeCheck   *widget.Check
	autoApproveCheck *widget.Check
	pollIntervalEntry *widget.Entry
	minimizeToTrayCheck *widget.Check
	statusLabel      *widget.Label
}

// NewSettingsView creates a new settings view
func NewSettingsView(store *storage.Storage, julesClient *jules.Client, githubClient *github.Client, engine *automation.Engine) *SettingsView {
	v := &SettingsView{
		storage:      store,
		julesClient:  julesClient,
		githubClient: githubClient,
		engine:       engine,
	}
	v.buildUI()
	return v
}

func (v *SettingsView) buildUI() {
	config := v.storage.GetConfig()

	// Header
	title := widget.NewLabelWithStyle("Settings", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})

	// Jules API Key
	v.julesKeyEntry = widget.NewPasswordEntry()
	v.julesKeyEntry.SetPlaceHolder("Enter your Jules API key")
	v.julesKeyEntry.SetText(config.JulesAPIKey)

	julesAPIURL, _ := url.Parse("https://jules.google.com/settings/api")
	julesAPILink := widget.NewHyperlink("Get your API key →", julesAPIURL)

	julesCard := widget.NewCard("Jules API", "", container.NewVBox(
		widget.NewLabel("API Key"),
		v.julesKeyEntry,
		julesAPILink,
	))

	// GitHub Token
	v.githubTokenEntry = widget.NewPasswordEntry()
	v.githubTokenEntry.SetPlaceHolder("Enter your GitHub personal access token")
	v.githubTokenEntry.SetText(config.GitHubToken)

	githubTokenURL, _ := url.Parse("https://github.com/settings/tokens/new")
	githubTokenLink := widget.NewHyperlink("Create new token →", githubTokenURL)

	githubCard := widget.NewCard("GitHub API", "", container.NewVBox(
		widget.NewLabel("Personal Access Token (Classic)"),
		v.githubTokenEntry,
		container.NewVBox(
			widget.NewLabelWithStyle("Token setup instructions:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			widget.NewLabel("• Name: Juler"),
			widget.NewLabel("• Expiration: No expiration (recommended)"),
			widget.NewLabel("• Scope: repo (full control of private repos)"),
		),
		githubTokenLink,
	))

	// Automation settings
	v.autoMergeCheck = widget.NewCheck("Auto-merge PRs when session completes", nil)
	v.autoMergeCheck.SetChecked(config.AutoMerge)

	v.autoApproveCheck = widget.NewCheck("Auto-approve Jules plans", nil)
	v.autoApproveCheck.SetChecked(config.AutoApprove)

	v.pollIntervalEntry = widget.NewEntry()
	v.pollIntervalEntry.SetPlaceHolder(strconv.Itoa(storage.DefaultPollIntervalSecs))
	v.pollIntervalEntry.SetText(strconv.Itoa(config.PollIntervalSecs))

	v.minimizeToTrayCheck = widget.NewCheck("Minimize to system tray instead of closing", nil)
	v.minimizeToTrayCheck.SetChecked(config.MinimizeToTray)

	automationCard := widget.NewCard("Automation", "", container.NewVBox(
		v.autoMergeCheck,
		v.autoApproveCheck,
		v.minimizeToTrayCheck,
		container.NewHBox(
			widget.NewLabel("Poll interval (seconds):"),
			v.pollIntervalEntry,
		),
	))

	// Save button
	v.statusLabel = widget.NewLabel("")
	saveBtn := widget.NewButtonWithIcon("Save Settings", theme.DocumentSaveIcon(), v.saveSettings)
	saveBtn.Importance = widget.HighImportance

	// Layout
	v.container = container.NewBorder(
		container.NewVBox(title, widget.NewSeparator()),
		container.NewVBox(
			widget.NewSeparator(),
			container.NewHBox(v.statusLabel, layout.NewSpacer(), saveBtn),
		),
		nil, nil,
		container.NewVScroll(container.NewVBox(
			julesCard,
			githubCard,
			automationCard,
		)),
	)
}

func (v *SettingsView) saveSettings() {
	pollInterval, err := strconv.Atoi(v.pollIntervalEntry.Text)
	if err != nil || pollInterval < 10 {
		pollInterval = storage.DefaultPollIntervalSecs
	}

	config := storage.AppConfig{
		JulesAPIKey:      v.julesKeyEntry.Text,
		GitHubToken:      v.githubTokenEntry.Text,
		AutoMerge:        v.autoMergeCheck.Checked,
		AutoApprove:      v.autoApproveCheck.Checked,
		MinimizeToTray:   v.minimizeToTrayCheck.Checked,
		PollIntervalSecs: pollInterval,
		MaxTaskHistory:   50,
	}

	if err := v.storage.SetConfig(config); err != nil {
		v.statusLabel.SetText("Error saving: " + err.Error())
		return
	}

	// Update API clients
	v.julesClient.SetAPIKey(config.JulesAPIKey)
	v.githubClient.SetToken(config.GitHubToken)

	// Update engine poll interval
	v.engine.SetPollInterval(time.Duration(pollInterval) * time.Second)

	v.statusLabel.SetText("Settings saved successfully!")
}

// Content returns the view content
func (v *SettingsView) Content() fyne.CanvasObject {
	return v.container
}

// Refresh refreshes the view
func (v *SettingsView) Refresh() {
	// Settings view doesn't need refresh
}
