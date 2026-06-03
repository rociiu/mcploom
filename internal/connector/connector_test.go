package connector

import (
	"context"
	"testing"

	"github.com/mcploom/mcploom/internal/domain"
)

type fakeParser struct{ st domain.SourceType }

func (f fakeParser) SourceType() domain.SourceType { return f.st }
func (fakeParser) Parse(context.Context, []byte) (*Spec, error) {
	return &Spec{Title: "fake"}, nil
}

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	r.Register(fakeParser{st: domain.SourceREST})

	p, err := r.Get(domain.SourceREST)
	if err != nil {
		t.Fatalf("Get(rest): %v", err)
	}
	if p.SourceType() != domain.SourceREST {
		t.Errorf("source type = %q", p.SourceType())
	}

	if _, err := r.Get(domain.SourceGraphQL); err == nil {
		t.Error("expected error for unregistered source type")
	}
}

func TestRegistryReplace(t *testing.T) {
	r := NewRegistry()
	r.Register(fakeParser{st: domain.SourceREST})
	r.Register(fakeParser{st: domain.SourceREST}) // replace, no panic
	if _, err := r.Get(domain.SourceREST); err != nil {
		t.Fatal(err)
	}
}
