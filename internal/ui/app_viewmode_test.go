package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"abacus/internal/beads"
	"abacus/internal/config"
	"abacus/internal/graph"

	tea "github.com/charmbracelet/bubbletea"
)

func TestViewModeCycling(t *testing.T) {
	t.Run("NextCyclesForward", func(t *testing.T) {
		mode := ViewModeAll
		mode = mode.Next()
		if mode != ViewModeActive {
			t.Errorf("expected ViewModeActive after Next(), got %v", mode)
		}
		mode = mode.Next()
		if mode != ViewModeReady {
			t.Errorf("expected ViewModeReady after Next(), got %v", mode)
		}
		mode = mode.Next()
		if mode != ViewModeAll {
			t.Errorf("expected ViewModeAll after wrapping, got %v", mode)
		}
	})

	t.Run("PrevCyclesBackward", func(t *testing.T) {
		mode := ViewModeAll
		mode = mode.Prev()
		if mode != ViewModeReady {
			t.Errorf("expected ViewModeReady after Prev(), got %v", mode)
		}
		mode = mode.Prev()
		if mode != ViewModeActive {
			t.Errorf("expected ViewModeActive after Prev(), got %v", mode)
		}
		mode = mode.Prev()
		if mode != ViewModeAll {
			t.Errorf("expected ViewModeAll after wrapping, got %v", mode)
		}
	})

	t.Run("String", func(t *testing.T) {
		if ViewModeAll.String() != "All" {
			t.Errorf("expected 'All', got %s", ViewModeAll.String())
		}
		if ViewModeActive.String() != "Active" {
			t.Errorf("expected 'Active', got %s", ViewModeActive.String())
		}
		if ViewModeReady.String() != "Ready" {
			t.Errorf("expected 'Ready', got %s", ViewModeReady.String())
		}
	})
}

func TestViewModeActiveHidesClosedIssues(t *testing.T) {
	openNode := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-open", Title: "Open Issue", Status: "open"},
	}
	closedNode := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-closed", Title: "Closed Issue", Status: "closed"},
	}
	inProgressNode := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-wip", Title: "In Progress", Status: "in_progress"},
	}

	app := &App{
		roots:    []*graph.Node{openNode, closedNode, inProgressNode},
		viewMode: ViewModeAll,
		keys:     DefaultKeyMap(),
	}

	// ViewModeAll should show all 3 nodes
	app.recalcVisibleRows()
	if len(app.visibleRows) != 3 {
		t.Errorf("ViewModeAll: expected 3 visible rows, got %d", len(app.visibleRows))
	}

	// ViewModeActive should hide closed node (show 2)
	app.viewMode = ViewModeActive
	app.recalcVisibleRows()
	if len(app.visibleRows) != 2 {
		t.Errorf("ViewModeActive: expected 2 visible rows, got %d", len(app.visibleRows))
	}

	// Verify the closed node is not in visible rows
	for _, row := range app.visibleRows {
		if row.Node.Issue.Status == "closed" {
			t.Error("ViewModeActive should hide closed issues")
		}
	}
}

func TestViewModeReadyShowsOnlyReadyIssues(t *testing.T) {
	readyNode := &graph.Node{
		Issue:     beads.FullIssue{ID: "ab-ready", Title: "Ready Issue", Status: "open"},
		IsBlocked: false,
	}
	blockedNode := &graph.Node{
		Issue:     beads.FullIssue{ID: "ab-blocked", Title: "Blocked Issue", Status: "open"},
		IsBlocked: true,
	}
	closedNode := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-closed", Title: "Closed Issue", Status: "closed"},
	}
	inProgressNode := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-wip", Title: "In Progress", Status: "in_progress"},
	}

	app := &App{
		roots:    []*graph.Node{readyNode, blockedNode, closedNode, inProgressNode},
		viewMode: ViewModeReady,
		keys:     DefaultKeyMap(),
	}

	app.recalcVisibleRows()

	// ViewModeReady should only show the ready node (open + not blocked)
	if len(app.visibleRows) != 1 {
		t.Errorf("ViewModeReady: expected 1 visible row, got %d", len(app.visibleRows))
	}
	if len(app.visibleRows) > 0 && app.visibleRows[0].Node.Issue.ID != "ab-ready" {
		t.Errorf("ViewModeReady: expected ab-ready to be visible, got %s", app.visibleRows[0].Node.Issue.ID)
	}
}

