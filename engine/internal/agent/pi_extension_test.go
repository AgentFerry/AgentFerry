package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentferry/agentferry/engine/internal/catalog"
	"github.com/agentferry/agentferry/engine/internal/edit"
	"github.com/agentferry/agentferry/engine/internal/provider"
)

// piExtensionHome is a sandbox home with a provider that decides
// (typesafe/jev) and one that draws (gpt-image-2, which takes images too).
func piExtensionHome(t *testing.T) string {
	t.Helper()
	home := syncHome(t)
	// no request reaches these: the extension only names them
	if err := provider.Save(provider.Provider{ID: "mixed", Name: "Mixed", Key: "k", Chat: "http://127.0.0.1:9/v1", Decide: "http://127.0.0.1:9/v1", Models: []string{"deepseek-v4.1-flash", "typesafe/jev"}}); err != nil {
		t.Fatal(err)
	}
	art := provider.Provider{ID: "art", Name: "Art", Responses: "http://127.0.0.1:9/v1", Key: "k"}
	if err := provider.Save(art); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("art", art.Responses, []catalog.Model{{ID: "text"}, {ID: "gpt-image-2", Name: "GPT Image 2", Draws: true, Images: true}}); err != nil {
		t.Fatal(err)
	}
	return home
}

type piExtensionData struct {
	BaseURL     string             `json:"baseUrl"`
	APIKey      string             `json:"apiKey"`
	Classifiers []piExtensionModel `json:"classifiers"`
	Images      []piExtensionModel `json:"images"`
}

// readPiExtension is the data in the extension agentferry wrote at path.
func readPiExtension(t *testing.T, path string) piExtensionData {
	t.Helper()
	src := readFile(path)
	if !strings.HasPrefix(src, piExtensionMark) {
		t.Fatalf("%s is not agentferry's: %.200s", path, src)
	}
	_, rest, ok := strings.Cut(src, "const AGENTFERRY = ")
	line, _, _ := strings.Cut(rest, ";\n")
	var d piExtensionData
	if !ok || json.Unmarshal([]byte(line), &d) != nil {
		t.Fatalf("no AGENTFERRY data in %s: %.400s", path, rest)
	}
	return d
}

func hasModel(ms []piExtensionModel, id string) (piExtensionModel, bool) {
	for _, m := range ms {
		if m.ID == id {
			return m, true
		}
	}
	return piExtensionModel{}, false
}

// Pi's codemode reaches classifier and image models, which models.json
// can't define (wangbinyq on Discord): picking a model of agentferry's writes
// extensions/agentferry.ts with agentferry's decision and image models. Clearing
// the current model leaves both available to explicit --model launches.
func TestPiExtensionListsDecisionAndImageModels(t *testing.T) {
	home := piExtensionHome(t)
	a := pi(home)
	path := piExtensionPath(a.Dir)
	if err := a.Field("model").Set(agentferryID + "/mixed/deepseek-v4.1-flash"); err != nil {
		t.Fatal(err)
	}
	d := readPiExtension(t, path)
	if d.BaseURL != here(home).v1() {
		t.Errorf("baseUrl = %q, want %q", d.BaseURL, here(home).v1())
	}
	if want := mustGet(t, filepath.Join(a.Dir, "models.json"), "providers.agentferry.apiKey"); d.APIKey != strings.Trim(want, `"`) {
		t.Errorf("apiKey = %q, models.json's is %s", d.APIKey, want)
	}
	if _, ok := hasModel(d.Classifiers, "mixed/typesafe/jev"); !ok {
		t.Errorf("classifiers = %+v, want mixed/typesafe/jev", d.Classifiers)
	}
	if _, ok := hasModel(d.Classifiers, "mixed/deepseek-v4.1-flash"); ok {
		t.Errorf("a chat model listed as a classifier: %+v", d.Classifiers)
	}
	img, ok := hasModel(d.Images, "art/gpt-image-2")
	if !ok {
		t.Fatalf("images = %+v, want art/gpt-image-2", d.Images)
	}
	if strings.Join(img.Input, ",") != "text,image" || img.Name != "GPT Image 2 · Art" {
		t.Errorf("image model = %+v", img)
	}
	if !strings.Contains(readFile(path), `pi.registerProvider("agentferry-systemone"`) || !strings.Contains(readFile(path), `"typesafe-system-one"`) {
		t.Errorf("extension source: %.300s", readFile(path))
	}

	if err := a.Field("model").Set(""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("extension removed while providers.agentferry still needs it: %v", err)
	}
}

