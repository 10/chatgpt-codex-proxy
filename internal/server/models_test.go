package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"

	"chatgpt-codex-proxy/internal/config"
	"chatgpt-codex-proxy/internal/models"
)

func TestHandleModelsReturnsCodexClientMetadata(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	app := &App{cfg: config.Config{ProxyAPIKey: "test-key", DefaultModel: "gpt-6.3-astra"}, engine: gin.New()}
	app.routes()
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/models?client_version=0.180.0", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	app.Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	var body struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if len(body.Models) == 0 {
		t.Fatal("models = empty")
	}
	model := body.Models[0]
	if model["slug"] == "" || model["context_window"] == nil || model["supported_reasoning_levels"] == nil {
		t.Fatalf("Codex client model metadata = %#v", model)
	}
	if _, hasOpenAIList := model["object"]; hasOpenAIList {
		t.Fatalf("Codex client model metadata unexpectedly uses OpenAI list shape: %#v", model)
	}
	ultraEfforts := []string{"low", "medium", "high", "xhigh", "max", "ultra"}
	for _, want := range []struct {
		slug, visibility, defaultEffort string
		contextWindow                   float64
		efforts                         []string
		modalities                      []any
	}{
		{"gpt-6.3-astra", "list", "medium", 272000, append(slices.Clone(ultraEfforts), "persistent"), []any{"text", "image", "audio"}},
		{"gpt-6.2-sol", "list", "low", 500000, ultraEfforts, []any{"text", "image"}},
		{"gpt-6.1-sol", "list", "low", 500000, ultraEfforts, []any{"text", "image"}},
		{"gpt-5.6-terra", "hide", "medium", 272000, ultraEfforts, []any{"text", "image"}},
	} {
		index := slices.IndexFunc(body.Models, func(model map[string]any) bool { return model["slug"] == want.slug })
		if index < 0 {
			t.Fatalf("Codex model catalog is missing %s", want.slug)
		}
		model := body.Models[index]
		if model["context_window"] != want.contextWindow || model["max_context_window"] != float64(872000) || model["default_reasoning_level"] != want.defaultEffort || model["visibility"] != want.visibility {
			t.Fatalf("%s metadata = %#v", want.slug, model)
		}
		if modalities, _ := model["input_modalities"].([]any); !slices.Equal(modalities, want.modalities) {
			t.Fatalf("%s input modalities = %v, want %v", want.slug, modalities, want.modalities)
		}
		var efforts []string
		for _, level := range model["supported_reasoning_levels"].([]any) {
			efforts = append(efforts, level.(map[string]any)["effort"].(string))
		}
		if !slices.Equal(efforts, want.efforts) {
			t.Fatalf("%s reasoning levels = %v, want %v", want.slug, efforts, want.efforts)
		}
	}
}

func TestHandleModelsFollowsUpstreamOrderAndVisibility(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	catalog := models.NewCatalog(models.BootstrapEntries())
	catalog.ApplyRouteModels("acct:acct_pro", []models.Entry{
		{ID: "codex-auto-review", Priority: 3, Hidden: true},
		{ID: "gpt-6-astra", Priority: 2},
		{ID: "gpt-6.1-sol", Priority: 1},
	})
	app := &App{cfg: config.Config{ProxyAPIKey: "test-key", DefaultModel: "gpt-6.1-sol"}, engine: gin.New(), models: catalog}
	app.routes()
	get := func(path, anthropicVersion string) []byte {
		t.Helper()
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer test-key")
		if anthropicVersion != "" {
			req.Header.Set("anthropic-version", anthropicVersion)
		}
		app.Handler().ServeHTTP(recorder, req)
		if recorder.Code != http.StatusOK {
			t.Fatalf("GET %s: status = %d, body = %s", path, recorder.Code, recorder.Body.String())
		}
		return recorder.Body.Bytes()
	}

	for _, anthropicVersion := range []string{"", "2023-06-01"} {
		var list struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(get("/v1/models", anthropicVersion), &list); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, model := range list.Data {
			ids = append(ids, model.ID)
		}
		if len(ids) < 2 || ids[0] != "gpt-6.1-sol" || ids[1] != "gpt-6-astra" || slices.Contains(ids, "codex-auto-review") {
			t.Fatalf("anthropic-version %q: model list = %v", anthropicVersion, ids)
		}
	}

	var codexList struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(get("/v1/models?client_version=0.169.0", ""), &codexList); err != nil {
		t.Fatal(err)
	}
	slugs := make([]any, 0, 3)
	for _, model := range codexList.Models[:3] {
		slugs = append(slugs, model["slug"], model["visibility"])
	}
	if modalities, _ := codexList.Models[0]["input_modalities"].([]any); !slices.Equal(modalities, []any{"text", "image"}) {
		t.Fatalf("input modalities for an entry without any = %v, want text and image", modalities)
	}
	if want := []any{"gpt-6.1-sol", "list", "gpt-6-astra", "list", "codex-auto-review", "hide"}; !slices.Equal(slugs, want) {
		t.Fatalf("Codex client models = %v, want %v", slugs, want)
	}
	if _, ok := catalog.Get("codex-auto-review"); !ok {
		t.Fatal("hidden model is no longer routable")
	}
}

func TestHandleModelsUsesRuntimeCatalog(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)

	catalog := models.NewCatalog(models.BootstrapEntries())
	catalog.ApplyRouteModels("acct:acct_plus", []models.Entry{{
		ID:        "gpt-dynamic-test",
		IsDefault: true,
	}})

	app := &App{
		cfg:    config.Config{DefaultModel: "gpt-5.6-terra"},
		models: catalog,
	}
	app.handleModels(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var body struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if len(body.Data) != 3 {
		t.Fatalf("len(data) = %d, want dynamic model plus two image models", len(body.Data))
	}
	found := false
	for _, model := range body.Data {
		if model["id"] == "gpt-dynamic-test" {
			found = true
		}
	}
	if !found {
		t.Fatal("model list missing gpt-dynamic-test")
	}
}