func TestViewModePreservesTreeHierarchy(t *testing.T) {
	// Child is open, parent is closed
	// ViewModeActive should show BOTH (parent shown because child matches)
	openChild := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-child", Title: "Open Child", Status: "open"},
	}
	closedParent := &graph.Node{
		Issue:    beads.FullIssue{ID: "ab-parent", Title: "Closed Parent", Status: "closed"},
		Children: []*graph.Node{openChild},
		Expanded: true,
	}
	openChild.Parent = closedParent

	app := &App{
		roots:    []*graph.Node{closedParent},
		viewMode: ViewModeActive,
		keys:     DefaultKeyMap(),
	}

	app.recalcVisibleRows()

	// Both should be visible: parent (due to child match) and child
	if len(app.visibleRows) != 2 {
		t.Errorf("ViewModeActive with tree hierarchy: expected 2 visible rows (parent+child), got %d", len(app.visibleRows))
	}
}

func TestViewModeReadyPreservesTreeHierarchy(t *testing.T) {
	// Child is ready (open + not blocked), parent is closed
	// ViewModeReady should show BOTH (parent shown because child matches)
	readyChild := &graph.Node{
		Issue:     beads.FullIssue{ID: "ab-child", Title: "Ready Child", Status: "open"},
		IsBlocked: false,
	}
	closedParent := &graph.Node{
		Issue:    beads.FullIssue{ID: "ab-parent", Title: "Closed Parent", Status: "closed"},
		Children: []*graph.Node{readyChild},
		Expanded: true,
	}
	readyChild.Parent = closedParent

	app := &App{
		roots:    []*graph.Node{closedParent},
		viewMode: ViewModeReady,
		keys:     DefaultKeyMap(),
	}

	app.recalcVisibleRows()

	// Both should be visible: parent (due to child match) and child
	if len(app.visibleRows) != 2 {
		t.Errorf("ViewModeReady with tree hierarchy: expected 2 visible rows (parent+child), got %d", len(app.visibleRows))
	}
	// Verify child is actually in the list
	hasChild := false
	for _, row := range app.visibleRows {
		if row.Node.Issue.ID == "ab-child" {
			hasChild = true
			break
		}
	}
	if !hasChild {
		t.Error("ViewModeReady: expected ready child to be visible")
	}
}

func TestViewModeWithSearchFilter(t *testing.T) {
	matchingOpen := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-1", Title: "Bug fix for login", Status: "open"},
	}
	matchingClosed := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-2", Title: "Bug fix for settings", Status: "closed"},
	}
	nonMatching := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-3", Title: "Feature request", Status: "open"},
	}

	app := &App{
		roots:      []*graph.Node{matchingOpen, matchingClosed, nonMatching},
		viewMode:   ViewModeActive,
		filterText: "bug",
		keys:       DefaultKeyMap(),
	}

	app.recalcVisibleRows()

	// Should only show matching open issue (combines ViewMode AND text filter)
	if len(app.visibleRows) != 1 {
		t.Errorf("ViewModeActive + search: expected 1 visible row, got %d", len(app.visibleRows))
	}
	if len(app.visibleRows) > 0 && app.visibleRows[0].Node.Issue.ID != "ab-1" {
		t.Errorf("ViewModeActive + search: expected ab-1, got %s", app.visibleRows[0].Node.Issue.ID)
	}
}

func TestViewModeKeyHandler(t *testing.T) {
	app := &App{
		ready:    true,
		viewMode: ViewModeAll,
		keys:     DefaultKeyMap(),
		roots:    []*graph.Node{},
	}

	// Press 'v' to cycle forward
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}}
	result, _ := app.Update(msg)
	app = result.(*App)

	if app.viewMode != ViewModeActive {
		t.Errorf("expected ViewModeActive after pressing 'v', got %v", app.viewMode)
	}

	// Press 'V' (shift+v) to cycle backward
	msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'V'}}
	result, _ = app.Update(msg)
	app = result.(*App)

	if app.viewMode != ViewModeAll {
		t.Errorf("expected ViewModeAll after pressing 'V', got %v", app.viewMode)
	}
}

func TestTickAlwaysReschedules(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*App)
	}{
		{
			name:  "normal state",
			setup: func(app *App) {},
		},
		{
			name: "autoRefresh disabled",
			setup: func(app *App) {
				app.autoRefresh = false
			},
		},
		{
			name: "refresh in flight",
			setup: func(app *App) {
				app.refreshInFlight = true
			},
		},
		{
			name: "db path empty",
			setup: func(app *App) {
				app.dbPath = ""
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := &App{
				refreshInterval: 3 * time.Second,
				autoRefresh:     true,
				dbPath:          "/nonexistent/path",
				keys:            DefaultKeyMap(),
			}
			tt.setup(app)

			_, cmd := app.Update(tickMsg{})

			if cmd == nil {
				t.Fatalf("tick must always reschedule, got nil command")
			}
		})
	}
}

