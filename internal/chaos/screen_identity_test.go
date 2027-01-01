// SPDX-License-Identifier: AGPL-3.0-or-later

package chaos

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jnnngs/3270Web/internal/host"
)

// textScreen is an 80x24 screen with no fields that says the given rows.
func textScreen(rows []string) *host.Screen {
	s := &host.Screen{Width: 80, Height: 24, Buffer: make([][]rune, 24)}
	for y := range s.Buffer {
		row := ""
		if y < len(rows) {
			row = rows[y]
		}
		s.Buffer[y] = []rune(fmt.Sprintf("%-80.80s", row))
	}
	return s
}

// variedRows fills a screen with text whose layout depends on seed, so two
// seeds make two screens that are not near-duplicates of each other.
func variedRows(title string, seed int) []string {
	rows := []string{title, ""}
	for y := 2; y < 24; y++ {
		var b strings.Builder
		for x := 0; b.Len() < 78; x++ {
			b.WriteString(strings.Repeat("W", 1+(seed*7+y*3+x*5)%9))
			b.WriteString(strings.Repeat(" ", 1+(seed*5+y*11+x)%6))
		}
		rows = append(rows, b.String())
	}
	return rows
}

func areaOf(s *host.Screen) *MindMapArea {
	return &MindMapArea{Label: areaLabelFromScreen(s), DedupSignature: buildAreaDedupSignature(s), ScreenWidth: 80, ScreenHeight: 24}
}

// bestAreaReference scores every area in full, as AreaForScreen did before it
// gave up early on the ones that cannot pass.
func bestAreaReference(mm *MindMap, s *host.Screen) string {
	sig, title := buildAreaDedupSignature(s), areaTitleDedupSignatureFromScreen(s)
	bestKey, bestScore := "", 0.0
	for key, area := range mm.Areas {
		score := similarityRatio(sig, normalizeDedupSignature(area.DedupSignature))
		if areaTitle := normalizeAreaTitleDedupSignature(area.Label); title != "" && areaTitle != "" {
			score = score*0.9 + similarityRatio(title, areaTitle)*0.1
		}
		if score > bestScore || (score == bestScore && key < bestKey) {
			bestKey, bestScore = key, score
		}
	}
	if bestScore < areaMatchSimilarity {
		return ""
	}
	return bestKey
}

func TestAreaForScreenPicksTheSameAreaAsScoringThemAll(t *testing.T) {
	base := variedRows("CUSTOMER MENU", 1)
	// changed blanks the last n rows' worth of cells in steps, walking the
	// layout score down through the threshold.
	changed := func(title string, cells int) *host.Screen {
		rows := append([]string{title}, base[1:]...)
		for y := 23; cells > 0; y-- {
			n := min(cells, 78)
			rows[y] = strings.Repeat("-", n) + rows[y][n:]
			cells -= n
		}
		return textScreen(rows)
	}
	live := textScreen(base)
	matched, refused := 0, 0
	for _, title := range []string{"CUSTOMER MENU", "CUSTOMER MENUS", "ORDERS", ""} {
		// Small steps, because the scores a matching title lifts over the
		// threshold span only about ten cells.
		for cells := 81; cells <= 125; cells += 4 {
			mm := &MindMap{Areas: map[string]*MindMapArea{
				"near":  areaOf(changed(title, cells)),
				"near2": areaOf(changed("CUSTOMER MENU", cells+20)),
				"other": areaOf(textScreen(variedRows("SOMETHING ELSE", 4))),
			}}
			want := bestAreaReference(mm, live)
			got, _, ok := AreaForScreen(mm, live)
			if got != want || ok != (want != "") {
				t.Fatalf("title %q, %d cells changed: AreaForScreen = %q, %v; scoring every area gives %q", title, cells, got, ok, want)
			}
			if want == "" {
				refused++
			} else {
				matched++
			}
		}
	}
	if matched == 0 || refused == 0 {
		t.Fatalf("%d matched and %d refused; the test needs both to mean anything", matched, refused)
	}
}

// An undiscovered screen is compared with every area and matches none, which
// is what a question about the live screen costs during exploration.
func BenchmarkAreaForScreenUnknownAmongMany(b *testing.B) {
	mm := &MindMap{Areas: map[string]*MindMapArea{}}
	for i := range 40 {
		mm.Areas[fmt.Sprintf("area-%d", i)] = areaOf(textScreen(variedRows(fmt.Sprintf("SCREEN %c", 'A'+i%26), i+2)))
	}
	live := textScreen(variedRows("SOMEWHERE NEW", 1))
	if key, _, ok := AreaForScreen(mm, live); ok {
		b.Fatalf("the live screen matched %s", key)
	}
	b.ReportAllocs()
	for b.Loop() {
		AreaForScreen(mm, live)
	}
}
