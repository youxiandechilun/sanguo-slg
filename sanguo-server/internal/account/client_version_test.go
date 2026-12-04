package account

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClientVersionCheckAndHotfixPatchDownload(t *testing.T) {
	s, _, _, _ := fixture(t)
	mux := http.NewServeMux()
	NewHandler(s).Register(mux, func(next http.HandlerFunc) http.HandlerFunc { return next })

	// 1. 低大版本触发强更（APK/桌面端整包更新）
	r1 := httptest.NewRequest(http.MethodPost, "/api/game/v1/client.version",
		strings.NewReader(`{"platform":"android","app_version":"3.5.0","res_version":"3.5.0.100"}`))
	w1 := httptest.NewRecorder()
	mux.ServeHTTP(w1, r1)
	var e1 struct {
		Code int                      `json:"code"`
		Data ClientVersionCheckResult `json:"data"`
	}
	if err := json.Unmarshal(w1.Body.Bytes(), &e1); err != nil || w1.Code != http.StatusOK || e1.Data.Status != "force_app_update" || !e1.Data.ForceUpdate {
		t.Fatalf("force update check = %d %s err=%v", w1.Code, w1.Body, err)
	}

	// 2. 同大版本低资源版本触发热更并下发补丁包清单
	r2 := httptest.NewRequest(http.MethodPost, "/api/game/v1/client.version",
		strings.NewReader(`{"platform":"windows","app_version":"3.7.0","res_version":"3.7.0.100"}`))
	w2 := httptest.NewRecorder()
	mux.ServeHTTP(w2, r2)
	var e2 struct {
		Code int                      `json:"code"`
		Data ClientVersionCheckResult `json:"data"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &e2); err != nil || w2.Code != http.StatusOK || e2.Data.Status != "hotfix_available" || len(e2.Data.Bundles) < 2 {
		t.Fatalf("hotfix check = %d %s err=%v", w2.Code, w2.Body, err)
	}

	// 3. 逐个下载补丁包并校验真实 SHA-256 哈希
	for _, b := range e2.Data.Bundles {
		pr := httptest.NewRequest(http.MethodGet, b.URL, nil)
		pw := httptest.NewRecorder()
		mux.ServeHTTP(pw, pr)
		if pw.Code != http.StatusOK {
			t.Fatalf("download patch %s = %d", b.URL, pw.Code)
		}
		sum := sha256.Sum256(pw.Body.Bytes())
		got := hex.EncodeToString(sum[:])
		if got != b.SHA256 {
			t.Fatalf("patch %s sha256 = %s; want %s", b.Name, got, b.SHA256)
		}
	}

	// 4. 更新到最新资源版本后再次检查应返回 up_to_date
	r3 := httptest.NewRequest(http.MethodPost, "/api/game/v1/client.version",
		strings.NewReader(`{"platform":"android","app_version":"3.7.0","res_version":"3.7.0.102"}`))
	w3 := httptest.NewRecorder()
	mux.ServeHTTP(w3, r3)
	var e3 struct {
		Data ClientVersionCheckResult `json:"data"`
	}
	if err := json.Unmarshal(w3.Body.Bytes(), &e3); err != nil || e3.Data.Status != "up_to_date" {
		t.Fatalf("up_to_date check = %d %s", w3.Code, w3.Body)
	}
}

func TestDiskPlatformHotfixManifestAndBinaryDownload(t *testing.T) {
	s, _, _, _ := fixture(t)
	tmp := t.TempDir()
	winDir := filepath.Join(tmp, "windows")
	if err := os.MkdirAll(winDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dllPayload := []byte("MOCK_HYBRIDCLR_HOTFIX_DLL_BYTES")
	sum := sha256.Sum256(dllPayload)
	dllSha := hex.EncodeToString(sum[:])
	if err := os.WriteFile(filepath.Join(winDir, "Sanguo.Hotfix.dll.bytes"), dllPayload, 0o644); err != nil {
		t.Fatal(err)
	}
	manifest, _ := json.Marshal(DiskHotfixManifest{
		Platform:     "windows",
		ResVersion:   "3.7.0.200",
		ReleaseNotes: []string{"热更新测试：更新主公与商城 UI"},
		Bundles: []HotfixBundle{
			{Name: "Sanguo.Hotfix.dll.bytes", Kind: "dll", SHA256: dllSha, SizeBytes: int64(len(dllPayload))},
		},
	})
	if err := os.WriteFile(filepath.Join(winDir, "manifest.json"), manifest, 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(s)
	h.versions.HotfixDir = tmp
	mux := http.NewServeMux()
	h.Register(mux, func(next http.HandlerFunc) http.HandlerFunc { return next })

	req := httptest.NewRequest(http.MethodPost, "/api/game/v1/client.version",
		strings.NewReader(`{"platform":"windows","app_version":"3.7.0","res_version":"3.7.0.100"}`))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var env struct {
		Data ClientVersionCheckResult `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || env.Data.Status != "hotfix_available" || env.Data.LatestResVersion != "3.7.0.200" || len(env.Data.Bundles) != 1 {
		t.Fatalf("disk hotfix check = %d %s err=%v", w.Code, w.Body, err)
	}
	dlReq := httptest.NewRequest(http.MethodGet, env.Data.Bundles[0].URL, nil)
	dlW := httptest.NewRecorder()
	mux.ServeHTTP(dlW, dlReq)
	if dlW.Code != http.StatusOK || dlW.Body.String() != string(dllPayload) {
		t.Fatalf("disk patch download = %d %q", dlW.Code, dlW.Body.String())
	}
}
