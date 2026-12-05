package endpoint

import "testing"

func TestOperatorOfMatchesWholeLabels(t *testing.T) {
	cases := map[string]string{
		"api.amemv.com":           "字节跳动",
		"open.douyin.com":         "字节跳动",
		"lf-aihub.douyinpic.com":  "字节跳动",
		"AMEMV.COM.":              "字节跳动",
		"firebaseio.com":          "Google",
		"x.y.googleapis.com":      "Google",
		"notamemv.com":            "",
		"someone.github.io":       "",
		"bucket.s3.amazonaws.com": "",
		"amemv.com.evil.example":  "",
		"example.com":             "",
		"localhost":               "",
		"":                        "",
	}
	for host, want := range cases {
		if got := OperatorOf(host); got != want {
			t.Errorf("OperatorOf(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestCollectNamesOperatorsOfDomainsOnly(t *testing.T) {
	got := Collect([]Source{{Finding: 1, Confidence: "observed", Texts: []string{"calls https://api.amemv.com/service/2/x and 8.8.8.8:53 and https://jqlang.github.io/jq"}}})
	operators := map[string]string{}
	for _, item := range got {
		operators[item.Host] = item.Operator
	}
	if operators["api.amemv.com"] != "字节跳动" || operators["jqlang.github.io"] != "" || operators["8.8.8.8"] != "" {
		t.Fatalf("%+v", got)
	}
}

func TestOperatorTableHasNoDomainTwice(t *testing.T) {
	seen := map[string]string{}
	for operator, domains := range operatorGroups {
		for _, domain := range domains {
			if other, dup := seen[domain]; dup {
				t.Errorf("%s is listed under both %s and %s", domain, other, operator)
			}
			seen[domain] = operator
		}
	}
}
