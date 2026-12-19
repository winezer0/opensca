package javascript

import (
	"testing"

	"github.com/winezer0/opensca/v3/opensca/sca/javascript"
	"github.com/winezer0/opensca/v3/opensca/settings"
	"github.com/winezer0/opensca/v3/test/tool"
)

func Test_JavaScript(t *testing.T) {

	ansi := tool.Dep("strip-ansi", "6.0.1",
		tool.Dep("ansi-regex", "5.0.1"),
	)
	width := tool.Dep("string-width", "4.2.3", tool.Dep("emoji-regex", "8.0.0"), tool.Dep("is-fullwidth-code-point", "3.0.0"), ansi)

	std := tool.Dep("", "",
		tool.Dep("js-test", "1.0.1",
			tool.Dep("cliui", "6.0.0",
				width,
				ansi,
				tool.Dep("wrap-ansi", "6.2.0",
					width, ansi,
					tool.Dep("ansi-styles", "4.3.0",
						tool.Dep("color-convert", "2.0.1",
							tool.Dep("color-name", "1.1.4"),
						),
					),
				),
			),
		),
	)

	tool.RunTaskCase(t, settings.Config{}, javascript.Sca{})([]tool.TaskCase{
		// package.lock
		{Path: "1", Result: std},
		// package.lock v3
		{Path: "2", Result: std},
		// yarn.lock
		{Path: "3", Result: std},
		// node_modules
		{Path: "4", Result: std},
		// A manifest without a lockfile only provides declared constraints.
		{Path: "5", VersionDirectory: tool.FixedVersionDirectory{"NPM:cliui": {"6.0.0"}}, Result: tool.Dep("", "", tool.Dep("js-test", "1.0.1", tool.Dep("cliui", "6.0.0")))},
		// package-lock.json without package.json
		{Path: "6", Result: tool.Dep("", "", tool.Dep("lock-only-project", "2.0.0", tool.Dep("left-pad", "1.3.0")))},
	})
}
