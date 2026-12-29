package shared

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.uber.org/fx"
)

type CommonArgs struct {
	Secret        *string
	ID            *string
	RPCURL        *string
	APIURL        *string
	StateFile     *string
	TLSRPC        *bool
	TLSSkipVerify *bool

	JoinToken *string
	Name      *string
	Ephemeral *bool
}

func BuildCommand(fs embed.FS) *cobra.Command {
	cfg := conf.Config{}
	cmds := []*cobra.Command{
		NewMasterCmd(cfg, fs),
		NewAgentCmd(cfg),
		NewJoinCmd(cfg),
		NewDialCmd(cfg),
		NewUpgradeCmd(cfg, ""),
		NewUpgradeWorkerCmd(),
		NewRestartWorkerCmd(),
		NewVersionCmd(),
	}
	return configuredRoot(append(cmds, NewServiceCommands("")...)...)
}

func BuildAgentCommand() *cobra.Command {
	cfg := conf.Config{}
	cmds := []*cobra.Command{
		NewAgentCmd(cfg),
		NewJoinCmd(cfg),
		NewUpgradeCmd(cfg, defs.AgentServiceName),
		NewUpgradeWorkerCmd(),
		NewRestartWorkerCmd(),
		NewVersionCmd(),
	}
	return configuredRoot(append(cmds, NewServiceCommands("agent")...)...)
}

type commandConfigKey struct{}

// configuredRoot 在参数解析后加载配置，让显式环境文件替代默认文件。
func configuredRoot(cmds ...*cobra.Command) *cobra.Command {
	root := NewRootCmd(cmds...)
	root.PersistentFlags().String("env-file", "", "load configuration from this env file")
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		// 1. 服务控制不依赖运行时配置，安装自行处理持久化。
		switch cmd.Name() {
		case "install", "uninstall", "start", "stop", "restart", utils.RestartWorkerSubcommand:
			return nil
		}

		// 2. 在运行命令之前加载一次配置。
		path, err := commandEnvFile(cmd)
		if err != nil {
			return err
		}
		cfg, err := conf.LoadConfig(path)
		if err != nil {
			return err
		}
		logger.UpdateLoggerOpt(cfg.Logger.FRPLoggerLevel, cfg.Logger.DefaultLoggerLevel, cfg.IsDebug)
		cmd.SetContext(context.WithValue(cmd.Context(), commandConfigKey{}, cfg))
		return nil
	}
	return root
}

func commandConfig(cmd *cobra.Command, fallback conf.Config) conf.Config {
	if cfg, ok := cmd.Context().Value(commandConfigKey{}).(conf.Config); ok {
		return cfg
	}
	return fallback
}

func commandEnvFile(cmd *cobra.Command) (string, error) {
	if !cmd.Flags().Changed("env-file") {
		return "", nil
	}
	path, err := cmd.Flags().GetString("env-file")
	if err == nil && path == "" {
		return "", errors.New("--env-file requires a path")
	}
	return path, err
}

func AddConnectionFlags(cmd *cobra.Command) {
	cmd.Flags().StringP("secret", "s", "", "connection secret")
	cmd.Flags().StringP("id", "i", "", "connection id")
	cmd.Flags().String("rpc-url", "", "master RPC URL (grpc/ws/wss)")
	cmd.Flags().String("api-url", "", "master API URL (http/https)")
	cmd.Flags().Bool("tls-rpc", true, "use TLS for native gRPC")
	cmd.Flags().Bool("tls-insecure-skip-verify", false, "skip verifying the master TLS certificate")
}

func AddCommonFlags(cmd *cobra.Command) {
	AddConnectionFlags(cmd)
	cmd.Flags().String("name", "", "reuse the agent identity with this name when joining")
	cmd.Flags().Bool("ephemeral", false, "create a temporary agent hidden after five minutes offline")
	cmd.Flags().StringP("join-token", "j", "", "your token from master, auto join with out webui")
}

