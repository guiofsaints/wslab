// Command wslabdeploy renders the Kubernetes objects of one environment from
// explicit render inputs and validates rendered objects offline. It never
// reads a kubeconfig or contacts a cluster or registry.
//
//	wslabdeploy render -inputs F -out DIR   write DIR/<environment-id>.yaml
//	wslabdeploy check  -inputs F [-dir DIR] validate DIR/<environment-id>.yaml,
//	                                       or a fresh in-memory render without -dir
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/guiofsaints/wslab/internal/platform/deployment"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "wslabdeploy:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || (args[0] != "render" && args[0] != "check") {
		return errors.New("usage: wslabdeploy render -inputs F -out DIR | check -inputs F [-dir DIR]")
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	inputs := fs.String("inputs", "", "render-inputs file")
	out := fs.String("out", "", "output directory (render)")
	dir := fs.String("dir", "", "directory with a rendered <environment-id>.yaml (check)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *inputs == "" || fs.NArg() > 0 || (args[0] == "render" && (*out == "" || *dir != "")) || (args[0] == "check" && *out != "") {
		return errors.New("usage: wslabdeploy render -inputs F -out DIR | check -inputs F [-dir DIR]")
	}
	plan, err := deployment.LoadInputs(*inputs)
	if err != nil {
		return err
	}
	stack, err := deployment.RenderStack(plan)
	if err != nil {
		return err
	}
	data, err := deployment.Marshal(plan, append(deployment.Render(plan), stack...))
	if err != nil {
		return err
	}
	name := plan.Inputs.Environment.ID + ".yaml"
	if args[0] == "render" {
		if err := os.MkdirAll(*out, 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(*out, name), data, 0o600); err != nil {
			return err
		}
		fmt.Printf("rendered %s (deployable: %t)\n", filepath.Join(*out, name), plan.Deployable())
		return nil
	}
	if *dir != "" {
		if data, err = os.ReadFile(filepath.Join(*dir, name)); err != nil { //nolint:gosec // operator-selected directory
			return err
		}
	}
	objs, err := deployment.ParseManifests(data)
	if err != nil {
		return err
	}
	if err := deployment.Check(plan, objs); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	fmt.Printf("ok %s: %d objects valid (deployable: %t, pending: %v)\n", name, len(objs), plan.Deployable(), plan.Pending)
	return nil
}
