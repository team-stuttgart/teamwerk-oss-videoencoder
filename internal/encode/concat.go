package encode

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// TotalDuration ist die Summe der Teildauern (Fortschrittsbasis beim
// Zusammenfügen). Ist eine Dauer unbekannt, bleibt der Fortschritt unbestimmt.
func TotalDuration(srcs []Source) time.Duration {
	var sum time.Duration
	for _, s := range srcs {
		if s.Duration <= 0 {
			return 0
		}
		sum += s.Duration
	}
	return sum
}

// BuildConcatArgs fügt mehrere Teile (z. B. zwei Halbzeiten) in der gegebenen
// Reihenfolge zu EINEM Encodat zusammen: ein einziger ffmpeg-Lauf mit
// concat-Filter, also keine Zwischendatei und keine Qualitätsverluste durch
// doppeltes Encodieren. Alle Teile werden auf dieselben Maße (die des ersten
// Teils, höchstens Profilhöhe), dieselbe Bildrate und dasselbe Audioformat
// gebracht; abweichende Seitenverhältnisse erhalten schwarze Balken. Das
// Ausgabeformat ist das von BuildArgs (Server-Vertrag unverändert).
//
// Teile mit und ohne Tonspur lassen sich nicht mischen: das Ergebnis hätte
// Tonlücken, die niemand bemerkt, bis das Video abgespielt wird.
func BuildConcatArgs(ins []string, out string, srcs []Source, p Profile) ([]string, error) {
	if len(ins) < 2 || len(ins) != len(srcs) {
		return nil, errors.New("zum Zusammenfügen werden mindestens zwei Teile gebraucht")
	}
	withAudio := 0
	for _, s := range srcs {
		if s.AudioCodec != "" {
			withAudio++
		}
	}
	if withAudio != 0 && withAudio != len(srcs) {
		return nil, errors.New("manche Teile haben keine Tonspur, andere schon — so lassen sie sich nicht zusammenfügen")
	}
	first := srcs[0]
	if first.Width <= 0 || first.Height <= 0 {
		return nil, errors.New("die Bildgröße des ersten Teils ist unbekannt")
	}
	h := first.Height
	if h > p.Height {
		h = p.Height
	}
	h &^= 1
	w := (first.Width*h/first.Height + 1) &^ 1
	fps := first.FPS
	if fps <= 0 {
		fps = 30
	}

	args := []string{"-hide_banner", "-nostdin", "-y", "-v", "error"}
	var fg strings.Builder
	var labels strings.Builder
	for i, in := range ins {
		args = append(args, "-i", in)
		fmt.Fprintf(&fg, "[%d:v:0]scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=%s[v%d];",
			i, w, h, w, h, strconv.FormatFloat(fps, 'f', -1, 64), i)
		fmt.Fprintf(&labels, "[v%d]", i)
		if withAudio > 0 {
			fmt.Fprintf(&fg, "[%d:a:0]aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo[a%d];", i, i)
			fmt.Fprintf(&labels, "[a%d]", i)
		}
	}
	aOut := 0
	mapA := ""
	if withAudio > 0 {
		aOut = 1
		mapA = "[a]"
	}
	fmt.Fprintf(&fg, "%sconcat=n=%d:v=1:a=%d[v]%s", labels.String(), len(ins), aOut, mapA)

	args = append(args, "-filter_complex", fg.String(), "-map", "[v]")
	if withAudio > 0 {
		args = append(args, "-map", mapA)
	}
	args = append(args, "-pix_fmt", "yuv420p")
	args = append(args, videoArgs(p)...)
	args = append(args, "-force_key_frames", "expr:gte(t,n_forced*4)")
	if withAudio > 0 {
		args = append(args, "-c:a", "aac", "-b:a", "128k")
	}
	return append(args, "-progress", "pipe:1", "-nostats", out), nil
}
