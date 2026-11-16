package encode

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func idx(args []string, s string) int {
	for i, a := range args {
		if a == s {
			return i
		}
	}
	return -1
}

func hasPair(args []string, a, b string) bool {
	i := idx(args, a)
	return i >= 0 && i+1 < len(args) && args[i+1] == b
}

// Zielformat im Rückfall-Profil: H.264/yuv420p, 720p, CRF 26/preset medium, 4-s-Keyframes,
// festes Profil/Level. -pix_fmt muss vor -c:v stehen.
func TestBuildArgs_TargetFormat(t *testing.T) {
	args := BuildArgs("in.mov", "out.mp4", Source{AudioCodec: "pcm_s16le"}, DefaultProfile)
	for _, p := range [][2]string{
		{"-pix_fmt", "yuv420p"},
		{"-c:v", "libx264"},
		{"-profile:v", "high"},
		{"-level:v", "4.0"},
		{"-preset", "medium"},
		{"-crf", "26"},
		{"-vf", `scale=-2:trunc(min(ih\,720)/2)*2`},
		{"-force_key_frames", "expr:gte(t,n_forced*4)"},
		{"-c:a", "aac"},
		{"-b:a", "128k"},
		{"-progress", "pipe:1"},
	} {
		if !hasPair(args, p[0], p[1]) {
			t.Errorf("missing %s %s in %v", p[0], p[1], args)
		}
	}
	if idx(args, "-pix_fmt") > idx(args, "-c:v") {
		t.Errorf("-pix_fmt must precede -c:v: %v", args)
	}
	if idx(args, "-i") > idx(args, "-c:v") || args[len(args)-1] != "out.mp4" {
		t.Errorf("input must come first and output last: %v", args)
	}
}

// Das Profil hängt nicht von der Quelle ab (Spec: „Profil bleibt über
// verschiedene Quellinhalte stabil").
func TestBuildArgs_ProfileIndependentOfSource(t *testing.T) {
	a := BuildArgs("a", "o", Source{AudioCodec: "aac", Duration: time.Hour}, DefaultProfile)
	b := BuildArgs("b", "o", Source{AudioCodec: "", Duration: time.Second}, DefaultProfile)
	for _, flag := range []string{"-profile:v", "-level:v"} {
		if a[idx(a, flag)+1] != b[idx(b, flag)+1] {
			t.Fatalf("%s differs between sources", flag)
		}
	}
}

func TestBuildArgs_AudioCopyForAAC(t *testing.T) {
	args := BuildArgs("in.mp4", "out.mp4", Source{AudioCodec: "aac"}, DefaultProfile)
	if !hasPair(args, "-c:a", "copy") || idx(args, "-b:a") >= 0 {
		t.Fatalf("AAC source must be stream-copied: %v", args)
	}
}

func TestParseProbe(t *testing.T) {
	out := `Input #0, mov,mp4,m4a,3gp,3g2,mj2, from 'IMG_0001.MOV':
  Duration: 01:02:03.50, start: 0.000000, bitrate: 25000 kb/s
  Stream #0:0[0x1](und): Video: hevc (Main 10) (hvc1 / 0x31637668), yuv420p10le(tv, bt2020nc), 3840x2160, 50 fps
  Stream #0:1[0x2](und): Audio: aac (LC) (mp4a / 0x6134706D), 48000 Hz, stereo, fltp, 191 kb/s
  Stream #0:2[0x3](und): Data: none (mebx / 0x7862656D), 0 kb/s
At least one output file must be specified`
	src := ParseProbe(out)
	want := time.Hour + 2*time.Minute + 3500*time.Millisecond
	if src.Duration != want || !src.HasVideo || src.AudioCodec != "aac" {
		t.Fatalf("got %+v, want duration %v, video, aac", src, want)
	}

	noAudio := ParseProbe("  Duration: N/A\n  Stream #0:0: Video: mjpeg, yuvj420p")
	if noAudio.Duration != 0 || !noAudio.HasVideo || noAudio.AudioCodec != "" {
		t.Fatalf("got %+v", noAudio)
	}
	if ParseProbe("x.txt: Invalid data found when processing input").HasVideo {
		t.Fatal("no stream lines must mean no video")
	}
}

func TestParseProgress(t *testing.T) {
	in := strings.Join([]string{
		"frame=0", "out_time_us=N/A", "out_time_ms=N/A", "progress=continue",
		"out_time_us=2500000", "out_time_ms=2500000", "progress=continue",
		"out_time_us=10000000", "out_time_ms=10000000", "progress=continue",
		"out_time_us=10500000", "progress=end",
	}, "\n")
	var got []float64
	parseProgress(strings.NewReader(in), 10*time.Second, func(f float64) { got = append(got, f) })
	want := []float64{0.25, 1, 1}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v (out_time_ms must not double-report)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	// Ältere ffmpeg-Versionen kennen nur out_time_ms.
	got = nil
	parseProgress(strings.NewReader("out_time_ms=5000000\n"), 10*time.Second, func(f float64) { got = append(got, f) })
	if len(got) != 1 || got[0] != 0.5 {
		t.Fatalf("legacy out_time_ms: got %v", got)
	}
}

