// Package encode baut und startet den ffmpeg-Aufruf, der eine Rohaufnahme in
// das Format bringt, das der TeamWERK-Server nur noch umpackt (Stream-Copy):
// 8-bit yuv420p, Keyframes alle 4 s, AAC — als H.264/720p oder H.265/1080p.
//
// Welches der beiden Formate encodiert wird, entscheidet der SERVER
// (VIDEO_ENCODE_PROFILE, GET /api/videos/encoding-profile): wo H.265 nicht
// abgespielt wird (ältere Chromecasts, Apple TV HD), schaltet er rein
// konfigurativ auf H.264 zurück, ohne neues Tool-Release. Der Worker prüft vor
// dem Remux Codec und Pixelformat (h264|hevc + yuv420p) — wer hier etwas
// daran ändert, muss die Prüfung dort (internal/videos/worker.go,
// probeInputFormat) mitziehen, sonst lehnt der Server jedes Video mit
// unsupported_input_format ab.
package encode

import (
	"fmt"
	"strconv"
)

// Codec-Namen im Encodier-Profil (wie ffprobe sie meldet).
const (
	CodecH264 = "h264"
	CodecHEVC = "hevc"
)

// Profile ist das vom Server vorgegebene Encodier-Profil. Der Server liefert
// die Zahlen (Auflösung, CRF, Bitrate, Preset); was ffmpeg dafür tun muss
// (Encoder, Profil, Level, Tags), steht hier, weil es vom Codec abhängt und
// zum Remux des Servers passen muss.
type Profile struct {
	Name        string `json:"profile"`
	Codec       string `json:"codec"`
	Height      int    `json:"height"`
	CRF         int    `json:"crf"`
	Preset      string `json:"preset"`
	MaxrateKbps int    `json:"maxrate_kbps"`
	BufsizeKbps int    `json:"bufsize_kbps"`
}

// DefaultProfile ist H.264/720p — das Format vor dem HEVC-Profil und überall
// abspielbar. Es gilt, wenn der Server das Profil nicht kennt (ältere Version).
var DefaultProfile = Profile{
	Name: "h264-720p", Codec: CodecH264, Height: 720,
	CRF: 26, Preset: "medium", MaxrateKbps: 2800, BufsizeKbps: 5600,
}

var presets = map[string]bool{
	"ultrafast": true, "superfast": true, "veryfast": true, "faster": true, "fast": true,
	"medium": true, "slow": true, "slower": true, "veryslow": true,
}

// Validate lehnt ein Profil ab, das ffmpeg nicht sinnvoll ausführen kann. Die
// Werte kommen vom Server und gehen als Argumente an ffmpeg (kein Shell-
// Aufruf, aber ein Tippfehler in der Server-Konfiguration soll als klare
// Meldung enden, nicht als ffmpeg-Abbruch nach Minuten).
func (p Profile) Validate() error {
	switch {
	case p.Codec != CodecH264 && p.Codec != CodecHEVC:
		return fmt.Errorf("unbekannter Codec %q", p.Codec)
	case p.Height < 144 || p.Height > 2160:
		return fmt.Errorf("unplausible Höhe %d", p.Height)
	case p.CRF < 0 || p.CRF > 51:
		return fmt.Errorf("CRF %d außerhalb 0–51", p.CRF)
	case !presets[p.Preset]:
		return fmt.Errorf("unbekanntes Preset %q", p.Preset)
	case p.MaxrateKbps <= 0 || p.BufsizeKbps <= 0:
		return fmt.Errorf("Bitrate/Puffer müssen positiv sein")
	}
	return nil
}

// Label ist die Anzeige im Tool, z. B. „H.265, 1080p“.
func (p Profile) Label() string {
	codec := "H.264"
	if p.Codec == CodecHEVC {
		codec = "H.265"
	}
	return fmt.Sprintf("%s, %dp", codec, p.Height)
}

// FileTag steht im Namen der Encodat-Datei, z. B. „1080p“.
func (p Profile) FileTag() string { return fmt.Sprintf("%dp", p.Height) }

