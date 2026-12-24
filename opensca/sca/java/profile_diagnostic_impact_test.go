package java

import (
	"context"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestProfileUnknownCoverageImpact(t *testing.T) {
	for _, tc := range []struct {
		name, body, sibling string
		external, partial   bool
	}{
		{"build only", `<build><plugins/></build>`, "", false, false},
		{"no dependency model fields", `<reporting/>`, "", false, false},
		{"properties may be inherited", `<properties><library.version>2</library.version></properties>`, "", false, true},
		{"dependency declaration", `<dependencies><dependency><groupId>g</groupId><artifactId>lib</artifactId><version>1</version></dependency></dependencies>`, "", false, true},
		{"repository changes lookup", `<repositories><repository><id>private</id><url>https://repo.invalid</url></repository></repositories>`, "", false, true},
		{"source modules", `<modules><module>child</module></modules>`, "", false, true},
		{"external reactor modules", `<modules><module>child</module></modules>`, "", true, false},
		{"suppresses default dependency", `<build/>`, `<profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><dependencies><dependency><groupId>g</groupId><artifactId>lib</artifactId><version>1</version></dependency></dependencies></profile>`, false, true},
		{"suppresses default property", `<build/>`, `<profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><properties><library.version>1</library.version></properties></profile>`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), dependencyModelKey{}, tc.external)
			pom := ReadPom(ctx, strings.NewReader(`<project><groupId>g</groupId><artifactId>root</artifactId><version>1</version><profiles><profile><id>unknown</id><activation><file><exists>target-marker</exists></file></activation>`+tc.body+`</profile>`+tc.sibling+`</profiles></project>`))
			var found []inventory.Diagnostic
			for _, d := range pom.Diagnostics {
				if d.Code == inventory.DiagnosticProfileActivationUnknown {
					found = append(found, d)
				}
			}
			if len(found) != 1 {
				t.Fatalf("diagnostics=%+v", pom.Diagnostics)
			}
			d := found[0]
			if d.Incomplete() != tc.partial || d.Profile != "unknown" || d.POM != "g:root:1" || len(d.UnknownConditions) == 0 {
				t.Fatalf("diagnostic=%+v", d)
			}
			if !tc.partial && (d.Severity != inventory.DiagnosticSeverityInfo || d.Category != inventory.DiagnosticPolicy || len(pom.Issues) != 0) {
				t.Fatalf("informational uncertainty became legacy coverage: %+v issues=%v", d, pom.Issues)
			}
		})
	}
}