// Exit-Code ≠ 0 wird zu einer lesbaren Meldung statt eines Absturzes.
func TestRun_FailureReportsExitCode(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not in PATH")
	}
	missing := filepath.Join(t.TempDir(), "gibt-es-nicht.mov")
	err = Run(context.Background(), ffmpeg, BuildArgs(missing, filepath.Join(t.TempDir(), "o.mp4"), Source{}, DefaultProfile), time.Second, func(float64) {})
	if err == nil || !strings.Contains(err.Error(), "Exit-Code") {
		t.Fatalf("expected exit-code error, got %v", err)
	}
}

// Integrationstest mit echtem ffmpeg: eine 10-bit-4:2:2-Quelle mit PCM-Ton
// kommt als H.264 High@4.0/yuv420p (360p bleibt 360p, kein Hochrechnen), AAC mit Keyframes bei 0/4/8 s heraus.
// Ohne ffmpeg/ffprobe/libx264 im PATH übersprungen.
func TestEncode_ResultMatchesTargetFormat(t *testing.T) {
	t.Parallel() // eigenes t.TempDir(), kein gemeinsamer Zustand; zwei ffmpeg-Läufe à ~1,8 s
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not in PATH")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not in PATH")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src.mkv")
	gen := exec.Command(ffmpeg, "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=640x360:rate=50:duration=9",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=9",
		"-c:v", "ffv1", "-pix_fmt", "yuv422p10le", "-c:a", "pcm_s16le", "-shortest", src)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("cannot generate source: %v: %s", err, out)
	}

	ctx := context.Background()
	s, err := Probe(ctx, ffmpeg, src)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if s.AudioCodec != "pcm_s16le" || s.Duration < 8*time.Second {
		t.Fatalf("unexpected probe result %+v", s)
	}

	out := filepath.Join(dir, "out.mp4")
	var last float64
	if err := Run(ctx, ffmpeg, BuildArgs(src, out, s, DefaultProfile), s.Duration, func(f float64) { last = f }); err != nil {
		if strings.Contains(err.Error(), "libx264") {
			t.Skipf("ffmpeg without libx264: %v", err)
		}
		t.Fatalf("Run: %v", err)
	}
	if last != 1 {
		t.Fatalf("final progress must be 1, got %v", last)
	}

	probe := func(args ...string) string {
		t.Helper()
		b, err := exec.Command("ffprobe", append([]string{"-v", "error"}, append(args, out)...)...).Output()
		if err != nil {
			t.Fatalf("ffprobe: %v", err)
		}
		return strings.TrimSpace(string(b))
	}
	v := probe("-select_streams", "v:0", "-show_entries", "stream=codec_name,pix_fmt,height,profile,level", "-of", "default=noprint_wrappers=1")
	for _, want := range []string{"codec_name=h264", "pix_fmt=yuv420p", "height=360", "profile=High", "level=40"} {
		if !strings.Contains(v, want) {
			t.Errorf("video stream: want %s in\n%s", want, v)
		}
	}
	if a := probe("-select_streams", "a:0", "-show_entries", "stream=codec_name", "-of", "default=noprint_wrappers=1:nokey=1"); a != "aac" {
		t.Errorf("audio codec = %q, want aac", a)
	}
	keys := probe("-select_streams", "v:0", "-skip_frame", "nokey", "-show_entries", "frame=pts_time", "-of", "csv=p=0")
	got := strings.Fields(keys)
	if len(got) != 3 || !strings.HasPrefix(got[1], "4.") || !strings.HasPrefix(got[2], "8.") {
		t.Errorf("keyframes at %v, want 0/4/8 s", got)
	}
}

// HEVC-Profil: libx265 Main@4.1 mit hvc1-Tag, geschlossenen GOPs und echten
// IDR-Frames an den erzwungenen Keyframes — jede Abweichung bricht entweder den
// Apple-Pfad (kein hvc1: nur Ton) oder das Segmentieren auf dem Server.
func TestBuildArgs_HEVC1080(t *testing.T) {
	p := Profile{Name: "h265-1080p", Codec: CodecHEVC, Height: 1080, CRF: 28, Preset: "fast", MaxrateKbps: 5000, BufsizeKbps: 10000}
	args := BuildArgs("in.mov", "out.mp4", Source{AudioCodec: "aac"}, p)
	for _, want := range [][2]string{
		{"-vf", `scale=-2:trunc(min(ih\,1080)/2)*2`}, {"-pix_fmt", "yuv420p"}, {"-c:v", "libx265"}, {"-profile:v", "main"},
		{"-tag:v", "hvc1"}, {"-preset", "fast"}, {"-crf", "28"}, {"-maxrate", "5000k"}, {"-bufsize", "10000k"},
		{"-forced-idr", "1"}, {"-force_key_frames", "expr:gte(t,n_forced*4)"}, {"-c:a", "copy"},
	} {
		if !hasPair(args, want[0], want[1]) {
			t.Errorf("missing %s %s in %v", want[0], want[1], args)
		}
	}
	params := args[idx(args, "-x265-params")+1]
	for _, want := range []string{"level-idc=4.1", "open-gop=0"} {
		if !strings.Contains(params, want) {
			t.Errorf("x265-params %q missing %s", params, want)
		}
	}
	if idx(args, "libx264") >= 0 || idx(args, "-level:v") >= 0 {
		t.Errorf("HEVC args must not carry H.264 options: %v", args)
	}
	if idx(args, "-pix_fmt") > idx(args, "-c:v") || args[len(args)-1] != "out.mp4" {
		t.Errorf("-pix_fmt must precede -c:v and output must be last: %v", args)
	}
}

