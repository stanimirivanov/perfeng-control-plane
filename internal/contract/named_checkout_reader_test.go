package contract

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
		SHA256, SharedReportContentSHA256                                       map[string]string
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		t.Fatal(err)
	}
	if lock.Repository != "https://github.com/stanimirivanov/perfeng-contracts" ||
		lock.Commit != "22d2638d4983abafe845d63a228e523bd30d2e00" || lock.BundleVersion != "0.30.0" ||
		lock.RunManagementAPIVersion != "0.7.0" || lock.OperationID != "getRunArtifactContent" {
		t.Fatal("unexpected named checkout reader contract selection")
	}
	wire := map[string]string{
		"operation.json": "9d60149a0ff1aff729037e5f3a59888c14209a6ed0bc4764be3c681166b0b0f7",
		"response.json":  "f39a18fcde2b27fc47d19cfe79640c4eb477183d51bccc242975653ff6dd9bf9",
	}
	shared := map[string]string{
		"schemas/analysis/v1/analysis-result.schema.json": "04d281d709497c511d69fb145a8fe1d3a9f10e0ef914d50c9ee5da596548eb93",
		"examples/analysis/slo-pass-regression-fail.json": "ddea48923c2eba4c9cf1ba90c067702946094c8cc99a04ebccf5640a49993029",
	}
	for _, pin := range []struct {
		selected, want map[string]string
		read           func(string) ([]byte, error)
	}{
		{lock.SHA256, wire, func(path string) ([]byte, error) {
			return os.ReadFile(filepath.Join(directory, path))
		}},
		{lock.SharedReportContentSHA256, shared, func(path string) ([]byte, error) {
			return ReportContentFiles.ReadFile("report-content/" + path)
		}},
	} {
		if len(pin.selected) != len(pin.want) {
			t.Fatal("unexpected named checkout reader contract inventory")
		}
		for path, digest := range pin.want {
			if pin.selected[path] != digest {
				t.Errorf("unexpected selection for %s", path)
			}
			content, err := pin.read(path)
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(content)) != digest {
				t.Errorf("pinned bytes changed for %s: %v", path, err)
			}
		}
	}
}
