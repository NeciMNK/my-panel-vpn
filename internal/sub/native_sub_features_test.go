package sub

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

const exportTestProfile = `{"Name":"RU","GlobalProxy":"false","BlockSites":["geosite:category-ads-all"],` +
	`"DirectSites":["domain:ru"," "],"DirectIp":["geoip:ru"],"ProxySites":["domain:youtube.com"],"ProxyIp":["91.108.4.0/22"]}`

func happDeeplink(profile string) string {
	return happRoutingAddPrefix + base64.StdEncoding.EncodeToString([]byte(profile))
}

// guide-gen.py produced these by hand from the Happ profile; the panel must emit
// the same rule order (block, direct, proxy, final) and honour GlobalProxy.
func TestRoutingExportsFromHappProfile(t *testing.T) {
	exports, ok := routingExportsFor(happDeeplink(exportTestProfile))
	if !ok {
		t.Fatal("exports missing for a populated profile")
	}
	var ng []map[string]any
	if err := json.Unmarshal([]byte(exports.V2rayNGRules), &ng); err != nil {
		t.Fatalf("v2rayNG rules are not JSON: %v", err)
	}
	type row struct{ remarks, tag, key, first string }
	want := []row{
		{"Block domains", "block", "domain", "geosite:category-ads-all"},
		{"Direct domains", "direct", "domain", "domain:ru"},
		{"Direct IP", "direct", "ip", "geoip:ru"},
		{"Proxy domains", "proxy", "domain", "domain:youtube.com"},
		{"Proxy IP", "proxy", "ip", "91.108.4.0/22"},
	}
	if len(ng) != len(want)+1 {
		t.Fatalf("v2rayNG rules = %d, want %d: %s", len(ng), len(want)+1, exports.V2rayNGRules)
	}
	for i, w := range want {
		list, _ := ng[i][w.key].([]any)
		if ng[i]["remarks"] != w.remarks || ng[i]["outboundTag"] != w.tag || len(list) != 1 || list[0] != w.first || ng[i]["enabled"] != true {
			t.Fatalf("rule %d = %v, want %+v", i, ng[i], w)
		}
	}
	if final := ng[len(ng)-1]; final["outboundTag"] != "direct" || final["port"] != "0-65535" {
		t.Fatalf("final rule = %v, want direct on 0-65535", final)
	}

	raw, err := base64.StdEncoding.DecodeString(exports.V2RayTunProfile)
	if err != nil {
		t.Fatalf("v2RayTun profile is not base64: %v", err)
	}
	var tun struct {
		DomainStrategy string           `json:"domainStrategy"`
		DomainMatcher  string           `json:"domainMatcher"`
		ID             string           `json:"id"`
		Balancers      []any            `json:"balancers"`
		Rules          []map[string]any `json:"rules"`
	}
	if err := json.Unmarshal(raw, &tun); err != nil {
		t.Fatalf("v2RayTun profile JSON: %v", err)
	}
	if tun.DomainStrategy != "IPIfNonMatch" || tun.DomainMatcher != "hybrid" || tun.ID == "" || tun.Balancers == nil || len(tun.Rules) != len(want)+1 {
		t.Fatalf("v2RayTun profile = %s", raw)
	}
	if r := tun.Rules[2]; r["__name__"] != "Direct IP" || r["type"] != "field" || r["outboundTag"] != "direct" || r["id"] == "" {
		t.Fatalf("v2RayTun rule 2 = %v", r)
	}
	again, _ := routingExportsFor(happDeeplink(exportTestProfile))
	if again != exports {
		t.Fatal("exports are not deterministic across calls")
	}

	t.Run("global proxy ends on proxy", func(t *testing.T) {
		exports, _ := routingExportsFor(`{"GlobalProxy":"true","DirectSites":["domain:ru"]}`)
		if !strings.Contains(exports.V2rayNGRules, `"outboundTag": "proxy",`+"\n    \"port\": \"0-65535\"") {
			t.Fatalf("final rule should be proxy:\n%s", exports.V2rayNGRules)
		}
	})
	t.Run("empty profile has no exports", func(t *testing.T) {
		if _, ok := routingExportsFor(`{"Name":"empty","GlobalProxy":"true"}`); ok {
			t.Fatal("an empty profile must not offer a catch-all-only export")
		}
	})
}

func TestIncyRoutingFromHapp(t *testing.T) {
	payload := base64.StdEncoding.EncodeToString([]byte(exportTestProfile))
	for _, tc := range []struct {
		name, source, want string
	}{
		{"add deeplink keeps its payload", happRoutingAddPrefix + payload, incyRoutingOnAddPrefix + payload},
		{"onadd deeplink keeps its payload", happRoutingOnAddPrefix + payload, incyRoutingOnAddPrefix + payload},
		{"inline JSON is compacted and wrapped", "{ \"Name\": \"x\" }", incyRoutingOnAddPrefix + base64.StdEncoding.EncodeToString([]byte(`{"Name":"x"}`))},
		{"garbage yields nothing", "happ://routing/add/!!!", ""},
		{"off yields nothing", "happ://routing/off", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := incyRoutingFromHapp(tc.source); got != tc.want {
				t.Fatalf("incyRoutingFromHapp = %q, want %q", got, tc.want)
			}
		})
	}
}

