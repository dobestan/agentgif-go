// AgentGIF CLI (Go) — GIF for humans. Cast for agents.
//
// Install: go install github.com/dobestan/agentgif-go@latest
// Usage:   agentgif login | upload | search | list | info | embed | badge
//
// Full documentation: https://agentgif.com/docs/cli/
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/dobestan/agentgif-go/internal"
)

const version = "0.2.0"

func main() {
	checkForUpdates()

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "version", "--version", "-v":
		fmt.Printf("agentgif %s\n", version)
	case "login":
		cmdLogin()
	case "logout":
		cmdLogout()
	case "whoami":
		cmdWhoami()
	case "upload":
		cmdUpload()
	case "search":
		cmdSearch()
	case "list":
		cmdList()
	case "info":
		cmdInfo()
	case "embed":
		cmdEmbed()
	case "update":
		cmdUpdate()
	case "delete":
		cmdDelete()
	case "generate":
		cmdGenerate()
	case "generate-status":
		cmdGenerateStatus()
	case "record":
		cmdRecord()
	case "badge":
		cmdBadge()
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func checkForUpdates() {
	client := internal.NewClient()
	data, err := client.CLIVersion()
	if err != nil {
		return
	}
	if latest, ok := data["latest"]; ok && latest != "" && latest != version {
		fmt.Fprintf(os.Stderr, "Update available: %s → %s. Run: go install github.com/dobestan/agentgif-go@latest\n", version, latest)
	}
}

func requireAuth() {
	if internal.GetAPIKey() == "" {
		fmt.Fprintln(os.Stderr, "Not logged in. Run: agentgif login")
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("AgentGIF — GIF for humans. Cast for agents.")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  login       Authenticate via browser")
	fmt.Println("  logout      Remove stored credentials")
	fmt.Println("  whoami      Show current user info")
	fmt.Println("  upload      Upload a GIF")
	fmt.Println("  search      Search public GIFs")
	fmt.Println("  list        List your GIFs")
	fmt.Println("  info        Show GIF details (JSON)")
	fmt.Println("  embed       Show embed codes")
	fmt.Println("  update      Update GIF metadata")
	fmt.Println("  delete      Delete a GIF")
	fmt.Println("  generate    Generate tape files from a URL")
	fmt.Println("  generate-status  Check generation job status")
	fmt.Println("  record      Record a GIF with VHS then upload")
	fmt.Println("  badge       Terminal-themed package badges")
	fmt.Println("  version     Show version")
	fmt.Println()
	fmt.Println("Docs: https://agentgif.com/docs/cli/")
}

// ── login ───────────────────────────────────────

func cmdLogin() {
	client := internal.NewClient()
	data, err := client.DeviceAuth()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	verifyURL, _ := data["verification_url"].(string)
	userCode, _ := data["user_code"].(string)
	deviceCode, _ := data["device_code"].(string)
	interval, _ := data["interval"].(float64)
	if interval < 1 {
		interval = 5
	}

	fmt.Printf("\nOpen this URL to authenticate:\n  %s\n\n", verifyURL)
	fmt.Printf("Your code: %s\n\n", userCode)

	// Try to open browser
	exec.Command("open", verifyURL).Start()

	fmt.Println("Waiting for approval...")

	for i := 0; i < 60; i++ {
		time.Sleep(time.Duration(interval) * time.Second)

		token, status, err := client.DeviceToken(deviceCode)
		if err != nil {
			continue
		}

		if status == 200 {
			apiKey, _ := token["api_key"].(string)
			username, _ := token["username"].(string)
			internal.SaveCredentials(apiKey, username)
			fmt.Printf("✓ Logged in as @%s\n", username)
			return
		}
		if status == 403 {
			fmt.Fprintln(os.Stderr, "Authorization denied by user")
			os.Exit(1)
		}
		if status == 410 {
			fmt.Fprintln(os.Stderr, "Device code expired — try again")
			os.Exit(1)
		}
		// 400 = still pending, continue
	}
	fmt.Fprintln(os.Stderr, "Authentication timed out after 5 minutes")
	os.Exit(1)
}

// ── logout ──────────────────────────────────────

func cmdLogout() {
	internal.ClearCredentials()
	fmt.Println("✓ Logged out")
}

// ── whoami ──────────────────────────────────────

func cmdWhoami() {
	requireAuth()
	client := internal.NewClient()
	user, err := client.Whoami()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	username, _ := user["username"].(string)
	displayName, _ := user["display_name"].(string)
	uploadCount, _ := user["upload_count"].(float64)
	fmt.Printf("@%s — %s\n", username, displayName)
	fmt.Printf("GIFs: %.0f\n", uploadCount)
}

// ── upload ──────────────────────────────────────

func cmdUpload() {
	requireAuth()
	args := os.Args[2:]
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "Usage: agentgif upload <gif> [--title <t>] [--command <c>] [--tags <t>] [--cast <p>] [--theme <t>] [--unlisted] [--no-repo]")
		os.Exit(1)
	}

	gifPath := args[0]
	opts := map[string]string{}
	unlisted := false
	noRepo := false

	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--title", "-t":
			if i+1 < len(args) {
				opts["title"] = args[i+1]
				i++
			}
		case "--description", "-d":
			if i+1 < len(args) {
				opts["description"] = args[i+1]
				i++
			}
		case "--command", "-c":
			if i+1 < len(args) {
				opts["command"] = args[i+1]
				i++
			}
		case "--tags":
			if i+1 < len(args) {
				opts["tags"] = args[i+1]
				i++
			}
		case "--cast":
			if i+1 < len(args) {
				opts["cast_path"] = args[i+1]
				i++
			}
		case "--theme":
			if i+1 < len(args) {
				opts["theme"] = args[i+1]
				i++
			}
		case "--unlisted":
			unlisted = true
		case "--no-repo":
			noRepo = true
		}
	}

	if unlisted {
		opts["visibility"] = "unlisted"
	} else {
		opts["visibility"] = "public"
	}

	if !noRepo {
		if repo := detectRepo(); repo != "" {
			opts["repo_slug"] = repo
		}
	}

	fmt.Printf("Uploading %s...\n", gifPath)
	client := internal.NewClient()
	result, err := client.Upload(gifPath, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Upload failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✓ Uploaded: %v\n", result["url"])
	if embed, ok := result["embed"].(map[string]interface{}); ok {
		if md, ok := embed["markdown"].(string); ok {
			fmt.Printf("  Embed: %s\n", md)
		}
	}
}

