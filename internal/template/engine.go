package template

import (
	"fmt"
	"strings"

	"github.com/vjranagit/woodpecker-kube-runner/pkg/types"
)

// Engine processes pipeline templates with variable substitution
type Engine struct {
	templates map[string]*Template
	stdlib    *StandardLibrary
}

// Template represents a reusable pipeline template
type Template struct {
	Name        string
	Description string
	Parameters  []Parameter
	Steps       []StepTemplate
	Services    []ServiceTemplate
}

// Parameter defines a template variable
type Parameter struct {
	Name         string
	Type         string // string, int, bool, []string
	Default      interface{}
	Required     bool
	Description  string
	AllowedValues []string
}

// StepTemplate defines a step in a template
type StepTemplate struct {
	Name        string
	Image       string
	Commands    []string
	Environment map[string]string
	When        string // Conditional expression
}

// ServiceTemplate defines a service in a template
type ServiceTemplate struct {
	Name        string
	Image       string
	Environment map[string]string
}

// NewEngine creates a new template engine
func NewEngine() *Engine {
	return &Engine{
		templates: make(map[string]*Template),
		stdlib:    NewStandardLibrary(),
	}
}

// Register adds a template to the engine
func (e *Engine) Register(tmpl *Template) error {
	if tmpl.Name == "" {
		return fmt.Errorf("template name cannot be empty")
	}
	
	if _, exists := e.templates[tmpl.Name]; exists {
		return fmt.Errorf("template %s already registered", tmpl.Name)
	}

	e.templates[tmpl.Name] = tmpl
	return nil
}

// Apply renders a template with the given variables
func (e *Engine) Apply(templateName string, vars map[string]interface{}) (*types.Pipeline, error) {
	tmpl, exists := e.templates[templateName]
	if !exists {
		return nil, fmt.Errorf("template %s not found", templateName)
	}

	// Validate and merge parameters
	params, err := e.validateParameters(tmpl, vars)
	if err != nil {
		return nil, fmt.Errorf("parameter validation failed: %w", err)
	}

	// Create pipeline
	pipeline := &types.Pipeline{
		Steps: make([]*types.Step, 0, len(tmpl.Steps)),
	}

	// Render steps
	for _, stepTmpl := range tmpl.Steps {
		step, err := e.renderStep(&stepTmpl, params)
		if err != nil {
			return nil, fmt.Errorf("failed to render step %s: %w", stepTmpl.Name, err)
		}

		// Skip step if condition is false
		if stepTmpl.When != "" {
			shouldRun, err := e.evaluateCondition(stepTmpl.When, params)
			if err != nil {
				return nil, fmt.Errorf("failed to evaluate condition for step %s: %w", stepTmpl.Name, err)
			}
			if !shouldRun {
				continue
			}
		}

		pipeline.Steps = append(pipeline.Steps, step)
	}

	return pipeline, nil
}

// validateParameters checks parameters and applies defaults
func (e *Engine) validateParameters(tmpl *Template, vars map[string]interface{}) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	// Process each parameter definition
	for _, param := range tmpl.Parameters {
		value, provided := vars[param.Name]

		// Check if required parameter is missing
		if param.Required && !provided {
			return nil, fmt.Errorf("required parameter %s not provided", param.Name)
		}

		// Use default if not provided
		if !provided {
			value = param.Default
		}

		// Validate allowed values
		if len(param.AllowedValues) > 0 {
			valueStr := fmt.Sprintf("%v", value)
			allowed := false
			for _, allowedValue := range param.AllowedValues {
				if valueStr == allowedValue {
					allowed = true
					break
				}
			}
			if !allowed {
				return nil, fmt.Errorf("parameter %s has invalid value %v (allowed: %v)", 
					param.Name, value, param.AllowedValues)
			}
		}

		result[param.Name] = value
	}

	return result, nil
}

// renderStep applies variables to a step template
func (e *Engine) renderStep(stepTmpl *StepTemplate, vars map[string]interface{}) (*types.Step, error) {
	step := &types.Step{
		Name:        e.substituteVariables(stepTmpl.Name, vars),
		Image:       e.substituteVariables(stepTmpl.Image, vars),
		Commands:    make([]string, len(stepTmpl.Commands)),
		Environment: make(map[string]string),
	}

	// Substitute commands
	for i, cmd := range stepTmpl.Commands {
		step.Commands[i] = e.substituteVariables(cmd, vars)
	}

	// Substitute environment variables
	for key, value := range stepTmpl.Environment {
		step.Environment[key] = e.substituteVariables(value, vars)
	}

	return step, nil
}

