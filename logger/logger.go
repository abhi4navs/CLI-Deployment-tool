package logger

import (
	"fmt"
	"sync"
	"time"

	"github.com/fatih/color"
)

// LogEntry represents a single log event for the web UI.
type LogEntry struct {
	Level   string `json:"level"`
	Server  string `json:"server"`
	Message string `json:"message"`
	Time    string `json:"time"`
}

// Logger provides thread-safe, colored, server-tagged log output.
type Logger struct {
	mu          sync.Mutex
	verbose     bool
	subscribers map[chan LogEntry]bool
}

// New creates a new Logger.
func New(verbose bool) *Logger {
	return &Logger{
		verbose:     verbose,
		subscribers: make(map[chan LogEntry]bool),
	}
}

// Subscribe returns a channel that receives log entries.
func (l *Logger) Subscribe() chan LogEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	ch := make(chan LogEntry, 100)
	l.subscribers[ch] = true
	return ch
}

// Unsubscribe removes a channel from subscribers.
func (l *Logger) Unsubscribe(ch chan LogEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.subscribers, ch)
	close(ch)
}

// broadcast sends a log entry to all subscribers.
// Must be called with lock held or guaranteed thread-safe context.
func (l *Logger) broadcast(level, server, msg string) {
	entry := LogEntry{
		Level:   level,
		Server:  server,
		Message: msg,
		Time:    time.Now().Format("15:04:05"),
	}
	for ch := range l.subscribers {
		select {
		case ch <- entry:
		default: // non-blocking drop if channel is full
		}
	}
}

var (
	greenBold   = color.New(color.FgGreen, color.Bold).SprintFunc()
	redBold     = color.New(color.FgRed, color.Bold).SprintFunc()
	yellowBold  = color.New(color.FgYellow, color.Bold).SprintFunc()
	cyanBold    = color.New(color.FgCyan, color.Bold).SprintFunc()
	magentaBold = color.New(color.FgMagenta, color.Bold).SprintFunc()
	white       = color.New(color.FgWhite).SprintFunc()
	gray        = color.New(color.FgHiBlack).SprintFunc()
	blueBold    = color.New(color.FgBlue, color.Bold).SprintFunc()
)

func timestamp() string {
	return gray(time.Now().Format("15:04:05"))
}

func serverTag(server string) string {
	if server == "" {
		return ""
	}
	return fmt.Sprintf(" %s ", magentaBold(fmt.Sprintf("[%s]", server)))
}

// Info logs an informational message.
func (l *Logger) Info(server, format string, args ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("%s %s%s%s\n", timestamp(), cyanBold("ℹ"), serverTag(server), white(msg))
	l.broadcast("info", server, msg)
}

// Success logs a success message.
func (l *Logger) Success(server, format string, args ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("%s %s%s%s\n", timestamp(), greenBold("✓"), serverTag(server), greenBold(msg))
	l.broadcast("success", server, msg)
}

// Warn logs a warning message.
func (l *Logger) Warn(server, format string, args ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("%s %s%s%s\n", timestamp(), yellowBold("⚠"), serverTag(server), yellowBold(msg))
	l.broadcast("warning", server, msg)
}

// Error logs an error message.
func (l *Logger) Error(server, format string, args ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("%s %s%s%s\n", timestamp(), redBold("✗"), serverTag(server), redBold(msg))
	l.broadcast("error", server, msg)
}

// Step logs a deployment step starting.
func (l *Logger) Step(server, stepName string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Printf("%s %s%s%s\n", timestamp(), blueBold("►"), serverTag(server), white(stepName))
	l.broadcast("step", server, stepName)
}

// Command logs a command that is being run.
func (l *Logger) Command(server, cmd string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Printf("%s %s%s%s %s\n", timestamp(), gray("$"), serverTag(server), gray("Running:"), white(cmd))
	l.broadcast("command", server, cmd)
}

// Output logs command output (only in verbose mode).
func (l *Logger) Output(server, output string) {
	if !l.verbose {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Printf("%s  %s%s\n", timestamp(), serverTag(server), gray(output))
	l.broadcast("output", server, output)
}

// Header prints a deployment phase header.
func (l *Logger) Header(phase string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	line := "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	fmt.Println()
	fmt.Printf("%s %s\n", timestamp(), cyanBold(line))
	fmt.Printf("%s %s %s\n", timestamp(), cyanBold("┃"), greenBold(phase))
	fmt.Printf("%s %s\n", timestamp(), cyanBold(line))
	l.broadcast("header", "", phase)
}

// Banner prints the deployer banner.
func (l *Logger) Banner() {
	l.mu.Lock()
	defer l.mu.Unlock()
	banner := `
    ____             __                    
   / __ \___  ____  / /___  __  _____  _____
  / / / / _ \/ __ \/ / __ \/ / / / _ \/ ___/
 / /_/ /  __/ /_/ / / /_/ / /_/ /  __/ /    
/_____/\___/ .___/_/\____/\__, /\___/_/     
          /_/            /____/              
`
	fmt.Println(cyanBold(banner))
	fmt.Printf("  %s\n\n", gray("Automated Deployment Tool — v1.0.0"))
	l.broadcast("banner", "", "Automated Deployment Tool")
}

// DryRun logs a dry-run notice for a command.
func (l *Logger) DryRun(server, stepName, cmd string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Printf("%s %s%s%s %s → %s\n",
		timestamp(),
		yellowBold("[DRY-RUN]"),
		serverTag(server),
		white(stepName),
		gray("|"),
		gray(cmd),
	)
	l.broadcast("dry-run", server, fmt.Sprintf("%s → %s", stepName, cmd))
}

// Summary prints a deployment summary.
func (l *Logger) Summary(succeeded, failed int, duration time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Println()
	line := "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
	fmt.Printf("%s %s\n", timestamp(), cyanBold(line))
	fmt.Printf("%s %s %s\n", timestamp(), cyanBold("┃"), greenBold("Deployment Summary"))
	fmt.Printf("%s %s\n", timestamp(), cyanBold(line))
	fmt.Printf("%s   Servers succeeded: %s\n", timestamp(), greenBold(fmt.Sprintf("%d", succeeded)))
	if failed > 0 {
		fmt.Printf("%s   Servers failed:    %s\n", timestamp(), redBold(fmt.Sprintf("%d", failed)))
	} else {
		fmt.Printf("%s   Servers failed:    %s\n", timestamp(), gray("0"))
	}
	fmt.Printf("%s   Total duration:    %s\n", timestamp(), white(duration.Round(time.Millisecond).String()))
	fmt.Println()
	
	l.broadcast("summary", "", fmt.Sprintf("Succeeded: %d, Failed: %d, Duration: %s", succeeded, failed, duration.Round(time.Millisecond).String()))
}
