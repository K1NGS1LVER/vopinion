package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"vopinion/internal/api"
	"vopinion/internal/domain"
	"vopinion/internal/embed"
	"vopinion/internal/eval"
	"vopinion/internal/llm"
	"vopinion/internal/mcp"
	"vopinion/internal/media"
	srvpkg "vopinion/internal/server"
	"vopinion/internal/sim"
	"vopinion/internal/store"
	"vopinion/internal/tui"
	"vopinion/internal/web"
)

func main() {
	if err := rootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "vopinion",
		Short:         "AI-agent Twitter/X simulator",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(serveCmd(), seedCmd(), spikeCmd(), turnCmd(), runCmd(), evalCmd(), tuiCmd(), userCmd(), tokenCmd(), mcpCmd(), replayCmd(), stopCmd())
	return root
}

func replayCmd() *cobra.Command {
	var dbPath, into string
	var verify, force bool
	cmd := &cobra.Command{
		Use:   "replay",
		Short: "Replay recorded decisions into a fresh database",
		RunE: func(cmd *cobra.Command, args []string) error {
			src, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer src.Close()

			if _, err := os.Stat(into); err == nil && !force {
				return fmt.Errorf("target %q already exists; pass --force to overwrite", into)
			}
			for _, suffix := range []string{"", "-wal", "-shm"} {
				_ = os.Remove(into + suffix)
			}

			dst, err := store.Open(into)
			if err != nil {
				return err
			}
			defer dst.Close()
			if err := store.Seed(dst); err != nil {
				return err
			}

			deps := &sim.Deps{Store: dst, Embedder: embed.NewHash(64)}
			replayed, err := sim.Replay(cmd.Context(), src, dst, deps)
			if err != nil {
				return err
			}
			original, err := sim.LoadDecisions(src, 100000)
			if err != nil {
				return err
			}

			fmt.Printf("replay: decisions=%d actions=%d\n",
				len(replayed), len(sim.FlattenDecisions(replayed)))

			if verify {
				if err := sim.CompareDecisions(original, replayed); err != nil {
					return err
				}
				fmt.Println("replay: verified identical action sequence")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "data/vopinion.db", "source sqlite path with recorded decisions")
	cmd.Flags().StringVar(&into, "into", "data/replay.db", "target sqlite path (created fresh)")
	cmd.Flags().BoolVar(&verify, "verify", true, "compare the replay against the recorded run")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite the target if it exists")
	return cmd
}

func buildMediaChain(localCmd string) media.Chain {
	var chain media.Chain
	if localCmd != "" {
		chain = append(chain, media.Command{Bin: "/bin/sh", Args: []string{"-c", localCmd}})
	}
	if id, token := os.Getenv("CLOUDFLARE_ACCOUNT_ID"), os.Getenv("CLOUDFLARE_API_TOKEN"); id != "" && token != "" {
		chain = append(chain, media.Cloudflare{AccountID: id, Token: token})
	}
	if key := os.Getenv("TOGETHER_API_KEY"); key != "" {
		chain = append(chain, media.Together{APIKey: key})
	}
	chain = append(chain, media.Library{})
	return chain
}

func mcpCmd() *cobra.Command {
	var dbPath, actor string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Serve the MCP tool interface over stdio",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return mcp.RunStdio(ctx, st, actor)
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "data/vopinion.db", "sqlite path")
	cmd.Flags().StringVar(&actor, "as", "mayachen", "handle to act as")
	return cmd
}

func userCmd() *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{Use: "user", Short: "Manage human accounts"}

	var handle, password, display string
	add := &cobra.Command{
		Use:   "add",
		Short: "Create or update a human account",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			handle = strings.ToLower(strings.TrimSpace(handle))
			if len(handle) < 3 {
				return fmt.Errorf("handle must be at least 3 characters")
			}
			if len(password) < 8 {
				return fmt.Errorf("password must be at least 8 characters")
			}
			hash, err := store.HashPassword(password)
			if err != nil {
				return err
			}

			acct, err := st.AccountByHandle(handle)
			if err == nil {
				if err := st.SetPasswordHash(acct.ID, hash); err != nil {
					return err
				}
				fmt.Printf("updated password for @%s\n", acct.Handle)
				return nil
			}

			if display == "" {
				display = handle
			}
			acct = domain.Account{
				ID:           domain.NewID("a"),
				Handle:       handle,
				DisplayName:  display,
				Kind:         domain.KindHuman,
				PasswordHash: hash,
				CreatedAt:    time.Now(),
			}
			if err := st.CreateAccount(acct); err != nil {
				return err
			}
			fmt.Printf("created human @%s\n", acct.Handle)
			return nil
		},
	}
	add.Flags().StringVar(&handle, "handle", "", "handle")
	add.Flags().StringVar(&password, "password", "", "password (min 8 chars)")
	add.Flags().StringVar(&display, "name", "", "display name")
	_ = add.MarkFlagRequired("handle")
	_ = add.MarkFlagRequired("password")

	cmd.PersistentFlags().StringVar(&dbPath, "db", "data/vopinion.db", "sqlite path")
	cmd.AddCommand(add)
	return cmd
}