func detectRepo() string {
	cmd := exec.Command("git", "remote", "get-url", "origin")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	url := strings.TrimSpace(string(out))
	url = strings.TrimSuffix(url, "/")
	parts := strings.Split(url, "/")
	name := parts[len(parts)-1]
	return strings.TrimSuffix(name, ".git")
}

// ── search ──────────────────────────────────────

func cmdSearch() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "Usage: agentgif search <query>")
		os.Exit(1)
	}
	query := strings.Join(os.Args[2:], " ")
	client := internal.NewClient()
	data, err := client.Search(query)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	results, _ := data["results"].([]interface{})
	if len(results) == 0 {
		fmt.Println("No results found.")
		return
	}

	fmt.Printf("Search: %s (%v results)\n\n", query, data["count"])
	fmt.Printf("%-10s  %-30s  %s\n", "ID", "Title", "Command")
	fmt.Printf("%-10s  %-30s  %s\n", strings.Repeat("─", 10), strings.Repeat("─", 30), strings.Repeat("─", 20))
	for _, r := range results {
		gif, _ := r.(map[string]interface{})
		id, _ := gif["id"].(string)
		title, _ := gif["title"].(string)
		cmd, _ := gif["command"].(string)
		if len(title) > 30 {
			title = title[:30]
		}
		fmt.Printf("%-10s  %-30s  %s\n", id, title, cmd)
	}
}

