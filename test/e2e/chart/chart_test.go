// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package chart_test renders the server's Helm chart with the pinned Helm
// program, without a cluster or the network.
package chart_test

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
	"go.yaml.in/yaml/v3"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

const data = "test/e2e/chart/testdata"

// scripts runs one script of testdata. Its helm command is the pinned Helm
// program, $CHART the chart, and $DATA the folder testdata.
func scripts(t *testing.T, name string) {
	t.Helper()

	program := os.Getenv("HELM")
	if program == "none" {
		t.Skip("no Helm is pinned for this system")
	}

	chart, err := filepath.Abs("deploy/helm/afakt-server")
	if err != nil {
		t.Fatal(err)
	}

	folder, err := filepath.Abs(data)
	if err != nil {
		t.Fatal(err)
	}

	var params testscript.Params

	params.Files = []string{filepath.Join(folder, name+".txt")}
	params.Cmds = map[string]func(*testscript.TestScript, bool, []string){
		"helm": testkit.Command("helm", testkit.Binary(t, program)),
	}
	params.Setup = func(env *testscript.Env) error {
		env.Setenv("CHART", chart)
		env.Setenv("DATA", folder)

		// Helm writes to no folder of the person who runs the test.
		for _, variable := range []string{"HELM_CACHE_HOME", "HELM_CONFIG_HOME", "HELM_DATA_HOME"} {
			env.Setenv(variable, env.WorkDir)
		}

		return nil
	}

	testscript.Run(t, params)
}

func TestChartRefusesValues(t *testing.T) {
	t.Parallel()

	scripts(t, "refuses")
}

func TestChartLint(t *testing.T) {
	t.Parallel()

	scripts(t, "lint")
}

func decode(t *testing.T, text []byte) []map[string]any {
	t.Helper()

	var objects []map[string]any

	for documents := yaml.NewDecoder(bytes.NewReader(text)); ; {
		var object map[string]any

		err := documents.Decode(&object)
		if errors.Is(err, io.EOF) {
			return objects
		}

		if err != nil {
			t.Fatal(err)
		}

		objects = append(objects, object)
	}
}

type pod struct {
	Automount    *bool  `yaml:"automountServiceAccountToken"`
	ServiceLinks *bool  `yaml:"enableServiceLinks"`
	Security     fields `yaml:"securityContext"`
	Containers   []struct {
		Image    string   `yaml:"image"`
		Security fields   `yaml:"securityContext"`
		EnvFrom  []fields `yaml:"envFrom"`
		Env      []struct {
			Name  string `yaml:"name"`
			Value string `yaml:"value"`
			From  fields `yaml:"valueFrom"`
		} `yaml:"env"`
		Mounts []struct {
			Name string `yaml:"name"`
			Path string `yaml:"mountPath"`
		} `yaml:"volumeMounts"`
	} `yaml:"containers"`
	InitContainers []fields `yaml:"initContainers"`
	Volumes        []fields `yaml:"volumes"`
	// Others has the fields that aren't named above, such as hostNetwork.
	Others fields `yaml:",inline"`
}

type fields = map[string]any

func TestChartObjects(t *testing.T) {
	t.Parallel()

	// The script proves that Helm renders the expected files, byte for byte.
	scripts(t, "renders")

	checksums := map[string]string{}

	for _, name := range []string{"small", "full"} {
		want, err := fs.ReadFile(os.DirFS(data), name+".yaml")
		if err != nil {
			t.Fatal(err)
		}

		var values struct {
			Config string `yaml:"config"`
		}

		text, err := fs.ReadFile(os.DirFS(data), name+".values.yaml")
		if err == nil {
			err = yaml.Unmarshal(text, &values)
		}

		if err != nil {
			t.Fatal(err)
		}

		checksums[checkObjects(t, decode(t, want), values.Config)] = name
	}

	if len(checksums) != 2 {
		t.Errorf("another config.toml keeps the pod's checksum: %v", checksums)
	}
}