func tokenCmd() *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{Use: "token", Short: "Manage agent API tokens"}

	var issueAgent, issueLabel string
	issue := &cobra.Command{
		Use:   "issue",
		Short: "Issue a bearer token for an agent",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			acct, err := st.AccountByHandle(issueAgent)
			if err != nil {
				return fmt.Errorf("agent %q: %w", issueAgent, err)
			}
			if acct.Kind != domain.KindAgent {
				return fmt.Errorf("@%s is not an agent", issueAgent)
			}
			token, err := st.IssueAgentToken(acct.ID, issueLabel)
			if err != nil {
				return err
			}
			fmt.Printf("token for @%s [%s]:\n%s\n", acct.Handle, issueLabel, token)
			fmt.Println("store this now; it is not recoverable")
			return nil
		},
	}
	issue.Flags().StringVar(&issueAgent, "agent", "", "agent handle")
	issue.Flags().StringVar(&issueLabel, "label", "default", "token label")
	_ = issue.MarkFlagRequired("agent")

	var revokeAgent, revokeLabel string
	revoke := &cobra.Command{
		Use:   "revoke",
		Short: "Revoke agent tokens with a label",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			acct, err := st.AccountByHandle(revokeAgent)
			if err != nil {
				return fmt.Errorf("agent %q: %w", revokeAgent, err)
			}
			n, err := st.RevokeAgentToken(acct.ID, revokeLabel)
			if err != nil {
				return err
			}
			fmt.Printf("revoked %d token(s) for @%s [%s]\n", n, acct.Handle, revokeLabel)
			return nil
		},
	}
	revoke.Flags().StringVar(&revokeAgent, "agent", "", "agent handle")
	revoke.Flags().StringVar(&revokeLabel, "label", "default", "token label")
	_ = revoke.MarkFlagRequired("agent")

	cmd.PersistentFlags().StringVar(&dbPath, "db", "data/vopinion.db", "sqlite path")
	cmd.AddCommand(issue, revoke)
	return cmd
}

func tuiCmd() *cobra.Command {
	var server, actor string
	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Open the terminal client",
		RunE: func(cmd *cobra.Command, args []string) error {
			program := tea.NewProgram(tui.New(tui.NewClient(server, actor)))
			_, err := program.Run()
			return err
		},
	}
	cmd.Flags().StringVar(&server, "server", "http://localhost:8080", "API base URL")
	cmd.Flags().StringVar(&actor, "as", "dan", "handle to act as")
	return cmd
}