// TestViewModeUnknownStatusIncluded verifies forward compatibility:
// Issues with unknown statuses (e.g., "reviewing", "pinned" from br) should
// still be visible in appropriate view modes, not silently filtered out.
func TestViewModeUnknownStatusIncluded(t *testing.T) {
	// Unknown status from br that abacus doesn't recognize
	unknownNode := &graph.Node{
		Issue:     beads.FullIssue{ID: "ab-unknown", Title: "Unknown Status Issue", Status: "reviewing"},
		IsBlocked: false,
	}
	openNode := &graph.Node{
		Issue:     beads.FullIssue{ID: "ab-open", Title: "Open Issue", Status: "open"},
		IsBlocked: false,
	}
	closedNode := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-closed", Title: "Closed Issue", Status: "closed"},
	}

	t.Run("ViewModeAll_ShowsUnknownStatus", func(t *testing.T) {
		app := &App{
			roots:    []*graph.Node{unknownNode, openNode, closedNode},
			viewMode: ViewModeAll,
			keys:     DefaultKeyMap(),
		}
		app.recalcVisibleRows()

		// All 3 should be visible
		if len(app.visibleRows) != 3 {
			t.Errorf("ViewModeAll: expected 3 visible rows, got %d", len(app.visibleRows))
		}

		// Verify the unknown status node is included
		hasUnknown := false
		for _, row := range app.visibleRows {
			if row.Node.Issue.ID == "ab-unknown" {
				hasUnknown = true
				break
			}
		}
		if !hasUnknown {
			t.Error("ViewModeAll: should include issues with unknown statuses")
		}
	})

	t.Run("ViewModeActive_ShowsUnknownStatus", func(t *testing.T) {
		// Unknown statuses should be considered "active" since they're not
		// explicitly closed, blocked, or deferred
		app := &App{
			roots:    []*graph.Node{unknownNode, openNode, closedNode},
			viewMode: ViewModeActive,
			keys:     DefaultKeyMap(),
		}
		app.recalcVisibleRows()

		// Should show unknown and open, hide closed (2 visible)
		if len(app.visibleRows) != 2 {
			t.Errorf("ViewModeActive: expected 2 visible rows, got %d", len(app.visibleRows))
		}

		// Verify the unknown status node is included
		hasUnknown := false
		for _, row := range app.visibleRows {
			if row.Node.Issue.ID == "ab-unknown" {
				hasUnknown = true
				break
			}
		}
		if !hasUnknown {
			t.Error("ViewModeActive: should include issues with unknown statuses")
		}
	})

	t.Run("ViewModeReady_ExcludesUnknownStatus", func(t *testing.T) {
		// Unknown statuses are NOT "open", so they don't qualify as "ready"
		// This is expected behavior - Ready is a specific state (open + not blocked)
		app := &App{
			roots:    []*graph.Node{unknownNode, openNode, closedNode},
			viewMode: ViewModeReady,
			keys:     DefaultKeyMap(),
		}
		app.recalcVisibleRows()

		// Should only show open (which is ready), exclude unknown and closed
		if len(app.visibleRows) != 1 {
			t.Errorf("ViewModeReady: expected 1 visible row, got %d", len(app.visibleRows))
		}
		if len(app.visibleRows) > 0 && app.visibleRows[0].Node.Issue.ID != "ab-open" {
			t.Errorf("ViewModeReady: expected ab-open, got %s", app.visibleRows[0].Node.Issue.ID)
		}
	})
}

func TestNewAppUsesConfiguredRefreshInterval(t *testing.T) {
	cleanup := config.ResetForTesting(t)
	defer cleanup()

	// Set a custom refresh interval via config (not the default)
	customSeconds := 42
	if err := config.Set(config.KeyAutoRefreshSeconds, customSeconds); err != nil {
		t.Fatalf("failed to set config: %v", err)
	}

	// Verify config returns our custom value
	if got := config.GetInt(config.KeyAutoRefreshSeconds); got != customSeconds {
		t.Fatalf("config not set correctly: expected %d, got %d", customSeconds, got)
	}

	// Set up mock client with required functions
	mock := beads.NewMockClient()
	mock.ExportFn = func(ctx context.Context) ([]beads.FullIssue, error) {
		return []beads.FullIssue{
			{ID: "ab-001", Title: "Test Issue", Status: "open"},
		}, nil
	}
	mock.CommentsFn = func(ctx context.Context, issueID string) ([]beads.Comment, error) {
		return nil, nil
	}

	// Create App with RefreshInterval=0 to trigger fallback
	cfg := Config{
		RefreshInterval: 0, // Should fall back to config value
		Client:          mock,
	}

	app, err := NewApp(cfg)
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}

	// Verify the app uses the configured value, not the hardcoded default
	expected := time.Duration(customSeconds) * time.Second
	if app.refreshInterval != expected {
		t.Errorf("NewApp should use configured refresh interval: expected %v, got %v", expected, app.refreshInterval)
	}
}

