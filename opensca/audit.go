package opensca

import (
	"context"

	"github.com/winezer0/opensca/v3/internal/versionaudit"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/endpoint"
	"github.com/winezer0/opensca/v3/opensca/model"
)

// AuditCandidates explicitly projects dependency declarations into audit
// candidates. Returned graphs are independent of facts; candidate versions do
// not establish transitive dependency evidence. Ordinary RunTask never calls it.
// Catalog configuration is validated only here. Context cancellation aborts
// candidate selection without substituting guessed versions into the facts.
func AuditCandidates(ctx context.Context, arg *TaskArg, facts ...*model.DepGraph) ([]*model.DepGraph, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if arg == nil {
		arg = &TaskArg{}
	}
	var directory versionaudit.Directory
	if arg.VersionDirectory != nil {
		directory = versionDirectoryAdapter{source: arg.VersionDirectory}
	} else {
		cfg, err := arg.Config.VersionAudit.Environment()
		if err != nil {
			return nil, err
		}
		cfg.Offline = cfg.Offline || arg.Config.Offline
		client, err := common.NewHTTPClient(arg.Config.Optional.Proxy, arg.Config.Optional.VerifyTLS(), cfg.Offline)
		if err != nil {
			return nil, err
		}
		defer client.CloseIdleConnections()
		if injected := common.Execution(ctx).HTTPClient; injected != nil && !cfg.Offline {
			client = injected
		}
		directory, err = cfg.Directory(client)
		if err != nil {
			return nil, err
		}
	}
	var candidates []*model.DepGraph
	for _, root := range facts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		candidates = append(candidates, endpoint.Expand(ctx, root, directory)...)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return candidates, nil
}