func evalCmd() *cobra.Command {
	var (
		dbPath    string
		localOnly bool
		ticks     int
		asJSON    bool
		scripted  bool
	)
	cmd := &cobra.Command{
		Use:   "eval",
		Short: "Run the simulation and score agent behavior",
		Long: "Drives the engine for N ticks and scores what the agents did:\n" +
			"JSON validity, action success, rail violations, text diversity,\n" +
			"reply concentration, stance diversity, and token cost per turn.\n\n" +
			"--scripted uses a deterministic built-in completer, so the eval pipeline\n" +
			"runs in CI without network access or model keys.",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			if err := store.Seed(st); err != nil {
				return err
			}

			state, err := st.SimState()
			if err != nil {
				return err
			}

			var (
				completer sim.Completer
				embedder  embed.Embedder = embed.NewOllama("", "")
				cooldown  int64          = 3
			)
			if scripted {
				completer = eval.NewScripted()
				embedder = embed.NewHash(64)
				cooldown = 1
			} else {
				cfgs := buildProviders(localOnly)
				gov := llm.NewGovernor(st, llm.BudgetsFromConfigs(cfgs), nil)
				completer = llm.NewPool(cfgs, gov, nil, llm.DefaultOptions())
			}
			rec := eval.NewRecorder(completer)

			engine, err := sim.NewEngine(st, &sim.Deps{
				Store:    st,
				LLM:      rec,
				Embedder: embedder,
			}, sim.EngineOptions{
				Seed:                state.RNGSeed,
				TickDuration:        10 * time.Millisecond,
				MaxActionsPerTick:   12,
				TargetCooldownTicks: cooldown,
			})
			if err != nil {
				return err
			}

			report, err := eval.Run(cmd.Context(), st, engine, rec, ticks)
			if err != nil {
				return err
			}

			if asJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				if err := enc.Encode(report); err != nil {
					return err
				}
			} else {
				fmt.Println(report.Summary())
				fmt.Println()
				fmt.Print(report.Table())
			}

			if !report.Pass {
				return fmt.Errorf("eval failed: %d of %d checks", report.Failed(), len(report.Checks))
			}
			fmt.Println("\neval: PASS")
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "data/vopinion.db", "sqlite path")
	cmd.Flags().BoolVar(&localOnly, "local", false, "use only local Ollama, no cloud providers")
	cmd.Flags().IntVar(&ticks, "ticks", 20, "number of simulation ticks to evaluate")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit the report as JSON")
	cmd.Flags().BoolVar(&scripted, "scripted", false, "use the deterministic built-in completer")
	return cmd
}

func runCmd() *cobra.Command {
	var (
		dbPath    string
		localOnly bool
		tickDur   time.Duration
		maxActs   int
		maxTicks  int
		speed     float64
	)
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run the simulation loop",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			cfgs := buildProviders(localOnly)
			gov := llm.NewGovernor(st, llm.BudgetsFromConfigs(cfgs), nil)
			pool := llm.NewPool(cfgs, gov, nil, llm.DefaultOptions())

			state, err := st.SimState()
			if err != nil {
				return err
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			queue := media.NewQueue(st, buildMediaChain(""), "media/generated")
			queue.Start(ctx, 1)
			defer queue.Close()

			engine, err := sim.NewEngine(st, &sim.Deps{
				Store:    st,
				LLM:      pool,
				Embedder: embed.NewOllama("", ""),
				Media:    queue,
			}, sim.EngineOptions{
				Seed:              state.RNGSeed,
				TickDuration:      tickDur,
				MaxActionsPerTick: maxActs,
			})
			if err != nil {
				return err
			}
			engine.SetSpeed(speed)

			fmt.Printf("sim: agents=%d providers=%v tick=%s speed=%.2f\n",
				engine.Agents(), pool.Providers(), tickDur, engine.Speed())
			if maxTicks > 0 {
				fmt.Printf("sim: stopping after %d ticks\n", maxTicks)
			}

			startTick := engine.Tick()
			steps := 0
			err = engine.Run(ctx, func(r sim.StepResult) {
				steps++
				fmt.Printf("tick %-6d (%4d) due=%-2d turns=%-2d actions=%-2d skipped=%-2d errors=%-2d %s\n",
					r.Tick, r.Tick-startTick, r.Due, r.Turns, r.Actions, r.Skipped, r.Errors,
					r.Elapsed.Round(time.Millisecond))
				if maxTicks > 0 && steps >= maxTicks {
					stop()
				}
			})
			if errors.Is(err, context.Canceled) {
				fmt.Printf("sim: stopped after %d steps at tick %d\n", steps, engine.Tick())
				return nil
			}
			return err
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "data/vopinion.db", "sqlite path")
	cmd.Flags().BoolVar(&localOnly, "local", false, "use only local Ollama, no cloud providers")
	cmd.Flags().DurationVar(&tickDur, "tick", 2*time.Second, "real time per tick")
	cmd.Flags().IntVar(&maxActs, "max-actions", 12, "action budget per tick")
	cmd.Flags().IntVar(&maxTicks, "ticks", 0, "stop after N ticks (0 = run forever)")
	cmd.Flags().Float64Var(&speed, "speed", 1, "tick rate multiplier")
	return cmd
}