// The catalog sync rewrites the extension as agentferry's models change, and
// removes it once models.json has no provider agentferry.
func TestPiExtensionFollowsSync(t *testing.T) {
	home := piExtensionHome(t)
	a := pi(home)
	path := piExtensionPath(a.Dir)
	if err := a.Field("model").Set(agentferryID + "/mixed/deepseek-v4.1-flash"); err != nil {
		t.Fatal(err)
	}
	// the one provider that draws removed: no image model is listed
	if err := provider.Delete("art"); err != nil {
		t.Fatal(err)
	}
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	if d := readPiExtension(t, path); len(d.Images) != 0 || len(d.Classifiers) == 0 {
		t.Errorf("after the drawing provider went: %+v", d)
	}
	models := filepath.Join(a.Dir, "models.json")
	if err := edit.DelJSON(models, "providers.agentferry"); err != nil {
		t.Fatal(err)
	}
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("extension left with no provider agentferry: %v", err)
	}
}

// A agentferry.ts the user wrote themselves is theirs: never written over,
// never removed.
func TestPiExtensionLeavesTheUsersOwn(t *testing.T) {
	home := piExtensionHome(t)
	a := pi(home)
	path := piExtensionPath(a.Dir)
	os.MkdirAll(filepath.Dir(path), 0o755)
	own := "// my own agentferry helpers\nexport default function (pi) {}\n"
	os.WriteFile(path, []byte(own), 0o644)
	if err := a.Field("model").Set(agentferryID + "/mixed/deepseek-v4.1-flash"); err != nil {
		t.Fatal(err)
	}
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	if got := readFile(path); got != own {
		t.Errorf("the user's file written over: %.200s", got)
	}
	if err := a.Field("model").Set(""); err != nil {
		t.Fatal(err)
	}
	if got := readFile(path); got != own {
		t.Errorf("the user's file removed or changed: %q", got)
	}
}

// OmO keeps Pi's files but may not load Pi's extensions: it gets none.
func TestPiExtensionPiOnly(t *testing.T) {
	home := piExtensionHome(t)
	a := omo(home)
	if err := a.Field("model").Set(agentferryID + "/mixed/deepseek-v4.1-flash"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(piExtensionPath(a.Dir)); !os.IsNotExist(err) {
		t.Errorf("OmO got Pi's extension: %v", err)
	}
}

// #7521: a classifier that takes images (Google's gemini-decision-1) is
// registered with them, so Pi sends it a context's images; Jev, text
// alone, stays text. A agentferry.ts written before, with every classifier
// text alone, is written again on the next sync.
func TestPiExtensionClassifierInput(t *testing.T) {
	home := piExtensionHome(t)
	// no request reaches it: the extension only names it
	if err := provider.Save(provider.Provider{ID: "gem", Name: "Gem", Gemini: provider.AIStudioGemini, Key: "AIza-test"}); err != nil {
		t.Fatal(err)
	}
	a := pi(home)
	path := piExtensionPath(a.Dir)
	if err := a.Field("model").Set(agentferryID + "/mixed/deepseek-v4.1-flash"); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		d := readPiExtension(t, path)
		for id, want := range map[string]string{"gem/" + provider.GoogleDecision: "text,image", "mixed/typesafe/jev": "text"} {
			m, ok := hasModel(d.Classifiers, id)
			if !ok {
				t.Fatalf("%s: classifiers = %+v, want %s", when, d.Classifiers, id)
			}
			if got := strings.Join(m.Input, ","); got != want {
				t.Errorf("%s: %s input = %q, want %q", when, id, got, want)
			}
		}
		// agentferry's /v1/systemone takes images as "images", where Pi's
		// default for a host not OpenRouter's is TypeSafe's assets
		if src := readFile(path); strings.Contains(src, `name: m.name, input: ["text"]`) || !strings.Contains(src, "input: m.input") || !strings.Contains(src, `imageInput: "images"`) {
			t.Errorf("%s: agentferry-systemone's models take no input of their own: %.1500s", when, src)
		}
	}
	check("written")

	// the file as agentferry wrote it before: classifiers with no input, and
	// agentferry-systemone's models text alone
	old := strings.Replace(readFile(path), "input: m.input ?? [\"text\"]", "input: [\"text\"]", 1)
	old = strings.Replace(old, `imageInput: "images"`, `imageInput: "assets"`, 1)
	old = strings.ReplaceAll(old, `,"input":["text","image"]}`, `}`)
	old = strings.ReplaceAll(old, `,"input":["text"]}`, `}`)
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	check("after a sync over the old file")
}