// ── list ────────────────────────────────────────

func cmdList() {
	requireAuth()
	repo := ""
	for i := 2; i < len(os.Args); i++ {
		if os.Args[i] == "--repo" && i+1 < len(os.Args) {
			repo = os.Args[i+1]
		}
	}

	client := internal.NewClient()
	data, err := client.ListGifs(repo)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	results, _ := data["results"].([]interface{})
	if len(results) == 0 {
		fmt.Println("No GIFs found.")
		return
	}

	fmt.Printf("My GIFs (%v)\n\n", data["count"])
	fmt.Printf("%-10s  %-30s  %6s\n", "ID", "Title", "Views")
	fmt.Printf("%-10s  %-30s  %6s\n", strings.Repeat("─", 10), strings.Repeat("─", 30), strings.Repeat("─", 6))
	for _, r := range results {
		gif, _ := r.(map[string]interface{})
		id, _ := gif["id"].(string)
		title, _ := gif["title"].(string)
		views, _ := gif["view_count"].(float64)
		if len(title) > 30 {
			title = title[:30]
		}
		fmt.Printf("%-10s  %-30s  %6.0f\n", id, title, views)
	}
}

// ── info ────────────────────────────────────────

func cmdInfo() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "Usage: agentgif info <gifId>")
		os.Exit(1)
	}
	client := internal.NewClient()
	data, err := client.GetGif(os.Args[2])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	out, _ := json.MarshalIndent(data, "", "  ")
	fmt.Println(string(out))
}

// ── embed ───────────────────────────────────────

func cmdEmbed() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "Usage: agentgif embed <gifId> [--format md|html|iframe|script|all]")
		os.Exit(1)
	}
	gifID := os.Args[2]
	format := "all"
	for i := 3; i < len(os.Args); i++ {
		if (os.Args[i] == "--format" || os.Args[i] == "-f") && i+1 < len(os.Args) {
			format = os.Args[i+1]
		}
	}

	client := internal.NewClient()
	codes, err := client.EmbedCodes(gifID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	keyMap := map[string]string{"md": "markdown", "html": "html", "iframe": "iframe", "script": "script"}
	if format == "all" {
		for name, code := range codes {
			fmt.Printf("%s:\n%s\n\n", name, code)
		}
	} else {
		key := keyMap[format]
		if key == "" {
			key = format
		}
		fmt.Println(codes[key])
	}
}

// ── update ──────────────────────────────────────

func cmdUpdate() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "Usage: agentgif update <gifId> [--title <t>] [--description <d>] [--command <c>] [--tags <t>]")
		os.Exit(1)
	}
	requireAuth()
	gifID := os.Args[2]
	fields := map[string]string{}

	for i := 3; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--title", "-t":
			if i+1 < len(os.Args) {
				fields["title"] = os.Args[i+1]
				i++
			}
		case "--description", "-d":
			if i+1 < len(os.Args) {
				fields["description"] = os.Args[i+1]
				i++
			}
		case "--command", "-c":
			if i+1 < len(os.Args) {
				fields["command"] = os.Args[i+1]
				i++
			}
		case "--tags":
			if i+1 < len(os.Args) {
				fields["tags"] = os.Args[i+1]
				i++
			}
		}
	}

	if len(fields) == 0 {
		fmt.Fprintln(os.Stderr, "No fields to update. Use --title, --description, --command, or --tags.")
		os.Exit(1)
	}

	client := internal.NewClient()
	result, err := client.UpdateGif(gifID, fields)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✓ Updated %s: %v\n", gifID, result["title"])
}

// ── delete ──────────────────────────────────────

