package app

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"deckreel/frontend"
)

// Wails exposes the bound type as window.go.<package>.<type>.
func TestFrontendBindings(t *testing.T) {
	for _, name := range []string{"index.html", "style.css", "app.js"} {
		data, err := frontend.Assets.ReadFile(name)
		if err != nil || len(data) == 0 {
			t.Fatalf("%s: empty or missing (%v)", name, err)
		}
	}
	js, err := frontend.Assets.ReadFile("app.js")
	if err != nil {
		t.Fatal(err)
	}
	bound := reflect.TypeOf(&App{})
	namespace := "window.go." + bound.Elem().String()
	if !strings.Contains(string(js), namespace+";") {
		t.Fatalf("missing binding for %s", namespace)
	}
	calls := regexp.MustCompile(`\bapi\.(\w+)\(`).FindAllSubmatch(js, -1)
	if len(calls) == 0 {
		t.Fatal("no frontend calls found")
	}
	for _, call := range calls {
		if _, ok := bound.MethodByName(string(call[1])); !ok {
			t.Errorf("missing Go method %s.%s", namespace, call[1])
		}
	}
}
