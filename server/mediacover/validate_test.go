package mediacover

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, data []byte) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "input.bin")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDetectContainer(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		kind mediaKind
		ok   bool
	}{
		{"mp4", []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), kindVideo, true},
		{"mov", []byte("\x00\x00\x00\x14ftypqt  \x00\x00\x00\x00qt  "), kindVideo, true},
		{"m4a", []byte("\x00\x00\x00\x18ftypM4A \x00\x00\x00\x00M4A mp42"), kindAudio, true},
		{"webm", []byte("\x1a\x45\xdf\xa3\x9f\x42\x86\x81\x01\x42\xf7\x81\x01"), kindVideo, true},
		{"avi", []byte("RIFF\x20\x00\x00\x00AVI LIST\x00\x00\x00\x00"), kindVideo, true},
		{"wav", []byte("RIFF\x20\x00\x00\x00WAVEfmt \x00\x00\x00\x00"), kindAudio, true},
		{"mp3", []byte("ID3\x03\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"), kindAudio, true},
		{"flac", []byte("fLaC\x00\x00\x00\x22\x00\x00\x00\x00\x00\x00"), kindAudio, true},
		{"fake-exe", []byte("MZ\x90\x00\x03\x00\x00\x00"), "", false},
		{"plain-text", []byte("hello world, not media at all"), "", false},
	}
	for _, c := range cases {
		got, ok := detectContainer(c.data)
		if ok != c.ok || (ok && got != c.kind) {
			t.Errorf("%s: got (%s,%v), want (%s,%v)", c.name, got, ok, c.kind, c.ok)
		}
	}
}

func TestValidateMediaForFrameRejectsNonVideo(t *testing.T) {
	// 音频容器不能当视频抽帧
	p := writeTemp(t, []byte("\x00\x00\x00\x18ftypM4A \x00\x00\x00\x00M4A mp42"))
	if _, err := ValidateMediaForFrame(p); err != ErrBadFormat && err == nil {
		t.Fatal("纯音频容器应被视频抽帧拒绝")
	}
	// 完全不是媒体
	p2 := writeTemp(t, []byte("MZ\x90\x00 this is an exe renamed to .mp4"))
	if _, err := ValidateMediaForFrame(p2); err == nil {
		t.Fatal("伪装的可执行文件应被拒绝")
	}
}

func TestValidateMediaForMarkAcceptsAudio(t *testing.T) {
	p := writeTemp(t, []byte("ID3\x03\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"))
	k, err := ValidateMediaForMark(p)
	if err != nil || k != kindAudio {
		t.Fatalf("AIGC 标识应接受音频，得到 %s %v", k, err)
	}
}

func TestHardenedArgs(t *testing.T) {
	args := hardenedArgs()
	joined := " " + strings.Join(args, " ") + " "
	for _, need := range []string{"-nostdin", "-threads 1", "-filter_threads 1", "-probesize", "-max_alloc"} {
		if !strings.Contains(joined, need) {
			t.Errorf("缺少加固参数 %s", need)
		}
	}
}
