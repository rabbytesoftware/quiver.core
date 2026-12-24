//go:build integration

package downloads_test

import "strings"

const (
	manifestHead = `schema: "arrow@v0"
metadata:
  name: quiver-test.downloads
  description: An arrow that downloads a file
targets:
  "*":
`
	uninstallSteps = `      uninstall:
        - type: run
          title: Uninstall
          command: echo uninstalled
          timeout: 10s
          exit_on_failure: false
`
)

func fetchStep(
	url string,
	to string,
) string {
	return `        - type: fetch
          title: Download
          url: "` + url + `"
          to: "` + to + `"
          timeout: 120s
          exit_on_failure: true
`
}

func runStep(
	command string,
) string {
	return `        - type: run
          title: Run
          command: '` + command + `'
          timeout: 120s
          exit_on_failure: true
`
}

func installing(
	steps ...string,
) string {
	return manifestHead + "    lifecycle:\n      install:\n" + strings.Join(steps, "") + uninstallSteps
}

func dependingOn(
	dependency string,
	steps ...string,
) string {
	tools := "    tools:\n      - " + dependency + "\n"
	return manifestHead + tools + strings.TrimPrefix(installing(steps...), manifestHead)
}

func updating(
	steps ...string,
) string {
	return installing(runStep("echo installed")) +
		"      update:\n" + strings.Join(steps, "") +
		"      execute:\n" + runStep("sleep 3600")
}
