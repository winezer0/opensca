package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/winezer0/opensca/v3/cmd/config"
	"github.com/winezer0/opensca/v3/cmd/detail"
	"github.com/winezer0/opensca/v3/cmd/format"
	"github.com/winezer0/opensca/v3/cmd/ui"
	"github.com/winezer0/opensca/v3/opensca"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/filter"
	"github.com/winezer0/scago/dependencycache"
	"github.com/winezer0/scago/inventory"
)

var version = "3.1.11"

const (
	scanExitComplete = 0
	scanExitPartial  = 1
	scanExitFailure  = 2
	scanExitEmpty    = 3
)

var logo = `
   ___                   ____   ____    _    
  / _ \ _ __   ___ _ __ / ___| / ___|  / \   
 | | | | '_ \ / _ \ '_ \\___ \| |     / _ \  
 | |_| | |_) |  __/ | | |___) | |___ / ___ \ 
  \___/| .__/ \___|_| |_|____/ \____/_/   \_\
       |_|`

const inventoryOutputHelp = "report path, support html/json/xml/csv/sarif/sqlite/cdx/spdx/swid/dsdx; scago-json: out.scago.json; fact view: out.inventory.json"

func main() {
	os.Exit(run())
}

func run() int {

	fmt.Println(logo)
	fmt.Println("Current version:", version)

	// 处理参数
	if err := args(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return scanExitFailure
	}

	// 初始化HttpClient
	if err := initHttpClient(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return scanExitFailure
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// 检测参数
	arg := &opensca.TaskArg{DataOrigin: config.Conf().Path, InputType: config.Conf().InputType, Config: config.Conf().ScanConfig()}

	// 是否跳过压缩包检测
	if config.Conf().Optional.DirOnly {
		arg.ExtractFileFilter = func(relpath string) bool { return false }
	}
	arg.IgnoreFileFilter = filter.IgnorePatterns(scanIgnorePatterns())

	// 开启进度条
	var stopProgress func()
	if config.Conf().Optional.ProgressBar {
		stopProgress = startProgressBar(arg)
	}

	// 运行检测任务
	result := opensca.RunTask(ctx, arg)

	// 日志中记录检测结果
	if result.Error != nil {
		logs.Error(result.Error)
	}
	for _, dep := range result.Deps {
		if dep.Name != "" || len(dep.Children) > 0 {
			logs.Debugf("dependency tree:\n%s", dep.Tree(false, false))
		}
	}

	// 生成报告
	report := taskReport(result)

	// 导出报告
	if err := format.Save(report, config.Conf().Output); err != nil {
		logs.Error(err)
		if stopProgress != nil {
			stopProgress()
		}
		return 2
	}

	// 等待进度条完成
	if config.Conf().Optional.ProgressBar {
		<-time.After(time.Millisecond * 200)
		if stopProgress != nil {
			stopProgress()
		}
	}

	// 打印概览信息
	dep, vul := format.Statis(report)
	exitCode := scanExitCode(result.Error, len(report.TaskInfo.Diagnostics), reportHasComponents(report))
	status := "Complete"
	switch exitCode {
	case scanExitPartial:
		status = "incomplete"
	case scanExitFailure:
		status = "failed"
	case scanExitEmpty:
		status = "empty"
	}
	fmt.Println("\n" + status + "\n" + dep + vul)
	logs.Info("\n" + status + "\n" + dep + vul)

	// 发送检测报告
	if !config.Conf().Offline && !config.Conf().DependenciesOnly {
		if err := format.Saas(report); err != nil {
			logs.Warnf("saas report error: %s", err)
		}
	}

	// 开启ui
	if config.Conf().Optional.UI {
		ui.OpenUI(report)
	}
	return exitCode
}

func scanExitCode(scanErr error, diagnosticCount int, hasComponents bool) int {
	if scanErr != nil || diagnosticCount > 0 {
		if hasComponents {
			return scanExitPartial
		}
		return scanExitFailure
	}
	if !hasComponents {
		return scanExitEmpty
	}
	return scanExitComplete
}

func reportHasComponents(report format.Report) bool {
	root := report.DepDetailGraph
	if root == nil {
		return false
	}
	hasComponents := false
	root.ForEach(func(component *detail.DepDetailGraph) bool {
		if component != root && !component.Project && component.Name != "" {
			hasComponents = true
			return false
		}
		return true
	})
	return hasComponents
}

func args() error {

	v := false
	login := false
	cfgf := ""
	proj := "x"
	profiles := ""
	cfg := config.Conf()
	flag.Bool(inventory.FlagMavenTargetEvaluation, false, inventory.MavenTargetEvaluationHelp)
	flag.BoolVar(&v, "version", false, "-version")
	flag.BoolVar(&login, "login", false, "login to cloud server. example: -login")
	flag.StringVar(&cfgf, "config", "", "config path. example: -config config.json")
	flag.StringVar(&cfg.Path, "path", cfg.Path, "project path. example: -path project_path")
	flag.StringVar(&cfg.Output, "out", cfg.Output, inventoryOutputHelp)
	flag.StringVar(&cfg.LogFile, "log", cfg.LogFile, "-log ./my_opensca_log.txt")
	flag.StringVar(&cfg.Origin.Token, "token", "", "web token, example: -token xxxx")
	flag.StringVar(&proj, "proj", proj, "saas project id, example: -proj xxxx")
	flag.BoolVar(&cfg.Offline, "offline", cfg.Offline, "disable built-in networking; external build tools use their own network settings")
	flag.Func("build", "external build mode: auto, on, or off; independent of metadata networking", func(value string) error {
		mode := common.BuildMode(value)
		if err := mode.Validate(); err != nil {
			return err
		}
		cfg.Optional.Build = mode
		return nil
	})
	flag.StringVar(&cfg.InputType, "input-type", cfg.InputType, "auto, project, or sbom; auto excludes SBOMs when scanning directories")
	flag.StringVar(&cfg.Java.DependencyCache.Directory, dependencycache.FlagDirectory, cfg.Java.DependencyCache.Directory, "persistent Maven download cache directory")
	flag.Int64Var(&cfg.Java.DependencyCache.MaxBytes, dependencycache.FlagMaxBytes, cfg.Java.DependencyCache.MaxBytes, "download cache capacity in bytes; zero selects 5 GiB")
	flag.BoolVar(&cfg.Java.DependencyCache.Refresh, dependencycache.FlagRefresh, cfg.Java.DependencyCache.Refresh, "refresh persistent Maven download cache")
	flag.StringVar(&cfg.CacheDir, "cache-dir", cfg.CacheDir, "dependency metadata cache directory")
	flag.StringVar(&cfg.Java.LocalRepository, "maven-repo", cfg.Java.LocalRepository, "Maven local repository")
	flag.StringVar(&cfg.Java.Settings, "maven-settings", cfg.Java.Settings, "Maven user settings.xml")
	flag.StringVar(&cfg.Java.GlobalSettings, "maven-global-settings", cfg.Java.GlobalSettings, "Maven global settings.xml")
	flag.StringVar(&cfg.Java.MavenCommand, "maven-command", cfg.Java.MavenCommand, "Maven executable path")
	flag.BoolVar(&cfg.Java.AuditPublicFallback, "maven-audit-public-fallback", cfg.Java.AuditPublicFallback, "allow public release metadata after configured Maven audit routes fail; independent of build settings")
	flag.StringVar(&profiles, "profiles", "", "comma-separated Maven profiles; prefix ! to disable")
	flag.StringVar(&cfg.Java.JDK, "java-version", cfg.Java.JDK, "JDK version used for profile activation")
	flag.BoolVar(&cfg.DependenciesOnly, "deps-only", cfg.DependenciesOnly, "resolve dependencies and export reports without vulnerability lookup")
	// flag.StringVar(&cfg.Optional.Proxy, "proxy", "", "set global proxy for http requests, eg: http://127.0.0.1:7890")
	flag.Parse()

	if v {
		os.Exit(0)
	}

	var err error
	cfgf, err = config.LoadConfig(cfgf)
	if err != nil {
		return err
	}
	flag.Parse()

	cfg.Origin.Url = strings.TrimRight(cfg.Origin.Url, "/")
	if profiles != "" {
		cfg.Java.Profiles = strings.Split(profiles, ",")
	}
	if proj != "x" {
		cfg.Origin.Proj = &proj
	}

	logs.CreateLog(config.Conf().LogFile)

	logs.Infof("opensca-cli version: %s", version)
	logs.Infof("use config: %s", cfgf)

	if login {
		if err := detail.Login(); err != nil {
			fmt.Printf("login failure: %s\n", err)
		} else {
			fmt.Println("login success")
		}
	}

	return nil
}

// initHttpClient configures CLI-only audit/report traffic using the same HTTP policy.
func initHttpClient() error {
	cfg := config.Conf()
	client, err := common.NewHTTPClient(cfg.Optional.Proxy, cfg.Optional.VerifyTLS(), cfg.Offline)
	if err != nil {
		return err
	}
	common.HttpSaasClient = client
	return nil
}

func startProgressBar(arg *opensca.TaskArg) (stop func()) {

	var progress atomic.Bool
	progress.Store(true)
	var find, deps atomic.Int64
	var bar int

	go func() {
		logos := []string{`[   ]`, `[=  ]`, `[== ]`, `[===]`, `[ ==]`, `[  =]`, `[   ]`, `[  =]`, `[ ==]`, `[===]`, `[== ]`, `[=  ]`}
		for progress.Load() {
			fmt.Printf("\r%s file:%d dependencies:%d", logos[bar], find.Load(), deps.Load())
			bar = (bar + 1) % len(logos)
			<-time.After(time.Millisecond * 100)
		}
	}()

	// 记录解析过的文件及依赖
	arg.ResCallFunc = func(file *model.File, root ...*model.DepGraph) {
		find.Add(1)
		for _, dep := range root {
			dep.ForEachNode(func(p, n *model.DepGraph) bool {
				if n.Name != "" {
					deps.Add(1)
				}
				return true
			})
		}
	}

	return func() {
		progress.Store(false)
	}
}

func taskReport(r opensca.TaskResult) format.Report {

	path := config.Conf().Path
	optional := config.Conf().Optional
	r = r.ForScope(opensca.DependencyScope{ExcludeDev: !optional.SaveDev})

	absPath, _ := filepath.Abs(path)
	appName := filepath.Base(absPath)

	logs.Info("prepare report")

	report := format.Report{NativeGraphs: r.Deps}
	report.TaskInfo.ToolVersion = version
	report.TaskInfo.AppName = appName
	report.TaskInfo.Size = r.Size
	report.TaskInfo.Diagnostics = append([]string(nil), r.Diagnostics...)
	report.TaskInfo.StructuredDiagnostics = r.StructuredDiagnostics

	if r.Error != nil {
		report.TaskInfo.ErrorString = r.Error.Error()
	}

	// Merge dependency results into the report graph.
	root := &model.DepGraph{}
	if len(r.Deps) > 1 {
		for _, dep := range r.Deps {
			root.AppendChild(dep)
		}
	} else if len(r.Deps) == 1 {
		root = r.Deps[0]
	}
	report.DepDetailGraph = detail.NewDepDetailGraph(root)
	report.ForEach(func(n *detail.DepDetailGraph) bool {
		if n.Name != "" && !n.Project && n.Purl() == "" {
			// Keep identity warnings separate from parser coverage diagnostics.
			logs.Warn("component has no valid PURL: " + n.Name + "@" + n.Version)
		}
		return true
	})
	for _, issue := range report.TaskInfo.Diagnostics {
		logs.Warn(issue)
	}

	// 组件去重
	if optional.Dedup && !config.Conf().DependenciesOnly && !strings.Contains(config.Conf().Output, ".cdx.") {
		logs.Info("remove dup component")
		report.RemoveDedup()
	}

	// 去掉dev组件

	// 查询组件详情(漏洞/许可证)
	var err error
	if !config.Conf().DependenciesOnly && !config.Conf().Offline {
		err = detail.SearchDetail(report.DepDetailGraph)
	}
	if err != nil {
		logs.Warnf("database origin error: %s", err.Error())
		if report.TaskInfo.ErrorString != "" {
			report.TaskInfo.ErrorString += "\n"
		}
		report.TaskInfo.ErrorString += err.Error()
	}

	// 仅保留漏洞组件
	/*if optional.VulnOnly {
		logs.Info("remove no-vuln component")
		var deps []*detail.DepDetailGraph
		report.ForEach(func(n *detail.DepDetailGraph) bool {
			if len(n.Vulnerabilities) > 0 {
				deps = append(deps, n)
			}
			return true
		})
		for _, d := range deps {
			d.Children = nil
		}
		report.DepDetailGraph = &detail.DepDetailGraph{Children: deps}
	}*/

	end := time.Now()
	report.TaskInfo.StartTime = r.Start.Format("2006-01-02 15:04:05")
	report.TaskInfo.EndTime = end.Format("2006-01-02 15:04:05")
	report.TaskInfo.CostTime = end.Sub(r.Start).Seconds()

	return report
}

//go:embed config.json
var defaultConfig []byte

func init() {
	if err := config.RegisterDefaultConfig(defaultConfig); err != nil {
		panic(err)
	}
}
