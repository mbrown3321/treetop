// Command treetop is a terminal dashboard for git worktrees and branches.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/mbrown3321/treetop/internal/ui"
)

var version = "dev"

func main() {
	dir := flag.String("C", ".", "run as if started in `dir`")
	cdMode := flag.Bool("cd", false, "draw the UI on stderr and print only the chosen worktree path on stdout (for a shell cd wrapper)")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "treetop — a dashboard for git worktrees and branches\n\nUsage: treetop [flags]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("treetop", version)
		return
	}

	var opts []tea.ProgramOption
	if *cdMode {
		opts = append(opts, tea.WithOutput(os.Stderr))
	}
	final, err := tea.NewProgram(ui.New(*dir), opts...).Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "treetop:", err)
		os.Exit(1)
	}
	m := final.(ui.Model)
	if m.Chosen == "" {
		if *cdMode {
			os.Exit(1) // nothing chosen: let the wrapper skip cd
		}
		return
	}
	if *cdMode {
		fmt.Println(m.Chosen)
	} else {
		// On a terminal the path is shown, so a hostile folder name can't send
		// escape sequences; captured output stays exact for scripts.
		if fi, err := os.Stdout.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			fmt.Println(ui.Display(m.Chosen))
		} else {
			fmt.Println(m.Chosen)
		}
		fmt.Fprintln(os.Stderr, "tip: add the shell function from the README to cd there automatically")
	}
}
