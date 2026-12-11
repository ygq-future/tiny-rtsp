package components

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tiny-rtsp/internal/ui/theme"
)

func TestAnimatedSwitchRadioAndModalTransitions(t *testing.T) {
	on := ui.NewSignal(false)
	mode := ui.NewSignal("a")
	open := ui.NewSignal(false)

	view := func() {
		c := ui.Current()
		c.SetTheme(theme.ToMyGoTheme(theme.DarkPalette))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
			Switch(on, "Enable Flag")
			RadioGroup(mode, []RadioOption[string]{
				{Value: "a", Label: func() string { return "Alpha" }},
				{Value: "b", Label: func() string { return "Beta" }},
			}, func() string { return "Mode" }, nil)
			Button(func() string { return "Open Modal" }, ButtonOptions{Variant: ButtonPrimary}).
				OnClick(func() { open.Set(true) })
		})
		Modal(open, ModalOptions{
			Title:      func() string { return "Test Modal" },
			CloseLabel: func() string { return "Close" },
		}, func() {
			ui.Text("Modal Content")
		})
	}

	tt := ui.NewTester(view, 600, 400)
	defer tt.Close()
	tt.Advance(200 * time.Millisecond)

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked reads: %v", u)
	}

	// Switch flip should trigger animation and settle cleanly.
	if err := tt.Click("Enable Flag"); err != nil {
		t.Fatalf("click switch: %v", err)
	}
	if !on.Peek() {
		t.Fatalf("expected switch signal true")
	}
	if !tt.Animating() {
		t.Fatalf("expected switch knob animation in flight")
	}
	tt.Advance(300 * time.Millisecond)
	if tt.Animating() {
		t.Fatalf("expected switch animation settled")
	}

	// RadioGroup selection change should animate sliding pill and settle cleanly.
	if err := tt.Click("Beta"); err != nil {
		t.Fatalf("click radio Beta: %v", err)
	}
	if mode.Peek() != "b" {
		t.Fatalf("expected mode 'b', got %q", mode.Peek())
	}
	if !tt.Animating() {
		t.Fatalf("expected RadioGroup sliding pill animation in flight")
	}
	tt.Advance(300 * time.Millisecond)
	if tt.Animating() {
		t.Fatalf("expected RadioGroup animation settled")
	}

	// Opening modal should animate panel entrance and settle cleanly.
	if err := tt.Click("Open Modal"); err != nil {
		t.Fatalf("click Open Modal: %v", err)
	}
	if !open.Peek() {
		t.Fatalf("expected modal open")
	}
	if !tt.Animating() {
		t.Fatalf("expected Modal enter animation in flight")
	}
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("Modal Content") {
		t.Fatalf("expected Modal Content visible")
	}

	// Closing modal should play exit animation and settle cleanly.
	if err := tt.Click("Close"); err != nil {
		t.Fatalf("click Close: %v", err)
	}
	if open.Peek() {
		t.Fatalf("expected modal open signal false")
	}
	tt.Advance(300 * time.Millisecond)
	if tt.Animating() {
		t.Fatalf("expected modal exit animation settled")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked reads after animations: %v", u)
	}
}
