package ui

import (
	"fmt"
	"image/color"
	"sort"
	"time"

	"juler/internal/storage"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

var repoPalette = []color.NRGBA{
	{R: 99, G: 102, B: 241, A: 255},  // Indigo
	{R: 236, G: 72, B: 153, A: 255},  // Pink
	{R: 34, G: 197, B: 94, A: 255},  // Green
	{R: 245, G: 158, B: 11, A: 255},  // Amber
	{R: 168, G: 85, B: 247, A: 255},  // Purple
	{R: 239, G: 68, B: 68, A: 255},   // Red
	{R: 6, G: 182, B: 212, A: 255},   // Cyan
	{R: 249, G: 115, B: 22, A: 255},  // Orange
}

func getRepoColor(name string) color.Color {
	sum := 0
	for _, char := range name {
		sum += int(char)
	}
	return repoPalette[sum%len(repoPalette)]
}

// MiniBarChart is a compact bar chart for displaying in the header
type MiniBarChart struct {
	widget.BaseWidget
	data        []storage.SessionBucket
	barWidth    float32
	barGap      float32
	height      float32
	onHover     func(*storage.SessionBucket)
	onMouseOut  func()
	hoverIndex  int
}

var _ fyne.Widget = (*MiniBarChart)(nil)
var _ desktop.Hoverable = (*MiniBarChart)(nil)

// NewMiniBarChart creates a new mini bar chart
func NewMiniBarChart(data []storage.SessionBucket) *MiniBarChart {
	chart := &MiniBarChart{
		data:       data,
		barWidth:   10,
		barGap:     2,
		height:     24,
		hoverIndex: -1,
	}
	chart.ExtendBaseWidget(chart)
	return chart
}

// SetData updates the chart data and refreshes
func (c *MiniBarChart) SetData(data []storage.SessionBucket) {
	c.data = data
	c.Refresh()
}

// MinSize returns the minimum size of the chart
func (c *MiniBarChart) MinSize() fyne.Size {
	num := len(c.data)
	if num == 0 {
		num = 14 // Always space for 14 bars
	}
	width := float32(num)*(c.barWidth+c.barGap) - c.barGap
	return fyne.NewSize(width, c.height)
}

// MouseIn is called when the mouse enters the widget
func (c *MiniBarChart) MouseIn(e *desktop.MouseEvent) {
	c.updateHover(e.Position)
}

// MouseMoved is called when the mouse moves inside the widget
func (c *MiniBarChart) MouseMoved(e *desktop.MouseEvent) {
	c.updateHover(e.Position)
}

// MouseOut is called when the mouse leaves the widget
func (c *MiniBarChart) MouseOut() {
	if c.hoverIndex != -1 {
		c.hoverIndex = -1
		if c.onMouseOut != nil {
			c.onMouseOut()
		}
		c.Refresh()
	}
}

func (c *MiniBarChart) updateHover(pos fyne.Position) {
	index := int(pos.X / (c.barWidth + c.barGap))
	if index >= 0 && index < len(c.data) {
		if c.hoverIndex != index {
			c.hoverIndex = index
			if c.onHover != nil {
				c.onHover(&c.data[index])
			}
			c.Refresh()
		}
	} else {
		if c.hoverIndex != -1 {
			c.hoverIndex = -1
			if c.onMouseOut != nil {
				c.onMouseOut()
			}
			c.Refresh()
		}
	}
}

// CreateRenderer creates the chart renderer
func (c *MiniBarChart) CreateRenderer() fyne.WidgetRenderer {
	return &miniBarChartRenderer{chart: c}
}

type miniBarChartRenderer struct {
	chart   *MiniBarChart
	objects []fyne.CanvasObject
}

func (r *miniBarChartRenderer) Layout(size fyne.Size) {
	r.updateBars(size)
}

func (r *miniBarChartRenderer) MinSize() fyne.Size {
	return r.chart.MinSize()
}

func (r *miniBarChartRenderer) Refresh() {
	r.updateBars(r.chart.Size())
	canvas.Refresh(r.chart)
}

func (r *miniBarChartRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}

func (r *miniBarChartRenderer) Destroy() {}

func (r *miniBarChartRenderer) updateBars(size fyne.Size) {
	data := r.chart.data
	if len(data) == 0 {
		r.objects = nil
		return
	}

	// Find global max value for scaling
	maxVal := 1
	for _, b := range data {
		if b.Total > maxVal {
			maxVal = b.Total
		}
	}

	barWidth := r.chart.barWidth
	barGap := r.chart.barGap
	height := size.Height

	// Clear objects
	r.objects = nil

	for i, bucket := range data {
		x := float32(i) * (barWidth + barGap)
		
		// If hovering, draw a background highlight
		if i == r.chart.hoverIndex {
			bg := canvas.NewRectangle(color.NRGBA{R: 255, G: 255, B: 255, A: 30})
			bg.Move(fyne.NewPos(x-1, 0))
			bg.Resize(fyne.NewSize(barWidth+2, height))
			r.objects = append(r.objects, bg)
		}

		if bucket.Total == 0 {
			// Draw a very faint base line for empty buckets
			base := canvas.NewRectangle(color.NRGBA{R: 255, G: 255, B: 255, A: 20})
			base.Move(fyne.NewPos(x, height-1))
			base.Resize(fyne.NewSize(barWidth, 1))
			r.objects = append(r.objects, base)
			continue
		}

		// Calculate total bar height
		totalHeight := (float32(bucket.Total) / float32(maxVal)) * (height - 2)
		if totalHeight < 2 {
			totalHeight = 2
		}

		// Draw stacked segments
		currentY := height
		
		// Sort repo names to keep stacks consistent
		repos := make([]string, 0, len(bucket.RepoCounts))
		for name := range bucket.RepoCounts {
			repos = append(repos, name)
		}
		sort.Strings(repos)

		for _, repoName := range repos {
			count := bucket.RepoCounts[repoName]
			segmentHeight := (float32(count) / float32(bucket.Total)) * totalHeight
			if segmentHeight < 1 && count > 0 {
				segmentHeight = 1
			}

			seg := canvas.NewRectangle(getRepoColor(repoName))
			
			seg.Move(fyne.NewPos(x, currentY-segmentHeight))
			seg.Resize(fyne.NewSize(barWidth, segmentHeight))
			r.objects = append(r.objects, seg)
			
			currentY -= segmentHeight
		}
	}
}

// SessionsChart is a container with the bar chart and weeks selector
type SessionsChart struct {
	container    *fyne.Container
	chart        *MiniBarChart
	weeksSelect  *widget.Select
	tooltipRows  *fyne.Container
	popup        *widget.PopUp
	storage      *storage.Storage
	currentWeeks int
}

// NewSessionsChart creates a new sessions chart with weeks selector
func NewSessionsChart(store *storage.Storage) *SessionsChart {
	sc := &SessionsChart{
		storage:      store,
		currentWeeks: 4,
	}

	// Create container for tooltip rows
	sc.tooltipRows = container.NewVBox()

	// Create background for tooltip
	tooltipBg := canvas.NewRectangle(color.NRGBA{R: 20, G: 20, B: 25, A: 245})
	tooltipBg.CornerRadius = 4
	tooltipBg.StrokeColor = color.NRGBA{R: 255, G: 255, B: 255, A: 60}
	tooltipBg.StrokeWidth = 1

	tooltipContent := container.NewStack(tooltipBg, container.NewPadded(sc.tooltipRows))

	// Create chart
	sc.chart = NewMiniBarChart([]storage.SessionBucket{})
	sc.chart.onHover = func(b *storage.SessionBucket) {
		if b == nil {
			if sc.popup != nil {
				sc.popup.Hide()
			}
			return
		}

		// Rebuild tooltip rows
		sc.tooltipRows.Objects = nil
		
		timeStr := b.StartTime.Format("Jan 02, 15:04") + " - " + b.EndTime.Format("15:04")
		header := widget.NewLabelWithStyle(fmt.Sprintf("%d sessions total", b.Total), fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
		subheader := widget.NewLabelWithStyle(timeStr, fyne.TextAlignCenter, fyne.TextStyle{Italic: true})
		sc.tooltipRows.Add(header)
		sc.tooltipRows.Add(subheader)
		sc.tooltipRows.Add(widget.NewSeparator())

		if len(b.RepoCounts) > 0 {
			repos := make([]string, 0, len(b.RepoCounts))
			for name := range b.RepoCounts {
				repos = append(repos, name)
			}
			sort.Slice(repos, func(i, j int) bool {
				return b.RepoCounts[repos[i]] > b.RepoCounts[repos[j]]
			})

			for _, repo := range repos {
				count := b.RepoCounts[repo]
				if count > 0 {
					displayName := repo
					slashIdx := -1
					for i := len(repo) - 1; i >= 0; i-- {
						if repo[i] == '/' {
							slashIdx = i
							break
						}
					}
					if slashIdx != -1 {
						displayName = repo[slashIdx+1:]
					}

					// Color indicator
					repoColor := getRepoColor(repo)
					dot := canvas.NewCircle(repoColor)
					dotContainer := container.NewGridWrap(fyne.NewSize(10, 10), dot)

					label := widget.NewLabel(fmt.Sprintf("%s: %d", displayName, count))
					// Apply color to label text too for better matching
					// (Fyne labels don't have easy SetColor, but we can use a canvas text or just the dot)
					
					row := container.NewHBox(
						container.NewCenter(dotContainer),
						label,
						layout.NewSpacer(),
					)
					sc.tooltipRows.Add(row)
				}
			}
		}

		sc.tooltipRows.Refresh()
		
		// Create or show popup
		if sc.popup == nil {
			canvas := fyne.CurrentApp().Driver().CanvasForObject(sc.chart)
			if canvas != nil {
				sc.popup = widget.NewPopUp(tooltipContent, canvas)
			}
		}
		
		if sc.popup != nil {
			// Position popup relative to the chart itself, not the mouse, for stability
			chartAbsPos := fyne.CurrentApp().Driver().AbsolutePositionForObject(sc.chart)
			// Move it 10px below the chart
			popupPos := chartAbsPos.Add(fyne.NewPos(-20, sc.chart.Size().Height + 10))
			sc.popup.ShowAtPosition(popupPos)
		}
	}

	sc.chart.onMouseOut = func() {
		if sc.popup != nil {
			sc.popup.Hide()
		}
	}

	// Create weeks selector
	sc.weeksSelect = widget.NewSelect([]string{"1w", "2w", "4w", "8w"}, func(selected string) {
		switch selected {
		case "1w":
			sc.currentWeeks = 1
		case "2w":
			sc.currentWeeks = 2
		case "4w":
			sc.currentWeeks = 4
		case "8w":
			sc.currentWeeks = 8
		}
		sc.Refresh()
	})
	sc.weeksSelect.SetSelected("4w")

	// Layout: only the chart and selector in the header
	sc.container = container.NewHBox(
		sc.chart,
		sc.weeksSelect,
	)

	sc.Refresh()
	return sc
}

// Refresh updates the chart data
func (sc *SessionsChart) Refresh() {
	// Always 14 bars as requested
	duration := time.Duration(sc.currentWeeks) * 7 * 24 * time.Hour
	data := sc.storage.GetSessionBuckets(14, duration)
	sc.chart.SetData(data)
}

// Content returns the chart container
func (sc *SessionsChart) Content() fyne.CanvasObject {
	return sc.container
}
