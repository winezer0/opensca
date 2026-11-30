package python

import (
	"testing"

	"github.com/winezer0/opensca/v3/cmd/config"
	"github.com/winezer0/opensca/v3/opensca/model"

	"github.com/winezer0/opensca/v3/opensca/sca/python"
	"github.com/winezer0/opensca/v3/test/tool"
)

func Test_Python(t *testing.T) {
	before := *config.Conf()
	t.Cleanup(func() { *config.Conf() = before })
	config.Conf().Offline = true
	config.Conf().Optional.Dynamic = config.DynamicOff

	tool.RunTaskCase(t, python.Sca{})([]tool.TaskCase{
		{Path: "2", VersionDirectory: tool.FixedVersionDirectory{"PyPI:elasticsearch": {"8.9.0", "9.0.0"}}, Result: tool.Dep("", "", tool.Dep("", "", tool.Dep("elasticsearch", "8.9.0"), tool.Dep("elasticsearch", "9.0.0")))},

		// rquirements.txt
		{Path: "1", Result: tool.Dep("", "", tool.Dep("", "",
			tool.Dep("elasticsearch", ""),
		))},

		// Pipfile.lock
		{Path: "3", Result: tool.Dep("", "", tool.Dep("", "",
			tool.Dep("elasticsearch", "8.9.0"),
			tool.Dep("elastic-transport", "8.4.0"),
			tool.Dep("certifi", "2023.7.22"),
			tool.Dep("urllib3", "1.26.16"),
		))},
	})

	pipfile := python.ParsePipfile(model.NewFile("2/Pipfile", "2/Pipfile"))
	want := tool.Dep("", "", tool.Dep("elasticsearch", "*"))
	if tool.Diff(pipfile, want) {
		t.Fatal("Pipfile static parser returned an unexpected dependency graph")
	}

}