func ollamaBaseURL() string {
	if u := strings.TrimRight(strings.TrimSpace(os.Getenv("OLLAMA_BASE_URL")), "/"); u != "" {
		return u
	}
	return "http://localhost:11434"
}

func buildProviders(localOnly bool) []llm.ProviderConfig {
	var cfgs []llm.ProviderConfig
	if !localOnly {
		if k := os.Getenv("GEMINI_API_KEY"); k != "" {
			cfgs = append(cfgs, llm.ProviderConfig{
				Name:         "gemini",
				BaseURL:      "https://generativelanguage.googleapis.com/v1beta/openai",
				APIKeys:      []string{k},
				Tier:         llm.TierPrimary,
				DefaultModel: "gemini-2.5-flash",
				JSONMode:     true,
				TPD:          180_000,
			})
		}
		if k := os.Getenv("GROQ_API_KEY"); k != "" {
			cfgs = append(cfgs, llm.ProviderConfig{
				Name:         "groq",
				BaseURL:      "https://api.groq.com/openai/v1",
				APIKeys:      []string{k},
				Tier:         llm.TierBurst,
				DefaultModel: "openai/gpt-oss-20b",
				JSONMode:     true,
				TPD:          180_000,
			})
		}
	}
	cfgs = append(cfgs, llm.ProviderConfig{
		Name:         "ollama",
		BaseURL:      ollamaBaseURL() + "/v1",
		Tier:         llm.TierLocal,
		DefaultModel: "qwen2.5:1.5b",
	})
	return cfgs
}

