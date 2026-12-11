package discover

import (
	"strconv"
	"strings"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobemotion "github.com/lobehub/lobe-mygo/pkg/motion"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"painless/internal/ui/components/mediacard"
)

var ignorePresets = []string{"temp", "cache", "raw", "backups", "archive"}

var protectedIgnoreRules = []string{"albums/", "node_modules/", ".* (hidden)", "lost+found"}

var ignoreTagTransition = mui.ElementTransition{
	Duration: 160 * time.Millisecond,
	Ease:     lobemotion.EaseOut,
	Enter:    &mui.Motion{Scale: 0.94},
	Exit:     &mui.Motion{Scale: 0.94},
}

// ignoreList renders the folder/path ignorelist editor. When compact is true
// (items are staged for review), it collapses to a one-row summary unless the
// user expands it so the upper scroll area stays cleanly unclipped.
func (s *Screen) ignoreList(c *mui.Context, tk *lobetheme.Tokens, reveal *mediacard.Reveal, slot int, compact bool) {
	s.mu.RLock()
	expanded := s.ignoreExpanded
	s.mu.RUnlock()

	collapsed := compact && !expanded

	revealCard(c, tk, "ignore-list", reveal, slot, func() {
		mui.Row(c).Wrap().Gap(10).AlignItems(mui.Center).Children(func() {
			mui.Row(c).Grow(1).MinWidth(180).Gap(10).AlignItems(mui.Center).Children(func() {
				sectionIconBadge(c, lucide.FolderMinus(), tk.Warning, 32, 16)
				mui.Text(c, "Folder & Path Ignorelist").FontSize(14).FontWeight(600).Grow(1)
			})
			mui.Row(c).Gap(8).Shrink(0).AlignItems(mui.Center).Children(func() {
				display.Tag(c, customCountLabel(len(s.ignoreRules)), display.TagProps{
					Size: lobetheme.Small, Color: display.TagWarning,
				})
				if collapsed {
					if action.Button(c, "Edit rules", action.ButtonProps{
						Variant: action.Text, Size: lobetheme.Small,
					}).Clicked() {
						s.mu.Lock()
						s.ignoreExpanded = true
						s.mu.Unlock()
					}
					return
				}
				if compact {
					if action.Button(c, "Hide", action.ButtonProps{
						Variant: action.Text, Size: lobetheme.Small,
					}).Clicked() {
						s.mu.Lock()
						s.ignoreExpanded = false
						s.mu.Unlock()
					}
				}
				if action.Button(c, "Reset Defaults", action.ButtonProps{
					Variant: action.Text, Size: lobetheme.Small,
				}).Disabled(len(s.ignoreRules) == 0).Clicked() {
					s.ignoreRules = nil
				}
			})
		})
		if collapsed {
			return
		}
		mui.Text(c, "The scanner bypasses matching folder names or path segments during discovery.").
			FontSize(12).TextColor(tk.TextSecondary)

		mui.Row(c).Gap(8).AlignItems(mui.Center).Children(func() {
			var input mui.Element
			mui.Column(c).Grow(1).MinWidth(0).Children(func() {
				input = field.Input(c, &s.ignoreInput, field.InputProps{
					Placeholder: "Add folder or path to ignore",
					Size:        lobetheme.Small,
				})
			})
			if input.Submitted() {
				s.addIgnoreRule(s.ignoreInput)
			}
			if action.Button(c, "+ Add", action.ButtonProps{Size: lobetheme.Small}).
				Disabled(strings.TrimSpace(s.ignoreInput) == "").Clicked() {
				s.addIgnoreRule(s.ignoreInput)
			}
		})

		mui.Row(c).Wrap().Gap(6).AlignItems(mui.Center).Children(func() {
			mui.Text(c, "QUICK PRESETS").FontSize(11).FontWeight(600).
				TextColor(tk.TextTertiary).LetterSpacing(0.3)
			for _, preset := range ignorePresets {
				preset := preset
				btn := action.Button(c, "+ "+preset, action.ButtonProps{Size: lobetheme.Small}).
					TextColor(tk.Text).Disabled(s.hasIgnoreRule(preset))
				if btn.Clicked() {
					s.addIgnoreRule(preset)
				}
			}
		})

		mui.Row(c).Wrap().Gap(6).AlignItems(mui.Center).Children(func() {
			for _, rule := range protectedIgnoreRules {
				display.Tag(c.Key("prot:"+rule), rule, display.TagProps{
					Size: lobetheme.Small, Color: display.TagGray, Icon: lucide.Shield(),
				})
			}
			for index, rule := range s.ignoreRules {
				index, rule := index, rule
				display.Tag(c.Key("custom:"+rule), rule, display.TagProps{
					Size: lobetheme.Small, Color: display.TagBlue, Closable: true,
					OnClose: func() { s.removeIgnoreRule(index) },
				}).Transition(ignoreTagTransition)
			}
		})
	})
}

func (s *Screen) hasIgnoreRule(pattern string) bool {
	pattern = trimRule(pattern)
	for _, existing := range s.ignoreRules {
		if existing == pattern {
			return true
		}
	}
	return false
}

func customCountLabel(count int) string {
	if count == 1 {
		return "1 custom"
	}
	return strconv.Itoa(count) + " custom"
}

func trimRule(pattern string) string {
	pattern = strings.TrimSpace(pattern)
	return strings.TrimRight(pattern, `/\\`)
}

func (s *Screen) addIgnoreRule(pattern string) {
	pattern = trimRule(pattern)
	if pattern == "" {
		return
	}
	for _, existing := range s.ignoreRules {
		if existing == pattern {
			return
		}
	}
	s.ignoreRules = append(s.ignoreRules, pattern)
	s.ignoreInput = ""
}

func (s *Screen) removeIgnoreRule(index int) {
	if index < 0 || index >= len(s.ignoreRules) {
		return
	}
	s.ignoreRules = append(s.ignoreRules[:index], s.ignoreRules[index+1:]...)
}

// ignorePatterns returns the custom patterns for the scanner.
func (s *Screen) ignorePatterns() []string {
	return append([]string(nil), s.ignoreRules...)
}
