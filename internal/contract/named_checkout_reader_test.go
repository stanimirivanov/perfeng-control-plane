package contract

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNamedCheckoutReaderPin(t *testing.T) {
	const directory = "named-checkout-reader"
	data, err := os.ReadFile(filepath.Join(directory, "lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	var lock struct {
		Repository, Commit, BundleVersion, RunManagementAPIVersion, OperationID string
		Files                                                                   map[string]struct{ Source, SHA256 string }
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		t.Fatal(err)
	}
	if lock.Repository != "https://github.com/stanimirivanov/perfeng-contracts" ||
		lock.Commit != "22d2638d4983abafe845d63a228e523bd30d2e00" || lock.BundleVersion != "0.30.0" ||
		lock.RunManagementAPIVersion != "0.7.0" || lock.OperationID != "getRunArtifactContent" {
		t.Fatal("unexpected named checkout reader contract selection")
	}
	want := map[string]string{
		"operation.json": "9d60149a0ff1aff729037e5f3a59888c14209a6ed0bc4764be3c681166b0b0f7",
		"response.json":  "f39a18fcde2b27fc47d19cfe79640c4eb477183d51bccc242975653ff6dd9bf9",
		"report-content/schemas/analysis/v1/analysis-result.schema.json": "04d281d709497c511d69fb145a8fe1d3a9f10e0ef914d50c9ee5da596548eb93",
		"report-content/examples/analysis/slo-pass-regression-fail.json": "ddea48923c2eba4c9cf1ba90c067702946094c8cc99a04ebccf5640a49993029",
	}
	if len(lock.Files) != len(want) {
		t.Fatal("unexpected named checkout reader contract inventory")
	}
	for path, digest := range want {
		if selected := lock.Files[path]; selected.SHA256 != digest || selected.Source == "" {
			t.Errorf("unexpected selection for %s", path)
		}
		var content []byte
		if strings.HasPrefix(path, "report-content/") {
			content, err = ReportContentFiles.ReadFile(path)
		} else {
			content, err = os.ReadFile(filepath.Join(directory, path))
		}
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(content)) != digest {
			t.Errorf("pinned bytes changed for %s: %v", path, err)
		}
	}
}
