package maprender

import (
	"net/url"
	"strings"
	"testing"

	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func TestParseOptions(t *testing.T) {
	options, err := ParseOptions(url.Values{
		"w":      {"640"},
		"h":      {"360"},
		"show":   {"title,pv"},
		"metric": {"uv"},
		"bg":     {"#FFFFFF"},
	})
	if err != nil {
		t.Fatalf("ParseOptions() error = %v", err)
	}
	if options.Width != 640 || options.Height != 360 || options.Metric != "uv" || options.BG != "ffffff" || !options.Show["title"] || options.Show["uv"] {
		t.Fatalf("ParseOptions() = %#v", options)
	}
}

func TestParseOptionsRejectsUnknownParameter(t *testing.T) {
	if _, err := ParseOptions(url.Values{"unknown": {"value"}}); err == nil {
		t.Fatal("ParseOptions() accepted an unknown parameter")
	}
}

func TestTransparentBackground(t *testing.T) {
	options, err := ParseOptions(url.Values{"bg": {"transparent"}})
	if err != nil {
		t.Fatalf("ParseOptions() transparent error = %v", err)
	}
	if options.BG != "transparent" {
		t.Fatalf("transparent background = %q", options.BG)
	}
	data := store.PublicMapData{SiteName: "Transparent", Pageviews: 1, UniqueVisitors: 1}
	result, err := Render(data, options)
	if err != nil {
		t.Fatalf("Render() transparent error = %v", err)
	}
	if !strings.Contains(string(result), `<rect width="100%" height="100%" fill="none"/>`) {
		t.Fatalf("transparent background was not rendered as none")
	}
	if strings.Contains(string(result), "#transparent") {
		t.Fatal("transparent background produced an invalid SVG color")
	}
}

func TestRenderEscapesLabelsAndIncludesMap(t *testing.T) {
	options := DefaultOptions()
	options.Title = "A <Site>"
	data := store.PublicMapData{
		SiteName:       "A <Site>",
		Pageviews:      12,
		UniqueVisitors: 8,
		Points: []store.MapPoint{{
			City:           "Wuhan",
			CountryCode:    "CN",
			Latitude:       30.59,
			Longitude:      114.30,
			Pageviews:      12,
			UniqueVisitors: 8,
		}},
	}
	result, err := Render(data, options)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	value := string(result)
	if !strings.Contains(value, "&lt;Site&gt;") || !strings.Contains(value, "<path") || !strings.Contains(value, "Wuhan") {
		t.Fatalf("rendered SVG is missing escaped title, basemap, or marker")
	}
	if !strings.Contains(value, `data-city="Wuhan"`) || !strings.Contains(value, `data-country="CN"`) || !strings.Contains(value, `data-pv="12" data-uv="8"`) || !strings.Contains(value, `tabindex="0" role="link"`) {
		t.Fatal("rendered marker is missing interactive metadata")
	}
	contentIndex := strings.Index(value, `class="visitortrace-map-content"`)
	mapIndex := strings.Index(value, `class="visitortrace-map"`)
	markerLayerIndex := strings.Index(value, `class="visitortrace-marker-layer"`)
	markerIndex := strings.Index(value, `class="visitortrace-marker"`)
	if contentIndex < 0 || mapIndex < contentIndex || markerLayerIndex < mapIndex || markerIndex < markerLayerIndex || !strings.Contains(value, `</g><g class="visitortrace-marker-layer">`) {
		t.Fatal("basemap and markers do not share the interactive map-content transform")
	}
	if strings.Contains(value, "DB-IP") {
		t.Fatal("provider attribution was drawn inside SVG")
	}
}

func TestRenderUsesCenteredNonStretchingTextAndSeparateTitleBand(t *testing.T) {
	options := DefaultOptions()
	options.Width = 240
	options.Height = 168
	options.Title = "VisitorTrace"
	options.PVLabel = "A deliberately long Pageview label"
	options.UVLabel = "A deliberately long Visitor label"
	data := store.PublicMapData{SiteName: "Demo", Pageviews: 1234, UniqueVisitors: 456}
	result, err := Render(data, options)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	value := string(result)
	if strings.Contains(value, "textLength=") || strings.Contains(value, "lengthAdjust=") {
		t.Fatal("rendered text still uses SVG font stretching")
	}
	titleIndex := strings.Index(value, `class="visitortrace-title"`)
	mapIndex := strings.Index(value, `<g class="visitortrace-map"`)
	if titleIndex < 0 || mapIndex < 0 || titleIndex > mapIndex {
		t.Fatal("title is not rendered before the map band")
	}
	if !strings.Contains(value, `class="visitortrace-map-viewport" transform="translate(0 22)" clip-path="url(#visitortrace-map-clip)"`) || !strings.Contains(value, `class="visitortrace-map-content"`) || !strings.Contains(value, `text-anchor="middle"`) {
		t.Fatal("title/map layout is not separated and centered")
	}
	if strings.Count(value, `class="visitortrace-stat"`) != 1 {
		t.Fatalf("statistics did not remain on one centered line: %d", strings.Count(value, `class="visitortrace-stat"`))
	}
}

func TestRenderUsesBeringStraitLongitudeBoundary(t *testing.T) {
	options := DefaultOptions()
	options.Width = 240
	data := store.PublicMapData{Points: []store.MapPoint{
		{City: "Bering", Longitude: -170, Latitude: 60, Pageviews: 1},
		{City: "Center", Longitude: 10, Latitude: 0, Pageviews: 1},
	}}
	result, err := Render(data, options)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	value := string(result)
	if !strings.Contains(value, `cx="0.00"`) || !strings.Contains(value, `cx="120.00"`) {
		t.Fatalf("markers do not use the 170W map boundary")
	}
	if strings.Count(value, `<path id="visitortrace-land" d=`) != 1 || strings.Count(value, `<use href="#visitortrace-land"`) != 2 {
		t.Fatalf("wrapped basemap does not reuse one path: paths=%d uses=%d", strings.Count(value, `<path id="visitortrace-land" d=`), strings.Count(value, `<use href="#visitortrace-land"`))
	}
	if strings.Count(value, `<use href="#visitortrace-boundaries"`) != 2 {
		t.Fatal("maritime boundary layer must wrap with the land layer")
	}
}

func TestEnglishMarkerLabelsKeepOriginalPositions(t *testing.T) {
	points := []store.MapPoint{
		{CountryCode: "CN", RegionCode: "AH", City: "宿州", Latitude: 33.64, Longitude: 116.98, Pageviews: 2},
		{CountryCode: "CN", RegionCode: "JS", City: "苏州", Latitude: 31.3, Longitude: 120.62, Pageviews: 3},
		{CountryCode: "CN", RegionCode: "HB", City: "未收录甲乙丙", Latitude: 30, Longitude: 114, Pageviews: 4},
	}
	svg, err := Render(store.PublicMapData{Points: points}, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	body := string(svg)
	for _, name := range []string{"Suzhou, Anhui", "Suzhou, Jiangsu", "Unknown · Hubei"} {
		if !strings.Contains(body, name) {
			t.Errorf("missing %s", name)
		}
	}
	if strings.Contains(body, "未收录") || strings.Count(body, `class="visitortrace-marker"`) != len(points) || !strings.Contains(body, `data-city="" data-label="Hubei"`) {
		t.Fatal("unexpected fallback or extra marker")
	}
}

func TestWidgetMarkerHasCityTitleAndParentLine(t *testing.T) {
	svg, err := Render(store.PublicMapData{Points: []store.MapPoint{
		{CountryCode: "CN", RegionCode: "GD", City: "广州", Latitude: 23, Longitude: 113, Pageviews: 12, UniqueVisitors: 5},
		{CountryCode: "CN", RegionCode: "JS", City: "苏州", Latitude: 31, Longitude: 120, Pageviews: 1, UniqueVisitors: 1},
	}}, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{`data-city="Guangzhou"`, `data-area="Guangdong, China"`, `<title>Guangzhou, Guangdong, China: 12 Pageviews, 5 Unique Visitors</title>`, `data-city="Suzhou"`, `data-area="Jiangsu, China"`} {
		if !strings.Contains(string(svg), text) {
			t.Errorf("missing %s", text)
		}
	}
}