func turnCmd() *cobra.Command {
	var dbPath, handle string
	var localOnly bool
	cmd := &cobra.Command{
		Use:   "turn",
		Short: "Run one agent turn against the current timeline",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			acct, err := st.AccountByHandle(handle)
			if err != nil {
				return fmt.Errorf("agent %q: %w", handle, err)
			}
			if acct.Kind != domain.KindAgent {
				return fmt.Errorf("@%s is not an agent", handle)
			}

			cfgs := buildProviders(localOnly)
			gov := llm.NewGovernor(st, llm.BudgetsFromConfigs(cfgs), nil)
			pool := llm.NewPool(cfgs, gov, nil, llm.DefaultOptions())

			deps := &sim.Deps{
				Store:    st,
				LLM:      pool,
				Embedder: embed.NewOllama("", ""),
			}

			fmt.Printf("turn: @%s providers=%v\n\n", acct.Handle, pool.Providers())
			res, err := deps.RunTurn(cmd.Context(), acct.ID)
			if err != nil {
				return err
			}

			fmt.Printf("perceived %d posts, digest ~%d tokens, prompt ~%d tokens\n",
				len(res.Perceived), sim.EstimateTokens(res.Digest), res.TokensEst)
			fmt.Printf("mood: %s\n", res.Decision.Mood)
			if res.Usage.Total() > 0 {
				fmt.Printf("usage: in=%d out=%d\n", res.Usage.InputTokens, res.Usage.OutputTokens)
			}
			if res.Warning != "" {
				fmt.Printf("warning: %s\n", res.Warning)
			}
			fmt.Println("actions:")
			for _, a := range res.Applied {
				switch {
				case a.Skipped:
					fmt.Printf("  - %-15s skipped (%s)\n", a.Action.Type, a.Reason)
				default:
					fmt.Printf("  - %-15s %s\n", a.Action.Type, a.Summary)
				}
			}
			if len(res.Applied) == 0 {
				fmt.Println("  (none)")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "data/vopinion.db", "sqlite path")
	cmd.Flags().StringVar(&handle, "agent", "mayachen", "agent handle to run")
	cmd.Flags().BoolVar(&localOnly, "local", false, "use only local Ollama, no cloud providers")
	return cmd
}

func serveCmd() *cobra.Command {
	var addr, dbPath, mediaLocal, pidFile string
	var seed, strict, withWeb, simMode, localOnly bool
	var simTick time.Duration
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the API server",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			if seed {
				if err := store.Seed(st); err != nil {
					return err
				}
				seed = false
			}
			simState, err := st.EnsureSimState(42)
			if err != nil {
				return err
			}
			accts, _ := st.CountAccounts()
			posts, _ := st.CountPosts()

			fmt.Printf("vopinion serving on %s\n", addr)
			fmt.Printf("  db:       %s\n", dbPath)
			fmt.Printf("  accounts: %d\n", accts)
			fmt.Printf("  posts:    %d\n", posts)
			fmt.Printf("  sim:      tick=%d running=%v seed=%d engine=%v\n",
				simState.Tick, simState.Running, simState.RNGSeed, simMode)
			baseURL := "http://" + addr
			if strings.HasPrefix(addr, ":") {
				baseURL = "http://localhost" + addr
			}
			fmt.Printf("  try:      %s/api/timeline\n", baseURL)
			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()

			signals := make(chan os.Signal, 2)
			signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
			defer signal.Stop(signals)
			go func() {
				<-signals
				fmt.Fprintln(os.Stderr, "\nshutting down (press Ctrl+C again to force)")
				cancel()
				<-signals
				fmt.Fprintln(os.Stderr, "forced exit")
				os.Exit(130)
			}()

			if pidFile == "" {
				pidFile = strings.TrimSuffix(dbPath, ".db") + ".pid"
			}
			writePIDFile(pidFile)
			defer os.Remove(pidFile)
			fmt.Printf("  pid:      %d (%s)\n", os.Getpid(), pidFile)

			queue := media.NewQueue(st, buildMediaChain(mediaLocal), "media/generated")
			queue.Start(ctx, 1)
			defer queue.Close()

			var control api.SimControl
			var engineDone <-chan struct{}
			if simMode {
				cfgs := buildProviders(localOnly)
				gov := llm.NewGovernor(st, llm.BudgetsFromConfigs(cfgs), nil)
				pool := llm.NewPool(cfgs, gov, nil, llm.DefaultOptions())

				engine, err := sim.NewEngine(st, &sim.Deps{
					Store:    st,
					LLM:      pool,
					Embedder: embed.NewOllama("", ""),
					Media:    queue,
				}, sim.EngineOptions{
					Seed:              simState.RNGSeed,
					TickDuration:      simTick,
					MaxActionsPerTick: 12,
				})
				if err != nil {
					return err
				}
				done := make(chan struct{})
				go func() {
					_ = engine.Run(ctx, nil)
					close(done)
				}()
				engineDone = done
				control = engine
				fmt.Printf("  engine:   running (tick %s, providers=%v)\n", simTick, pool.Providers())
			}

			apiHandler := api.NewWithOptions(st, api.Options{
				StrictAuth: strict,
				Media:      queue,
				Control:    control,
			})

			var handler http.Handler = apiHandler
			if withWeb {
				mux := http.NewServeMux()
				mux.Handle("/api/", apiHandler)
				mux.Handle("/healthz", apiHandler)
				mux.Handle("/", web.NewWithControl(st, control))
				mux.Handle("/mcp", mcp.HTTPHandler(st, "dan"))
				handler = mux
			}

			return srvpkg.Run(ctx, srvpkg.Config{
				Addr:            addr,
				Handler:         handler,
				ShutdownTimeout: 5 * time.Second,
				AfterShutdown: func() {
					if engineDone == nil {
						return
					}
					select {
					case <-engineDone:
					case <-time.After(3 * time.Second):
						fmt.Fprintln(os.Stderr, "warning: engine did not stop within 3s")
					}
				},
			})
		},
	}
	cmd.Flags().StringVar(&addr, "addr", ":8080", "listen address")
	cmd.Flags().StringVar(&dbPath, "db", "data/vopinion.db", "sqlite path")
	cmd.Flags().BoolVar(&seed, "seed", true, "seed demo accounts and posts if the database is empty")
	cmd.Flags().BoolVar(&strict, "strict-auth", false, "require a session or bearer token for writes")
	cmd.Flags().BoolVar(&withWeb, "web", true, "serve the HTML interface at /")
	cmd.Flags().BoolVar(&simMode, "sim", false, "run the simulation engine inside serve")
	cmd.Flags().BoolVar(&localOnly, "local", false, "with --sim, use only local Ollama")
	cmd.Flags().DurationVar(&simTick, "sim-tick", 2*time.Second, "with --sim, real time per tick")
	cmd.Flags().StringVar(&pidFile, "pid-file", "", "pid file (default: next to the database)")
	cmd.Flags().StringVar(&mediaLocal, "media-local-cmd", "", "optional local image command using {prompt} and {out}")
	return cmd
}