func TestProfile_Validate(t *testing.T) {
	if err := DefaultProfile.Validate(); err != nil {
		t.Fatalf("default profile invalid: %v", err)
	}
	ok := Profile{Codec: CodecHEVC, Height: 1080, CRF: 28, Preset: "fast", MaxrateKbps: 5000, BufsizeKbps: 10000}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}
	for name, mut := range map[string]func(*Profile){
		"codec":   func(p *Profile) { p.Codec = "vp9" },
		"höhe":    func(p *Profile) { p.Height = 0 },
		"crf":     func(p *Profile) { p.CRF = 99 },
		"preset":  func(p *Profile) { p.Preset = "-i /etc/passwd" },
		"maxrate": func(p *Profile) { p.MaxrateKbps = 0 },
		"bufsize": func(p *Profile) { p.BufsizeKbps = -1 },
	} {
		p := ok
		mut(&p)
		if p.Validate() == nil {
			t.Errorf("%s: invalid profile accepted: %+v", name, p)
		}
	}
}

func TestProfile_LabelAndTag(t *testing.T) {
	if got := (Profile{Codec: CodecHEVC, Height: 1080}).Label(); got != "H.265, 1080p" {
		t.Errorf("Label = %q", got)
	}
	if got := DefaultProfile.Label(); got != "H.264, 720p" {
		t.Errorf("Label = %q", got)
	}
	if DefaultProfile.FileTag() != "720p" {
		t.Errorf("FileTag = %q", DefaultProfile.FileTag())
	}
}

// Integrationstest mit echtem ffmpeg (libx265): HEVC Main@4.1, yuv420p, hvc1,
// Keyframes bei 0/4/8 s als IDR. Ohne ffmpeg/ffprobe/libx265 übersprungen.
func TestEncode_HEVC_ResultMatchesTargetFormat(t *testing.T) {
	t.Parallel() // eigenes t.TempDir(), kein gemeinsamer Zustand; zwei ffmpeg-Läufe à ~1,8 s
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not in PATH")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not in PATH")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src.mkv")
	gen := exec.Command(ffmpeg, "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=640x360:rate=50:duration=9",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=9",
		"-c:v", "ffv1", "-pix_fmt", "yuv422p10le", "-c:a", "pcm_s16le", "-shortest", src)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("cannot generate source: %v: %s", err, out)
	}
	ctx := context.Background()
	s, err := Probe(ctx, ffmpeg, src)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	// 360p statt 1080p, damit der Test schnell bleibt; das Profil ist sonst echt.
	p := Profile{Name: "h265-1080p", Codec: CodecHEVC, Height: 360, CRF: 28, Preset: "ultrafast", MaxrateKbps: 5000, BufsizeKbps: 10000}
	out := filepath.Join(dir, "out.mp4")
	if err := Run(ctx, ffmpeg, BuildArgs(src, out, s, p), s.Duration, func(float64) {}); err != nil {
		if strings.Contains(err.Error(), "libx265") || strings.Contains(err.Error(), "Unknown encoder") {
			t.Skipf("ffmpeg without libx265: %v", err)
		}
		t.Fatalf("Run: %v", err)
	}
	probe := func(args ...string) string {
		t.Helper()
		b, err := exec.Command("ffprobe", append([]string{"-v", "error"}, append(args, out)...)...).Output()
		if err != nil {
			t.Fatalf("ffprobe: %v", err)
		}
		return strings.TrimSpace(string(b))
	}
	v := probe("-select_streams", "v:0", "-show_entries", "stream=codec_name,pix_fmt,height,profile,level,codec_tag_string", "-of", "default=noprint_wrappers=1")
	for _, want := range []string{"codec_name=hevc", "pix_fmt=yuv420p", "height=360", "profile=Main", "level=123", "codec_tag_string=hvc1"} {
		if !strings.Contains(v, want) {
			t.Errorf("video stream: want %s in\n%s", want, v)
		}
	}
	keys := strings.Fields(probe("-select_streams", "v:0", "-skip_frame", "nokey", "-show_entries", "frame=pts_time", "-of", "csv=p=0"))
	if len(keys) != 3 || !strings.HasPrefix(keys[1], "4.") || !strings.HasPrefix(keys[2], "8.") {
		t.Errorf("keyframes at %v, want 0/4/8 s", keys)
	}
}