func cmdDelete() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "Usage: agentgif delete <gifId> [-y]")
		os.Exit(1)
	}
	requireAuth()
	gifID := os.Args[2]

	// Check for -y flag
	confirmed := false
	for _, a := range os.Args[3:] {
		if a == "-y" || a == "--yes" {
			confirmed = true
		}
	}

	if !confirmed {
		fmt.Printf("Delete %s? [y/N] ", gifID)
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Scan()
		if strings.ToLower(scanner.Text()) != "y" {
			fmt.Println("Cancelled.")
			return
		}
	}

	client := internal.NewClient()
	if err := client.DeleteGif(gifID); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✓ Deleted %s\n", gifID)
}

// ── generate ────────────────────────────────────

func cmdGenerate() {
	requireAuth()
	args := os.Args[2:]

	sourceURL := ""
	sourceType := ""
	pypiPkg := ""
	npmPkg := ""
	maxGifs := 5
	noWait := false
	useStdin := false

	// Parse flags and positional arg
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--pypi":
			if i+1 < len(args) {
				pypiPkg = args[i+1]
				i++
			}
		case "--npm":
			if i+1 < len(args) {
				npmPkg = args[i+1]
				i++
			}
		case "--max", "--max-gifs":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &maxGifs)
				i++
			}
		case "--no-wait":
			noWait = true
		case "--stdin":
			useStdin = true
		case "--source-type":
			if i+1 < len(args) {
				sourceType = args[i+1]
				i++
			}
		default:
			if !strings.HasPrefix(args[i], "-") && sourceURL == "" {
				sourceURL = args[i]
			}
		}
	}

	rawMarkdown := ""

	// Resolve source from shortcut flags
	if pypiPkg != "" {
		sourceURL = fmt.Sprintf("https://pypi.org/project/%s/", pypiPkg)
		sourceType = "pypi"
	} else if npmPkg != "" {
		sourceURL = fmt.Sprintf("https://www.npmjs.com/package/%s", npmPkg)
		sourceType = "npm"
	} else if useStdin {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading stdin: %v\n", err)
			os.Exit(1)
		}
		rawMarkdown = string(data)
		if rawMarkdown == "" {
			fmt.Fprintln(os.Stderr, "No input on stdin. Pipe markdown: cat README.md | agentgif generate --stdin")
			os.Exit(1)
		}
	} else if sourceURL != "" && sourceType == "" {
		sourceType = detectSourceType(sourceURL)
	}

	if sourceURL == "" && rawMarkdown == "" {
		fmt.Fprintln(os.Stderr, "Usage: agentgif generate <url> [--pypi <pkg>] [--npm <pkg>] [--max N] [--no-wait] [--stdin]")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "Examples:")
		fmt.Fprintln(os.Stderr, "  agentgif generate https://github.com/fyipedia/colorfyi")
		fmt.Fprintln(os.Stderr, "  agentgif generate --pypi colorfyi")
		fmt.Fprintln(os.Stderr, "  agentgif generate --npm emojifyi")
		fmt.Fprintln(os.Stderr, "  cat README.md | agentgif generate --stdin")
		os.Exit(1)
	}

	payload := map[string]interface{}{
		"max_gifs": maxGifs,
	}
	if sourceURL != "" {
		payload["source_url"] = sourceURL
	}
	if sourceType != "" {
		payload["source_type"] = sourceType
	}
	if rawMarkdown != "" {
		payload["raw_markdown"] = rawMarkdown
	}

	client := internal.NewClient()
	result, err := client.GenerateTape(payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	jobID, _ := result["job_id"].(string)

	if noWait {
		fmt.Printf("Job created: %s\n", jobID)
		if statusURL, ok := result["status_url"].(string); ok && statusURL != "" {
			fmt.Printf("  Status URL: %s\n", statusURL)
		}
		fmt.Printf("  Check: agentgif generate-status %s\n", jobID)
		return
	}

	fmt.Printf("Generation started: %s\n", jobID)
	fmt.Printf("Polling for status...\n\n")

	pollGenerateStatus(client, jobID)
}