func GetCommonArgs(cmd *cobra.Command) (CommonArgs, error) {
	var args CommonArgs
	for _, field := range []struct {
		name string
		dest **string
	}{
		{"id", &args.ID}, {"secret", &args.Secret},
		{"rpc-url", &args.RPCURL}, {"api-url", &args.APIURL},
		{"join-token", &args.JoinToken}, {"state-file", &args.StateFile},
		{"name", &args.Name},
	} {
		if !cmd.Flags().Changed(field.name) {
			continue
		}
		value, err := cmd.Flags().GetString(field.name)
		if err != nil {
			return args, err
		}
		*field.dest = &value
	}
	for _, field := range []struct {
		name string
		dest **bool
	}{
		{"ephemeral", &args.Ephemeral}, {"tls-rpc", &args.TLSRPC},
		{"tls-insecure-skip-verify", &args.TLSSkipVerify},
	} {
		if !cmd.Flags().Changed(field.name) {
			continue
		}
		value, err := cmd.Flags().GetBool(field.name)
		if err != nil {
			return args, err
		}
		*field.dest = &value
	}
	return args, nil
}

func NewJoinCmd(cfg conf.Config) *cobra.Command {
	cmd := &cobra.Command{
		Use: "join", Short: "join the master and save an agent identity", SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			args, err := GetCommonArgs(cmd)
			if err != nil {
				return err
			}
			ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer cancel()
			prepared, err := prepareAgentConfig(ctx, commandConfig(cmd, cfg), args)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Agent identity ready:", prepared.Agent.ID)
			return err
		},
	}
	AddCommonFlags(cmd)
	cmd.Flags().String("state-file", "", "agent identity file (default: user config directory/frpp/agent.json)")
	return cmd
}

func NewMasterCmd(cfg conf.Config, fs embed.FS) *cobra.Command {
	return &cobra.Command{
		Use:   "master",
		Short: "run frp-panel manager",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := commandConfig(cmd, cfg)
			opts := []fx.Option{
				fx.StartTimeout(defs.AppStartTimeout),
				applicationMod,
				masterMod,
				fx.Supply(
					cfg,
					fx.Annotate(cfg, fx.ResultTags(`name:"originConfig"`)),
					fs,
				),
				fx.Invoke(NewConfigPrinter),
				fx.Invoke(runProfiler),
				fx.Invoke(runMaster),
			}

			if !cfg.IsDebug {
				opts = append(opts, fx.NopLogger)
			}

			ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer cancel()
			err := runApplicationProcess(ctx, fx.New(opts...), defs.MasterServiceName, args)
			var legacyDB *v1DatabaseError
			if errors.As(err, &legacyDB) {
				cmd.SilenceUsage = true
				return legacyDB
			}
			return err
		},
	}
}

// serviceCommandTarget requires an explicit role in the combined binary.
func serviceCommandTarget(args []string, defaultRole string) (string, []string, error) {
	role := defaultRole
	if len(args) > 0 && (args[0] == "master" || args[0] == "agent") {
		role = args[0]
	} else if role != "" && (len(args) == 0 || strings.HasPrefix(args[0], "-")) {
		args = append([]string{role}, args...)
	} else {
		return "", nil, fmt.Errorf("specify master or agent as the service role")
	}
	if defaultRole != "" && role != defaultRole {
		return "", nil, fmt.Errorf("%s-only binary cannot manage %s service", defaultRole, role)
	}
	switch role {
	case "master":
		return defs.MasterServiceName, args, nil
	case "agent":
		return defs.AgentServiceName, args, nil
	default:
		return "", nil, fmt.Errorf("specify master or agent as the service role")
	}
}

func resolveRestartServiceName(args []string, defaultRole, override string) (string, error) {
	if trimmed := strings.TrimSpace(override); len(trimmed) > 0 {
		return trimmed, nil
	}
	name, _, err := serviceCommandTarget(args, defaultRole)
	return name, err
}

