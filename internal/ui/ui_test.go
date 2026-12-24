package ui

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestColumnsNavigation(t *testing.T) {
	childItems := []Item{{Name: "leaf-1"}, {Name: "leaf-2"}}
	child := &Screen{
		Title: "child",
		Noun:  "leaves",
		List: func(ctx context.Context) ([]Item, error) {
			return childItems, nil
		},
	}
	rootItems := []Item{
		{Name: "a", Child: func() *Screen { return child }},
		{Name: "b", Child: func() *Screen { return child }},
	}
	root := &Screen{
		Title: "root",
		Noun:  "items",
		List: func(ctx context.Context) ([]Item, error) {
			return rootItems, nil
		},
	}

	m := newModel(context.Background(), root)
	m.columns = true
	m.width = 80
	m.height = 24

	step := func(msg tea.Msg) {
		t.Helper()
		mm, _ := m.Update(msg)
		m = mm.(model)
	}

	step(itemsLoadedMsg{seq: m.seq, items: rootItems})
	if len(m.stack) != 1 || m.focus != 0 {
		t.Fatalf("after root load: stack=%d focus=%d, want 1/0", len(m.stack), m.focus)
	}

	// Descend into the selected item's child pane.
	step(tea.KeyMsg{Type: tea.KeyRight})
	if len(m.stack) != 2 || m.focus != 1 {
		t.Fatalf("after right: stack=%d focus=%d, want 2/1", len(m.stack), m.focus)
	}
	step(itemsLoadedMsg{seq: m.seq, items: childItems})
	if got := len(m.stack[1].items); got != 2 {
		t.Fatalf("child pane items = %d, want 2", got)
	}

	// Focus back to the parent pane; the child pane stays loaded.
	step(tea.KeyMsg{Type: tea.KeyLeft})
	if len(m.stack) != 2 || m.focus != 0 {
		t.Fatalf("after left: stack=%d focus=%d, want 2/0", len(m.stack), m.focus)
	}

	// Moving the cursor in the parent invalidates the child pane.
	step(tea.KeyMsg{Type: tea.KeyDown})
	if len(m.stack) != 1 || m.focus != 0 {
		t.Fatalf("after cursor move: stack=%d focus=%d, want 1/0", len(m.stack), m.focus)
	}
	if m.stack[0].cursor != 1 {
		t.Fatalf("root cursor = %d, want 1", m.stack[0].cursor)
	}

	// The columns view renders all visible panes without panicking.
	step(tea.KeyMsg{Type: tea.KeyRight})
	step(itemsLoadedMsg{seq: m.seq, items: childItems})
	view := m.View()
	for _, want := range []string{"root", "child", "leaf-1"} {
		if !strings.Contains(view, want) {
			t.Errorf("columns view missing %q", want)
		}
	}

	// Opening a leaf's detail keeps the column layout: ancestor panes on
	// the left, detail in the rightmost pane.
	step(tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateDetail {
		t.Fatalf("after enter on leaf: state=%v, want stateDetail", m.state)
	}
	view = m.View()
	for _, want := range []string{"root", "child", "leaf-1"} {
		if !strings.Contains(view, want) {
			t.Errorf("detail columns view missing %q", want)
		}
	}
	step(tea.KeyMsg{Type: tea.KeyEsc})
	if m.state != stateList {
		t.Fatalf("after esc from detail: state=%v, want stateList", m.state)
	}
	if len(m.stack) != 2 || m.focus != 1 {
		t.Fatalf("after esc from detail: stack=%d focus=%d, want 2/1", len(m.stack), m.focus)
	}

	// esc walks focus back to the root pane, then quits.
	step(tea.KeyMsg{Type: tea.KeyEsc})
	if m.focus != 0 {
		t.Fatalf("after esc: focus=%d, want 0", m.focus)
	}
	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = mm.(model)
	if cmd == nil {
		t.Fatal("esc at root should quit")
	}
}

func TestColumnsPreview(t *testing.T) {
	childItems := []Item{{Name: "leaf-1"}}
	child := &Screen{
		Title: "child",
		Noun:  "leaves",
		List: func(ctx context.Context) ([]Item, error) {
			return childItems, nil
		},
	}
	rootItems := []Item{
		{Name: "a", Child: func() *Screen { return child }},
		{Name: "b", Child: func() *Screen { return child }},
	}
	root := &Screen{
		Title: "root",
		Noun:  "items",
		List: func(ctx context.Context) ([]Item, error) {
			return rootItems, nil
		},
	}

	m := newModel(context.Background(), root)
	m.columns = true
	m.width = 80
	m.height = 24

	step := func(msg tea.Msg) {
		t.Helper()
		mm, _ := m.Update(msg)
		m = mm.(model)
	}

	// Loading the root pane arms a debounced preview of its selection.
	step(itemsLoadedMsg{seq: m.seq, items: rootItems})
	if m.previewSeq == 0 {
		t.Fatal("root load should arm a preview")
	}

	// The preview tick pushes the child pane without moving focus.
	step(previewMsg{seq: m.previewSeq})
	if len(m.stack) != 2 || m.focus != 0 {
		t.Fatalf("after preview: stack=%d focus=%d, want 2/0", len(m.stack), m.focus)
	}
	step(itemsLoadedMsg{seq: m.seq, items: childItems})
	if got := len(m.stack[1].items); got != 1 {
		t.Fatalf("preview pane items = %d, want 1", got)
	}

	// Moving the cursor drops the stale child pane and re-arms the preview
	// for the new selection.
	prevSeq := m.previewSeq
	step(tea.KeyMsg{Type: tea.KeyDown})
	if len(m.stack) != 1 {
		t.Fatalf("after cursor move: stack=%d, want 1", len(m.stack))
	}
	if m.previewSeq <= prevSeq {
		t.Fatal("cursor move should re-arm the preview")
	}

	// A stale tick from before the cursor move is ignored.
	step(previewMsg{seq: prevSeq})
	if len(m.stack) != 1 {
		t.Fatalf("stale preview applied: stack=%d, want 1", len(m.stack))
	}
	step(previewMsg{seq: m.previewSeq})
	if len(m.stack) != 2 || m.focus != 0 {
		t.Fatalf("after re-preview: stack=%d focus=%d, want 2/0", len(m.stack), m.focus)
	}
}

func TestParseJSONObject(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []kvPair
		ok    bool
	}{
		{
			name:  "flat object preserves key order",
			input: `{"username":"admin","password":"p@ss","port":5432,"ssl":true}`,
			want: []kvPair{
				{key: "username", value: "admin"},
				{key: "password", value: "p@ss"},
				{key: "port", value: "5432"},
				{key: "ssl", value: "true"},
			},
			ok: true,
		},
		{
			name:  "nested values shown as compact JSON",
			input: `{"db": { "host" : "localhost", "port" : 5432 },"tags":[ "a", "b" ],"none":null}`,
			want: []kvPair{
				{key: "db", value: `{"host":"localhost","port":5432}`},
				{key: "tags", value: `["a","b"]`},
				{key: "none", value: "null"},
			},
			ok: true,
		},
		{
			name:  "empty object",
			input: `{}`,
			want:  nil,
			ok:    true,
		},
		{name: "plain string", input: "hello", ok: false},
		{name: "quoted string", input: `"hello"`, ok: false},
		{name: "number", input: "42", ok: false},
		{name: "array", input: `[{"a":1}]`, ok: false},
		{name: "truncated object", input: `{"a":1`, ok: false},
		{name: "trailing garbage", input: `{"a":1} extra`, ok: false},
		{name: "empty string", input: "", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseJSONObject(tt.input)
			if ok != tt.ok {
				t.Fatalf("parseJSONObject(%q) ok = %v, want %v", tt.input, ok, tt.ok)
			}
			if ok && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseJSONObject(%q) = %#v, want %#v", tt.input, got, tt.want)
			}
		})
	}
}

