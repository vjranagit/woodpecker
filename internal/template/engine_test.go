package template

import (
	"testing"
)

func TestRegisterTemplate(t *testing.T) {
	engine := NewEngine()
	
	tmpl := &Template{
		Name:        "test-template",
		Description: "A test template",
		Parameters: []Parameter{
			{Name: "version", Type: "string", Default: "latest", Required: false},
		},
		Steps: []StepTemplate{
			{Name: "test", Image: "alpine", Commands: []string{"echo test"}},
		},
	}
	
	err := engine.Register(tmpl)
	if err != nil {
		t.Fatalf("failed to register template: %v", err)
	}
	
	// Try to register again
	err = engine.Register(tmpl)
	if err == nil {
		t.Error("expected error when registering duplicate template")
	}
}

func TestApplyTemplate(t *testing.T) {
	engine := NewEngine()
	
	tmpl := &Template{
		Name: "test-template",
		Parameters: []Parameter{
			{Name: "image_name", Type: "string", Required: true},
			{Name: "image_tag", Type: "string", Default: "latest", Required: false},
		},
		Steps: []StepTemplate{
			{
				Name:  "build",
				Image: "docker",
				Commands: []string{
					"docker build -t ${image_name}:${image_tag} .",
				},
			},
		},
	}
	
	if err := engine.Register(tmpl); err != nil {
		t.Fatal(err)
	}
	
	vars := map[string]interface{}{
		"image_name": "myapp",
		"image_tag":  "v1.0",
	}
	
	pipeline, err := engine.Apply("test-template", vars)
	if err != nil {
		t.Fatalf("failed to apply template: %v", err)
	}
	
	if len(pipeline.Steps) != 1 {
		t.Errorf("expected 1 step, got %d", len(pipeline.Steps))
	}
	
	step := pipeline.Steps[0]
	if step.Name != "build" {
		t.Errorf("expected step name 'build', got %s", step.Name)
	}
	
	expectedCmd := "docker build -t myapp:v1.0 ."
	if step.Commands[0] != expectedCmd {
		t.Errorf("expected command %q, got %q", expectedCmd, step.Commands[0])
	}
}

func TestTemplateWithDefaults(t *testing.T) {
	engine := NewEngine()
	
	tmpl := &Template{
		Name: "test-defaults",
		Parameters: []Parameter{
			{Name: "required_param", Type: "string", Required: true},
			{Name: "optional_param", Type: "string", Default: "default_value", Required: false},
		},
		Steps: []StepTemplate{
			{
				Name:     "test",
				Image:    "alpine",
				Commands: []string{"echo ${required_param} ${optional_param}"},
			},
		},
	}
	
	if err := engine.Register(tmpl); err != nil {
		t.Fatal(err)
	}
	
	// Provide only required parameter
	vars := map[string]interface{}{
		"required_param": "hello",
	}
	
	pipeline, err := engine.Apply("test-defaults", vars)
	if err != nil {
		t.Fatalf("failed to apply template: %v", err)
	}
	
	expectedCmd := "echo hello default_value"
	if pipeline.Steps[0].Commands[0] != expectedCmd {
		t.Errorf("expected command %q, got %q", expectedCmd, pipeline.Steps[0].Commands[0])
	}
}

func TestMissingRequiredParameter(t *testing.T) {
	engine := NewEngine()
	
	tmpl := &Template{
		Name: "test-required",
		Parameters: []Parameter{
			{Name: "required_param", Type: "string", Required: true},
		},
		Steps: []StepTemplate{
			{Name: "test", Image: "alpine", Commands: []string{"echo test"}},
		},
	}
	
	if err := engine.Register(tmpl); err != nil {
		t.Fatal(err)
	}
	
	// Don't provide required parameter
	vars := map[string]interface{}{}
	
	_, err := engine.Apply("test-required", vars)
	if err == nil {
		t.Error("expected error for missing required parameter")
	}
}

func TestConditionalSteps(t *testing.T) {
	engine := NewEngine()
	
	tmpl := &Template{
		Name: "test-conditional",
		Parameters: []Parameter{
			{Name: "run_tests", Type: "bool", Default: true, Required: false},
		},
		Steps: []StepTemplate{
			{
				Name:     "build",
				Image:    "alpine",
				Commands: []string{"echo building"},
			},
			{
				Name:     "test",
				Image:    "alpine",
				Commands: []string{"echo testing"},
				When:     "${run_tests}",
			},
		},
	}
	
	if err := engine.Register(tmpl); err != nil {
		t.Fatal(err)
	}
	
	// Test with run_tests = true
	vars := map[string]interface{}{
		"run_tests": true,
	}
	
	pipeline, err := engine.Apply("test-conditional", vars)
	if err != nil {
		t.Fatalf("failed to apply template: %v", err)
	}
	
	if len(pipeline.Steps) != 2 {
		t.Errorf("expected 2 steps when run_tests=true, got %d", len(pipeline.Steps))
	}
	
	// Test with run_tests = false
	vars["run_tests"] = false
	
	pipeline, err = engine.Apply("test-conditional", vars)
	if err != nil {
		t.Fatalf("failed to apply template: %v", err)
	}
	
	if len(pipeline.Steps) != 1 {
		t.Errorf("expected 1 step when run_tests=false, got %d", len(pipeline.Steps))
	}
}

func TestLoadStandardLibrary(t *testing.T) {
	engine := NewEngine()
	
	err := engine.LoadStandardLibrary()
	if err != nil {
		t.Fatalf("failed to load standard library: %v", err)
	}
	
	// Verify that built-in templates are loaded
	builtinTemplates := []string{"docker-build", "go-test", "k8s-deploy"}
	
	for _, name := range builtinTemplates {
		_, exists := engine.templates[name]
		if !exists {
			t.Errorf("expected built-in template %s to be loaded", name)
		}
	}
}

func TestDockerBuildTemplate(t *testing.T) {
	engine := NewEngine()
	if err := engine.LoadStandardLibrary(); err != nil {
		t.Fatal(err)
	}
	
	vars := map[string]interface{}{
		"image_name": "myapp",
		"image_tag":  "v1.0",
		"push":       false,
	}
	
	pipeline, err := engine.Apply("docker-build", vars)
	if err != nil {
		t.Fatalf("failed to apply docker-build template: %v", err)
	}
	
	// Should have 1 step (build only, no push)
	if len(pipeline.Steps) != 1 {
		t.Errorf("expected 1 step, got %d", len(pipeline.Steps))
	}
	
	if pipeline.Steps[0].Name != "build-docker-image" {
		t.Errorf("expected build step, got %s", pipeline.Steps[0].Name)
	}
}

func TestGoTestTemplate(t *testing.T) {
	engine := NewEngine()
	if err := engine.LoadStandardLibrary(); err != nil {
		t.Fatal(err)
	}
	
	vars := map[string]interface{}{
		"go_version": "1.21",
		"coverage":   true,
	}
	
	pipeline, err := engine.Apply("go-test", vars)
	if err != nil {
		t.Fatalf("failed to apply go-test template: %v", err)
	}
	
	// Should have 2 steps: download deps + run tests with coverage
	if len(pipeline.Steps) != 2 {
		t.Errorf("expected 2 steps, got %d", len(pipeline.Steps))
	}
}