func newRestartCommand(defaultRole string) *cobra.Command {
	var (
		serviceName string
		wait        bool
		syncFlag    bool
		delay       time.Duration
		logFile     string
	)

	restartCmd := &cobra.Command{
		Use:          "restart [master|agent]",
		Short:        "restart a v02 Master or Agent service safely (survives tunneled SSH disconnects)",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			name, err := resolveRestartServiceName(args, defaultRole, serviceName)
			if err != nil {
				return err
			}
			res, err := utils.RestartSystemService(ctx, utils.RestartOptions{
				ServiceName: name,
				Delay:       delay,
				Wait:        wait || syncFlag,
				LogFile:     logFile,
			})
			if err != nil {
				logger.Logger(ctx).WithError(err).Errorf("restart service [%s] failed", name)
				return err
			}
			if res.Dispatched {
				if len(res.LogFile) > 0 {
					logger.Logger(ctx).Infof("restart dispatched for service [%s] via %s; connection may drop briefly (worker log: %s)", name, res.Method, res.LogFile)
				} else {
					logger.Logger(ctx).Infof("restart dispatched for service [%s] via %s; connection may drop briefly", name, res.Method)
				}
				return nil
			}
			logger.Logger(ctx).Infof("service [%s] restarted successfully", name)
			return nil
		},
	}

	restartCmd.Flags().StringVar(&serviceName, "service-name", "", "override service name to restart (defaults to master/agent v02 service)")
	restartCmd.Flags().BoolVar(&wait, "wait", false, "wait until restart completes")
	restartCmd.Flags().BoolVar(&syncFlag, "sync", false, "alias for --wait")
	restartCmd.Flags().DurationVar(&delay, "delay", utils.DefaultRestartDelay, "delay before detached worker stops service (allows SSH output to flush)")
	restartCmd.Flags().StringVar(&logFile, "log-file", utils.DefaultRestartLogFile(), "log file path for detached restart worker")

	return restartCmd
}

func NewRestartWorkerCmd() *cobra.Command {
	var (
		serviceName   string
		delay         time.Duration
		logFile       string
		resultFile    string
		scmHelperName string
	)

	workerCmd := &cobra.Command{
		Use:          utils.RestartWorkerSubcommand,
		Short:        "internal restart worker (do not call manually)",
		Hidden:       true,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return utils.RunRestartWorker(context.Background(), utils.RestartOptions{
				ServiceName:   serviceName,
				Delay:         delay,
				LogFile:       logFile,
				ResultFile:    resultFile,
				SCMHelperName: scmHelperName,
			})
		},
	}

	workerCmd.Flags().StringVar(&serviceName, "service-name", defs.AgentServiceName, "service name to restart")
	workerCmd.Flags().DurationVar(&delay, "delay", utils.DefaultRestartDelay, "delay before stopping service")
	workerCmd.Flags().StringVar(&logFile, "log-file", utils.DefaultRestartLogFile(), "worker log file path")
	workerCmd.Flags().StringVar(&resultFile, "result-file", "", "internal result file path")
	workerCmd.Flags().StringVar(&scmHelperName, "scm-helper", "", "internal Windows SCM helper service name")
	_ = workerCmd.Flags().MarkHidden("service-name")
	_ = workerCmd.Flags().MarkHidden("delay")
	_ = workerCmd.Flags().MarkHidden("log-file")
	_ = workerCmd.Flags().MarkHidden("result-file")
	_ = workerCmd.Flags().MarkHidden("scm-helper")

	return workerCmd
}

func NewServiceCommands(defaultRole string) []*cobra.Command {
	commands := []*cobra.Command{newInstallCommand(defaultRole)}
	for _, action := range []string{"uninstall", "start", "stop"} {
		commands = append(commands, &cobra.Command{
			Use:                action + " [master|agent]",
			Short:              action + " a v02 Master or Agent service",
			DisableFlagParsing: true,
			RunE: func(cmd *cobra.Command, args []string) error {
				name, serviceArgs, err := serviceCommandTarget(args, defaultRole)
				if err != nil {
					return err
				}
				return utils.ManageSystemService(name, serviceArgs, action)
			},
		})
	}
	commands = append(commands, newRestartCommand(defaultRole))
	return commands
}