func TestViewModeCollapseAndExpand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		viewMode ViewMode
	}{
		{name: "active", viewMode: ViewModeActive},
		{name: "ready", viewMode: ViewModeReady},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			child := &graph.Node{
				Issue: beads.FullIssue{ID: "ab-child", Title: "Open Child", Status: "open"},
			}
			parent := &graph.Node{
				Issue:    beads.FullIssue{ID: "ab-parent", Title: "Open Parent", Status: "open"},
				Children: []*graph.Node{child},
				Expanded: true,
			}
			child.Parent = parent

			app := &App{
				roots:    []*graph.Node{parent},
				viewMode: tt.viewMode,
				keys:     DefaultKeyMap(),
			}

			app.recalcVisibleRows()
			if got := len(app.visibleRows); got != 2 {
				t.Fatalf("initial visible rows = %d, want 2", got)
			}

			app.cursor = 0
			app.handleTreeCollapse()

			if got := len(app.visibleRows); got != 1 {
				t.Fatalf("visible rows after collapse = %d, want 1", got)
			}
			if app.isNodeExpandedInView(app.visibleRows[0]) {
				t.Fatal("parent still reports expanded after collapse")
			}

			app.handleTreeExpand()

			if got := len(app.visibleRows); got != 2 {
				t.Fatalf("visible rows after re-expand = %d, want 2", got)
			}
			if !app.isNodeExpandedInView(app.visibleRows[0]) {
				t.Fatal("parent reports collapsed after expand")
			}
		})
	}
}

func TestViewModeCollapsePreservesMultiParentInstances(t *testing.T) {
	t.Parallel()

	subtask := &graph.Node{
		Issue: beads.FullIssue{ID: "ab-subtask", Title: "Subtask", Status: "open"},
	}
	sharedTask := &graph.Node{
		Issue:    beads.FullIssue{ID: "ab-task", Title: "Shared Task", Status: "open"},
		Children: []*graph.Node{subtask},
		Expanded: true,
	}
	subtask.Parent = sharedTask
	epic1 := &graph.Node{
		Issue:    beads.FullIssue{ID: "ab-epic1", Title: "Epic 1", Status: "open"},
		Children: []*graph.Node{sharedTask},
		Expanded: true,
	}
	epic2 := &graph.Node{
		Issue:    beads.FullIssue{ID: "ab-epic2", Title: "Epic 2", Status: "open"},
		Children: []*graph.Node{sharedTask},
		Expanded: true,
	}
	sharedTask.Parents = []*graph.Node{epic1, epic2}

	app := &App{
		roots:    []*graph.Node{epic1, epic2},
		viewMode: ViewModeActive,
		keys:     DefaultKeyMap(),
	}

	app.recalcVisibleRows()
	if got := len(app.visibleRows); got != 6 {
		t.Fatalf("initial visible rows = %d, want 6", got)
	}

	app.cursor = 1
	if row := app.visibleRows[app.cursor]; row.Parent == nil || row.Parent.Issue.ID != "ab-epic1" {
		t.Fatalf("cursor not positioned on shared task under epic1: %+v", row.Parent)
	}

	app.handleTreeCollapse()

	if got := len(app.visibleRows); got != 5 {
		t.Fatalf("visible rows after collapsing task under epic1 = %d, want 5", got)
	}

	subtaskCount := 0
	for _, row := range app.visibleRows {
		if row.Node.Issue.ID == "ab-subtask" {
			subtaskCount++
		}
	}
	if subtaskCount != 1 {
		t.Fatalf("visible subtasks after collapse = %d, want 1", subtaskCount)
	}
}

// --- NewApp layout config loading tests ---

// TestNewAppLoadsLayoutTallFromConfig verifies that when config has layout.mode=tall,
// NewApp initializes with LayoutTall.
func TestNewAppLoadsLayoutTallFromConfig(t *testing.T) {
	cleanup := config.ResetForTesting(t)
	defer cleanup()

	if err := config.Set(config.KeyLayoutMode, "tall"); err != nil {
		t.Fatalf("failed to set config: %v", err)
	}

	mock := beads.NewMockClient()
	mock.ExportFn = func(ctx context.Context) ([]beads.FullIssue, error) {
		return []beads.FullIssue{
			{ID: "ab-001", Title: "Test Issue", Status: "open"},
		}, nil
	}
	mock.CommentsFn = func(ctx context.Context, issueID string) ([]beads.Comment, error) {
		return nil, nil
	}

	app, err := NewApp(Config{Client: mock})
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}
	if app.layout != LayoutTall {
		t.Errorf("expected LayoutTall from config, got %v", app.layout)
	}
}

