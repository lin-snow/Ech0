package notification

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	htmltemplate "html/template"
	"path"
	"strings"
	texttemplate "text/template"
)

//go:embed templates
var templateFS embed.FS

// Renderer renders one kind in one locale. It falls back to en-US when the
// requested locale has no template.
type Renderer struct{}

func NewRenderer() *Renderer { return &Renderer{} }

// Render returns the subject, plain text, and HTML for one payload.
func (r *Renderer) Render(kind, locale string, data any) (string, string, string, error) {
	dir := templateDir(kind)
	for _, candidate := range []string{locale, "en-US"} {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		subject, err := r.render(path.Join("templates", dir, candidate+".subject.tmpl"), data, false)
		if err != nil {
			if errors.Is(err, errTemplateMissing) {
				continue
			}
			return "", "", "", fmt.Errorf("notification: render %s/%s subject: %w", kind, candidate, err)
		}
		text, err := r.render(path.Join("templates", dir, candidate+".text.tmpl"), data, false)
		if err != nil {
			return "", "", "", fmt.Errorf("notification: render %s/%s text: %w", kind, candidate, err)
		}
		html, err := r.render(path.Join("templates", dir, candidate+".html.tmpl"), data, true)
		if err != nil {
			return "", "", "", fmt.Errorf("notification: render %s/%s html: %w", kind, candidate, err)
		}
		return strings.TrimSpace(subject), strings.TrimSpace(text), strings.TrimSpace(html), nil
	}
	return "", "", "", fmt.Errorf("notification: no template for kind %q", kind)
}

var errTemplateMissing = errors.New("template missing")

func (r *Renderer) render(name string, data any, html bool) (string, error) {
	body, err := templateFS.ReadFile(name)
	if err != nil {
		return "", errTemplateMissing
	}
	var out bytes.Buffer
	if html {
		tmpl, err := htmltemplate.New(path.Base(name)).Parse(string(body))
		if err != nil {
			return "", err
		}
		if err := tmpl.Execute(&out, data); err != nil {
			return "", err
		}
		return out.String(), nil
	}
	tmpl, err := texttemplate.New(path.Base(name)).Parse(string(body))
	if err != nil {
		return "", err
	}
	if err := tmpl.Execute(&out, data); err != nil {
		return "", err
	}
	return out.String(), nil
}
