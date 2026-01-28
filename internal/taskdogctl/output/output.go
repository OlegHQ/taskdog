package output

import (
	"encoding/json"
	"fmt"
	"io"
)

type NextStep struct {
	Cmd string `json:"cmd"`
	Why string `json:"why"`
}

type Response struct {
	OK        bool           `json:"ok"`
	Summary   string         `json:"summary"`
	Context   map[string]any `json:"context,omitempty"`
	Result    any            `json:"result,omitempty"`
	NextSteps []NextStep     `json:"next_steps,omitempty"`
}

type Printer struct {
	JSON bool
	Out  io.Writer
}

func (p *Printer) Print(resp Response, resultLines []string, rawOutput string) error {
	if p.Out == nil {
		return fmt.Errorf("output: nil writer")
	}

	if p.JSON {
		b, err := json.MarshalIndent(resp, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(p.Out, string(b))
		return err
	}

	status := "error"
	if resp.OK {
		status = "ok"
	}

	fmt.Fprintf(p.Out, "STATUS: %s\n", status)
	if resp.Summary != "" {
		fmt.Fprintf(p.Out, "SUMMARY: %s\n", resp.Summary)
	}
	if len(resp.Context) > 0 {
		// Keep it compact and stable.
		fmt.Fprint(p.Out, "CONTEXT:")
		first := true
		for k, v := range resp.Context {
			if first {
				fmt.Fprint(p.Out, " ")
				first = false
			} else {
				fmt.Fprint(p.Out, " ")
			}
			fmt.Fprintf(p.Out, "%s=%v", k, v)
		}
		fmt.Fprintln(p.Out)
	}

	fmt.Fprintln(p.Out, "RESULT:")
	if len(resultLines) == 0 {
		fmt.Fprintln(p.Out, "- (none)")
	} else {
		for _, l := range resultLines {
			fmt.Fprintf(p.Out, "- %s\n", l)
		}
	}

	if rawOutput != "" {
		fmt.Fprintln(p.Out, "OUTPUT:")
		fmt.Fprintln(p.Out, rawOutput)
	}

	fmt.Fprintln(p.Out, "NEXT:")
	if len(resp.NextSteps) == 0 {
		fmt.Fprintln(p.Out, "- (none)")
	} else {
		for _, ns := range resp.NextSteps {
			if ns.Why != "" {
				fmt.Fprintf(p.Out, "- %s    # %s\n", ns.Cmd, ns.Why)
			} else {
				fmt.Fprintf(p.Out, "- %s\n", ns.Cmd)
			}
		}
	}
	return nil
}