func longPackageList(n int) []string {
	list := make([]string, n)
	for i := range list {
		list[i] = "com.example.app" + strings.Repeat("x", i%7) + string(rune('a'+i%26))
	}
	return list
}

func TestIncyPerAppListCompressesLongLists(t *testing.T) {
	short := "com.a,com.b"
	if got := incyCompressedList(short); got != short {
		t.Fatalf("short list = %q, want it unchanged", got)
	}
	csv := strings.Join(longPackageList(224), ",")
	got := incyCompressedList(csv)
	packed, ok := strings.CutPrefix(got, "base64:gzip:")
	if !ok || len(got) >= len(csv) {
		t.Fatalf("224-app list not compressed: %d -> %d bytes", len(csv), len(got))
	}
	zipped, err := base64.StdEncoding.DecodeString(packed)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(zipped))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(zr)
	if string(plain) != csv {
		t.Fatal("gzip payload does not round-trip to the CSV list")
	}
}

func TestApplySharedPerAppList(t *testing.T) {
	happ, incy := HappConfig{}, IncyConfig{PerAppProxyList: "own.incy"}
	applySharedPerAppList("shared.a\nshared.b", &happ, &incy)
	if happ.PerAppList != "shared.a\nshared.b" || incy.PerAppProxyList != "own.incy" {
		t.Fatalf("happ=%q incy=%q: blank list takes shared, own list wins", happ.PerAppList, incy.PerAppProxyList)
	}
}

func serveSub(t *testing.T, router *gin.Engine, target, userAgent string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("User-Agent", userAgent)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	return resp
}

func nativeSubRouter(options ...SUBControllerOption) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	NewSUBController(router.Group("/"), append([]SUBControllerOption{WithSUBEncryption(false)}, options...)...)
	return router
}

// A 224-app list made Happ's headers ~7 KB, which needed proxy_buffer_size 16k;
// the body line carries it instead and the header only stays for short lists.
func TestHappPerAppListRidesTheBody(t *testing.T) {
	seedSubDB(t)
	seedSubInbound(t, "s1", "perapp", 4481, 1, `{"network":"tcp","security":"none"}`)
	long := strings.Join(longPackageList(224), "\n")

	for _, tc := range []struct {
		name       string
		list       string
		wantHeader bool
	}{
		{"long list leaves the header", long, false},
		{"short list keeps the header", "com.a\ncom.b", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := nativeSubRouter(WithSUBHappConfig(HappConfig{AutoDetect: true, PerAppMode: "include", PerAppList: tc.list}))
			resp := serveSub(t, router, "http://sub.example.com/sub/s1", "Happ/3.0")
			body := resp.Body.String()
			wantLines := "#per-app-proxy-mode: on\n#per-app-proxy-list: " + joinPackageList(tc.list) + "\n"
			if !strings.HasPrefix(body, wantLines) || !strings.Contains(body, "vless://") {
				t.Fatalf("body does not start with the per-app lines:\n%.300s", body)
			}
			if got := resp.Header().Get("Per-App-Proxy-List") != ""; got != tc.wantHeader {
				t.Fatalf("Per-App-Proxy-List header present=%v, want %v", got, tc.wantHeader)
			}
			if got := resp.Header().Get("Per-App-Proxy-Mode") == "on"; got != tc.wantHeader {
				t.Fatalf("Per-App-Proxy-Mode header present=%v, want %v", got, tc.wantHeader)
			}
		})
	}

	t.Run("other clients never see the lines", func(t *testing.T) {
		router := nativeSubRouter(WithSUBHappConfig(HappConfig{AutoDetect: true, PerAppMode: "include", PerAppList: "com.a"}))
		if body := serveSub(t, router, "http://sub.example.com/sub/s1", "v2rayNG/1.9").Body.String(); strings.Contains(body, "#per-app") {
			t.Fatalf("non-Happ body carries Happ lines:\n%s", body)
		}
	})
}

func TestIncyPerAppListURL(t *testing.T) {
	seedSubDB(t)
	seedSubInbound(t, "s1", "incyurl", 4482, 1, `{"network":"tcp","security":"none"}`)
	router := nativeSubRouter(
		WithSUBIncyConfig(IncyConfig{AutoDetect: true, PerAppProxyList: "com.a, com.b\ncom.c"}),
		WithSUBPerAppListURL(true),
	)

	resp := serveSub(t, router, "http://sub.example.com/sub/s1", "INCY/3.9.9/android")
	if got, want := resp.Header().Get("Per-App-Proxy-List"), "http://sub.example.com/sub/s1/per-app.txt"; got != want {
		t.Fatalf("Per-App-Proxy-List = %q, want %q", got, want)
	}
	list := serveSub(t, router, "http://sub.example.com/sub/s1/per-app.txt", "INCY/3.9.9/android")
	if list.Code != http.StatusOK || list.Body.String() != "com.a\ncom.b\ncom.c\n" {
		t.Fatalf("per-app.txt = %d %q", list.Code, list.Body.String())
	}
	if unknown := serveSub(t, router, "http://sub.example.com/sub/nope/per-app.txt", "INCY/3.9.9"); unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown subscription per-app.txt = %d, want 404", unknown.Code)
	}
}