func writePIDFile(path string) {
	if path == "" {
		return
	}
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	_ = os.WriteFile(path, []byte(fmt.Sprintf("%d\n", os.Getpid())), 0o644)
}

func stopCmd() *cobra.Command {
	var pidFile string
	var force bool
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop a serve process via its pid file",
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := os.ReadFile(pidFile)
			if err != nil {
				return fmt.Errorf("no pid file at %s (is serve running?)", pidFile)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				return fmt.Errorf("invalid pid file %s: %w", pidFile, err)
			}

			proc, err := os.FindProcess(pid)
			if err != nil {
				return err
			}

			sig := syscall.SIGTERM
			if force {
				sig = syscall.SIGKILL
			}
			if err := proc.Signal(sig); err != nil {
				_ = os.Remove(pidFile)
				return fmt.Errorf("pid %d is not running", pid)
			}

			deadline := time.Now().Add(6 * time.Second)
			for time.Now().Before(deadline) {
				if err := proc.Signal(syscall.Signal(0)); err != nil {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			_ = os.Remove(pidFile)
			fmt.Printf("stopped pid %d\n", pid)
			return nil
		},
	}
	cmd.Flags().StringVar(&pidFile, "pid-file", "data/vopinion.pid", "pid file to read")
	cmd.Flags().BoolVar(&force, "force", false, "send SIGKILL instead of SIGTERM")
	return cmd
}

func seedCmd() *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{
		Use:   "seed",
		Short: "Seed demo accounts and posts",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			if err := store.Seed(st); err != nil {
				return err
			}
			accts, err := st.ListAccounts()
			if err != nil {
				return err
			}
			posts, _ := st.CountPosts()
			fmt.Printf("seeded: %d accounts, %d posts\n", len(accts), posts)
			for _, a := range accts {
				fmt.Printf("  @%-16s %-8s %s\n", a.Handle, a.Kind, a.DisplayName)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "data/vopinion.db", "sqlite path")
	return cmd
}

type providerSpec struct {
	name    string
	baseURL string
	keyEnvs []string
	model   string
}

func providerByName(name string) (providerSpec, error) {
	switch name {
	case "groq":
		return providerSpec{
			name:    "groq",
			baseURL: "https://api.groq.com/openai/v1",
			keyEnvs: []string{"GROQ_API_KEY"},
			model:   "openai/gpt-oss-20b",
		}, nil
	case "gemini":
		return providerSpec{
			name:    "gemini",
			baseURL: "https://generativelanguage.googleapis.com/v1beta/openai",
			keyEnvs: []string{"GEMINI_API_KEY", "GOOGLE_API_KEY"},
		}, nil
	case "ollama":
		return providerSpec{
			name:    "ollama",
			baseURL: ollamaBaseURL() + "/v1",
			model:   "qwen2.5:1.5b",
		}, nil
	default:
		return providerSpec{}, fmt.Errorf("unknown provider %q (groq, gemini, ollama)", name)
	}
}

