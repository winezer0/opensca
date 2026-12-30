package java

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"

	"github.com/winezer0/opensca/v3/opensca"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/endpoint"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/java"
	"github.com/winezer0/opensca/v3/opensca/settings"
	"github.com/winezer0/opensca/v3/test/tool"
	"github.com/winezer0/scago/inventory"
)

var cases = []tool.TaskCase{

	// 使用parent属性
	{Path: "1", Result: tool.Dep("", "",
		tool.Dep3("com.foo", "demo", "1.0"),
		tool.Dep3("com.foo", "mod", "1.0",
			tool.Dep3("org.springframework", "spring-context", "4.3.6.RELEASE",
				tool.Dep3("org.springframework", "spring-aop", "4.3.6.RELEASE",
					tool.Dep3("org.springframework", "spring-beans", "4.3.6.RELEASE",
						tool.Dep3("org.springframework", "spring-core", "4.3.6.RELEASE"),
					),
					tool.Dep3("org.springframework", "spring-core", "4.3.6.RELEASE"),
				),
				tool.Dep3("org.springframework", "spring-beans", "4.3.6.RELEASE",
					tool.Dep3("org.springframework", "spring-core", "4.3.6.RELEASE"),
				),
				tool.Dep3("org.springframework", "spring-core", "4.3.6.RELEASE"),
				tool.Dep3("org.springframework", "spring-expression", "4.3.7.RELEASE",
					tool.Dep3("org.springframework", "spring-core", "4.3.6.RELEASE"),
				),
			),
		),
	)},

	// exclusion排除子依赖
	{Path: "2", Result: tool.Dep("", "",
		tool.Dep3("com.foo", "demo", "1.0"),
		tool.Dep3("com.foo", "mod", "1.0",
			tool.Dep3("org.springframework", "spring-context", "4.3.6.RELEASE",
				tool.Dep3("org.springframework", "spring-beans", "4.3.6.RELEASE",
					tool.Dep3("org.springframework", "spring-core", "4.3.6.RELEASE"),
				),
				tool.Dep3("org.springframework", "spring-core", "4.3.6.RELEASE"),
				tool.Dep3("org.springframework", "spring-expression", "4.3.7.RELEASE",
					tool.Dep3("org.springframework", "spring-core", "4.3.6.RELEASE"),
				),
			),
		),
	)},

	// dependencyManagement传递scope
	{Path: "3", Result: tool.Dep("", "",
		tool.Dep3("com.foo", "demo", "1.0"),
		tool.Dep3("com.foo", "mod", "1.0",
			tool.Dep3("org.springframework", "spring-context", "4.3.6.RELEASE",
				tool.Dep3("org.springframework", "spring-aop", "4.3.7.RELEASE",
					tool.Dep3("org.springframework", "spring-beans", "4.3.7.RELEASE",
						tool.Dep3("org.springframework", "spring-core", "4.3.7.RELEASE"),
					),
					tool.Dep3("org.springframework", "spring-core", "4.3.7.RELEASE"),
				),
				tool.Dep3("org.springframework", "spring-beans", "4.3.7.RELEASE"),
				tool.Dep3("org.springframework", "spring-core", "4.3.7.RELEASE"),
			),
		),
	)},

	// 继承parent 优先使用根pom的属性及DependencyManagement
	{Path: "4", Result: tool.Dep("", "",
		tool.Dep3("com.foo", "demo", "1.0",
			tool.Dep3("org.springframework", "spring-expression", "4.3.6.RELEASE"),
		),
		tool.Dep3("com.foo", "mod", "1.0",
			tool.Dep3("org.springframework", "spring-expression", "4.3.4.RELEASE"),
		),
	)},

	// 属性多级引用
	{Path: "5", Result: tool.Dep("", "",
		tool.Dep3("my.foo", "demo", "1.4.10",
			tool.Dep3("org.jetbrains.kotlin", "kotlin-stdlib", "1.4.10",
				tool.Dep3("org.jetbrains.kotlin", "kotlin-stdlib-common", "1.4.10"),
				tool.Dep3("org.jetbrains", "annotations", "13.0"),
			),
		),
	)},

	// import使用自身pom而非根pom中的属性
	{Path: "6", Result: tool.Dep("", "",
		tool.Dep3("my.foo", "demo", "1.4.10",
			tool.Dep3("org.jetbrains.kotlin", "kotlin-stdlib", "1.6.21",
				tool.Dep3("org.jetbrains.kotlin", "kotlin-stdlib-common", "1.6.20"),
				tool.Dep3("org.jetbrains", "annotations", "13.0"),
			),
		),
	)},

	// 同一个pom中存在厂商和组件相同的依赖时使用后声明的依赖
	{Path: "7", Result: tool.Dep("", "",
		tool.Dep3("my.foo", "demo", "1.4.10",
			tool.Dep3("org.jetbrains.kotlin", "kotlin-stdlib", "1.6.20",
				tool.Dep3("org.jetbrains.kotlin", "kotlin-stdlib-common", "1.6.20"),
				tool.Dep3("org.jetbrains", "annotations", "13.0"),
			),
		),
	)},

	// 子依赖使用本身的pom而非根pom
	{Path: "8", Result: tool.Dep("", "",
		tool.Dep3("com.foo", "mod", "1.0",
			tool.Dep3("com.alibaba.nacos", "nacos-all", "2.0.3"),
		),
		tool.Dep3("com.foo", "demo", "1.0",
			tool.Dep3("com.foo", "mod", "1.0",
				tool.Dep3("com.alibaba.nacos", "nacos-all", "2.0.3"),
			),
		),
	)},

	// 存在多个厂商和组件名相同的间接依赖时保留最新声明的
	{Path: "9", Result: tool.Dep("", "",
		tool.Dep3("my.foo", "demo", "1.0",
			tool.Dep3("org.springframework.boot", "spring-boot-starter-json", "2.7.14",
				tool.Dep3("com.fasterxml.jackson.core", "jackson-databind", "2.13.5",
					tool.Dep3("com.fasterxml.jackson.core", "jackson-annotations", "2.13.5"),
				),
			),
			tool.Dep3("com.alibaba.nacos", "nacos-client", "2.0.4",
				tool.Dep3("com.fasterxml.jackson.core", "jackson-core", "2.12.2"),
				tool.Dep3("com.fasterxml.jackson.core", "jackson-databind", "2.13.5",
					tool.Dep3("com.fasterxml.jackson.core", "jackson-core", "2.12.2"),
				),
			),
		),
	)},

	// 项目中pom属性多层传递
	{Path: "10", Result: tool.Dep("", "",
		tool.Dep3("com.foo", "demo", "1.0"),
		tool.Dep3("com.foo", "mod", "2.0"),
		tool.Dep3("com.foo", "mod2", "2.0"),
	)},

	// 支持relativePath
	{Path: "11", Result: tool.Dep("", "",
		tool.Dep3("com", "a", "2.0"),
		tool.Dep3("com", "b", "2.0",
			tool.Dep3("com", "xx", "2.0"),
		),
		tool.Dep3("com", "c", "1.0",
			tool.Dep3("com", "xx", "1.0"),
		),
		tool.Dep3("com", "d", "1.0",
			tool.Dep3("com", "xx", "1.0"),
		),
	)},

	// 间接依赖继承自身pom
	{Path: "12", Result: tool.Dep("", "",
		tool.Dep3("my.foo", "demo", "1.0",
			tool.Dep3("com.google.guava", "guava", "22.0",
				tool.Dep3("com.google.errorprone", "error_prone_annotations", "2.0.18"),
			),
		),
	)},

	// 支持profiles
	{Path: "13", Result: tool.Dep("", "",
		tool.Dep3("my.foo", "demo", "1.0",
			tool.Dep3("org.jboss.resteasy", "resteasy-jaxrs", "3.15.6.Final",
				tool.Dep3("commons-io", "commons-io", "2.10.0"),
			),
		),
	)},

	// 子依赖需要先解析变量再尝试用dependencyManagement补全
	{Path: "14", Result: tool.Dep("", "",
		tool.Dep3("my.foo", "demo", "1.0",
			tool.Dep3("org.glassfish.jaxb", "jaxb-runtime", "2.3.3-b02",
				tool.Dep3("org.glassfish.jaxb", "txw2", "2.3.3-b02"),
			),
		),
	)},

	// 直接依赖继承parent
	{Path: "15", Result: tool.Dep("", "",
		tool.Dep3("my.foo", "demo", "1.0",
			tool.Dep3("com.fasterxml.jackson.datatype", "jackson-datatype-jsr310", "2.17.0",
				tool.Dep3("com.fasterxml.jackson.core", "jackson-annotations", "2.17.0"),
				tool.Dep3("com.fasterxml.jackson.core", "jackson-core", "2.17.0"),
				tool.Dep3("com.fasterxml.jackson.core", "jackson-databind", "2.17.0",
					tool.Dep3("net.bytebuddy", "byte-buddy", "1.14.9"),
					tool.Dep3("com.fasterxml.jackson.core", "jackson-annotations", "2.17.0"),
					tool.Dep3("com.fasterxml.jackson.core", "jackson-core", "2.17.0"),
				),
			),
		),
	)},

	// 依赖的pom中DependencyManagement管理范围
	{Path: "16", Result: tool.Dep("", "",
		tool.Dep3("org.example", "demo", "1.0",
			tool.Dep3("com.aliyun", "alibabacloud-dkms-gcs-sdk", "0.5.2",
				tool.Dep3("com.aliyun", "tea-util", "0.2.18",
					tool.Dep3("com.google.code.gson", "gson", "2.8.9"),
				),
			),
		),
	)},

	// import的pom需要继承parent
	{Path: "17", Result: tool.Dep("", "",
		tool.Dep3("foo", "demo", "1.0",
			tool.Dep3("org.apache.logging.log4j", "log4j-api", "2.17.2"),
			tool.Dep3("org.apache.logging.log4j", "log4j-core", "2.17.2",
				tool.Dep3("org.apache.logging.log4j", "log4j-api", "2.17.2"),
			),
		),
	)},

	// 直接依赖优先级高于dependencyManagement
	{Path: "18", Result: tool.Dep("", "",
		tool.Dep3("foo", "demo", "1.0",
			tool.DevDep3("org.apache.logging.log4j", "log4j-core", "1.0"),
			tool.DevDep3("org.apache.logging.log4j", "log4j-core2", "2.0"),
			tool.Dep3("org.apache.logging.log4j", "log4j-core3", "3.0"),
		),
	)},
}