func detectSourceType(u string) string {
	if strings.Contains(u, "github.com") {
		return "github"
	}
	if strings.Contains(u, "pypi.org") {
		return "pypi"
	}
	if strings.Contains(u, "npmjs.com") {
		return "npm"
	}
	return "url"
}

func pollGenerateStatus(client *internal.Client, jobID string) {
	deadline := time.Now().Add(5 * time.Minute)
	lastStatus := ""

	for time.Now().Before(deadline) {
		data, err := client.GenerateStatus(jobID)
		if err != nil {
			// Retry on 5xx errors
			if apiErr, ok := err.(*internal.APIError); ok && apiErr.Status >= 500 {
				time.Sleep(2 * time.Second)
				continue
			}
			fmt.Fprintf(os.Stderr, "Error polling: %v\n", err)
			os.Exit(1)
		}

		status, _ := data["status"].(string)
		if status != lastStatus {
			fmt.Printf("Status: %s\n", status)
			lastStatus = status
		}

		if status == "completed" {
			printGenerateResult(data)
			return
		}
		if status == "failed" {
			errMsg, _ := data["error_message"].(string)
			if errMsg == "" {
				errMsg = "Unknown error"
			}
			fmt.Fprintf(os.Stderr, "Generation failed: %s\n", errMsg)
			os.Exit(1)
		}

		time.Sleep(2 * time.Second)
	}
	fmt.Fprintf(os.Stderr, "Timed out after 5 minutes. Check status:\n  agentgif generate-status %s\n", jobID)
	os.Exit(1)
}

func printGenerateResult(data map[string]interface{}) {
	gifsCreated, _ := data["gifs_created"].(float64)
	gifs, _ := data["gifs"].([]interface{})
	if gifsCreated == 0 {
		gifsCreated = float64(len(gifs))
	}
	fmt.Printf("\nDone! %.0f GIFs generated.\n\n", gifsCreated)

	if len(gifs) > 0 {
		fmt.Printf("%-10s  %-30s  %s\n", "ID", "Title", "URL")
		fmt.Printf("%-10s  %-30s  %s\n", strings.Repeat("─", 10), strings.Repeat("─", 30), strings.Repeat("─", 40))
		for _, g := range gifs {
			gif, _ := g.(map[string]interface{})
			id, _ := gif["id"].(string)
			title, _ := gif["title"].(string)
			gifURL, _ := gif["url"].(string)
			if len(title) > 30 {
				title = title[:30]
			}
			fmt.Printf("%-10s  %-30s  %s\n", id, title, gifURL)
		}
	}
}

func printGenerateStatus(jobID string, data map[string]interface{}) {
	status, _ := data["status"].(string)
	fmt.Printf("Job:    %s\n", jobID)
	fmt.Printf("Status: %s\n", status)

	if cmdsFound, ok := data["commands_found"].(float64); ok && cmdsFound > 0 {
		fmt.Printf("Commands found: %.0f\n", cmdsFound)
	}
	if gifsCreated, ok := data["gifs_created"].(float64); ok && gifsCreated > 0 {
		fmt.Printf("GIFs created:   %.0f\n", gifsCreated)
	}
	if errMsg, ok := data["error_message"].(string); ok && errMsg != "" {
		fmt.Printf("Error: %s\n", errMsg)
	}

	gifs, _ := data["gifs"].([]interface{})
	if len(gifs) > 0 {
		fmt.Println()
		fmt.Printf("%-10s  %-30s  %s\n", "ID", "Title", "URL")
		fmt.Printf("%-10s  %-30s  %s\n", strings.Repeat("─", 10), strings.Repeat("─", 30), strings.Repeat("─", 40))
		for _, g := range gifs {
			gif, _ := g.(map[string]interface{})
			id, _ := gif["id"].(string)
			title, _ := gif["title"].(string)
			gifURL, _ := gif["url"].(string)
			if len(title) > 30 {
				title = title[:30]
			}
			fmt.Printf("%-10s  %-30s  %s\n", id, title, gifURL)
		}
	}
}

