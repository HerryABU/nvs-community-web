package autoupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"5.1.2", "5.1.1", 1},
		{"v5.1.2", "5.1.2", 0},
		{"5.2.0", "5.1.99", 1},
		{"5.1.2", "5.1.10", -1},
		{"5.2.0-rc1", "5.2.0", -1},
		{"5.2.0", "5.2.0-rc1", 1},
		{"5.1.2", "5.1.2", 0},
	}
	for _, tc := range cases {
		if got := CompareVersion(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersion(%q,%q)=%d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestConfigNormalize(t *testing.T) {
	c, err := (Config{}).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if c.Repo != DefaultRepo || c.APIBase != DefaultAPIBase || c.CheckIntervalHours != 6 {
		t.Fatalf("默认配置异常: %+v", c)
	}
	if _, err := (Config{Repo: "evil.com/x"}).Normalize(); err == nil {
		t.Fatal("应拒绝非 owner/repo 仓库")
	}
	if _, err := (Config{APIBase: "http://api.github.com"}).Normalize(); err == nil {
		t.Fatal("应拒绝非本机 http API 地址")
	}
	if c, err := (Config{APIBase: "http://127.0.0.1:8080", CheckIntervalHours: 999}).Normalize(); err != nil || c.CheckIntervalHours != 168 {
		t.Fatalf("本地镜像或间隔上限异常: %+v %v", c, err)
	}
}

func TestSelectAssetAndChecksum(t *testing.T) {
	rel := &Release{Assets: []Asset{
		{Name: "SHA256SUMS"},
		{Name: "nvs-server_5.1.2_" + AssetSuffix() + ArchiveExt(), BrowserDownloadURL: "https://example.com/a"},
		{Name: "nvs-server_5.1.2_other-os.zip", BrowserDownloadURL: "https://example.com/b"},
	}}
	a, err := SelectAsset(rel)
	if err != nil || a.Name != "nvs-server_5.1.2_"+AssetSuffix()+ArchiveExt() {
		t.Fatalf("SelectAsset 失败: %+v %v", a, err)
	}
	sums := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  " + a.Name + "\n"
	got, err := parseChecksum(sums, a.Name)
	if err != nil || got != strings.Repeat("a", 64) {
		t.Fatalf("parseChecksum 失败: %q %v", got, err)
	}
	if _, err := parseChecksum(sums, "missing.zip"); err == nil {
		t.Fatal("应拒绝缺失校验值")
	}
}

func TestExtractBinaryZipAndRejectTraversal(t *testing.T) {
	dir := t.TempDir()

	// 正常 zip：只含 nvs-server / nvs-server.exe
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create(BinaryName())
	_, _ = w.Write([]byte("fake-binary-content"))
	_ = zw.Close()
	archive := filepath.Join(dir, "nvs-server_9.9.9_"+AssetSuffix()+ArchiveExt())
	if err := os.WriteFile(archive, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	// 直接用 extractZipBinary 验证核心提取逻辑
	dest := filepath.Join(dir, "out.bin")
	found, err := extractZipBinary(archive, dest)
	if err != nil || !found {
		t.Fatalf("提取失败: %v found=%v", err, found)
	}
	b, _ := os.ReadFile(dest)
	if string(b) != "fake-binary-content" {
		t.Fatalf("内容不符: %q", b)
	}
	// 恶意 zip：路径穿越
	var evil bytes.Buffer
	ew := zip.NewWriter(&evil)
	w2, _ := ew.Create("../nvs-server.exe")
	_, _ = w2.Write([]byte("evil"))
	_ = ew.Close()
	evilPath := filepath.Join(dir, "evil.zip")
	_ = os.WriteFile(evilPath, evil.Bytes(), 0644)
	if found, err := extractZipBinary(evilPath, filepath.Join(dir, "evil.out")); found || err != nil {
		t.Fatalf("路径穿越应被忽略，found=%v err=%v", found, err)
	}
	// 恶意 tar.gz：符号链接
	var tbuf bytes.Buffer
	gw := gzip.NewWriter(&tbuf)
	tw := tar.NewWriter(gw)
	_ = tw.WriteHeader(&tar.Header{Name: BinaryName(), Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	_ = tw.Close()
	_ = gw.Close()
	tarPath := filepath.Join(dir, "evil.tar.gz")
	_ = os.WriteFile(tarPath, tbuf.Bytes(), 0644)
	if _, err := extractTarGzBinary(tarPath, filepath.Join(dir, "evil.tar.out")); err == nil {
		t.Fatal("应拒绝符号链接")
	}
}

func TestRenderScriptSafe(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "nvs-server"+map[bool]string{true: ".exe"}[runtime.GOOS == "windows"])
	src := exe + ".new"
	bak := exe + ".bak"
	s, err := renderScript(exe, src, bak, 12345)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, "12345") || !strings.Contains(s, exe) {
		t.Fatalf("脚本内容异常: %s", s)
	}
	if _, err := renderScript(exe+`"; calc`, src, bak, 1); err == nil {
		t.Fatal("应拒绝含引号的路径")
	}
}

func TestFetchDownloadVerifyExtract(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NVS_AUTO_UPDATE_DIR", dir)

	// 构造一个合法的平台压缩包，仅含一个二进制（按当前平台选择 zip / tar.gz）
	content := []byte("new-version-binary")
	var payload []byte
	if ArchiveExt() == ".zip" {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create(BinaryName())
		_, _ = w.Write(content)
		_ = zw.Close()
		payload = buf.Bytes()
	} else {
		var buf bytes.Buffer
		gw := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gw)
		_ = tw.WriteHeader(&tar.Header{Name: BinaryName(), Mode: 0755, Size: int64(len(content)), Typeflag: tar.TypeReg})
		_, _ = tw.Write(content)
		_ = tw.Close()
		_ = gw.Close()
		payload = buf.Bytes()
	}
	sum := sha256.Sum256(payload)
	assetName := "nvs-server_9.9.9_" + AssetSuffix() + ArchiveExt()
	sums := hex.EncodeToString(sum[:]) + "  " + assetName + "\n"

	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/HerryABU/nvs-community-web/releases/latest":
			rel := Release{
				TagName: "v9.9.9",
				HTMLURL: "https://github.com/HerryABU/nvs-community-web/releases/tag/v9.9.9",
				Assets: []Asset{
					{Name: assetName, Size: int64(len(payload)), BrowserDownloadURL: srv.URL + "/asset"},
					{Name: "SHA256SUMS", BrowserDownloadURL: srv.URL + "/sums"},
				},
			}
			_ = json.NewEncoder(w).Encode(rel)
		case "/asset":
			_, _ = w.Write(payload)
		case "/sums":
			_, _ = w.Write([]byte(sums))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	testTransport = srv.Client().Transport
	defer func() { testTransport = nil }()

	cfg := Config{Enabled: true, Repo: "HerryABU/nvs-community-web", APIBase: srv.URL, CheckIntervalHours: 6}
	rel, err := FetchLatest(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := SelectAsset(rel)
	if err != nil {
		t.Fatal(err)
	}
	archive, gotSum, err := Download(context.Background(), rel, asset)
	if err != nil {
		t.Fatal(err)
	}
	if gotSum != hex.EncodeToString(sum[:]) {
		t.Fatal("SHA256 不匹配")
	}
	bin, err := ExtractBinary(archive, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(bin)
	if string(b) != "new-version-binary" {
		t.Fatalf("提取内容错误: %q", b)
	}
	if got := PendingBinary("9.9.9"); got != bin {
		t.Fatalf("PendingBinary 错误: %s != %s", got, bin)
	}

	// 篡改 SHA256SUMS 后必须拒绝下载
	sums = fmt.Sprintf("%064x  %s\n", 0, assetName)
	_ = os.Remove(filepath.Join(dir, "downloads", assetName))
	if _, _, err := Download(context.Background(), rel, asset); err == nil {
		t.Fatal("SHA256 不匹配时应拒绝")
	}
}