var detectInstalledUpgradeServices = func(candidates []string) []string {
	var installed []string
	for _, name := range candidates {
		if utils.IsSystemServiceInstalled(name) {
			installed = append(installed, name)
		}
	}
	return installed
}

func resolveUpgradeService(ctx context.Context, defaultServiceName, serviceName string, serviceFlagChanged, restartService bool) (string, bool, error) {
	serviceName = strings.TrimSpace(serviceName)
	defaultServiceName = strings.TrimSpace(defaultServiceName)
	if !restartService {
		return serviceName, false, nil
	}
	if serviceFlagChanged {
		if serviceName == "" {
			return "", false, errors.New("specify a non-empty --service-name, or use --restart-service=false")
		}
		return serviceName, true, nil
	}
	candidates := []string{defs.MasterServiceName, defs.AgentServiceName}
	if defaultServiceName != "" {
		candidates = []string{defaultServiceName}
	}
	installed := detectInstalledUpgradeServices(candidates)
	switch len(installed) {
	case 0:
		logger.Logger(ctx).Info("no installed frp-panel system service detected; upgrading binary only — please restart the running process manually")
		return "", false, nil
	case 1:
		logger.Logger(ctx).Infof("auto-detected installed system service: %s", installed[0])
		return installed[0], true, nil
	default:
		return "", false, fmt.Errorf("multiple installed services detected (%s); specify --service-name, or use --restart-service=false", strings.Join(installed, ", "))
	}
}

func NewUpgradeCmd(cfg conf.Config, defaultServiceName string) *cobra.Command {
	upgradeCmd := &cobra.Command{
		Use:   "upgrade",
		Short: "OTA upgrade frp-panel binary (no service interruption unless restart)",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			cfg := commandConfig(cmd, cfg)

			version, _ := cmd.Flags().GetString("version")
			downloadURL, _ := cmd.Flags().GetString("download-url")
			githubProxy, _ := cmd.Flags().GetString("github-proxy")
			httpProxy, _ := cmd.Flags().GetString("http-proxy")
			binPath, _ := cmd.Flags().GetString("bin")
			noBackup, _ := cmd.Flags().GetBool("no-backup")
			serviceName, _ := cmd.Flags().GetString("service-name")
			useGithubProxy, _ := cmd.Flags().GetBool("use-github-proxy")
			workDir, _ := cmd.Flags().GetString("workdir")
			restartService, _ := cmd.Flags().GetBool("restart-service")
			var err error
			serviceName, restartService, err = resolveUpgradeService(
				ctx,
				defaultServiceName,
				serviceName,
				cmd.Flags().Changed("service-name"),
				restartService,
			)
			if err != nil {
				return err
			}

			if useGithubProxy && len(githubProxy) == 0 {
				githubProxy = cfg.App.GithubProxyUrl
			}
			if len(httpProxy) == 0 {
				httpProxy = cfg.HTTP_PROXY
			}

			opts := upgrade.Options{
				Version:        version,
				DownloadURL:    downloadURL,
				GithubProxy:    githubProxy,
				UseGithubProxy: useGithubProxy,
				HTTPProxy:      httpProxy,
				TargetPath:     binPath,
				Backup:         !noBackup,
				ServiceName:    serviceName,
				RestartService: restartService,
				WorkDir:        workDir,
				ServiceArgs:    args,
			}

			res, err := upgrade.StartWithResult(ctx, opts)
			if err != nil {
				logger.Logger(ctx).Errorf("upgrade failed: %v", err)
				return err
			}

			if res.Dispatched {
				logger.Logger(ctx).Infof("upgrade dispatched to background worker, connection may drop; plan: %s", res.PlanPath)
				return nil
			}

			if restartService {
				logger.Logger(ctx).Info("upgrade completed (service restarted if applicable)")
				return nil
			}
			logger.Logger(ctx).Info("upgrade completed. to take effect, restart service/process when convenient")
			return nil
		},
	}

	upgradeCmd.Flags().StringP("version", "v", "latest", "target version, default latest")
	upgradeCmd.Flags().String("download-url", "", "custom download url (highest priority), if set will ignore github-proxy")
	upgradeCmd.Flags().Bool("use-github-proxy", true, "use github proxy when downloading release asset")
	upgradeCmd.Flags().String("github-proxy", "", "github proxy prefix, e.g. https://githubdown.moyefu.cn/")
	upgradeCmd.Flags().String("http-proxy", "", "http/https proxy for download, default HTTP_PROXY")
	upgradeCmd.Flags().String("bin", "", "binary path to overwrite, default current running binary")
	upgradeCmd.Flags().Bool("no-backup", false, "do not create .bak backup before overwrite")
	upgradeCmd.Flags().String("service-name", defaultServiceName, "service to restart; auto-detected if omitted (required only when both master and agent services are installed)")
	upgradeCmd.Flags().String("workdir", "", "upgrade worker plan/lock directory (default system temp)")
	upgradeCmd.Flags().Bool("restart-service", true, "restart service after replace (will interrupt service)")

	upgradeCmd.AddCommand(NewUpgradeStatusCmd())

	return upgradeCmd
}

