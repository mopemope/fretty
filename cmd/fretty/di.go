package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/term"
	"github.com/mopemope/fretty/internal/recording"
)

func chooseDI(out io.Writer) error {
	terminal, ok := out.(*os.File)
	if !ok || !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(terminal.Fd()) {
		return fmt.Errorf("recording select-di requires a terminal on stdin and stdout")
	}
	return selectDI(os.Stdin, out)
}

func selectDI(in io.Reader, out io.Writer) error {
	takes, err := recording.Recent(4096)
	if err != nil {
		return err
	}
	var options []recording.Take
	menu := bufio.NewWriter(out)
	for _, take := range takes {
		if strings.HasSuffix(take.Path, ".di.wav") {
			options = append(options, take)
			fmt.Fprintf(menu, "%d  %s  %.2f s\n", len(options), filepath.Base(take.Path), float64(take.Frames)/recording.Rate)
		}
	}
	if len(options) == 0 {
		return recording.DINone
	}
	fmt.Fprintln(menu, "All --allow-di MCP sessions for this user and data directory may analyze the chosen DI for 30 minutes. Hosts may send metrics and model settings to external AI. Audio and recording names stay local.")
	fmt.Fprint(menu, "Choose DI number to allow (Enter cancels): ")
	if err := menu.Flush(); err != nil {
		return err
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil {
		return err
	}
	if strings.TrimSpace(line) == "" {
		fmt.Fprintln(out, "Selection unchanged.")
		return nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(options) {
		return fmt.Errorf("Invalid DI number")
	}
	if err := options[n-1].SelectDI(); err != nil {
		return fmt.Errorf("Could not select this DI. Check the take and run fretty recording select-di again: %w", err)
	}
	fmt.Fprintln(out, "Selected for 30 minutes. Revoke with fretty recording clear-di.")
	return nil
}
