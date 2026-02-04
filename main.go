package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type Step struct {
	Name    string                 `toml:"name"`
	Bench   bool                   `toml:"bench"`
	Batch   int                    `toml:"batch"`
	Tasks   int                    `toml:"tasks"`
	Payload map[string]interface{} `toml:"payload"`
}

type Config struct {
	Steps []Step `toml:"steps"`
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	// First pass: find -server and its argument
	serverFlagIndex := -1
	for i, arg := range os.Args {
		if arg == "-server" || arg == "--server" {
			serverFlagIndex = i
			break
		}
	}

	if serverFlagIndex == -1 || serverFlagIndex+1 >= len(os.Args) {
		fmt.Println("Error: -server <executable> is required")
		os.Exit(1)
	}

	serverPath := os.Args[serverFlagIndex+1]

	// Everything after the executable is passed to the server
	serverArgs := []string{}
	if serverFlagIndex+2 < len(os.Args) {
		serverArgs = os.Args[serverFlagIndex+2:]
	}

	// Now parse *your* flags from the part BEFORE -server
	benchArgs := os.Args[1:serverFlagIndex]

	fs := flag.NewFlagSet("mcp-bench", flag.ExitOnError)
	logFile := fs.String("log-file", "", "Log raw JSON messages")

	err := fs.Parse(benchArgs)
	if err != nil {
		panic(err)
	}

	fmt.Println("Benchmark tool flags:")
	fmt.Println("  log-file:", *logFile)

	fmt.Println("Server executable:", serverPath)
	fmt.Println("Server args:", serverArgs)

	// ... continue with benchmark logic ...

	// Load TOML config from bench.toml
	configBytes, err := os.ReadFile("bench.toml")
	must(err)

	var cfg Config
	must(toml.Unmarshal(configBytes, &cfg))

	// Start server
	cmd := exec.Command(serverPath, serverArgs...)
	stdin, err := cmd.StdinPipe()
	must(err)
	stdout, err := cmd.StdoutPipe()
	must(err)
	cmd.Stderr = os.Stderr

	must(cmd.Start())

	reader := bufio.NewReader(stdout)
	writer := bufio.NewWriter(stdin)

	var logWriter io.Writer
	enableLogging := *logFile != ""
	if enableLogging {
		f, err := os.Create(*logFile)
		must(err)
		logWriter = f
	}

	log := func(prefix string, data []byte) {
		if enableLogging {
			fmt.Fprintf(logWriter, "%s %s\n", prefix, data)
		}
	}

	// Read loop goroutine
	responses := make(chan []byte, 1024)
	go func() {
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				close(responses)
				return
			}
			log("<--", line)
			responses <- bytes.TrimSpace(line)
		}
	}()

	// Send request helper with mutex for concurrent writes
	var sendMutex sync.Mutex
	send := func(payload map[string]interface{}) {
		b, err := json.Marshal(payload)
		must(err)
		b = append(b, '\n')
		log("-->", b)

		sendMutex.Lock()
		defer sendMutex.Unlock()
		_, err = writer.Write(b)
		must(err)
		writer.Flush()
	}

	// Wait for a single response
	waitResponse := func() []byte {
		resp := <-responses
		return resp
	}

	// Benchmark execution
	for _, step := range cfg.Steps {
		if !step.Bench {
			continue
		}

		fmt.Printf("== Step: %s ==\n", step.Name)

		// Simple request
		if step.Batch == 0 && step.Tasks == 0 {
			send(step.Payload)
			resp := waitResponse()
			fmt.Printf("Response: %s\n", resp)
			continue
		}

		// Batch benchmark
		batch := step.Batch
		tasks := step.Tasks

		fmt.Printf("Running %d tasks in batches of %d\n", tasks, batch)

		start := time.Now()

		var wg sync.WaitGroup
		wg.Add(tasks)

		for i := 0; i < tasks; i++ {
			go func() {
				defer wg.Done()
				send(step.Payload)
				_ = waitResponse()
			}()
		}

		wg.Wait()
		elapsed := time.Since(start)

		fmt.Printf("Completed %d tasks in %s (%.2f req/s)\n",
			tasks, elapsed, float64(tasks)/elapsed.Seconds())
	}

	cmd.Process.Kill()
}