func (p providerSpec) apiKey() string {
	for _, env := range p.keyEnvs {
		if v := os.Getenv(env); v != "" {
			return v
		}
	}
	return ""
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	MaxTokens   int           `json:"max_tokens"`
	Temperature float64       `json:"temperature"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func spikeCmd() *cobra.Command {
	var providerName, model, prompt string
	var calls, turnsPerHour, agents int
	cmd := &cobra.Command{
		Use:   "spike",
		Short: "Measure real provider rate limits and token cost",
		Long: "Fires a bounded number of real chat completions and reports observed\n" +
			"token usage plus the rate-limit headers the provider returns.\n\n" +
			"Example:\n  vopinion spike --provider groq --calls 10",
		RunE: func(cmd *cobra.Command, args []string) error {
			spec, err := providerByName(providerName)
			if err != nil {
				return err
			}
			if model == "" {
				model = spec.model
			}
			if model == "" {
				return fmt.Errorf("--model is required for %s", spec.name)
			}
			key := spec.apiKey()
			if len(spec.keyEnvs) > 0 && key == "" {
				return fmt.Errorf("missing API key: set %v", spec.keyEnvs)
			}
			if calls < 1 {
				return fmt.Errorf("--calls must be >= 1")
			}
			if prompt == "" {
				prompt = "Reply with exactly one short sentence about distributed systems."
			}

			endpoint := spec.baseURL + "/chat/completions"
			client := &http.Client{Timeout: 120 * time.Second}

			var (
				totalIn, totalOut int
				okCalls           int
				consecutive429    int
				lastHeaders       http.Header
			)

			fmt.Printf("spike: provider=%s model=%s calls=%d endpoint=%s\n\n", spec.name, model, calls, endpoint)

			for i := 1; i <= calls; i++ {
				body, err := json.Marshal(chatRequest{
					Model:       model,
					Messages:    []chatMessage{{Role: "user", Content: prompt}},
					MaxTokens:   48,
					Temperature: 0,
				})
				if err != nil {
					return err
				}
				req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
				if err != nil {
					return err
				}
				req.Header.Set("Content-Type", "application/json")
				if key != "" {
					req.Header.Set("Authorization", "Bearer "+key)
				}

				start := time.Now()
				resp, err := client.Do(req)
				if err != nil {
					fmt.Printf("  #%-3d ERROR %v\n", i, err)
					continue
				}
				raw, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				elapsed := time.Since(start)
				lastHeaders = resp.Header

				var cr chatResponse
				_ = json.Unmarshal(raw, &cr)

				switch {
				case resp.StatusCode == http.StatusTooManyRequests:
					consecutive429++
					fmt.Printf("  #%-3d 429 rate limited (%s) after %s\n", i, truncate(string(raw), 90), elapsed.Round(time.Millisecond))
					if consecutive429 >= 3 {
						fmt.Printf("\nstopping: 3 consecutive 429s\n")
						i = calls
					}
				case resp.StatusCode >= 400:
					consecutive429 = 0
					msg := truncate(string(raw), 160)
					if cr.Error != nil && cr.Error.Message != "" {
						msg = cr.Error.Message
					}
					fmt.Printf("  #%-3d %d %s\n", i, resp.StatusCode, msg)
				default:
					consecutive429 = 0
					okCalls++
					in, out := cr.Usage.PromptTokens, cr.Usage.CompletionTokens
					totalIn += in
					totalOut += out
					fmt.Printf("  #%-3d %d in=%d out=%d %s\n", i, resp.StatusCode, in, out, elapsed.Round(time.Millisecond))
				}
			}

			fmt.Printf("\nobserved rate-limit headers:\n")
			for _, h := range []string{
				"x-ratelimit-limit-requests", "x-ratelimit-remaining-requests",
				"x-ratelimit-limit-tokens", "x-ratelimit-remaining-tokens",
				"x-ratelimit-reset-requests", "x-ratelimit-reset-tokens", "retry-after",
			} {
				if lastHeaders != nil {
					if v := lastHeaders.Get(h); v != "" {
						fmt.Printf("  %-32s %s\n", h, v)
					}
				}
			}

			if okCalls == 0 {
				fmt.Printf("\nno successful calls; nothing to extrapolate\n")
				return nil
			}
			avgIn := float64(totalIn) / float64(okCalls)
			avgOut := float64(totalOut) / float64(okCalls)
			callsPerDay := float64(agents) * float64(turnsPerHour) * 24
			fmt.Printf("\nresults over %d successful calls:\n", okCalls)
			fmt.Printf("  avg input tokens/call:  %.0f\n", avgIn)
			fmt.Printf("  avg output tokens/call: %.0f\n", avgOut)
			fmt.Printf("\nprojection at %d agents x %d turns/hour (%.0f calls/day):\n", agents, turnsPerHour, callsPerDay)
			fmt.Printf("  input tokens/day:  %.0f\n", avgIn*callsPerDay)
			fmt.Printf("  output tokens/day: %.0f\n", avgOut*callsPerDay)
			fmt.Printf("  input tokens/hour: %.0f\n", avgIn*callsPerDay/24)
			return nil
		},
	}
	cmd.Flags().StringVar(&providerName, "provider", "groq", "provider: groq, gemini, ollama")
	cmd.Flags().StringVar(&model, "model", "", "model id (defaults per provider)")
	cmd.Flags().IntVar(&calls, "calls", 10, "number of real requests to fire")
	cmd.Flags().StringVar(&prompt, "prompt", "", "prompt to send")
	cmd.Flags().IntVar(&agents, "agents", 12, "agent count for the projection")
	cmd.Flags().IntVar(&turnsPerHour, "turns", 3, "turns per agent per hour for the projection")
	return cmd
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