// substituteVariables replaces template variables with actual values
func (e *Engine) substituteVariables(text string, vars map[string]interface{}) string {
	result := text

	// Simple variable substitution: ${VAR_NAME}
	for key, value := range vars {
		placeholder := fmt.Sprintf("${%s}", key)
		replacement := fmt.Sprintf("%v", value)
		result = strings.ReplaceAll(result, placeholder, replacement)
	}

	return result
}

// evaluateCondition evaluates a simple boolean condition
func (e *Engine) evaluateCondition(condition string, vars map[string]interface{}) (bool, error) {
	// Substitute variables
	expr := e.substituteVariables(condition, vars)

	// Simple conditions: "true", "false", or variable name
	expr = strings.TrimSpace(expr)
	
	switch strings.ToLower(expr) {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no", "":
		return false, nil
	default:
		// Try to evaluate as boolean variable
		if val, ok := vars[expr]; ok {
			switch v := val.(type) {
			case bool:
				return v, nil
			case string:
				return v == "true" || v == "1" || v == "yes", nil
			case int:
				return v != 0, nil
			}
		}
	}

	return false, fmt.Errorf("cannot evaluate condition: %s", condition)
}

// StandardLibrary provides built-in templates
type StandardLibrary struct {
	templates []*Template
}

// NewStandardLibrary creates the standard template library
func NewStandardLibrary() *StandardLibrary {
	lib := &StandardLibrary{}
	lib.initTemplates()
	return lib
}

// initTemplates creates built-in templates
func (s *StandardLibrary) initTemplates() {
	s.templates = []*Template{
		// Docker build template
		{
			Name:        "docker-build",
			Description: "Build and optionally push a Docker image",
			Parameters: []Parameter{
				{Name: "dockerfile", Type: "string", Default: "Dockerfile", Required: false},
				{Name: "context", Type: "string", Default: ".", Required: false},
				{Name: "image_name", Type: "string", Required: true},
				{Name: "image_tag", Type: "string", Default: "latest", Required: false},
				{Name: "push", Type: "bool", Default: false, Required: false},
			},
			Steps: []StepTemplate{
				{
					Name:  "build-docker-image",
					Image: "docker:latest",
					Commands: []string{
						"docker build -f ${dockerfile} -t ${image_name}:${image_tag} ${context}",
					},
				},
				{
					Name:  "push-docker-image",
					Image: "docker:latest",
					Commands: []string{
						"docker push ${image_name}:${image_tag}",
					},
					When: "${push}",
				},
			},
		},

		// Go test template - simplified
		{
			Name:        "go-test",
			Description: "Run Go tests with coverage",
			Parameters: []Parameter{
				{Name: "go_version", Type: "string", Default: "1.21", Required: false},
				{Name: "test_flags", Type: "string", Default: "-v -race", Required: false},
				{Name: "coverage", Type: "bool", Default: true, Required: false},
			},
			Steps: []StepTemplate{
				{
					Name:  "download-dependencies",
					Image: "golang:${go_version}",
					Commands: []string{
						"go mod download",
					},
				},
				{
					Name:  "run-tests",
					Image: "golang:${go_version}",
					Commands: []string{
						"go test ${test_flags} -coverprofile=coverage.out ./...",
					},
				},
			},
		},

		// Kubernetes deploy template - simplified
		{
			Name:        "k8s-deploy",
			Description: "Deploy to Kubernetes cluster",
			Parameters: []Parameter{
				{Name: "namespace", Type: "string", Required: true},
				{Name: "manifests", Type: "string", Required: true},
				{Name: "kubectl_version", Type: "string", Default: "latest", Required: false},
				{Name: "wait", Type: "bool", Default: true, Required: false},
			},
			Steps: []StepTemplate{
				{
					Name:  "deploy",
					Image: "bitnami/kubectl:${kubectl_version}",
					Commands: []string{
						"kubectl apply -f ${manifests} -n ${namespace}",
						"kubectl rollout status deployment -n ${namespace}",
					},
				},
			},
		},
	}
}

// GetTemplates returns all built-in templates
func (s *StandardLibrary) GetTemplates() []*Template {
	return s.templates
}

// LoadStandardLibrary loads built-in templates into the engine
func (e *Engine) LoadStandardLibrary() error {
	for _, tmpl := range e.stdlib.GetTemplates() {
		if err := e.Register(tmpl); err != nil {
			return fmt.Errorf("failed to load template %s: %w", tmpl.Name, err)
		}
	}
	return nil
}
