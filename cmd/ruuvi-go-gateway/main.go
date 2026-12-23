package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Scrin/ruuvi-go-gateway/common/logging"
	"github.com/Scrin/ruuvi-go-gateway/common/version"
	"github.com/Scrin/ruuvi-go-gateway/config"
	"github.com/Scrin/ruuvi-go-gateway/gateway"
	log "github.com/sirupsen/logrus"
)

var readConfig = config.ReadConfig
var setupLogging = logging.Setup
var printVersion = version.Print
var runGateway = gateway.Run

func run(args []string) error {
	flags := flag.NewFlagSet("ruuvi-go-gateway", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	configPath := flags.String("config", "./config.yml", "The path to the configuration")
	strictConfig := flags.Bool("strict-config", false, "Use strict parsing for the config file; will throw errors for invalid fields")
	versionFlag := flags.Bool("version", false, "Prints the version and exits")
	if err := flags.Parse(args); err != nil {
		return err
	}

	if *versionFlag {
		printVersion()
		return nil
	}

	conf, err := readConfig(*configPath, *strictConfig)
	setupLogging(conf.Logging) // logging should be set up with logging config before logging a possible error in the config, weird, I know
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	log.WithFields(log.Fields{
		"configfile": *configPath,
	}).Debug("Config loaded")

	if err := runGateway(conf); err != nil {
		return err
	}
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil && err != flag.ErrHelp {
		log.WithError(err).Fatal("Failed to run ruuvi-go-gateway")
	}
}