func TestDetailAction(t *testing.T) {
	var gotInput string
	items := []Item{{
		Name: "approval",
		Actions: []Action{{
			Key:    "a",
			Label:  "approve",
			Prompt: "comment",
			Run: func(ctx context.Context, input string) (string, error) {
				gotInput = input
				return "Approved approval", nil
			},
		}},
	}}
	root := &Screen{
		Title: "root",
		Noun:  "items",
		List:  func(ctx context.Context) ([]Item, error) { return items, nil },
	}

	m := newModel(context.Background(), root)
	m.columns = true
	m.width = 80
	m.height = 24
	step := func(msg tea.Msg) tea.Cmd {
		t.Helper()
		mm, cmd := m.Update(msg)
		m = mm.(model)
		return cmd
	}

	step(itemsLoadedMsg{seq: m.seq, items: items})
	step(tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateDetail {
		t.Fatalf("state=%v, want stateDetail", m.state)
	}
	if !strings.Contains(m.View(), "a: approve") {
		t.Error("detail help should list the action key")
	}

	// esc cancels the prompt and stays in the detail view.
	step(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if m.pendingAction == nil {
		t.Fatal("pressing the action key should open its prompt")
	}
	step(tea.KeyMsg{Type: tea.KeyEsc})
	if m.pendingAction != nil || m.state != stateDetail {
		t.Fatalf("after esc: pending=%v state=%v, want nil/stateDetail", m.pendingAction, m.state)
	}

	step(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	step(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("lgtm")})
	if !strings.Contains(m.View(), "Approve approval?") {
		t.Error("status line should show the confirmation prompt")
	}
	cmd := step(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.actionRunning || cmd == nil {
		t.Fatal("enter should start the action")
	}
	// Run the batched commands to find the action's result.
	var done tea.Msg
	for _, c := range cmd().(tea.BatchMsg) {
		if msg, ok := c().(actionDoneMsg); ok {
			done = msg
		}
	}
	if done == nil {
		t.Fatal("action did not report completion")
	}
	if gotInput != "lgtm" {
		t.Errorf("action input = %q, want %q", gotInput, "lgtm")
	}

	// Completion returns to the list and reloads it, keeping the result.
	step(done)
	if m.state != stateList || !m.loading {
		t.Fatalf("after done: state=%v loading=%v, want stateList/true", m.state, m.loading)
	}
	step(itemsLoadedMsg{seq: m.seq, items: items})
	if m.status != "Approved approval" {
		t.Errorf("status = %q, want the action's result", m.status)
	}
}

func TestBackgroundRefresh(t *testing.T) {
	child := &Screen{Title: "child", Noun: "leaves", List: func(ctx context.Context) ([]Item, error) { return nil, nil }}
	childFn := func() *Screen { return child }
	items := []Item{{Name: "a", Child: childFn}, {Name: "b", Child: childFn}, {Name: "c", Child: childFn}}
	refreshed := []Item{{Name: "new"}, {Name: "a", Child: childFn}, {Name: "b", Child: childFn}, {Name: "c", Child: childFn}}
	root := &Screen{
		Title:   "root",
		Noun:    "items",
		Refresh: time.Second,
		List:    func(ctx context.Context) ([]Item, error) { return refreshed, nil },
	}

	m := newModel(context.Background(), root)
	m.columns = true
	m.width = 80
	m.height = 24
	step := func(msg tea.Msg) tea.Cmd {
		t.Helper()
		mm, cmd := m.Update(msg)
		m = mm.(model)
		return cmd
	}

	step(itemsLoadedMsg{seq: m.seq, items: items})
	gen := m.stack[0].refreshGen
	if gen == 0 {
		t.Fatal("loading a screen with Refresh should start a refresh chain")
	}
	step(tea.KeyMsg{Type: tea.KeyDown}) // cursor on "b"
	step(tea.KeyMsg{Type: tea.KeyRight})
	step(itemsLoadedMsg{seq: m.seq, items: nil})
	if len(m.stack) != 2 {
		t.Fatalf("stack=%d, want 2", len(m.stack))
	}

	// The tick runs the screen's List; the result keeps the cursor on "b"
	// even though a new item was inserted above it, and keeps the child.
	cmd := step(refreshTickMsg{screen: root, gen: gen})
	if cmd == nil {
		t.Fatal("tick should start a refresh")
	}
	step(cmd())
	if it, _ := frameSelected(&m.stack[0]); it.Name != "b" {
		t.Errorf("selected after refresh = %q, want b", it.Name)
	}
	if len(m.stack) != 2 || m.focus != 1 {
		t.Errorf("after refresh: stack=%d focus=%d, want child pane kept", len(m.stack), m.focus)
	}
	if m.stack[0].refreshGen == gen {
		t.Error("refresh should schedule the next tick in a new chain")
	}

	// A tick from a superseded chain is ignored.
	if cmd := step(refreshTickMsg{screen: root, gen: gen}); cmd != nil {
		t.Error("stale tick should be dropped")
	}

	// When the selected item disappears, the child pane showing it is dropped.
	root.List = func(ctx context.Context) ([]Item, error) { return []Item{{Name: "x"}}, nil }
	cmd = step(refreshTickMsg{screen: root, gen: m.stack[0].refreshGen})
	step(cmd())
	if len(m.stack) != 1 || m.focus != 0 {
		t.Errorf("after selection vanished: stack=%d focus=%d, want 1/0", len(m.stack), m.focus)
	}

	if !strings.Contains(m.View(), "root ⟳") {
		t.Error("auto-refreshing pane title should show ⟳")
	}
}

func TestPaneWidths(t *testing.T) {
	for _, tc := range []struct {
		total, k int
		want     []int
	}{
		{80, 1, []int{80}},
		{91, 2, []int{30, 60}},
		{82, 3, []int{20, 20, 40}},
		{103, 4, []int{20, 20, 20, 40}},
	} {
		if got := paneWidths(tc.total, tc.k); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("paneWidths(%d, %d) = %v, want %v", tc.total, tc.k, got, tc.want)
		}
	}
}

func TestColumnsShowFourPanes(t *testing.T) {
	var screen func(depth int) *Screen
	screen = func(depth int) *Screen {
		title := fmt.Sprintf("level%d", depth)
		return &Screen{
			Title: title,
			Noun:  "items",
			List: func(ctx context.Context) ([]Item, error) {
				return []Item{{Name: title + "-item", Child: func() *Screen { return screen(depth + 1) }}}, nil
			},
		}
	}
	m := newModel(context.Background(), screen(0))
	m.columns = true
	m.width = 160
	m.height = 24
	step := func(msg tea.Msg) {
		t.Helper()
		mm, _ := m.Update(msg)
		m = mm.(model)
	}
	load := func() {
		items, _ := m.deepest().screen.List(context.Background())
		step(itemsLoadedMsg{seq: m.seq, items: items})
	}
	load()
	for i := 0; i < 4; i++ {
		step(tea.KeyMsg{Type: tea.KeyRight})
		load()
	}
	// Five levels deep: the window shows the last four.
	view := m.View()
	if strings.Contains(view, "level0") {
		t.Error("level0 should scroll out of a four-pane window")
	}
	for _, want := range []string{"level1", "level2", "level3", "level4"} {
		if !strings.Contains(view, want) {
			t.Errorf("four-pane view missing %q", want)
		}
	}
}

func TestNoPreviewAndActionHint(t *testing.T) {
	child := &Screen{Title: "child", Noun: "x", List: func(ctx context.Context) ([]Item, error) { return nil, nil }}
	items := []Item{
		{Name: "history", NoPreview: true, Child: func() *Screen { return child }},
		{Name: "approval", Actions: []Action{{Key: "a", Label: "approve"}, {Key: "x", Label: "reject"}}},
	}
	root := &Screen{Title: "root", Noun: "items", List: func(ctx context.Context) ([]Item, error) { return items, nil }}
	m := newModel(context.Background(), root)
	m.columns = true
	m.width = 120
	m.height = 24
	mm, cmd := m.Update(itemsLoadedMsg{seq: m.seq, items: items})
	m = mm.(model)
	if cmd != nil {
		if _, ok := cmd().(previewMsg); ok {
			t.Error("a NoPreview item should not arm a preview")
		}
	}
	if strings.Contains(m.View(), "a: approve") {
		t.Error("action hint shown for an item without actions")
	}
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(model)
	if !strings.Contains(m.View(), "enter, then a: approve / x: reject") {
		t.Error("list help should explain how to run the selected item's actions")
	}
}

func TestTableAlignment(t *testing.T) {
	items := []Item{
		{Name: "short", Prefix: "✓ ", Cells: []string{"Succeeded", "8 days ago", "Source abc"}},
		{Name: "a-much-longer-name", Prefix: "⏳ ", Cells: []string{"Waiting for approval at Plan", "1 minute ago", "Source def"}},
	}
	root := &Screen{Title: "root", Noun: "items", List: func(ctx context.Context) ([]Item, error) { return items, nil }}
	m := newModel(context.Background(), root)
	m.width = 200
	m.height = 10
	mm, _ := m.Update(itemsLoadedMsg{seq: m.seq, items: items})
	m = mm.(model)
	f := &m.stack[0]
	col := func(line, s string) int {
		plain := ansi.Strip(line)
		return lipgloss.Width(plain[:strings.Index(plain, s)])
	}
	l0, l1 := m.renderLine(f, 0, true), m.renderLine(f, 1, true)
	for _, pair := range [][2]string{{"short", "a-much-longer-name"}, {"Succeeded", "Waiting"}, {"8 days", "1 minute"}, {"Source abc", "Source def"}} {
		if c0, c1 := col(l0, pair[0]), col(l1, pair[1]); c0 != c1 {
			t.Errorf("%q at column %d but %q at %d:\n%s\n%s", pair[0], c0, pair[1], c1, ansi.Strip(l0), ansi.Strip(l1))
		}
	}
}

func TestWithFilter(t *testing.T) {
	items := []Item{{Name: "api-production"}, {Name: "web-production"}, {Name: "api-staging"}}
	root := &Screen{
		Title: "root",
		Noun:  "items",
		List:  func(ctx context.Context) ([]Item, error) { return items, nil },
	}
	m := newModel(context.Background(), root)
	WithFilter("api")(&m)
	m.width, m.height = 80, 24

	mm, _ := m.Update(itemsLoadedMsg{seq: m.seq, items: items})
	m = mm.(model)

	var got []string
	for _, li := range m.stack[0].filtered {
		got = append(got, m.stack[0].items[li.itemIndex].Name)
	}
	if len(got) != 2 || !strings.HasPrefix(got[0], "api-") || !strings.HasPrefix(got[1], "api-") {
		t.Errorf("filtered = %q, want the two api-* items", got)
	}
}

func TestPartialErrorWarning(t *testing.T) {
	items := []Item{{Name: "a"}, {Name: "b"}}
	warn := &PartialError{Err: fmt.Errorf("skipped prod (not logged in)")}
	root := &Screen{
		Title: "root",
		Noun:  "items",
		List:  func(ctx context.Context) ([]Item, error) { return items, warn },
	}
	m := newModel(context.Background(), root)
	m.columns = true
	m.width, m.height = 80, 24

	msg := listCmd(context.Background(), root, m.seq)()
	loaded, ok := msg.(itemsLoadedMsg)
	if !ok {
		t.Fatalf("listCmd = %T, want itemsLoadedMsg", msg)
	}
	mm, _ := m.Update(loaded)
	m = mm.(model)
	if got := len(m.stack[0].items); got != 2 {
		t.Errorf("items = %d, want 2", got)
	}
	if got := ansi.Strip(m.statusLine()); !strings.Contains(got, "skipped prod (not logged in)") {
		t.Errorf("status line = %q, want the warning", got)
	}

	// A later refresh that loads everything clears the warning.
	mm, _ = m.Update(refreshedMsg{screen: root, gen: m.stack[0].refreshGen, items: items})
	m = mm.(model)
	if got := ansi.Strip(m.statusLine()); strings.Contains(got, "skipped") {
		t.Errorf("status line after clean refresh = %q, want no warning", got)
	}
}
