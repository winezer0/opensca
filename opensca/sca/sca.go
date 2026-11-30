package sca

import (
	"context"

	"github.com/winezer0/opensca/opensca/model"
	"github.com/winezer0/opensca/opensca/sca/erlang"
	"github.com/winezer0/opensca/opensca/sca/golang"
	"github.com/winezer0/opensca/opensca/sca/groovy"
	"github.com/winezer0/opensca/opensca/sca/java"
	"github.com/winezer0/opensca/opensca/sca/javascript"
	"github.com/winezer0/opensca/opensca/sca/nuget"
	"github.com/winezer0/opensca/opensca/sca/php"
	"github.com/winezer0/opensca/opensca/sca/python"
	"github.com/winezer0/opensca/opensca/sca/ruby"
	"github.com/winezer0/opensca/opensca/sca/rust"
	"github.com/winezer0/opensca/opensca/sca/sbom"
)

type Sca interface {
	Language() model.Language
	Filter(relpath string) bool
	Sca(ctx context.Context, parent *model.File, files []*model.File, call model.ResCallback)
}

var AllSca = []Sca{
	python.Sca{},
	javascript.Sca{},
	nuget.Sca{},
	golang.Sca{},
	ruby.Sca{},
	rust.Sca{},
	erlang.Sca{},
	php.Sca{},
	java.Sca{},
	groovy.Sca{},
	sbom.Sca{},
}
