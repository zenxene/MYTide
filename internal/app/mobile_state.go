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
	// slideStart times one slide: a device that cannot keep the asked
	// pace flips the overlays to their short slide for itself.
	slideStart time.Time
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
