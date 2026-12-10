package app

import (
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
	"time"
)

type mobileUI struct {
	sheetMotion, navMotion mobileOverlayMotion
	sheetOpen              *ui.Signal[bool]
	rev, sheetRev          *ui.Signal[int]
	sheet, title           string
	song                   *music.Track
	options                []string
	selected               string
	pick                   func(string)
	listTab                *ui.Signal[int]
	addSong                *music.Track
	dragX, dragY           float32
	axis                   int
	turn                   int
	turnAt                 time.Time
	greeted                bool
	born                   time.Time
	touched                bool
	sleepUntil             time.Time
	sleepGeneration        int
	barStyle               int
}

type mobileOverlayMotion struct {
	open           bool
	from, progress float32
	at             time.Time
	pull           float32
	value          *ui.Signal[float32]
	// anim is the slide itself, 0 while the overlay is closed and 1 while
	// it is open, made once and kept here: a panel mounted again starts
	// where the last one ended, and its pose follows this.
	anim *ui.Animated
	// slideStart times one slide, slideAsked holds the pace it was
	// asked for: a device that runs past its own pace (by an eighth)
	// shortens its slides, then shows them at once.
	slideStart  time.Time
	slideAsked  time.Duration
	slideFrames int
}

func (m *mobileUI) init() {
	if m.sheetOpen != nil {
		return
	}
	m.sheetOpen = ui.NewSignal(false)
	m.listTab = ui.NewSignal(0)
	m.rev = ui.NewSignal(0)
	m.sheetRev = ui.NewSignal(0)
	m.sheetMotion.value = ui.NewSignal(float32(0))
	m.navMotion.value = ui.NewSignal(float32(0))
}
