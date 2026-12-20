package detail

import "testing"

func TestVersionlessIdentityDoesNotMatchVulnerabilities(t *testing.T) {
	origin := NewBaseOrigin()
	origin.LoadDataOrigin(VulnInfo{Vuln: &Vuln{Id: "fixture"}, Vendor: "g", Product: "a", Language: "java", Version: "[0,2]"})
	deps := []Dep{
		{Vendor: "g", Name: "a", Language: "Java", PackageType: "test-jar", Classifier: "tests"},
		{Vendor: "g", Name: "a", Version: "1", Language: "Java"},
		{Vendor: "g", Name: "a", Version: "[0,2]", Language: "Java", PackageURL: "pkg:maven/g/a@1"},
	}
	if got := (&DepDetailGraph{Dep: deps[0]}).Purl(); got != "pkg:maven/g/a?classifier=tests&type=test-jar" {
		t.Fatalf("versionless identity = %q", got)
	}
	got := origin.SearchVuln(deps)
	if len(got) != 3 || len(got[0]) != 0 || len(got[1]) != 1 || len(got[2]) != 0 {
		t.Fatalf("versionless and concrete matches = %+v", got)
	}
}
