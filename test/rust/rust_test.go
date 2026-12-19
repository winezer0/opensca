package rust

import (
	"testing"

	"github.com/winezer0/opensca/v3/opensca/sca/rust"
	"github.com/winezer0/opensca/v3/opensca/settings"
	"github.com/winezer0/opensca/v3/test/tool"
)

func Test_Rust(t *testing.T) {
	targets := tool.Dep("windows-targets", "0.48.0", tool.Dep("windows_x86_64_gnu", "0.48.0"))
	tool.RunTaskCase(t, settings.Config{}, rust.Sca{})([]tool.TaskCase{

		// Cargo.lock
		{Path: "1", Result: tool.Dep("", "",
			tool.Dep("foo", "0.1.0",
				tool.Dep("tokio", "1.28.0",
					tool.Dep("windows-sys", "0.48.0", targets),
				),
				targets,
			),
		)},
	})
}