// checkObjects checks what has to hold for any values, whatever the expected files
// say. It returns the checksum that restarts the pod.
func checkObjects(t *testing.T, objects []map[string]any, config string) string {
	t.Helper()

	var checksum string

	for _, object := range objects {
		switch object["kind"] {
		case "ConfigMap":
			if !reflect.DeepEqual(object["data"], fields{"config.toml": config}) {
				t.Errorf("the ConfigMap holds %v, not the value config", object["data"])
			}
		case "ServiceAccount":
			if object["automountServiceAccountToken"] != false {
				t.Error("the ServiceAccount mounts its token")
			}
		case "Deployment":
			checksum = checkDeployment(t, object)
		}
	}

	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(checksum) {
		t.Errorf("checksum/config is %q", checksum)
	}

	return checksum
}

// checkDeployment returns the checksum of the pod that it checks.
func checkDeployment(t *testing.T, object fields) string {
	t.Helper()

	var deployment struct {
		Spec struct {
			Template struct {
				Metadata struct {
					Annotations map[string]string `yaml:"annotations"`
				} `yaml:"metadata"`
				Spec pod `yaml:"spec"`
			} `yaml:"template"`
		} `yaml:"spec"`
	}

	text, err := yaml.Marshal(object)
	if err == nil {
		err = yaml.Unmarshal(text, &deployment)
	}

	if err != nil {
		t.Fatal(err)
	}

	checkPod(t, deployment.Spec.Template.Spec)

	return deployment.Spec.Template.Metadata.Annotations["checksum/config"]
}

func check(t *testing.T, holds bool, what string) {
	t.Helper()

	if !holds {
		t.Error("the pod breaks: " + what)
	}
}

// checkPod checks the restricted standard for pods, and that each Secret reaches
// the server as a file that only its user and group read.
func checkPod(t *testing.T, spec pod) {
	t.Helper()

	check(t, spec.Automount != nil && !*spec.Automount, "no token")
	check(t, spec.ServiceLinks != nil && !*spec.ServiceLinks, "no service links")

	for _, namespace := range []string{"hostNetwork", "hostPID", "hostIPC"} {
		check(t, spec.Others[namespace] == nil, "no "+namespace)
	}

	check(t, reflect.DeepEqual(spec.Security, fields{
		"runAsNonRoot": true, "runAsUser": 65532, "runAsGroup": 65532, "fsGroup": 65532,
		"seccompProfile": fields{"type": "RuntimeDefault"},
	}), "the user, group and seccomp profile")
	check(t, len(spec.Containers) == 1 && len(spec.InitContainers) == 0, "one container")
	checkContainers(t, spec, checkVolumes(t, spec.Volumes))
}

// checkVolumes returns the names of the volumes that hold a Secret.
func checkVolumes(t *testing.T, volumes []fields) map[string]bool {
	t.Helper()

	secrets := map[string]bool{}

	for _, volume := range volumes {
		name, _ := volume["name"].(string)
		secret, isSecret := volume["secret"].(fields)
		_, isConfig := volume["configMap"]
		_, isEmpty := volume["emptyDir"]

		check(t, len(volume) == 2 && (isSecret || isConfig || isEmpty), "volume types")

		if isSecret {
			secrets[name] = true

			check(t, secret["defaultMode"] == 0o440, "Secret files with the mode 0440")
		}
	}

	return secrets
}

func checkContainers(t *testing.T, spec pod, secrets map[string]bool) {
	t.Helper()

	for _, container := range spec.Containers {
		check(t, regexp.MustCompile(`^[^@]+@sha256:[0-9a-f]{64}$`).MatchString(container.Image),
			"an image by digest")
		check(t, reflect.DeepEqual(container.Security, fields{
			"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
			"capabilities": fields{"drop": []any{"ALL"}},
		}), "no privileges, no capabilities and a read-only root")
		check(t, len(container.EnvFrom) == 0, "no variables from a whole object")

		paths := map[string]bool{}
		for _, mount := range container.Mounts {
			paths[mount.Path] = secrets[mount.Name]
		}

		for _, variable := range container.Env {
			_, field := variable.From["fieldRef"]
			check(t, variable.From == nil || field, variable.Name+" without a Secret's content")

			if strings.HasSuffix(variable.Name, "_FILE") {
				folder := filepath.Dir(variable.Value)
				check(t, paths[folder], variable.Name+" names a mounted Secret")
			}
		}
	}
}
