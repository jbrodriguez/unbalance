package main

import (
	"fmt"
	"log"
	"path/filepath"

	"github.com/alecthomas/kong"
	"github.com/cskr/pubsub"
	"gopkg.in/natefinch/lumberjack.v2"

	"unbalance/daemon/cmd"
	"unbalance/daemon/common"
	"unbalance/daemon/domain"
	"unbalance/daemon/lib"
)

var Version string

// const ReservedSpace int64 = 512 * 1024 * 1024 // 512Mb

var cli struct {
	Port          string `default:"7090" help:"port to listen on"`
	LogsDir       string `default:"/var/log" help:"directory to store logs"`
	SetupCodeFile string `default:"/var/run/unbalanced/setup-code" help:"file that holds the one-time code needed to set the first password"`

	// Config vars
	DryRun         bool     `env:"DRY_RUN" default:"true" help:"perform a dry-run rather than actual work"`
	NotifyPlan     int      `env:"NOTIFY_PLAN" default:"0" help:"notify via email after plan operation has completed (unraid notifications must be set up first): 0 - No notifications; 1 - Simple notifications; 2 - Detailed notifications"`
	NotifyTransfer int      `env:"NOTIFY_TRANSFER" default:"0" help:"notify via email after transfer operation has completed (unraid notifications must be set up first): 0 - No notifications; 1 - Simple notifications; 2 - Detailed notifications"`
	ReservedAmount uint64   `env:"RESERVED_AMOUNT" default:"1" help:"Minimun Amount of space to reserve"`
	ReservedUnit   string   `env:"RESERVED_UNIT" default:"Gb" help:"Reserved Amount unit: Gb or %"`
	RsyncArgs      []string `env:"RSYNC_ARGS" default:"-X" help:"custom rsync arguments"`
	Verbosity      int      `env:"VERBOSITY" default:"0" help:"include rsync output in log files: 0 (default) - include; 1 - do not include"`
	RefreshRate    int      `env:"REFRESH_RATE" default:"1000" help:"how often to refresh the ui while running a command (in milliseconds)"`
	LogLines       int      `env:"LOG_LINES" default:"100" help:"number of log lines shown in the web ui logs page"`
	SpeedWindow    string   `env:"SPEED_WINDOW" default:"90s" help:"time window used to calculate recent transfer speed"`
	AuthEnabled    bool     `env:"AUTH_ENABLED" default:"true" help:"require login before using the web ui"`
	AuthUsername   string   `env:"AUTH_USERNAME" default:"admin" help:"admin username used to log into the web ui"`
	AuthPassword   string   `env:"AUTH_PASSWORD_HASH" default:"" help:"stored admin password hash (Argon2id for new passwords; bcrypt remains supported for migration)"`

	Boot cmd.Boot `cmd:"" default:"1" help:"start processing"`
}

// settingsForLog formats the settings for the log, with the password hash
// replaced by whether one is set.
func settingsForLog() string {
	shown := cli
	shown.AuthPassword = "(empty)"
	if cli.AuthPassword != "" {
		shown.AuthPassword = "(set)"
	}

	return fmt.Sprintf("%+v", shown)
}

func main() {
	// Users can set some value that falls below ReservedSpace, but during planning we force ReservedSpace if
	// reservation is less than that
	// Also, if they enter some unrecognized unit, we will used ReservedSpace (in planning as well)
	// ctx := kong.Parse(&cli, kong.Vars{
	// 	"reserved_amount": strconv.FormatUint(common.ReservedSpace/1024/1024, 10),
	// })
	ctx := kong.Parse(&cli)

	log.SetOutput(&lumberjack.Logger{
		Filename:   filepath.Join(cli.LogsDir, "unbalanced.log"),
		MaxSize:    10, // megabytes
		MaxBackups: 10,
		MaxAge:     28, //days
		// Compress:   true, // disabled by default
	})

	// Read AUTH_PASSWORD_HASH directly from disk to sidestep bash's mangling
	// of $-characters in password hashes when the start script sources the
	// env file. Kong's env-driven value is intentionally overridden.
	envPath := filepath.Join(common.PluginLocation, "unbalanced.env")
	if hash, err := lib.LoadAuthHash(envPath); err != nil {
		log.Printf("warning: unable to read auth hash from %s: %s", envPath, err)
	} else {
		cli.AuthPassword = hash
	}

	log.Printf("cli: %s", settingsForLog())

	err := ctx.Run(&domain.Context{
		Port:          cli.Port,
		SetupCodeFile: cli.SetupCodeFile,
		Config: domain.Config{
			Version:        Version,
			DryRun:         cli.DryRun,
			NotifyPlan:     cli.NotifyPlan,
			NotifyTransfer: cli.NotifyTransfer,
			ReservedAmount: cli.ReservedAmount,
			ReservedUnit:   cli.ReservedUnit,
			RsyncArgs:      cli.RsyncArgs,
			Verbosity:      cli.Verbosity,
			RefreshRate:    cli.RefreshRate,
			LogLines:       cli.LogLines,
			SpeedWindow:    cli.SpeedWindow,
			AuthEnabled:    cli.AuthEnabled,
			AuthUsername:   cli.AuthUsername,
			AuthPassword:   cli.AuthPassword,
		},
		Hub: pubsub.New(23),
	})
	ctx.FatalIfErrorf(err)
}
