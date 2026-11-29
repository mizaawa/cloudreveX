package setting

import "testing"

func TestEmailDomainRules(t *testing.T) {
	for _, v := range []struct {
		email, allow, deny string
		want               bool
	}{{"a@EXAMPLE.org", "example.org", "", true}, {"a@sub.example.org", "example.org", "", false}, {"a@example.org", "example.org", "EXAMPLE.ORG", false}, {"a@example.net", "", "example.org", true}, {"a@xn--bcher-kva.de", "bücher.de", "", true}, {"a@example.org", "*.org", "", false}, {"a@", "", "", false}} {
		if got := AllowsEmail(v.email, v.allow, v.deny); got != v.want {
			t.Errorf("%#v got %t", v, got)
		}
	}
}