func Test_JavaWithStatic(t *testing.T) {
	tool.RunTaskCase(t, settings.Config{Repo: common.Repositories{Maven: []common.RepoConfig{{Url: "https://maven.aliyun.com/repository/public"}}}}, java.Sca{NotUseMvn: true})(cases)
}

func Test_JavaWithMvn(t *testing.T) {
	if os.Getenv("OPENSCA_TEST_LIVE_MAVEN") != "1" {
		t.Skip("live Maven resolution requires OPENSCA_TEST_LIVE_MAVEN=1; parser is covered by deterministic unit tests")
	}
	if _, err := exec.LookPath("mvn"); err != nil {
		t.Fatal("live Maven test requested but mvn is unavailable:", err)
	}
	tool.RunTaskCase(t, settings.Config{Optional: common.ExecutionOptions{Build: common.BuildOn}}, java.Sca{NotUseStatic: true})(nativeCases())
}

// nativeCases retains all original static assertions. Maven 3.9.9 / dependency
// plugin 3.9.0 confirms managed test dependencies in these native observations.
func nativeCases() []tool.TaskCase {
	result := append([]tool.TaskCase(nil), cases...)
	for i := range result {
		c := &result[i]
		c.Verify = verifyNativeMavenResult
		if c.Path != "3" && c.Path != "16" {
			continue
		}
		c.Result = endpoint.Project(c.Result, false)
		c.Result.ForEachNode(func(_ *model.DepGraph, parent *model.DepGraph) bool {
			if c.Path == "3" && parent.Name == "spring-context" {
				parent.AppendChild(tool.DevDep3("org.springframework", "spring-expression", "4.3.5.RELEASE",
					tool.DevDep3("org.springframework", "spring-core", "4.3.7.RELEASE")))
			}
			if c.Path == "16" && parent.Name == "alibabacloud-dkms-gcs-sdk" {
				parent.AppendChild(tool.DevDep3("com.aliyun", "tea", "1.2.3"))
			}
			return true
		})
	}
	return result
}

func verifyNativeMavenResult(t *testing.T, native opensca.TaskResult) {
	t.Helper()
	if len(native.Diagnostics) != 0 {
		t.Fatalf("native observation incomplete: %v", native.Diagnostics)
	}
	result, err := native.InventoryResult(inventory.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var read inventory.Result
	if err = json.Unmarshal(data, &read); err != nil {
		t.Fatal(err)
	}
	if len(read.Document.Relations) != len(result.Document.Relations) || len(read.Document.Nodes) != len(result.Document.Nodes) {
		t.Fatal("native paths lost during result roundtrip")
	}
	if _, err := read.ForScope(inventory.Scope{ExcludeDev: true}); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMavenExpectationsDoNotMutateStaticFixtures(t *testing.T) {
	native := nativeCases()
	for _, path := range []string{"3", "16"} {
		for i, c := range cases {
			if c.Path != path {
				continue
			}
			if native[i].Result == c.Result {
				t.Fatal("native fixture aliases static graph")
			}
			count := 0
			c.Result.ForEachNode(func(_ *model.DepGraph, node *model.DepGraph) bool {
				if node.Develop {
					count++
				}
				return true
			})
			if count != 0 {
				t.Fatalf("static expectation changed for %s", path)
			}
		}
	}
}
