package gocronometer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// Cronometer's web app is GWT. Its RPC bodies name a serialization policy (a hash of the compiled
// service) and a signature for every serialized type ("Serving/2895043750"). Both change when the app
// is rebuilt, so rather than trusting the hardcoded values this file reads the current ones from the
// published app files. If discovery fails the hardcoded values stay in use.

var (
	gwtHashRegexp     = regexp.MustCompile(`\b[0-9A-F]{32}\b`)
	gwtTypeSigRegexp  = regexp.MustCompile(`(com\.cronometer\.[A-Za-z0-9_.$]+|java\.util\.[A-Za-z0-9_.$]+)/(\d+)`)
	gwtPolicyTypeLine = regexp.MustCompile(`(?m)^(\S+), (?:true|false), (?:true|false), (?:true|false), (?:true|false), (\S+)/(\d+), \d+$`)
)

// GWTBuild is what DiscoverGWT learned about the current web build.
type GWTBuild struct {
	// Policy is the serialization policy hash that goes in every request body.
	Policy string
	// TypeSigs maps a type name ("com.cronometer...Serving") to its current signature.
	TypeSigs map[string]string
}

// ErrGWTBuildChanged is returned when the discovered build cannot be used.
var ErrGWTBuildChanged = fmt.Errorf("Cronometer web build changed, GWT values need refreshing")

// parseGWTPolicy reads a .gwt.rpc policy file and returns its type signatures and whether it describes
// the CronometerService.
func parseGWTPolicy(policy string) (sigs map[string]string, isService bool) {
	sigs = map[string]string{}
	for _, m := range gwtPolicyTypeLine.FindAllStringSubmatch(policy, -1) {
		sigs[m[2]] = m[3]
	}
	// Service interfaces are listed without the usual serialization flags, so look for the name directly.
	isService = strings.Contains(policy, "com.cronometer.shared.rpc.CronometerService")
	return sigs, isService
}

// findPolicyCandidates returns the 32 hex character tokens in the compiled app script, which include
// the strong names of the serialization policies.
func findPolicyCandidates(script string) []string {
	seen := map[string]bool{}
	var out []string
	for _, h := range gwtHashRegexp.FindAllString(script, -1) {
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out
}

func (c *Client) getText(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer closeAndExhaustReader(resp.Body)
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s returned %d", url, resp.StatusCode)
	}
	return string(body), nil
}

// DiscoverGWT loads the current permutation and serialization policy from the Cronometer web app and
// stores them on the client. Call it once after creating the client. On error the client keeps the
// hardcoded values.
func (c *Client) DiscoverGWT(ctx context.Context) error {
	base := strings.TrimRight(c.GWTModuleBase, "/") + "/"
	boot, err := c.getText(ctx, base+"cronometer.nocache.js")
	if err != nil {
		return fmt.Errorf("%w: bootstrap script: %s", ErrGWTBuildChanged, err)
	}
	perms := findPolicyCandidates(boot)
	if len(perms) == 0 {
		return fmt.Errorf("%w: no permutation found in cronometer.nocache.js", ErrGWTBuildChanged)
	}
	for _, perm := range perms {
		script, err := c.getText(ctx, base+perm+".cache.js")
		if err != nil {
			continue
		}
		for _, cand := range findPolicyCandidates(script) {
			if cand == perm {
				continue
			}
			policy, err := c.getText(ctx, base+cand+".gwt.rpc")
			if err != nil {
				continue
			}
			sigs, isService := parseGWTPolicy(policy)
			if !isService {
				continue
			}
			c.GWTHeader = cand
			c.gwtTypeSigs = sigs
			return nil
		}
	}
	return fmt.Errorf("%w: no CronometerService serialization policy found", ErrGWTBuildChanged)
}

// applyGWTBuild rewrites type signatures in a request body to the ones discovered for the current build.
// Types the policy does not list are left alone.
func (c *Client) applyGWTBuild(body string) string {
	if len(c.gwtTypeSigs) == 0 {
		return body
	}
	return gwtTypeSigRegexp.ReplaceAllStringFunc(body, func(m string) string {
		parts := gwtTypeSigRegexp.FindStringSubmatch(m)
		if sig, ok := c.gwtTypeSigs[parts[1]]; ok {
			return parts[1] + "/" + sig
		}
		return m
	})
}

// FoodMeasure is one serving unit of a food, as returned by Cronometer's food endpoint.
type FoodMeasure struct {
	ID     int     `json:"id"`
	Name   string  `json:"name"`
	Value  float64 `json:"value"`
	Amount float64 `json:"amount"`
}

// MeasureGrams returns how many of the diary's amount units one unit of the measure is worth. The
// diary stores "value/amount" units per serving, for example 10 for 10 g of butter but 200 for 30 ml of a
// food whose ml measure is 6.67 units. This is the factor the web app applies to what the user types.
func (c *Client) MeasureGrams(ctx context.Context, foodID, measureID int) (float64, error) {
	text, err := c.getText(ctx, fmt.Sprintf("https://cronometer.com/api/v3/food/%d", foodID))
	if err != nil {
		return 0, err
	}
	var food struct {
		Measures []FoodMeasure `json:"measures"`
	}
	if err := json.Unmarshal([]byte(text), &food); err != nil {
		return 0, fmt.Errorf("failed to parse food %d: %s", foodID, err)
	}
	return measureFactor(food.Measures, measureID)
}

func measureFactor(measures []FoodMeasure, measureID int) (float64, error) {
	for _, m := range measures {
		if m.ID == measureID {
			if m.Amount == 0 {
				return 0, fmt.Errorf("measure %d has no amount", measureID)
			}
			return m.Value / m.Amount, nil
		}
	}
	return 0, fmt.Errorf("measure %d not found for this food", measureID)
}
