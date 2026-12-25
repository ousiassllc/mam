// Package graphfile hands ffmpeg its filter graph in a file. A graph grows with every cut (one with a camera move takes
// about 1,500 characters) and a command line has a limit: 32,767 characters in all on Windows.
package graphfile

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Run writes graph to a file in dir and calls run with the arguments of ffmpeg: before, the option that reads the graph
// from that file, then after.
func Run(dir, graph string, before, after []string, run func(args []string) error) error {
	path := filepath.Join(dir, "graph.txt")
	if err := os.WriteFile(path, []byte(graph), 0o600); err != nil {
		return fmt.Errorf("write filter graph: %w", err)
	}
	// ffmpeg 7.0 and later read the value of any option from a file with "-/"; older ones only have -filter_complex_script.
	args := slices.Concat(before, []string{"-/filter_complex", path}, after)
	err := run(args)
	if err != nil && strings.Contains(err.Error(), "Unrecognized option '/filter_complex'") {
		args[len(before)] = "-filter_complex_script"
		err = run(args)
	}
	if err != nil && strings.Contains(err.Error(), "Option 'dec_threads' not found") {
		if werr := os.WriteFile(path, []byte(strings.ReplaceAll(graph, oneThread, "")), 0o600); werr != nil {
			return fmt.Errorf("write filter graph: %w", werr)
		}
		err = run(args)
	}
	return err
}
