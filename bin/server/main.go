package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/zond/juicemud/server"
	"gopkg.in/natefinch/lumberjack.v2"
)

func main() {
	config := server.DefaultConfig()
	var logFile string

	flag.StringVar(&config.SSHAddr, "ssh", config.SSHAddr, "Where to listen to SSH connections.")
	flag.StringVar(&config.Dir, "dir", filepath.Join(os.Getenv("HOME"), ".juicemud"), "Where to save database and settings.")
	flag.StringVar(&logFile, "logfile", "", "Path to log file, rotated at 100 MB (default: stderr).")

	flag.Parse()

	if logFile != "" {
		// Same rotation as the audit log, so neither file grows without bound.
		rotating := &lumberjack.Logger{
			Filename:   logFile,
			MaxSize:    100, // megabytes
			MaxBackups: 10,
			MaxAge:     365, // days
			Compress:   true,
		}
		defer rotating.Close()
		log.SetOutput(rotating)
	}

	srv, err := server.New(config)
	if err != nil {
		log.Fatal(err)
	}

	log.Fatal(srv.Start(context.Background()))
}