// ── generate-status ─────────────────────────────

func cmdGenerateStatus() {
	requireAuth()
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "Usage: agentgif generate-status <job_id> [--poll] [--json]")
		os.Exit(1)
	}

	jobID := os.Args[2]
	poll := false
	jsonOutput := false
	for _, a := range os.Args[3:] {
		switch a {
		case "--poll":
			poll = true
		case "--json":
			jsonOutput = true
		}
	}

	client := internal.NewClient()

	if poll {
		pollGenerateStatus(client, jobID)
		return
	}

	data, err := client.GenerateStatus(jobID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if jsonOutput {
		out, _ := json.MarshalIndent(data, "", "  ")
		fmt.Println(string(out))
	} else {
		printGenerateStatus(jobID, data)
	}
}

// ── record ──────────────────────────────────────

func cmdRecord() {
	requireAuth()
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "Usage: agentgif record <tape_file> [--theme <t>] [--title <t>] [--tags <t>] [--unlisted]")
		os.Exit(1)
	}

	tapeFile := os.Args[2]

	// Verify tape file exists
	if _, err := os.Stat(tapeFile); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: tape file not found: %s\n", tapeFile)
		os.Exit(1)
	}

	// Check vhs is installed
	if _, err := exec.LookPath("vhs"); err != nil {
		fmt.Fprintln(os.Stderr, "Error: vhs is not installed. Install it: https://github.com/charmbracelet/vhs")
		os.Exit(1)
	}

	// Parse upload options from remaining args
	opts := map[string]string{}
	for i := 3; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--title", "-t":
			if i+1 < len(os.Args) {
				opts["title"] = os.Args[i+1]
				i++
			}
		case "--description", "-d":
			if i+1 < len(os.Args) {
				opts["description"] = os.Args[i+1]
				i++
			}
		case "--command", "-c":
			if i+1 < len(os.Args) {
				opts["command"] = os.Args[i+1]
				i++
			}
		case "--tags":
			if i+1 < len(os.Args) {
				opts["tags"] = os.Args[i+1]
				i++
			}
		case "--theme":
			if i+1 < len(os.Args) {
				opts["theme"] = os.Args[i+1]
				i++
			}
		case "--unlisted":
			opts["visibility"] = "unlisted"
		}
	}

	// Auto-generate title from filename if not provided
	if opts["title"] == "" {
		base := strings.TrimSuffix(filepath.Base(tapeFile), filepath.Ext(tapeFile))
		opts["title"] = titleCase(strings.NewReplacer("-", " ", "_", " ").Replace(base))
	}

	if _, ok := opts["visibility"]; !ok {
		opts["visibility"] = "public"
	}

	// Parse Output path from tape file
	gifPath := parseOutputFromTape(tapeFile)
	if gifPath == "" {
		// Default: same name with .gif extension
		gifPath = strings.TrimSuffix(tapeFile, filepath.Ext(tapeFile)) + ".gif"
	}

	// Run vhs
	fmt.Printf("Recording %s...\n", tapeFile)
	cmd := exec.Command("vhs", tapeFile)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "vhs failed: %v\n", err)
		os.Exit(1)
	}

	// Verify GIF was created
	if _, err := os.Stat(gifPath); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Expected output not found: %s\n", gifPath)
		os.Exit(1)
	}

	// Look for cast file (VHS generates it if tape has `Set CastFile`)
	castPath := strings.TrimSuffix(tapeFile, filepath.Ext(tapeFile)) + ".cast"
	if _, err := os.Stat(castPath); err == nil {
		opts["cast_path"] = castPath
	}

	// Upload
	fmt.Printf("Uploading %s...\n", gifPath)
	client := internal.NewClient()
	result, err := client.Upload(gifPath, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Upload failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✓ Recorded and uploaded: %v\n", result["url"])
	if embed, ok := result["embed"].(map[string]interface{}); ok {
		if md, ok := embed["markdown"].(string); ok {
			fmt.Printf("  Embed: %s\n", md)
		}
	}
}

