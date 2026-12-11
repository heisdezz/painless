package discover

import (
	"strconv"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/ui/components/mediacard"
)

// scannerStatus shows live scan telemetry and the pause/stop controls.
func (s *Screen) scannerStatus(c *mui.Context, tk *lobetheme.Tokens, reveal *mediacard.Reveal, slot int) {
	s.mu.RLock()
	paused, scanning := s.isPaused, s.isScanning
	progress := s.scanProg
	rules := len(protectedIgnoreRules) + len(s.ignoreRules)
	s.mu.RUnlock()

	borderColor := tk.BorderSecondary
	state, color := "IDLE", display.TagGray
	switch {
	case paused:
		state, color = "PAUSED", display.TagWarning
		borderColor = tk.Warning.Alpha(0.45)
	case scanning:
		state, color = "SCANNING", display.TagBlue
		borderColor = tk.Primary.Alpha(0.45)
	}

	card := revealCard(c, tk, "scanner-status", reveal, slot, func() {
		mui.Text(c, "Scanner Status").FontSize(14).FontWeight(600)

		statusRow(c, tk, "State", func() {
			display.Tag(c, state, display.TagProps{Size: lobetheme.Small, Color: color})
		})

		checked := 0
		if scanning && progress.IsRunning {
			checked = progress.FilesScanned
		}
		statusRow(c, tk, "Checked Files", func() {
			mui.Text(c, comma(checked)).FontSize(13).Font("monospace").FontFeatures("tnum")
		})

		statusRow(c, tk, "Active Ignore Rules", func() {
			mui.Text(c, comma(rules)+" rules").FontSize(13).TextColor(tk.Warning).FontFeatures("tnum")
		})

		cataloged := 0
		if s.catalogCount != nil {
			cataloged = s.catalogCount()
		}
		statusRow(c, tk, "SQLite Cataloged", func() {
			mui.Text(c, comma(cataloged)).FontSize(13).TextColor(tk.Success).FontFeatures("tnum")
		})

		mui.Box(c).Height(1).FillWidth().Background(tk.BorderSecondary)

		mui.Row(c).Gap(8).Children(func() {
			label := "Pause"
			if paused {
				label = "Resume"
			}
			action.Button(c, label, action.ButtonProps{Size: lobetheme.Small}).
				Grow(1).Basis(0).Disabled(!scanning).OnClick(func() {
				if paused {
					s.resumeScan()
				} else {
					s.pauseScan()
				}
			})
			stopBtn := action.Button(c, "Stop Scan", action.ButtonProps{Size: lobetheme.Small}).
				Grow(1).Basis(0).Disabled(!scanning).OnClick(func() { s.stopScan() })
			if scanning {
				stopBtn.TextColor(tk.Error)
			}
		})
	})
	card.Border(1, card.AnimateColor("status-border", borderColor, cardBorderTransition))
}

func statusRow(c *mui.Context, tk *lobetheme.Tokens, label string, value func()) {
	mui.Row(c).Gap(12).AlignItems(mui.Center).Children(func() {
		mui.Text(c, label).FontSize(12).TextColor(tk.TextSecondary).Grow(1)
		value()
	})
}

func comma(value int) string {
	text := strconv.Itoa(value)
	if len(text) <= 3 {
		return text
	}
	out := make([]byte, 0, len(text)+len(text)/3)
	for index, digit := range text {
		if index > 0 && (len(text)-index)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(digit))
	}
	return string(out)
}
