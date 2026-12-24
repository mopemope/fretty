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
	if !term.IsTerminal(os.Stdin.Fd()) {
		return fmt.Errorf("Select a DI in a terminal")
	}
	return selectDI(os.Stdin, out)
}

func selectDI(in io.Reader, out io.Writer) error {
	takes, err := recording.Recent(4096)
	if err != nil {
		return err
	}
	var options []string
	for _, take := range takes {
		if strings.HasSuffix(take.Path, ".di.wav") {
			options = append(options, take.Path)
			fmt.Fprintf(out, "%d  %s  %.2f s\n", len(options), filepath.Base(take.Path), float64(take.Frames)/recording.Rate)
		}
	}
	if len(options) == 0 {
		return recording.DINone
	}
	fmt.Fprintln(out, "All --allow-di MCP sessions for this user and data directory may analyze the chosen DI for 30 minutes. Hosts may send metrics and model settings to external AI. Audio and recording names stay local.")
	fmt.Fprint(out, "Choose DI number to allow (Enter cancels): ")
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
	if err := recording.SelectDI(options[n-1]); err != nil {
		return err
	}
	fmt.Fprintln(out, "Selected for 30 minutes. Revoke with fretty recording clear-di.")
	return nil
}
