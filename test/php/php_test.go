package php

import (
	"testing"

	"github.com/winezer0/opensca/v3/opensca/sca/php"
	"github.com/winezer0/opensca/v3/opensca/settings"
	"github.com/winezer0/opensca/v3/test/tool"
)

func Test_Php(t *testing.T) {
	message := tool.Dep("psr/http-message", "2.0")
	factory := tool.Dep("psr/http-factory", "1.0.2", message)

	std := tool.Dep("", "",
		tool.Dep("opensca/test", "",
			tool.Dep("http-interop/http-factory-guzzle", "1.2.0",
				tool.Dep("guzzlehttp/psr7", "2.6.1",
					tool.Dep("ralouphie/getallheaders", "3.0.3"),
					factory, message,
				),
				factory,
			),
			message,
		),
	)

	tool.RunTaskCase(t, settings.Config{}, php.Sca{})([]tool.TaskCase{

		// composer.lock
		{Path: "1", Result: std},

		// Resolve direct constraints using the fixed test version directory.
		{Path: "2", VersionDirectory: tool.FixedVersionDirectory{"Composer:http-interop/http-factory-guzzle": {"1.2.0", "1.2.1"}, "Composer:psr/http-message": {"2.0"}}, Result: tool.Dep("", "", tool.Dep("opensca/test", "",
			tool.Dep("http-interop/http-factory-guzzle", "1.2.0"),
			tool.Dep("http-interop/http-factory-guzzle", "1.2.1"),
			tool.Dep("psr/http-message", "2.0"),
		))},
	})

}
