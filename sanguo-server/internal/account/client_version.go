package account

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

// HotfixBundle describes one incremental hot-update asset/config/dll patch file.
type HotfixBundle struct {
	Name      string `json:"name"`
	Kind      string `json:"kind,omitempty"` // dll | aot | bundle | config
	URL       string `json:"url"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
}

// DiskHotfixManifest is written by Unity SanguoHotfixBuilder into hotfix/{platform}/manifest.json.
type DiskHotfixManifest struct {
	Platform     string         `json:"platform"`
	ResVersion   string         `json:"res_version"`
	MinAppVer    string         `json:"min_app_version,omitempty"`
	ReleaseNotes []string       `json:"release_notes,omitempty"`
	Bundles      []HotfixBundle `json:"bundles"`
}

// ClientVersionCheckResult is returned by POST /api/game/v1/client.version.
type ClientVersionCheckResult struct {
	Platform         string         `json:"platform"`
	Status           string         `json:"status"` // up_to_date | hotfix_available | force_app_update
	CurrentAppVer    string         `json:"current_app_version"`
	CurrentResVer    string         `json:"current_res_version"`
	MinAppVersion    string         `json:"min_app_version"`
	LatestAppVersion string         `json:"latest_app_version"`
	LatestResVersion string         `json:"latest_res_version"`
	ForceUpdate      bool           `json:"force_update"`
	PackageURL       string         `json:"package_url,omitempty"`
	TotalBytes       int64          `json:"total_bytes"`
	Bundles          []HotfixBundle `json:"bundles"`
	ReleaseNotes     []string       `json:"release_notes"`
}

type hotfixPatchFile struct {
	Name    string
	Content []byte
	SHA256  string
}

// VersionCatalog serves version metadata and downloadable hotfix patch payloads for Android / Windows / iOS.
type VersionCatalog struct {
	MinAppVersion    string
	LatestAppVersion string
	LatestResVersion string
	HotfixDir        string
	PackageURLs      map[string]string
	ReleaseNotes     []string
	Patches          map[string]hotfixPatchFile
	PatchOrder       []string
}

func NewDefaultVersionCatalog() *VersionCatalog {
	hotfixDir := strings.TrimSpace(os.Getenv("SANGUO_HOTFIX_DIR"))
	if hotfixDir == "" {
		hotfixDir = "hotfix"
	}
	c := &VersionCatalog{
		MinAppVersion:    "3.7.0",
		LatestAppVersion: "3.7.0",
		LatestResVersion: "3.7.0.102",
		HotfixDir:        hotfixDir,
		PackageURLs: map[string]string{
			"android": "https://cdn.sanguo-slg.example/releases/SanguoBaye-v3.7.0.apk",
			"windows": "https://cdn.sanguo-slg.example/releases/SanguoBaye-v3.7.0-win64.zip",
			"ios":     "https://apps.apple.com/app/sanguo-baye",
		},
		ReleaseNotes: []string{
			"1. [热更] 同步武将 36 阶外观演进配置与自由锦囊跨将换装补丁；",
			"2. [热更] 优化登录页赤壁烽火实时渲染与多端（Android/桌面端）自适配体验；",
			"3. 增量补丁自动 SHA-256 校验，无需重新下载完整安装包。",
		},
		Patches: make(map[string]hotfixPatchFile),
	}

	p1, _ := json.Marshal(map[string]any{
		"patch":        "configs_patch_101",
		"res_version":  "3.7.0.101",
		"innate_stage": 36,
		"sub_levels":   10,
	})
	p2, _ := json.Marshal(map[string]any{
		"patch":         "ui_theme_patch_102",
		"res_version":   "3.7.0.102",
		"title_bright":  true,
		"desktop_ready": true,
	})
	c.addPatch("configs_patch_101.json", p1)
	c.addPatch("ui_theme_patch_102.json", p2)
	return c
}

func (c *VersionCatalog) addPatch(name string, content []byte) {
	sum := sha256.Sum256(content)
	c.Patches[name] = hotfixPatchFile{
		Name:    name,
		Content: append([]byte(nil), content...),
		SHA256:  hex.EncodeToString(sum[:]),
	}
	c.PatchOrder = append(c.PatchOrder, name)
}

func (c *VersionCatalog) Check(platform, appVer, resVer string) ClientVersionCheckResult {
	plat := strings.ToLower(strings.TrimSpace(platform))
	if plat == "" {
		plat = "android"
	}
	if appVer == "" {
		appVer = c.LatestAppVersion
	}
	if resVer == "" {
		resVer = c.LatestAppVersion + ".100"
	}

	res := ClientVersionCheckResult{
		Platform:         plat,
		CurrentAppVer:    appVer,
		CurrentResVer:    resVer,
		MinAppVersion:    c.MinAppVersion,
		LatestAppVersion: c.LatestAppVersion,
		LatestResVersion: c.LatestResVersion,
		PackageURL:       c.PackageURLs[plat],
		ReleaseNotes:     append([]string(nil), c.ReleaseNotes...),
		Bundles:          make([]HotfixBundle, 0),
	}

	// 优先实时读取磁盘 hotfix/{platform}/manifest.json（无需重启服务端即可热发 HybridCLR DLL + AssetBundle）
	if disk, ok := c.loadDiskManifest(plat); ok {
		minApp := c.MinAppVersion
		if strings.TrimSpace(disk.MinAppVer) != "" {
			minApp = strings.TrimSpace(disk.MinAppVer)
		}
		res.MinAppVersion = minApp
		if strings.TrimSpace(disk.ResVersion) != "" {
			res.LatestResVersion = strings.TrimSpace(disk.ResVersion)
		}
		if len(disk.ReleaseNotes) > 0 {
			res.ReleaseNotes = append([]string(nil), disk.ReleaseNotes...)
		}
		if compareSemver(appVer, minApp) < 0 {
			res.Status = "force_app_update"
			res.ForceUpdate = true
			return res
		}
		if compareSemver(resVer, res.LatestResVersion) < 0 {
			res.Status = "hotfix_available"
			for _, b := range disk.Bundles {
				if !isSafePatchSegment(b.Name) {
					continue
				}
				u := b.URL
				if strings.TrimSpace(u) == "" {
					u = "/api/game/v1/client.patch/" + plat + "/" + b.Name
				}
				res.TotalBytes += b.SizeBytes
				res.Bundles = append(res.Bundles, HotfixBundle{
					Name:      b.Name,
					Kind:      b.Kind,
					URL:       u,
					SHA256:    b.SHA256,
					SizeBytes: b.SizeBytes,
				})
			}
			return res
		}
		res.Status = "up_to_date"
		return res
	}

	if compareSemver(appVer, c.MinAppVersion) < 0 {
		res.Status = "force_app_update"
		res.ForceUpdate = true
		return res
	}
	if compareSemver(resVer, c.LatestResVersion) < 0 {
		res.Status = "hotfix_available"
		for _, name := range c.PatchOrder {
			pf := c.Patches[name]
			sz := int64(len(pf.Content))
			res.TotalBytes += sz
			res.Bundles = append(res.Bundles, HotfixBundle{
				Name:      pf.Name,
				URL:       "/api/game/v1/client.patch/" + pf.Name,
				SHA256:    pf.SHA256,
				SizeBytes: sz,
			})
		}
		return res
	}

	res.Status = "up_to_date"
	return res
}

func compareSemver(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(strings.TrimSpace(a), "v"), ".")
	pb := strings.Split(strings.TrimPrefix(strings.TrimSpace(b), "v"), ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

func (h *Handler) checkClientVersion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Platform   string `json:"platform"`
		AppVersion string `json:"app_version"`
		ResVersion string `json:"res_version"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	cat := h.versions
	if cat == nil {
		cat = NewDefaultVersionCatalog()
	}
	response.OK(w, cat.Check(req.Platform, req.AppVersion, req.ResVersion))
}

