package gocronometer

import (
	"fmt"
	"strings"
	"testing"
)

// A trimmed policy file in the format GWT writes. The type names are real, the numbers are the
// signatures of the build captured in December 2026.
const testPolicy = `@FinalFields, false
com.cronometer.shared.entries.models.Serving, true, true, true, true, com.cronometer.shared.entries.models.Serving/2895043750, 2895043750
[Lcom.cronometer.shared.entries.models.Serving;, true, true, true, true, [Lcom.cronometer.shared.entries.models.Serving;/831648359, 831648359
com.cronometer.shared.entries.changes.AddEntryChange, true, true, true, true, com.cronometer.shared.entries.changes.AddEntryChange/3949104564, 3949104564
com.cronometer.shared.rpc.CronometerService, false, false, false, false, _, 2579759045
`

func TestParseGWTPolicy(t *testing.T) {
	sigs, isService := parseGWTPolicy(testPolicy)
	if !isService {
		t.Fatal("expected the policy to be recognised as the CronometerService policy")
	}
	if got := sigs["com.cronometer.shared.entries.models.Serving"]; got != "2895043750" {
		t.Errorf("Serving signature = %q", got)
	}
	if got := sigs["com.cronometer.shared.entries.changes.AddEntryChange"]; got != "3949104564" {
		t.Errorf("AddEntryChange signature = %q", got)
	}
	if _, isService := parseGWTPolicy("@FinalFields, false\ncom.example.Other, true, true, true, true, com.example.Other/1, 1\n"); isService {
		t.Error("a policy without the service must not be accepted")
	}
}

func TestFindPolicyCandidates(t *testing.T) {
	script := "a('app','C52D2FBC7F9F1326C3AAC17D1EC705B5',x);b('8581287D242FD705802D6AF03C82567E');c('C52D2FBC7F9F1326C3AAC17D1EC705B5');deadbeef"
	got := findPolicyCandidates(script)
	if len(got) != 2 || got[0] != "C52D2FBC7F9F1326C3AAC17D1EC705B5" || got[1] != "8581287D242FD705802D6AF03C82567E" {
		t.Errorf("candidates = %v", got)
	}
}

func TestApplyGWTBuildRewritesKnownTypesOnly(t *testing.T) {
	c := &Client{gwtTypeSigs: map[string]string{
		"com.cronometer.shared.entries.models.Serving": "42",
	}}
	in := "x|com.cronometer.shared.entries.models.Serving/2895043750|com.cronometer.shared.entries.models.Day/782579793|java.lang.String/2004016611|"
	want := "x|com.cronometer.shared.entries.models.Serving/42|com.cronometer.shared.entries.models.Day/782579793|java.lang.String/2004016611|"
	if got := c.applyGWTBuild(in); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got := (&Client{}).applyGWTBuild(in); got != in {
		t.Error("without discovery the body must be unchanged")
	}
}

func TestMeasureFactor(t *testing.T) {
	measures := []FoodMeasure{
		{ID: 1, Name: "g", Value: 1, Amount: 1},
		{ID: 2, Name: "ml", Value: 6.666666666666667, Amount: 1},
		{ID: 3, Name: "tbsp", Value: 14.1875, Amount: 1},
		{ID: 4, Name: "two", Value: 10, Amount: 2},
	}
	for id, want := range map[int]float64{1: 1, 4: 5} {
		got, err := measureFactor(measures, id)
		if err != nil || got != want {
			t.Errorf("measure %d: got %v, %v; want %v", id, got, err, want)
		}
	}
	// 30 ml of a food whose ml measure is 6.67 units is 200 diary units, as the web app sent in the capture.
	f, err := measureFactor(measures, 2)
	if err != nil || fmt.Sprintf("%.2f", 30*f) != "200.00" {
		t.Errorf("30 ml = %v, %v", 30*f, err)
	}
	if _, err := measureFactor(measures, 99); err == nil {
		t.Error("an unknown measure must be an error")
	}
}

func TestExtractServingIDsIgnoresClassNames(t *testing.T) {
	raw := `//OK[0,0,0,3,0,1002650,"FMhg2V",451497,7.0,12260059,0,5,13,6,131073,0,5,1,1,2026,12,13,2,4,0,90510267,"FMhg2M",78037234,200.0,["com.cronometer.shared.entries.models.DayInfo/416556043","java.util.ArrayList/4159755760","[Lcom.cronometer.shared.entries.models.Serving;/831648359"],0,7]`
	got := extractServingIDs(raw)
	if len(got) != 2 || got[0] != "FMhg2V" || got[1] != "FMhg2M" {
		t.Errorf("ids = %v", got)
	}
}

// The add-food body must match what the web app sent in December 2026 for the same entry.
func TestAddServingTemplatesMatchCapture(t *testing.T) {
	const nonce = "00000000000000000000000000000000"
	noTime := fmt.Sprintf(GWTUpdateDiaryAddServing, GWTHeader, nonce, "12260059", 13, 12, 2026, 131073, "100", 78037234, 90510267)
	wantTail := "|8|12260059|9|10|1|1|11|12|13|12|2026|1|1|0|131073|0|0|100|78037234|A|90510267|0|"
	if !strings.HasSuffix(noTime, wantTail) {
		t.Errorf("no-time body ends with %q", noTime[len(noTime)-len(wantTail)-10:])
	}
	withTime := fmt.Sprintf(GWTUpdateDiaryAddServingWithTime, GWTHeader, nonce, "12260059", 13, 12, 2026, 131074, 18, 12, "5", 451497, 1002650)
	wantTail = "|8|12260059|9|10|1|1|11|12|13|12|2026|1|1|0|131074|13|18|12|0|0|5|451497|A|1002650|0|"
	if !strings.HasSuffix(withTime, wantTail) {
		t.Errorf("timed body ends with %q", withTime[len(withTime)-len(wantTail)-10:])
	}
	if !strings.Contains(noTime, "Serving/2895043750") {
		t.Error("Serving signature is not the 2026-12 build's")
	}
}

func TestGroupValueMatchesCapture(t *testing.T) {
	// Captured from the web app: breakfast 65537, lunch 131073, uncategorized 1.
	for group, want := range map[int]int{0: 1, 1: 65537, 2: 131073, 3: 196609, 4: 262145} {
		if got := groupValue(group); got != want {
			t.Errorf("groupValue(%d) = %d, want %d", group, got, want)
		}
	}
}