const (
	// Profile und Level sind fest gepinnt statt dem libx264-Default überlassen:
	// der Default hängt vom Inhalt ab (Auflösung, Bildrate, Referenzframes), das
	// Ergebnis soll aber je Tool-Version für alle Quellen gleich sein.
	//
	// Level 4.0 statt des naheliegenden 3.1: 3.1 endet bei 720p mit 30 fps.
	// Hallenaufnahmen mit 50/60 fps lägen darüber, das signalisierte Level wäre
	// dann schlicht falsch. High@4.0 dekodieren Apple TV und alle iOS-Geräte.
	//
	// H.265: Main@4.1 reicht für 1080p bis 60 fps (Main-Tier, bis 20 Mbit/s) und
	// ist, was Apple TV 4K und Chromecast Ultra/Google TV dekodieren; der Server
	// leitet den CODECS-String (hvc1.1.6.L123.B0) aus genau diesem Level ab.
	H264Profile = "high"
	H264Level   = "4.0"

	// KeyframeInterval muss zur Server-Segmentlänge (`-hls_time 4`) passen:
	// beim Stream-Copy kann der Server nur an vorhandenen Keyframes schneiden.
	KeyframeInterval = 4
)

// BuildArgs baut die ffmpeg-Argumentliste für den Encode von in nach out (MP4)
// im Format p. Reine Funktion, damit Tests das exakte Layout prüfen können.
func BuildArgs(in, out string, src Source, p Profile) []string {
	args := []string{
		"-hide_banner", "-nostdin", "-y",
		"-v", "error",
		"-i", in,
		// Nur die erste Video- und (falls vorhanden) die erste Audiospur: Handys
		// und Action-Cams legen Daten-/Metadatenspuren bei, die den MP4-Muxer
		// scheitern lassen oder beim Server-Remux Ärger machen.
		"-map", "0:v:0", "-map", "0:a:0?",
		"-vf", scaleFilter(p.Height),
		// 8-bit erzwingen: moderne iPhones filmen 10-bit, libx264 würde daraus
		// yuv420p10 machen, das tvOS nicht dekodiert (Ton ohne Bild). Steht vor
		// -c:v, damit das Ausgabeformat vor der Codec-Wahl feststeht.
		"-pix_fmt", "yuv420p",
	}
	args = append(args, videoArgs(p)...)
	args = append(args,
		// Ohne erzwungene Keyframes wächst die GOP bei Sport-Content auf 16+ s;
		// der Server könnte dann nur dort schneiden → riesige Segmente,
		// Buffer-Underrun auf Mobilgeräten.
		"-force_key_frames", "expr:gte(t,n_forced*4)",
	)
	if src.AudioCodec == "aac" {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "128k")
	}
	return append(args,
		// Fortschritt als key=value-Zeilen auf stdout (siehe parseProgress).
		"-progress", "pipe:1", "-nostats",
		out,
	)
}

// videoArgs liefert die codecspezifischen Encoder-Argumente.
func videoArgs(p Profile) []string {
	rate := []string{
		"-crf", strconv.Itoa(p.CRF),
		"-maxrate", strconv.Itoa(p.MaxrateKbps) + "k",
		"-bufsize", strconv.Itoa(p.BufsizeKbps) + "k",
	}
	if p.Codec == CodecHEVC {
		return append([]string{
			"-c:v", "libx265",
			"-profile:v", "main",
			// hvc1 statt des ffmpeg-Defaults hev1: Apple-Geräte spielen sonst nur
			// den Ton. Der Server setzt den Tag beim Umpacken ebenfalls.
			"-tag:v", "hvc1",
			"-preset", p.Preset,
			// Level 4.1 fest (siehe oben); geschlossene GOPs, damit der Server
			// an jedem Keyframe schneiden kann, ohne dass ein Segment auf
			// Bilder des Vorgängers verweist. -forced-idr macht die per
			// -force_key_frames erzwungenen Bilder zu echten IDR-Frames —
			// sonst sind sie nur I-Frames, und HLS-Segmente beginnen nicht
			// an einem Zugriffspunkt.
			"-x265-params", "level-idc=4.1:open-gop=0:log-level=error",
			"-forced-idr", "1",
		}, rate...)
	}
	return append([]string{
		"-c:v", "libx264",
		"-profile:v", H264Profile,
		"-level:v", H264Level,
		"-preset", p.Preset,
	}, rate...)
}

// scaleFilter skaliert auf höchstens height Zeilen: kleineres Ausgangsmaterial
// bleibt, wie es ist (Hochrechnen kostet Platz und bringt kein Bild). ih ist die
// Höhe nach ffmpegs automatischer Drehung, also auch bei Hochkant-Handyvideos
// die angezeigte. Auf eine gerade Zeilenzahl gerundet (yuv420p verlangt gerade
// Maße); das Komma im min() ist für den Filtergraph escaped.
func scaleFilter(height int) string {
	return fmt.Sprintf(`scale=-2:trunc(min(ih\,%d)/2)*2`, height)
}
