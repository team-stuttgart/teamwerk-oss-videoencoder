package encode

import (
	"strings"
	"testing"
	"time"
)

func twoParts() []Source {
	return []Source{
		{Duration: 30 * time.Minute, AudioCodec: "aac", Width: 1920, Height: 1080, FPS: 25},
		{Duration: 31 * time.Minute, AudioCodec: "aac", Width: 1920, Height: 1080, FPS: 25},
	}
}

func TestBuildConcatArgs_Layout(t *testing.T) {
	args, err := BuildConcatArgs([]string{"h1.mp4", "h2.mp4"}, "out.mp4", twoParts(), DefaultProfile)
	if err != nil {
		t.Fatal(err)
	}
	if i, j := idx(args, "h1.mp4"), idx(args, "h2.mp4"); i < 0 || j < i {
		t.Errorf("Reihenfolge der Eingaben verloren: %v", args)
	}
	fg := args[idx(args, "-filter_complex")+1]
	for _, want := range []string{"scale=1280:720", "fps=25", "[v0][a0][v1][a1]concat=n=2:v=1:a=1[v][a]"} {
		if !strings.Contains(fg, want) {
			t.Errorf("filter_complex ohne %q: %s", want, fg)
		}
	}
	if args[len(args)-1] != "out.mp4" || !hasPair(args, "-c:v", "libx264") || !hasPair(args, "-pix_fmt", "yuv420p") {
		t.Errorf("Ausgabeformat weicht von BuildArgs ab: %v", args)
	}
	if TotalDuration(twoParts()) != 61*time.Minute {
		t.Errorf("TotalDuration falsch")
	}
}

func TestBuildConcatArgs_NoAudio(t *testing.T) {
	s := twoParts()
	s[0].AudioCodec, s[1].AudioCodec = "", ""
	args, err := BuildConcatArgs([]string{"a", "b"}, "o", s, DefaultProfile)
	if err != nil {
		t.Fatal(err)
	}
	if idx(args, "-c:a") >= 0 || !strings.Contains(args[idx(args, "-filter_complex")+1], "a=0[v]") {
		t.Errorf("ohne Ton darf kein Audio gemappt werden: %v", args)
	}
}

func TestBuildConcatArgs_Errors(t *testing.T) {
	if _, err := BuildConcatArgs([]string{"a"}, "o", twoParts()[:1], DefaultProfile); err == nil {
		t.Error("ein Teil allein muss abgelehnt werden")
	}
	mixed := twoParts()
	mixed[1].AudioCodec = ""
	if _, err := BuildConcatArgs([]string{"a", "b"}, "o", mixed, DefaultProfile); err == nil {
		t.Error("gemischt mit/ohne Ton muss abgelehnt werden")
	}
}

func TestParseProbe_DimensionsAndRotation(t *testing.T) {
	out := "  Duration: 00:10:00.00, start: 0.0\n  Stream #0:0(und): Video: h264 (High), yuv420p(tv), 1920x1080 [SAR 1:1 DAR 16:9], 29.97 fps, 30 tbr\n" +
		"    Side data:\n      displaymatrix: rotation of -90.00 degrees\n"
	s := ParseProbe(out)
	if s.Width != 1080 || s.Height != 1920 || s.FPS != 29.97 {
		t.Errorf("Probe = %+v", s)
	}
}