// TestNewAppDefaultsToWideLayout verifies that without a config override, NewApp initializes
// with LayoutWide (the default).
func TestNewAppDefaultsToWideLayout(t *testing.T) {
	cleanup := config.ResetForTesting(t)
	defer cleanup()

	mock := beads.NewMockClient()
	mock.ExportFn = func(ctx context.Context) ([]beads.FullIssue, error) {
		return []beads.FullIssue{
			{ID: "ab-001", Title: "Test Issue", Status: "open"},
		}, nil
	}
	mock.CommentsFn = func(ctx context.Context, issueID string) ([]beads.Comment, error) {
		return nil, nil
	}

	app, err := NewApp(Config{Client: mock})
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}
	if app.layout != LayoutWide {
		t.Errorf("expected LayoutWide by default, got %v", app.layout)
	}
}

func TestNewAppLoadsViewModeFromConfig(t *testing.T) {
	tests := []struct {
		value    string
		wantMode ViewMode
		wantRows int
	}{
		{value: "all", wantMode: ViewModeAll, wantRows: 3},
		{value: "active", wantMode: ViewModeActive, wantRows: 2},
		{value: "ready", wantMode: ViewModeReady, wantRows: 1},
		{value: " Active ", wantMode: ViewModeActive, wantRows: 2},
		{value: "bogus", wantMode: ViewModeAll, wantRows: 3},
		{value: "", wantMode: ViewModeAll, wantRows: 3},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			cleanup := config.ResetForTesting(t)
			defer cleanup()
			if err := config.Set(config.KeyViewMode, tt.value); err != nil {
				t.Fatalf("failed to set config: %v", err)
			}

			mock := beads.NewMockClient()
			mock.ExportFn = func(context.Context) ([]beads.FullIssue, error) {
				return []beads.FullIssue{
					{ID: "ab-001", Title: "Open", Status: "open"},
					{ID: "ab-002", Title: "Started", Status: "in_progress"},
					{ID: "ab-003", Title: "Done", Status: "closed"},
				}, nil
			}

			app, err := NewApp(Config{Client: mock})
			if err != nil {
				t.Fatalf("NewApp failed: %v", err)
			}
			if app.viewMode != tt.wantMode {
				t.Errorf("viewMode = %v, want %v", app.viewMode, tt.wantMode)
			}
			if len(app.visibleRows) != tt.wantRows {
				t.Errorf("visible rows = %d, want %d", len(app.visibleRows), tt.wantRows)
			}
		})
	}
}

func TestNewAppRestoresLastViewMode(t *testing.T) {
	tests := []struct {
		name string
		mode string
		last string
		want ViewMode
	}{
		{name: "last restores saved view", mode: "last", last: "ready", want: ViewModeReady},
		{name: "nothing saved", mode: "last", last: "", want: ViewModeAll},
		{name: "invalid saved view", mode: "last", last: "bogus", want: ViewModeAll},
		{name: "fixed mode wins", mode: "active", last: "ready", want: ViewModeActive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanup := config.ResetForTesting(t)
			defer cleanup()
			for key, value := range map[string]string{config.KeyViewMode: tt.mode, config.KeyViewLast: tt.last} {
				if err := config.Set(key, value); err != nil {
					t.Fatalf("failed to set config: %v", err)
				}
			}
			mock := beads.NewMockClient()
			mock.ExportFn = func(context.Context) ([]beads.FullIssue, error) {
				return []beads.FullIssue{{ID: "ab-001", Title: "Open", Status: "open"}}, nil
			}

			app, err := NewApp(Config{Client: mock})
			if err != nil {
				t.Fatalf("NewApp failed: %v", err)
			}
			if app.viewMode != tt.want {
				t.Errorf("viewMode = %v, want %v", app.viewMode, tt.want)
			}
		})
	}
}

func TestViewModeKeysSaveLastView(t *testing.T) {
	var saved []string
	app := &App{
		keys:         DefaultKeyMap(),
		saveViewMode: func(mode string) error { saved = append(saved, mode); return nil },
	}

	for _, r := range []rune{'v', 'v', 'V'} {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}

	if got, want := strings.Join(saved, ","), "active,ready,active"; got != want {
		t.Errorf("saved views = %q, want %q", got, want)
	}
}
