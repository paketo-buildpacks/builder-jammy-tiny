package smoke_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/paketo-buildpacks/occam"
	"github.com/sclevine/spec"

	. "github.com/onsi/gomega"
	. "github.com/paketo-buildpacks/occam/matchers"
)

func testNodejs(t *testing.T, context spec.G, it spec.S) {
	var (
		Expect     = NewWithT(t).Expect
		Eventually = NewWithT(t).Eventually

		pack   occam.Pack
		docker occam.Docker
	)

	it.Before(func() {
		pack = occam.NewPack().WithVerbose().WithNoColor()
		docker = occam.NewDocker()
	})

	context("nodejs buildpack specified at build time", func() {
		var (
			image     occam.Image
			container occam.Container

			name   string
			source string
		)

		it.Before(func() {
			var err error
			name, err = occam.RandomName()
			Expect(err).NotTo(HaveOccurred())
		})

		it.After(func() {
			Expect(docker.Container.Remove.Execute(container.ID)).To(Succeed())
			Expect(docker.Volume.Remove.Execute(occam.CacheVolumeNames(name))).To(Succeed())
			Expect(docker.Image.Remove.Execute(image.ID)).To(Succeed())
			Expect(os.RemoveAll(source)).To(Succeed())
		})

		it("builds successfully", func() {
			var err error
			source, err = occam.Source(filepath.Join("testdata", "nodejs"))
			Expect(err).NotTo(HaveOccurred())

			// Tiny has no shell; tini does not interpret the sample start script's `&&`.
			packageJSONPath := filepath.Join(source, "package.json")
			contents, err := os.ReadFile(packageJSONPath)
			Expect(err).NotTo(HaveOccurred())

			var pkg map[string]any
			Expect(json.Unmarshal(contents, &pkg)).To(Succeed())
			scripts, ok := pkg["scripts"].(map[string]any)
			Expect(ok).To(BeTrue())
			scripts["start"] = "node server.js"
			contents, err = json.MarshalIndent(pkg, "", "  ")
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(packageJSONPath, append(contents, '\n'), os.ModePerm)).To(Succeed())

			var logs fmt.Stringer
			image, logs, err = pack.Build.
				WithPullPolicy("always").
				WithBuilder(Builder).
				WithBuildpacks(config.Tini, config.Nodejs).
				WithEnv(map[string]string{"BP_LAUNCH_WITH_TINI": "true"}).
				Execute(name, source)
			Expect(err).ToNot(HaveOccurred(), logs.String)

			container, err = docker.Container.Run.
				WithEnv(map[string]string{"PORT": "8080"}).
				WithPublish("8080").
				Execute(image.ID)
			Expect(err).NotTo(HaveOccurred())

			Eventually(container).Should(BeAvailable())

			Expect(logs).To(ContainLines(ContainSubstring("Paketo Buildpack for Node Engine")))
			Expect(logs).To(ContainLines(ContainSubstring("Paketo Buildpack for NPM Install")))
			Expect(logs).To(ContainLines(ContainSubstring("Paketo Buildpack for NPM Start")))
			Expect(logs).To(ContainLines(ContainSubstring("Paketo Buildpack for Tini")))
			Expect(logs).To(ContainLines(ContainSubstring("Using tini for process launching")))
			Expect(logs).To(ContainLines(MatchRegexp(`Selected Node Engine version \(using(?: <unknown>)?\): 26\.\d+\.\d+`)))
		})
	})
}
