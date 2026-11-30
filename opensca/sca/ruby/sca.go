package ruby

import (
	"context"

	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/filter"
)

type Sca struct{}

func (sca Sca) Language() model.Language {
	return model.Lan_Ruby
}

func (sca Sca) Filter(relpath string) bool {
	return filter.RubyGemfileLock(relpath)
}

func (sca Sca) Sca(ctx context.Context, parent *model.File, files []*model.File, call model.ResCallback) {
	for _, file := range files {
		if filter.RubyGemfileLock(file.Relpath()) {
			call(file, ParseGemfileLock(file))
		}
	}
}