func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
		}
	}
	return strings.Join(words, " ")
}

func parseOutputFromTape(tapeFile string) string {
	f, err := os.Open(tapeFile)
	if err != nil {
		return ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "Output ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Output"))
		}
	}
	return ""
}

// ── badge ───────────────────────────────────────

func cmdBadge() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: agentgif badge <url|themes>")
		fmt.Println()
		fmt.Println("  url      Generate a badge URL and embed codes")
		fmt.Println("  themes   List available terminal themes")
		os.Exit(1)
	}

	switch os.Args[2] {
	case "url":
		cmdBadgeURL()
	case "themes":
		cmdBadgeThemes()
	default:
		fmt.Fprintf(os.Stderr, "Unknown badge command: %s\n", os.Args[2])
		os.Exit(1)
	}
}

func cmdBadgeURL() {
	provider := ""
	pkg := ""
	metric := "version"
	theme := ""
	style := ""
	format := "all"

	for i := 3; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--provider", "-p":
			if i+1 < len(os.Args) {
				provider = os.Args[i+1]
				i++
			}
		case "--package", "-k":
			if i+1 < len(os.Args) {
				pkg = os.Args[i+1]
				i++
			}
		case "--metric", "-m":
			if i+1 < len(os.Args) {
				metric = os.Args[i+1]
				i++
			}
		case "--theme":
			if i+1 < len(os.Args) {
				theme = os.Args[i+1]
				i++
			}
		case "--style":
			if i+1 < len(os.Args) {
				style = os.Args[i+1]
				i++
			}
		case "--format", "-f":
			if i+1 < len(os.Args) {
				format = os.Args[i+1]
				i++
			}
		}
	}

	if provider == "" || pkg == "" {
		fmt.Fprintln(os.Stderr, "Usage: agentgif badge url -p <provider> -k <package> [--metric <m>] [--theme <t>] [--style <s>] [--format <f>]")
		os.Exit(1)
	}

	opts := map[string]string{"metric": metric, "theme": theme, "style": style}
	client := internal.NewClient()
	data, err := client.BadgeURL(provider, pkg, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	switch format {
	case "all":
		fmt.Printf("URL:  %s\n", data["url"])
		fmt.Printf("Markdown:\n%s\n", data["markdown"])
		fmt.Printf("HTML:\n%s\n", data["html"])
		fmt.Printf("Image:\n%s\n", data["img"])
	case "url":
		fmt.Println(data["url"])
	case "md":
		fmt.Println(data["markdown"])
	case "html":
		fmt.Println(data["html"])
	case "img":
		fmt.Println(data["img"])
	}
}

func cmdBadgeThemes() {
	client := internal.NewClient()
	data, err := client.BadgeThemes()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	count, _ := data["count"].(float64)
	fmt.Printf("Badge Themes (%.0f)\n\n", count)
	fmt.Printf("%-20s  %-25s  %-12s  %s\n", "Slug", "Name", "Category", "Preview URL")
	fmt.Printf("%-20s  %-25s  %-12s  %s\n", strings.Repeat("─", 20), strings.Repeat("─", 25), strings.Repeat("─", 12), strings.Repeat("─", 40))

	themes, _ := data["themes"].([]interface{})
	for _, t := range themes {
		th, _ := t.(map[string]interface{})
		slug, _ := th["slug"].(string)
		name, _ := th["name"].(string)
		cat, _ := th["category"].(string)
		previewURL, _ := th["preview_url"].(string)
		if len(name) > 25 {
			name = name[:25]
		}
		fmt.Printf("%-20s  %-25s  %-12s  %s\n", slug, name, cat, previewURL)
	}
}