func NewUpgradeStatusCmd() *cobra.Command {
	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "show last upgrade status (from workdir/status.json)",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			workDir, _ := cmd.Flags().GetString("workdir")
			st, p, err := upgrade.ReadStatus(workDir)
			if err != nil {
				logger.Logger(ctx).Errorf("read upgrade status failed: %v", err)
				return err
			}
			logger.Logger(ctx).Infof("status file: %s", p)
			logger.Logger(ctx).Infof("success=%v updated_at=%s message=%s", st.Success, st.UpdatedAt.Format(time.RFC3339), st.Message)
			return nil
		},
	}
	statusCmd.Flags().String("workdir", "", "upgrade worker plan/lock directory (default system temp)")
	return statusCmd
}

func NewUpgradeWorkerCmd() *cobra.Command {
	workerCmd := &cobra.Command{
		Use:                   "__upgrade-worker",
		Short:                 "internal upgrade worker (do not call manually)",
		Hidden:                true,
		DisableFlagParsing:    false,
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			planPath, _ := cmd.Flags().GetString("plan")
			if len(planPath) == 0 {
				return errors.New("missing --plan")
			}
			return upgrade.RunWorker(ctx, planPath)
		},
	}
	workerCmd.Flags().String("plan", "", "upgrade plan file path")
	_ = workerCmd.Flags().MarkHidden("plan")
	return workerCmd
}

func NewVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version info of frp-panel",
		Long:  `All software has versions. This is frp-panel's`,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println(conf.GetVersion().String())
		},
	}
}

func SetMasterCommandIfNonePresent(rootCmd *cobra.Command) {
	cmd, _, err := rootCmd.Find(os.Args[1:])
	if err == nil && cmd.Use == rootCmd.Use && cmd.Flags().Parse(os.Args[1:]) != pflag.ErrHelp {
		args := append([]string{"master"}, os.Args[1:]...)
		rootCmd.SetArgs(args)
	}
}

func SetAgentCommandIfNonePresent(rootCmd *cobra.Command) {
	cmd, _, err := rootCmd.Find(os.Args[1:])
	if err == nil && cmd.Use == rootCmd.Use && cmd.Flags().Parse(os.Args[1:]) != pflag.ErrHelp {
		args := append([]string{"agent"}, os.Args[1:]...)
		rootCmd.SetArgs(args)
	}
}

func NewRootCmd(cmds ...*cobra.Command) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "frp-panel",
		Short: "frp-panel is a frp panel QwQ",
	}

	rootCmd.AddCommand(cmds...)

	return rootCmd
}
