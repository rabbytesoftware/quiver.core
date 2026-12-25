package parser

import (
	"fmt"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/compiler"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator"
)

type Parser interface {
	Arrow(
		data []byte,
	) (*domain.Arrow, error)
	Collection(
		data []byte,
		ns domain.Namespace,
	) (*domain.Collection, error)
}

type parser struct {
	translator translator.Translator
	compiler   compiler.Compiler
	ruleset    ruleset.Ruleset
}

func New(
	trs translator.Translator,
	cmp compiler.Compiler,
	rls ruleset.Ruleset,
) Parser {
	return &parser{translator: trs, compiler: cmp, ruleset: rls}
}

func (p *parser) Arrow(
	data []byte,
) (*domain.Arrow, error) {
	module, err := p.translator.Arrow(data)
	if err != nil {
		return nil, fmt.Errorf("manifold: parse arrow: %w: %w", ErrInvalidManifest, err)
	}

	if readme, ok := p.translator.ExtractReadme(data); ok {
		module.Manifest.Readme = readme
	}

	if err := p.ruleset.ValidatePrecompile(module.Manifest, module.Precompiled); err != nil {
		return nil, fmt.Errorf("manifold: parse arrow: %w: %w", ErrInvalidManifest, err)
	}

	if err := p.compiler.Compile(module.Manifest, module.Precompiled, module.Selector); err != nil {
		return nil, fmt.Errorf("manifold: parse arrow: %w: %w", ErrInvalidManifest, err)
	}

	if err := p.ruleset.ValidateCompiled(module.Manifest); err != nil {
		return nil, fmt.Errorf("manifold: parse arrow: %w: %w", ErrInvalidManifest, err)
	}

	return module.Manifest, nil
}

func (p *parser) Collection(
	data []byte,
	ns domain.Namespace,
) (*domain.Collection, error) {
	mod, err := p.translator.Collection(data)
	if err != nil {
		return nil, err
	}

	if err := p.ruleset.ValidateCollectionEntries(mod.Entries); err != nil {
		return nil, err
	}

	arrows, err := deriveArrows(mod.Entries, ns)
	if err != nil {
		return nil, err
	}

	coll := mod.Manifest
	coll.Namespace = ns
	coll.Arrows = arrows

	if err := p.ruleset.ValidateCollection(&coll); err != nil {
		return nil, err
	}
	return &coll, nil
}

func deriveArrows(
	entries []domain.CollectionArrowEntry,
	collNS domain.Namespace,
) ([]domain.CollectionArrow, error) {
	bare := collNS.BareNamespace()
	ref := collNS.Ref()
	arrows := make([]domain.CollectionArrow, len(entries))
	var err error
	for i := 0; i < len(entries) && err == nil; i++ {
		arrows[i], err = deriveArrow(entries[i], bare, ref)
	}
	if err != nil {
		return nil, err
	}
	return arrows, nil
}

func deriveArrow(
	e domain.CollectionArrowEntry,
	bare domain.Namespace,
	ref string,
) (domain.CollectionArrow, error) {
	if e.Namespace != "" {
		return domain.CollectionArrow{Namespace: domain.Namespace(e.Namespace), IsLocal: false}, nil
	}

	sourcePath := domain.Namespace(strings.Trim(e.Path, "/")).BareNamespace().String()

	auid := e.AUID
	if auid == "" {
		segments := strings.Split(sourcePath, "/")
		auid = segments[len(segments)-1]
	}
	if auid == "" {
		return domain.CollectionArrow{}, fmt.Errorf("manifold: arrow path %q produces an empty namespace segment", e.Path)
	}

	local := domain.Namespace(string(bare) + "/" + auid)
	return domain.CollectionArrow{
		Namespace:  local.WithRef(ref),
		IsLocal:    true,
		SourcePath: sourcePath,
	}, nil
}