func (c *VersionCatalog) loadDiskManifest(plat string) (DiskHotfixManifest, bool) {
	if strings.TrimSpace(c.HotfixDir) == "" || !isSafePatchSegment(plat) {
		return DiskHotfixManifest{}, false
	}
	p := filepath.Join(c.HotfixDir, plat, "manifest.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return DiskHotfixManifest{}, false
	}
	var m DiskHotfixManifest
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Bundles) == 0 {
		return DiskHotfixManifest{}, false
	}
	return m, true
}

func isSafePatchSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, `/\`) || strings.Contains(seg, "..") {
		return false
	}
	return true
}

func (h *Handler) downloadClientPatch(w http.ResponseWriter, r *http.Request) {
	cat := h.versions
	if cat == nil {
		cat = NewDefaultVersionCatalog()
	}
	rel := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/game/v1/client.patch/"), "/")
	if rel == "" || strings.Contains(rel, "..") {
		response.Fail(w, http.StatusBadRequest, 1101, "无效的补丁文件名")
		return
	}

	// 支持 /api/game/v1/client.patch/{platform}/{filename} 从磁盘热更目录读取真实 DLL / AssetBundle
	if parts := strings.Split(rel, "/"); len(parts) == 2 {
		plat, file := strings.ToLower(parts[0]), parts[1]
		if !isSafePatchSegment(plat) || !isSafePatchSegment(file) {
			response.Fail(w, http.StatusBadRequest, 1101, "无效的补丁路径")
			return
		}
		if strings.TrimSpace(cat.HotfixDir) != "" {
			diskPath := filepath.Join(cat.HotfixDir, plat, file)
			if data, err := os.ReadFile(diskPath); err == nil {
				sum := sha256.Sum256(data)
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("X-Patch-SHA256", hex.EncodeToString(sum[:]))
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(data)
				return
			}
		}
		response.Fail(w, http.StatusNotFound, 1104, "热更补丁不存在")
		return
	}

	name := path.Base(rel)
	if !isSafePatchSegment(name) {
		response.Fail(w, http.StatusBadRequest, 1101, "无效的补丁文件名")
		return
	}
	pf, ok := cat.Patches[name]
	if !ok {
		response.Fail(w, http.StatusNotFound, 1104, "热更补丁不存在")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Patch-SHA256", pf.SHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pf.Content)
}
