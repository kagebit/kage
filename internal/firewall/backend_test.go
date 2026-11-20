package firewall

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/kagebit/kage/internal/model"
)

// readOnly answers only the read-only commands kage may run and fails the test on anything
// else: a scan must never write a firewall rule.
type readOnly struct {
	t       *testing.T
	answers map[string]string // command line -> output; missing = "not found"
	calls   []string
}

var allowed = []string{"iptables --version", "iptables -w -S DOCKER-USER", "nft list ruleset"}

func (r *readOnly) run(_ context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := strings.Join(append([]string{name}, args...), " ")
	r.calls = append(r.calls, cmd)
	if stdin != nil || !slices.Contains(allowed, cmd) {
		r.t.Fatalf("a scan ran a command that is not read-only: %q", cmd)
	}
	out, ok := r.answers[cmd]
	if !ok {
		return nil, errors.New("exec: not found")
	}
	return []byte(out), nil
}

func host(t *testing.T, fs map[string]string, answers map[string]string, netAdmin bool, dockerBackend string) (Host, *readOnly) {
	r := &readOnly{t: t, answers: answers}
	return Host{
		ReadFile:      files(fs),
		Run:           r.run,
		NetAdmin:      func() bool { return netAdmin },
		DockerBackend: func(context.Context) string { return dockerBackend },
	}, r
}

const (
	nftVersion    = "iptables v1.8.11 (nf_tables)\n"
	legacyVersion = "iptables v1.8.9 (legacy)\n"
	dockerUser    = "-N DOCKER-USER\n-A DOCKER-USER -s 192.168.1.0/24 -j RETURN\n-A DOCKER-USER -j DROP\n-A DOCKER-USER -j RETURN\n"
)

func TestBackendIsDetectedWithoutRoot(t *testing.T) {
	for _, tc := range []struct {
		name          string
		files         map[string]string
		version       string
		dockerBackend string
		want          string
		wantIPTables  string
	}{
		{"iptables-nft", map[string]string{osRelease: debian}, nftVersion, "", "iptables-nft", "nf_tables"},
		{"iptables-legacy", map[string]string{osRelease: debian}, legacyVersion, "", "iptables-legacy", "legacy"},
		{"docker on nftables", map[string]string{osRelease: debian}, nftVersion, "nftables", "nftables", "nf_tables"},
		{"only a saved nftables.conf", map[string]string{osRelease: debian, nftablesConf: "flush ruleset\n"}, "", "", "nftables", ""},
		{"nothing", map[string]string{osRelease: debian}, "", "", "none", ""},
		{"UFW wins: it is what the user configures", map[string]string{osRelease: debian, ufwConf: "ENABLED=yes\n"}, nftVersion, "", "ufw", "nf_tables"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			answers := map[string]string{}
			if tc.version != "" {
				answers["iptables --version"] = tc.version
			}
			h, r := host(t, tc.files, answers, false, tc.dockerBackend)
			st, err := h.Status(context.Background(), published)
			if err != nil {
				t.Fatal(err)
			}
			if st.Backend != tc.want || st.IPTables != tc.wantIPTables || st.DockerBackend != tc.dockerBackend {
				t.Fatalf("got backend %q iptables %q docker %q", st.Backend, st.IPTables, st.DockerBackend)
			}
			if st.Rules != RulesNeedRoot || st.DockerUserRules != nil {
				t.Fatalf("without CAP_NET_ADMIN no rule is read: %+v", st)
			}
			if len(r.calls) > 1 {
				t.Fatalf("without CAP_NET_ADMIN only the version is asked: %v", r.calls)
			}
		})
	}
}

func TestWithNetAdminDockerUserIsReadReadOnly(t *testing.T) {
	h, r := host(t, map[string]string{osRelease: debian}, map[string]string{"iptables --version": nftVersion, "iptables -w -S DOCKER-USER": dockerUser}, true, "")
	st, err := h.Status(context.Background(), published)
	if err != nil {
		t.Fatal(err)
	}
	// Only a count leaves the package: Docker's -N and final RETURN are not the user's rules.
	if st.Rules != RulesRead || st.DockerUserRules == nil || *st.DockerUserRules != 2 {
		t.Fatalf("rules not read: %+v", st)
	}
	if r.calls[len(r.calls)-1] != "iptables -w -S DOCKER-USER" {
		t.Fatalf("calls: %v", r.calls)
	}
}

func TestWithNetAdminNftablesBackendReadsTheRuleset(t *testing.T) {
	h, _ := host(t, map[string]string{osRelease: debian}, map[string]string{"iptables --version": nftVersion, "nft list ruleset": "table inet filter {\n}\n"}, true, "nftables")
	st, _ := h.Status(context.Background(), nil)
	if st.Rules != RulesRead || st.DockerUserRules != nil {
		t.Fatalf("nft ruleset not read: %+v", st)
	}
}

func TestRulesThatCannotBeReadAreSaidSo(t *testing.T) {
	// No DOCKER-USER chain: Docker 29 with its nftables backend, or Docker not running.
	h, _ := host(t, map[string]string{osRelease: debian}, map[string]string{"iptables --version": nftVersion}, true, "")
	st, _ := h.Status(context.Background(), nil)
	if st.Rules != RulesFailed || st.DockerUserRules != nil {
		t.Fatalf("a failed read is not 'no rules': %+v", st)
	}
}

func TestNoRunnerRunsNothing(t *testing.T) {
	st, err := Host{ReadFile: files(map[string]string{osRelease: debian})}.Status(context.Background(), []model.Port{})
	if err != nil || st.Backend != "none" || st.Rules != RulesNeedRoot {
		t.Fatalf("got %+v %v", st, err)
	}
}

func TestHugeRuleListingsAreCapped(t *testing.T) {
	line := "-A DOCKER-USER -j DROP\n"
	huge := strings.Repeat(line, 2*MaxRuleBytes/len(line))
	h, _ := host(t, map[string]string{osRelease: debian}, map[string]string{"iptables --version": nftVersion, "iptables -w -S DOCKER-USER": huge}, true, "")
	st, _ := h.Status(context.Background(), nil)
	if st.DockerUserRules == nil || *st.DockerUserRules > MaxRuleBytes/len(line) {
		t.Fatalf("only the first %d bytes are read: %v", MaxRuleBytes, st.DockerUserRules)
	}
}
