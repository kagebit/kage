package firewall

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/kagebit/kage/internal/model"
)

func files(m map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		if v, ok := m[path]; ok {
			return []byte(v), nil
		}
		return nil, fs.ErrNotExist
	}
}

var published = []model.Port{
	{HostPort: 3306, ContainerPort: 3306, Exposure: model.ExposureAll},
	{HostIP: "127.0.0.1", HostPort: 8080, ContainerPort: 80, Exposure: model.ExposureLoopback},
	{HostIP: "10.0.0.2", HostPort: 9000, ContainerPort: 9000, Exposure: model.ExposureSpecific},
}

const debian = "ID=debian\nPRETTY_NAME=\"Debian GNU/Linux 13\"\n"

func TestActiveUFWReportsPortsThatBypassIt(t *testing.T) {
	u := Host{ReadFile: files(map[string]string{osRelease: debian, ufwConf: "# comment\nENABLED=yes\nLOGLEVEL=low\n"})}
	st, err := u.Status(context.Background(), published)
	if err != nil {
		t.Fatal(err)
	}
	if st.Backend != "ufw" || !st.UFWActive || st.Unsupported != "" {
		t.Fatalf("status wrong: %+v", st)
	}
	if len(st.Bypassed) != 2 || st.Bypassed[0].HostPort != 3306 || st.Bypassed[1].HostPort != 9000 {
		t.Fatalf("only non-loopback ports bypass the firewall: %+v", st.Bypassed)
	}
}

func TestInactiveUFWBypassesNothing(t *testing.T) {
	u := Host{ReadFile: files(map[string]string{osRelease: debian, ufwConf: "ENABLED=no\n"})}
	st, _ := u.Status(context.Background(), published)
	if st.Backend != "ufw" || st.UFWActive || len(st.Bypassed) != 0 {
		t.Fatalf("status wrong: %+v", st)
	}
}

func TestNoUFWInstalled(t *testing.T) {
	u := Host{ReadFile: files(map[string]string{osRelease: "ID=ubuntu\n"})}
	st, _ := u.Status(context.Background(), published)
	if st.Backend != "none" || st.UFWActive || st.Unsupported != "" {
		t.Fatalf("status wrong: %+v", st)
	}
}

func TestOtherDistrosAreMarkedUnsupported(t *testing.T) {
	for name, release := range map[string]string{"fedora": "ID=fedora\n", "unknown": ""} {
		u := Host{ReadFile: files(map[string]string{osRelease: release, ufwConf: "ENABLED=yes\n"})}
		st, _ := u.Status(context.Background(), published)
		if st.Unsupported == "" {
			t.Errorf("%s: expected an unsupported note, got %+v", name, st)
		}
	}
	derived := Host{ReadFile: files(map[string]string{osRelease: "ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n"})}
	if st, _ := derived.Status(context.Background(), nil); st.Unsupported != "" {
		t.Errorf("Debian derivatives are supported: %+v", st)
	}
}

func TestUnreadableConfigIsAnError(t *testing.T) {
	u := Host{ReadFile: func(path string) ([]byte, error) {
		if path == osRelease {
			return []byte(debian), nil
		}
		return nil, errors.New("permission denied")
	}}
	if _, err := u.Status(context.Background(), published); err == nil {
		t.Fatal("expected an error")
	}
}
