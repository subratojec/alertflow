package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	_ "time/tzdata"

	"github.com/alertflow/backend/pkg/engine"
	"github.com/spf13/cobra"
)

var eng = engine.NewEngine()

var rootCmd = &cobra.Command{
	Use:   "alertflow",
	Short: "AlertFlow is an Alertmanager Route Visualizer & CI Checker",
}

var checkCmd = &cobra.Command{
	Use:   "check [config.yml]",
	Short: "Check an Alertmanager config for valid routing",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		content, err := os.ReadFile(args[0])
		if err != nil {
			fmt.Printf("Error reading file: %v\n", err)
			os.Exit(1)
		}

		res, err := eng.Validate(string(content))
		if err != nil {
			fmt.Printf("Internal error validating config: %v\n", err)
			os.Exit(1)
		}

		if !res.Valid {
			fmt.Println("Validation failed with errors:")
			for _, e := range res.Errors {
				fmt.Printf(" - %s\n", e.Message)
			}
			os.Exit(1)
		}

		if len(res.Warnings) > 0 {
			fmt.Println("Config is valid but has warnings:")
			for _, w := range res.Warnings {
				fmt.Printf(" - %s\n", w.Message)
			}
			failOnWarning, _ := cmd.Flags().GetBool("fail-on-warning")
			if failOnWarning {
				os.Exit(2)
			}
		} else {
			fmt.Println("Config is valid.")
		}
	},
}

type alertDiff struct {
	Index        int
	Labels       map[string]string
	OldReceivers []string
	NewReceivers []string
	OldInhibited bool
	NewInhibited bool
	OldMuted     bool
	NewMuted     bool
}

func runDiff(oldConfig, newConfig string, sampleAlerts []map[string]string, simTime string) ([]alertDiff, error) {
	if len(sampleAlerts) == 0 {
		return nil, fmt.Errorf("sample alerts file must contain at least one alert")
	}

	oldRes, err := eng.Simulate(engine.SimulateRequest{
		Config: oldConfig,
		Alerts: sampleAlerts,
		Time:   simTime,
	})
	if err != nil {
		return nil, fmt.Errorf("error simulating old config: %w", err)
	}

	newRes, err := eng.Simulate(engine.SimulateRequest{
		Config: newConfig,
		Alerts: sampleAlerts,
		Time:   simTime,
	})
	if err != nil {
		return nil, fmt.Errorf("error simulating new config: %w", err)
	}

	if len(oldRes.Results) != len(sampleAlerts) || len(newRes.Results) != len(sampleAlerts) {
		return nil, fmt.Errorf("unexpected simulation result count: got %d (old) and %d (new) for %d alerts", len(oldRes.Results), len(newRes.Results), len(sampleAlerts))
	}

	var diffs []alertDiff
	for i, alert := range sampleAlerts {
		oldItem := oldRes.Results[i]
		newItem := newRes.Results[i]

		oldCopy := append([]string(nil), oldItem.ReceiversNotified...)
		newCopy := append([]string(nil), newItem.ReceiversNotified...)
		slices.Sort(oldCopy)
		slices.Sort(newCopy)

		if !slices.Equal(oldCopy, newCopy) || oldItem.Inhibited != newItem.Inhibited || oldItem.Muted != newItem.Muted {
			diffs = append(diffs, alertDiff{
				Index:        i,
				Labels:       alert,
				OldReceivers: oldItem.ReceiversNotified,
				NewReceivers: newItem.ReceiversNotified,
				OldInhibited: oldItem.Inhibited,
				NewInhibited: newItem.Inhibited,
				OldMuted:     oldItem.Muted,
				NewMuted:     newItem.Muted,
			})
		}
	}

	return diffs, nil
}

var diffCmd = &cobra.Command{
	Use:   "diff [old.yml] [new.yml]",
	Short: "Diff routing behavior between two configs",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		alertsFile, _ := cmd.Flags().GetString("alerts")
		if alertsFile == "" {
			fmt.Fprintln(os.Stderr, "Error: --alerts flag is required for diffing")
			os.Exit(1)
		}

		simTime, _ := cmd.Flags().GetString("time")

		alertsData, err := os.ReadFile(alertsFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading alerts file: %v\n", err)
			os.Exit(1)
		}

		var sampleAlerts []map[string]string
		if err := json.Unmarshal(alertsData, &sampleAlerts); err != nil {
			fmt.Fprintf(os.Stderr, "Error parsing alerts JSON: %v\n", err)
			os.Exit(1)
		}

		oldContent, err := os.ReadFile(args[0])
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading old config: %v\n", err)
			os.Exit(1)
		}

		newContent, err := os.ReadFile(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading new config: %v\n", err)
			os.Exit(1)
		}

		diffs, err := runDiff(string(oldContent), string(newContent), sampleAlerts, simTime)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(2)
		}

		if len(diffs) == 0 {
			fmt.Println("No routing differences found for the provided sample alerts.")
			return
		}

		for _, d := range diffs {
			fmt.Printf("Diff found for alert %d %v:\n", d.Index+1, d.Labels)
			fmt.Printf("  Old receivers: %v\n", d.OldReceivers)
			fmt.Printf("  New receivers: %v\n", d.NewReceivers)
			if d.OldInhibited != d.NewInhibited {
				fmt.Printf("  Inhibited: %t -> %t\n", d.OldInhibited, d.NewInhibited)
			}
			if d.OldMuted != d.NewMuted {
				fmt.Printf("  Muted: %t -> %t\n", d.OldMuted, d.NewMuted)
			}
		}
		os.Exit(1)
	},
}

