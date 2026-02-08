# Juler - Jules Automation Desktop App

A cross-platform GUI desktop application that maximizes your Jules API usage by automating task submission, PR management, and workflow orchestration.

![Go](https://img.shields.io/badge/Go-1.25-00ADD8?style=flat&logo=go)
![Fyne](https://img.shields.io/badge/Fyne-2.7-purple?style=flat)
![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20macOS%20%7C%20Linux-lightgrey)

## 🎯 Problem

You have 100 Jules jobs per day but typically use only 10. This app automates the entire workflow:

1. **Submit** a task to Jules for your repo
2. **Monitor** session progress automatically
3. **Merge** the PR via GitHub API when complete
4. **Delete** the branch after merge
5. **Chain** immediately to the next queued task

## ✨ Features

- **Multi-repo Task Queues** - Queue multiple tasks per repository with drag-and-drop reordering
- **Automatic PR Merging** - Merges PRs and deletes branches when Jules completes
- **Scheduled Job Detection** - Waits for existing sessions to complete to avoid merge conflicts
- **Session Monitoring** - Real-time session state tracking with event log
- **Task History** - Reuse previous prompts with one click
- **Merged PR History** - Track all merged PRs with links to GitHub

## 🛠️ Prerequisites

### Windows

Fyne requires a C compiler for CGO. Install one of:

**Option 1: TDM-GCC (Recommended)**
1. Download from [TDM-GCC](https://jmeubank.github.io/tdm-gcc/)
2. Run the installer and select "MinGW-w64"
3. Restart your terminal

**Option 2: MSYS2**
1. Download from [MSYS2](https://www.msys2.org/)
2. Run: `pacman -S mingw-w64-x86_64-gcc`
3. Add `C:\msys64\mingw64\bin` to your PATH

### macOS

```bash
xcode-select --install
```

### Linux

```bash
# Debian/Ubuntu
sudo apt-get install gcc libgl1-mesa-dev xorg-dev

# Fedora
sudo dnf install gcc mesa-libGL-devel libXcursor-devel libXrandr-devel libXinerama-devel libXi-devel
```

## 🚀 Installation

```bash
# Clone the repository
git clone https://github.com/yourusername/juler.git
cd juler

# Install dependencies
go mod tidy

# Build the application
go build -o juler.exe ./cmd/juler

# Run
./juler.exe
```

## ⚙️ Configuration

1. Launch the app and go to **Settings**
2. Enter your **Jules API Key** (from Google Cloud Console)
3. Enter your **GitHub Personal Access Token** (needs `repo` scope)
4. Configure automation preferences:
   - **Auto-merge PRs** - Automatically merge when session completes
   - **Auto-approve plans** - Automatically approve Jules plans
   - **Poll interval** - How often to check session status

## 📖 Usage

### 1. Sync Repositories

1. Go to **Repositories** view
2. Click **Sync from Jules** to load your connected repos

### 2. Queue Tasks

1. Select a repository
2. Go to **Task Queue** view
3. Enter your task prompt and click **Add to Queue**
4. Reorder tasks with the up/down buttons

### 3. Start Automation

1. Click **Start Automation** in the sidebar
2. The app will:
   - Check for existing active sessions (scheduled jobs)
   - Wait for them to complete to avoid conflicts
   - Submit your first queued task
   - Monitor until completion
   - Merge the PR and delete the branch
   - Automatically start the next task

### 4. Monitor Progress

- **Monitor** view shows real-time session state
- Event log tracks all automation activity
- Click **Open in Jules** to view the session in browser

### 5. Review History

- **History** view shows all merged PRs
- Filter by repository
- Click **Open** to view PR on GitHub

## 🏗️ Project Structure

```
juler/
├── cmd/juler/
│   └── main.go              # Application entry point
├── internal/
│   ├── automation/
│   │   └── engine.go        # Automation workflow engine
│   ├── github/
│   │   └── client.go        # GitHub API client
│   ├── jules/
│   │   ├── client.go        # Jules API client
│   │   └── models.go        # API data models
│   ├── storage/
│   │   ├── models.go        # Storage data models
│   │   └── storage.go       # JSON persistence
│   └── ui/
│       ├── app.go           # Main UI with navigation
│       ├── history.go       # Merged PR history view
│       ├── monitor.go       # Session monitoring view
│       ├── repos.go         # Repository management view
│       ├── settings.go      # Settings/configuration view
│       ├── tasks.go         # Task queue management view
│       └── theme.go         # Custom Fyne theme
└── go.mod
```

## 🔒 Security

- API keys and tokens are stored locally in your user config directory
- No data is sent to third-party servers (only Jules and GitHub APIs)
- All communication uses HTTPS

## 📝 License

MIT License - see [LICENSE](LICENSE) for details.

## 🤝 Contributing

Contributions welcome! Please feel free to submit a Pull Request.
