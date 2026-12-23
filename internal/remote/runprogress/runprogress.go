// Package runprogress reads how far a long job is from the last lines its
// terminal shows: the epoch of a training run and the progress bar under
// it, as Ultralytics (YOLO), tqdm, Lightning and Keras print them. It
// guesses from text made for people, so it only ever says what a line
// states, and nothing when none does.
package runprogress

import (
	"regexp"
	"strconv"
	"strings"
)

// Progress is what the lines tell of a job.
type Progress struct {
	// Epoch of Epochs, from 1; 0 when no line names one.
	Epoch, Epochs int
	// Pct is the last bar's percentage, when HasPct.
	Pct    float64
	HasPct bool
	// Left is what the bar says remains, as it printed it ("00:59"), and
	// Rate its speed ("9.8it/s"); "" when it does not say.
	Left, Rate string
	// epochPct is how far the epoch's own line is, when epochHas.
	epochPct float64
	epochHas bool
}

// Done is the share of the whole job done, from 0 to 1: its epochs when
// it has them, else its bar.
func (p Progress) Done() float64 {
	if p.Epochs > 0 {
		done := float64(p.Epoch - 1)
		if p.epochHas {
			done += p.epochPct / 100
		}
		return min(max(done/float64(p.Epochs), 0), 1)
	}
	return p.Pct / 100
}

// tail is how many lines, from the last, are read: an epoch's line stays
// above the table its validation prints.
const tail = 40

// maxLine bounds a line read, past which it is no progress bar.
const maxLine = 1000

var (
	// bar is "45%|████      | 123/456" and "45% ━━━━╸     123/456": a
	// percentage, then a bar or a count. A percentage alone may be
	// anything, as a GPU's load.
	bar = regexp.MustCompile(`(?:^|[^\d.])(\d{1,3})%\s*(?:\|[^|]*\||[━─╸╺╾╼█▉▊▋▌▍▎▏▰▱#=>\-]+)?\s*(?:\[?\s*)?(\d+(?:\.\d+)?[kKMG]?)/(\d+(?:\.\d+)?[kKMG]?)`)
	// left is what follows "<" in "[01:49<00:59, 38.4it/s]" and
	// "12.3s<33.2s".
	left = regexp.MustCompile(`<\s*(\d+(?::\d\d){1,3}|\d+(?:\.\d+)?s|(?:\d+[dhm])+(?:\d+(?:\.\d+)?s)?)(?:[\s,\]]|$)`)
	rate = regexp.MustCompile(`(\d+(?:\.\d+)?\s?(?:(?:it|batch|batches|img|imgs|sample|samples|step|steps|B|kB|MB|GB)/s|s/(?:it|batch|img|step)))(?:[\s,\]]|$)`)
	// yolo is the start of Ultralytics' row: "37/100  9.84G  1.12 …".
	yolo = regexp.MustCompile(`^\s*(\d+)/(\d+)\s+\d+(?:\.\d+)?[GM]B?\s`)
	// epoch is "Epoch 3/10", "Epoch [3/10]", "epoch: 3 of 10".
	epoch = regexp.MustCompile(`(?i)\bepochs?\b\s*[:#=]?\s*[\[(]?\s*(\d+)\s*(?:/|of)\s*(\d+)`)
)

// Parse reads the lines a terminal shows, the last one last; false when
// none tells of any progress.
func Parse(lines []string) (Progress, bool) {
	if n := len(lines) - tail; n > 0 {
		lines = lines[n:]
	}
	var p Progress
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if len(line) > maxLine || strings.TrimSpace(line) == "" {
			continue
		}
		pct, hasPct := percent(line)
		if hasPct && !p.HasPct {
			p.Pct, p.HasPct = pct, true
			if m := left.FindStringSubmatch(line); m != nil {
				p.Left = m[1]
			}
			if m := rate.FindStringSubmatch(line); m != nil {
				p.Rate = strings.ReplaceAll(m[1], " ", "")
			}
		}
		if p.Epochs == 0 {
			if n, of, ok := epochOf(line); ok {
				p.Epoch, p.Epochs, p.epochPct, p.epochHas = n, of, pct, hasPct
			}
		}
		if p.HasPct && p.Epochs > 0 {
			break
		}
	}
	if p.Epochs > 0 && p.HasPct && !p.epochHas {
		// A bar with no epoch of its own under one that names it: the
		// epoch's, as Lightning and Keras print them, unless it is under
		// a row that had its own, as Ultralytics' validation.
		p.epochPct, p.epochHas = p.Pct, true
	}
	return p, p.HasPct || p.Epochs > 0
}

func percent(line string) (float64, bool) {
	// The last bar of the line is the one it was left at.
	all := bar.FindAllStringSubmatch(line, -1)
	if len(all) == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(all[len(all)-1][1])
	if err != nil || n > 100 {
		return 0, false
	}
	return float64(n), true
}

func epochOf(line string) (n, of int, ok bool) {
	m := yolo.FindStringSubmatch(line)
	if m == nil {
		m = epoch.FindStringSubmatch(line)
	}
	if m == nil {
		return 0, 0, false
	}
	n, err := strconv.Atoi(m[1])
	of, err2 := strconv.Atoi(m[2])
	if err != nil || err2 != nil || of < 1 || of > 10_000_000 || n < 0 || n > of {
		return 0, 0, false
	}
	return max(n, 1), of, true
}