func TestIncyRoutingFromHappReachesIncyBody(t *testing.T) {
	seedSubDB(t)
	seedSubInbound(t, "s1", "incyhapp", 4483, 1, `{"network":"tcp","security":"none"}`)
	payload := base64.StdEncoding.EncodeToString([]byte(exportTestProfile))
	router := nativeSubRouter(
		WithSUBRoutingRules(happRoutingAddPrefix+payload),
		WithSUBIncyEnableRouting(true),
		WithSUBIncyRoutingFromHapp(true),
	)
	body := serveSub(t, router, "http://sub.example.com/sub/s1", "INCY/3.9.9/ios").Body.String()
	if !strings.Contains(body, "\n"+incyRoutingOnAddPrefix+payload+"\n") {
		t.Fatalf("INCY body lacks the Happ profile as an INCY deeplink:\n%s", body)
	}
	if happBody := serveSub(t, router, "http://sub.example.com/sub/s1", "Happ/3.0").Body.String(); strings.Contains(happBody, "incy://") {
		t.Fatal("the INCY line leaked into a Happ body")
	}
}

func TestSubInfoCarriesGuideAndRoutingExports(t *testing.T) {
	seedSubDB(t)
	seedSubInbound(t, "s1", "guide", 4484, 1, `{"network":"tcp","security":"none"}`)
	guide := "## Android\n\n```\nhttps://example.com\n```"
	for _, tc := range []struct {
		name        string
		routing     bool
		wantExports bool
	}{
		{"routing on exposes exports", true, true},
		{"routing off hides exports", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := nativeSubRouter(
				WithSUBGuide(guide),
				WithSUBEnableRouting(tc.routing),
				WithSUBRoutingRules(happDeeplink(exportTestProfile)),
			)
			resp := serveSub(t, router, "http://sub.example.com/sub/s1?format=info", "Mozilla/5.0")
			var info struct {
				Guide          string          `json:"guide"`
				RoutingExports *RoutingExports `json:"routingExports"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &info); err != nil {
				t.Fatalf("info JSON: %v; %s", err, resp.Body.String())
			}
			if info.Guide != guide {
				t.Fatalf("guide = %q", info.Guide)
			}
			if got := info.RoutingExports != nil && info.RoutingExports.V2rayNGRules != ""; got != tc.wantExports {
				t.Fatalf("exports present=%v, want %v", got, tc.wantExports)
			}
		})
	}
}

func headerBytes(h http.Header) int {
	total := 0
	for name, values := range h {
		for _, v := range values {
			total += len(name) + len(v) + 4
		}
	}
	return total
}

// Stand bug on #116: Happ served JSON (entryless auto-select, #113) never reached
// the body-line code, so a 224-app list kept headers at 6.4 KB and nginx 502'd.
func TestHappJsonResponseDropsOversizedPerAppHeaders(t *testing.T) {
	seedSubDB(t)
	seedSubInbound(t, "s1", "perappjson", 4485, 1, `{"network":"tcp","security":"none"}`)
	for _, tc := range []struct {
		name       string
		list       string
		wantHeader bool
	}{
		{"224-app list leaves the headers", strings.Join(longPackageList(224), "\n"), false},
		{"short list keeps them", "com.a\ncom.b", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := nativeSubRouter(
				WithSUBJsonEnabled(true),
				WithSUBJsonAutoDetect(true),
				WithSUBJsonUserAgentRegex(`(?i)happ`),
				WithSUBHappConfig(HappConfig{AutoDetect: true, PerAppMode: "include", PerAppList: tc.list}),
			)
			resp := serveSub(t, router, "http://sub.example.com/sub/s1", "Happ/3.0")
			if !strings.HasPrefix(resp.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("Happ was not served JSON: %q", resp.Header().Get("Content-Type"))
			}
			gotList := resp.Header().Get("Per-App-Proxy-List") != ""
			gotMode := resp.Header().Get("Per-App-Proxy-Mode") != ""
			if gotList != tc.wantHeader || gotMode != tc.wantHeader {
				t.Fatalf("per-app headers list=%v mode=%v, want %v", gotList, gotMode, tc.wantHeader)
			}
			if size := headerBytes(resp.Header()); size > 4096 {
				t.Fatalf("JSON response headers = %d B, over a 4 KB proxy buffer", size)
			}
		})
	}
}
