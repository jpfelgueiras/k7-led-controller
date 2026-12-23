package main

import (
	"context"
	"fmt"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type status struct {
	Lamp struct {
		Connection   string `json:"connection"`
		LastExchange string `json:"last_exchange_at,omitempty"`
		LastCommand  string `json:"last_command,omitempty"`
		LastAttempt  string `json:"last_attempt_at,omitempty"`
		Verified     bool   `json:"acknowledgements_verified"`
	} `json:"lamp"`
	Output struct {
		Desired       []int  `json:"desired"`
		DesiredAt     string `json:"desired_at,omitempty"`
		LastAttempted []int  `json:"last_attempted,omitempty"`
		LastAttempt   string `json:"last_attempt_at,omitempty"`
		Unknown       bool   `json:"unknown"`
	} `json:"output"`
}

type capabilities struct {
	Capabilities map[string]bool `json:"capabilities"`
}

type schedule struct {
	Device string  `json:"device"`
	Known  bool    `json:"schedule_known"`
	Shift  int     `json:"schedule_shift_minutes"`
	Rows   [][]int `json:"schedule,omitempty"`
}

type ramp struct {
	Active    bool   `json:"active"`
	Consent   bool   `json:"consent"`
	Interval  int    `json:"interval_minutes"`
	Native    bool   `json:"native_auto"`
	Temporary *int   `json:"temporary_hour,omitempty"`
	Pending   *int   `json:"pending_hour,omitempty"`
	Attempts  *int   `json:"attempts,omitempty"`
	Stopping  *bool  `json:"stopping,omitempty"`
	Recovery  *bool  `json:"recovery_pending,omitempty"`
	Conflict  string `json:"conflict,omitempty"`
}

type master struct {
	Configured    int  `json:"configured_value"`
	OutputUnknown bool `json:"lamp_output_unknown"`
}
type change struct {
	Value int `json:"value"`
}

func (c *controller) brightness(ctx context.Context, input *change) (master, error) {
	var body any
	if input != nil {
		body = input
	}
	var result struct {
		Value *int `json:"value"`
	}
	if err := c.call(ctx, "/api/master", body, &result); err != nil {
		return master{}, err
	}
	if input != nil && (result.Value == nil || *result.Value != input.Value) {
		return master{}, errUnknown
	}
	if result.Value == nil || *result.Value < 0 || *result.Value > 200 {
		return master{}, errInvalid
	}
	return master{*result.Value, true}, nil
}

func readTool[T any](s *mcp.Server, name, description string, get func(context.Context) (T, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, T, error) {
			value, err := get(ctx)
			return nil, value, err
		})
}

func server(c *controller, write bool) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "k7-controller", Version: "1.1.0"}, nil)
	registerReefTools(s, c)
	readTool(s, "controller_status", "Lamp connection and last successful exchange, distinct from command attempts and desired channels. Actual output is unknown.", func(ctx context.Context) (status, error) {
		var v status
		err := c.call(ctx, "/api/controller/status", nil, &v)
		if err == nil && (v.Lamp.Connection == "" || !v.Output.Unknown || v.Lamp.Verified) {
			err = errInvalid
		}
		return v, err
	})
	readTool(s, "capabilities", "Controller features, independent of tools enabled here.", func(ctx context.Context) (capabilities, error) {
		var v capabilities
		err := c.call(ctx, "/api/capabilities", nil, &v)
		if err == nil && v.Capabilities == nil {
			err = errInvalid
		}
		return v, err
	})
	readTool(s, "configured_schedule", "Saved daily base schedule before shift and effects. Each row is hour, minute and six wire channels. No physical readback.", func(ctx context.Context) (schedule, error) {
		var v schedule
		if err := c.call(ctx, "/api/state", nil, &v); err != nil {
			return schedule{}, err
		}
		if !v.Known {
			v.Rows = nil
		} else {
			if len(v.Rows) != 24 {
				return schedule{}, errInvalid
			}
			for _, row := range v.Rows {
				if len(row) != 8 {
					return schedule{}, errInvalid
				}
			}
		}
		return v, nil
	})
	readTool(s, "ramp_status", "Smooth Ramp and experimental native Auto status including UTC hours, conflicts and recovery.", func(ctx context.Context) (ramp, error) {
		var v ramp
		err := c.call(ctx, "/api/ramp/status", nil, &v)
		if err == nil && v.Interval <= 0 {
			err = errInvalid
		}
		return v, err
	})
	readTool(s, "master_brightness", "Configured master brightness (0–200), independent of actual lamp output.", func(ctx context.Context) (master, error) { return c.brightness(ctx, nil) })
	if write {
		destructive := true
		mcp.AddTool(s, &mcp.Tool{
			Name:        "set_master_brightness",
			Description: "Persist controller master brightness. May affect light output. Success does not confirm lamp output. Never retry automatically.",
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: &destructive},
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"value": map[string]any{"type": "integer", "minimum": 0, "maximum": 200},
				},
				"required":             []string{"value"},
				"additionalProperties": false,
			},
		},
			func(ctx context.Context, _ *mcp.CallToolRequest, input change) (*mcp.CallToolResult, master, error) {
				v, err := c.brightness(ctx, &input)
				return nil, v, err
			})
	}
	return s
}

func main() {
	c, err := configure()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if server(c, os.Getenv("K7_ALLOW_MASTER") == "1").Run(context.Background(), &mcp.StdioTransport{}) != nil {
		fmt.Fprintln(os.Stderr, "MCP transport failed")
		os.Exit(1)
	}
}