var mermaidCmd = &cobra.Command{
	Use:   "mermaid [config.yml]",
	Short: "Export routing tree as Mermaid flowchart TD",
	Long:  "Export routing trees directly as Mermaid Markdown format (flowchart TD) for embedding into GitHub/GitLab pull requests, runbooks, and RFCs.",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		content, err := os.ReadFile(args[0])
		if err != nil {
			fmt.Printf("Error reading file: %v\n", err)
			os.Exit(1)
		}

		markdown, _ := cmd.Flags().GetBool("markdown")
		outputFile, _ := cmd.Flags().GetString("output")
		alertsFile, _ := cmd.Flags().GetString("alerts")
		simTime, _ := cmd.Flags().GetString("time")

		var res string
		if alertsFile != "" {
			alertsData, err := os.ReadFile(alertsFile)
			if err != nil {
				fmt.Printf("Error reading alerts file: %v\n", err)
				os.Exit(1)
			}
			var sampleAlerts []map[string]string
			if err := json.Unmarshal(alertsData, &sampleAlerts); err != nil {
				fmt.Printf("Error parsing alerts JSON: %v\n", err)
				os.Exit(1)
			}

			tree, err := eng.BuildTree(string(content))
			if err != nil {
				fmt.Printf("Error building routing tree: %v\n", err)
				os.Exit(1)
			}

			simRes, err := eng.Simulate(engine.SimulateRequest{
				Config: string(content),
				Alerts: sampleAlerts,
				Time:   simTime,
			})
			if err != nil {
				fmt.Printf("Error simulating alerts: %v\n", err)
				os.Exit(1)
			}

			var sb strings.Builder
			for i, r := range simRes.Results {
				diagram := eng.ToMermaidSimulation(tree, &r)
				if markdown {
					sb.WriteString(fmt.Sprintf("### Simulation: Alert %d\n```mermaid\n%s```\n\n", i+1, diagram))
				} else {
					sb.WriteString(diagram)
					sb.WriteString("\n")
				}
			}
			res = sb.String()
		} else {
			if markdown {
				res, err = eng.ExportMermaidMarkdown(string(content))
			} else {
				res, err = eng.ExportMermaid(string(content))
			}
			if err != nil {
				fmt.Printf("Error generating Mermaid diagram: %v\n", err)
				os.Exit(1)
			}
		}

		if outputFile != "" {
			if err := os.WriteFile(outputFile, []byte(res), 0644); err != nil {
				fmt.Printf("Error writing to output file: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Successfully exported Mermaid diagram to %s\n", outputFile)
		} else {
			fmt.Print(res)
		}
	},
}

var exportCmd = &cobra.Command{
	Use:   "export [config.yml]",
	Short: "Export routing tree to various diagram formats",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		format, _ := cmd.Flags().GetString("format")
		if format != "mermaid" {
			fmt.Printf("Unsupported format %q. Supported formats: mermaid\n", format)
			os.Exit(1)
		}
		mermaidCmd.Run(cmd, args)
	},
}

func init() {
	checkCmd.Flags().Bool("fail-on-warning", false, "Exit with code 2 if warnings are found")
	diffCmd.Flags().String("alerts", "", "Path to sample alerts JSON file")
	diffCmd.Flags().String("time", "", "RFC3339 timestamp to evaluate mute/active time intervals deterministically")

	mermaidCmd.Flags().BoolP("markdown", "m", false, "Wrap output in Markdown code block (```mermaid ... ```)")
	mermaidCmd.Flags().StringP("output", "o", "", "Write diagram output to file instead of stdout")
	mermaidCmd.Flags().String("alerts", "", "Path to sample alerts JSON file to export simulation flow diagram")
	mermaidCmd.Flags().String("time", "", "RFC3339 timestamp to evaluate mute/active time intervals deterministically (with --alerts)")

	exportCmd.Flags().StringP("format", "f", "mermaid", "Export format (currently supports 'mermaid')")
	exportCmd.Flags().BoolP("markdown", "m", false, "Wrap output in Markdown code block (```mermaid ... ```)")
	exportCmd.Flags().StringP("output", "o", "", "Write diagram output to file instead of stdout")
	exportCmd.Flags().String("alerts", "", "Path to sample alerts JSON file to export simulation flow diagram")
	exportCmd.Flags().String("time", "", "RFC3339 timestamp to evaluate mute/active time intervals deterministically (with --alerts)")

	rootCmd.AddCommand(checkCmd)
	rootCmd.AddCommand(diffCmd)
	rootCmd.AddCommand(mermaidCmd)
	rootCmd.AddCommand(exportCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
