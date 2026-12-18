// Command hogorun runs a js/wasm program using hogosuru in a headless Chrome,
// and forwards its output and exit code. It is meant for go test:
//
//	GOOS=js GOARCH=wasm go test -exec hogorun ./...
//
// The page forbids eval, as a strict Content-Security-Policy does, unless
// -unsafe-eval is given before the program.
//
// It also runs an application, in a Chrome that can be seen:
//
//	hogorun -headless=false -static . -index index.html -as app.wasm app.wasm
//
// -static serves the files of a folder for the addresses hogorun does not
// answer, -index serves one of them instead of the page of hogorun (with no
// Content-Security-Policy, the page starts the program itself), -as serves the
// program also at that address. The output of the program is then in the
// console of the browser, and closing the browser stops hogorun.
//
// -ws /ws stands for the WebSocket of the application's server at that
// address: hogorun accepts the connections of the page and prints what it
// sends. The page gets hogorunWS.send(message), which makes hogorun send the
// message to them, as the server would:
//
//	await hogorunWS.send({ state: "on" }) // a string is sent as it is
//
// go test and go run give no flags: HOGORUN_STATIC, HOGORUN_INDEX, HOGORUN_AS,
// HOGORUN_WS and HOGORUN_HEADLESS=off do the same. CHROME gives the browser to use, and
// HOGORUN_CHROME_FLAGS extra flags.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/realPy/hogosuru/v2/glue"
)

const csp = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'%s; style-src 'self' 'unsafe-inline'"

const page = `<!doctype html><meta charset="utf-8"><title>hogorun</title>
<body><script src="wasm_exec.js"></script><script type="module" src="main.js"></script>`

const mainJS = `import { run } from "./hogosuru.js";
let queue = Promise.resolve();
const post = (path, body) => { queue = queue.then(() => fetch(path, { method: "POST", body })).catch(() => {}); };
let exited = false;
const crash = (e) => {
  if (exited) return; // a Go timer may outlive the program
  post("/out", "hogorun: " + (e?.stack ?? e) + "\n"); post("/exit", "2");
};
addEventListener("error", (e) => {
  // A harmless warning of the browser, reported as an error.
  if (!e.message?.startsWith("ResizeObserver loop")) crash(e.error ?? e.message);
});
addEventListener("unhandledrejection", (e) => crash(e.reason));
globalThis.fs.writeSync = (fd, buf) => { post("/out", buf.slice()); return buf.length; };
globalThis.fs.write = (fd, buf, offset, length, position, done) => {
  post("/out", buf.slice(offset, offset + length));
  done(null, length);
};
// TinyGo writes its output to the console.
for (const f of ["log", "error"]) {
  const print = console[f].bind(console);
  console[f] = (...a) => { print(...a); post("/out", a.join(" ") + "\n"); };
}
const go = new Go();
go.argv = await (await fetch("/args")).json();
let code = 0;
go.exit = (c) => { code = c; exited = true; };
run("prog.wasm", { go }).then((c) => post("/exit", String(c ?? code)), crash);
`

// config is what main reads from the flags and the environment.
type config struct {
	unsafeEval bool
	wasmExec   string
	static     string // folder served for the other addresses
	index      string // page of the application, in static
	as         string // other address of the program
	headless   bool
	addr       string
	ws         string // address of the WebSocket of -ws
	hub        *wsHub // its server, made by newHandler if nil
}

func main() {
	var c config
	flag.BoolVar(&c.unsafeEval, "unsafe-eval", false, "let the program use eval")
	flag.StringVar(&c.wasmExec, "wasm-exec", "", "wasm_exec.js of the compiler used (default the one of go)")
	flag.StringVar(&c.static, "static", os.Getenv("HOGORUN_STATIC"), "folder served for the other addresses (HOGORUN_STATIC)")
	flag.StringVar(&c.index, "index", os.Getenv("HOGORUN_INDEX"), "page of the application in the static folder, served at / (HOGORUN_INDEX)")
	flag.StringVar(&c.as, "as", os.Getenv("HOGORUN_AS"), "other address of the program, as app.wasm (HOGORUN_AS)")
	flag.BoolVar(&c.headless, "headless", os.Getenv("HOGORUN_HEADLESS") != "off", "hide the browser (HOGORUN_HEADLESS=off shows it)")
	flag.StringVar(&c.addr, "addr", "127.0.0.1:0", "address of the server")
	flag.StringVar(&c.ws, "ws", os.Getenv("HOGORUN_WS"), "address of a WebSocket for the page, as /ws: what the page sends is printed, hogorunWS.send(message) in the page sends to it (HOGORUN_WS)")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: hogorun [flags] prog.wasm [args]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	code, err := run(flag.Arg(0), flag.Args()[1:], c)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hogorun:", err)
		code = 2
	}
	os.Exit(code)
}

// newHandler answers the page: the program, its arguments, its output and its
// exit code, the test addresses, and the static files.
func newHandler(prog string, argv []string, c config, wasmExec []byte, exit chan<- int) (http.Handler, error) {
	if c.index != "" && c.static == "" {
		return nil, errors.New("-index needs -static")
	}
	policy := fmt.Sprintf(csp, "")
	if c.unsafeEval {
		policy = fmt.Sprintf(csp, " 'unsafe-eval'")
	}
	mux := http.NewServeMux()
	serve := func(path, mime string, body []byte) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", mime)
			w.Header().Set("Content-Security-Policy", policy)
			// Isolation gives the page precise timers.
			w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
			w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
			w.Write(body)
		})
	}
	argsJSON, err := json.Marshal(argv)
	if err != nil {
		return nil, err
	}
	if c.ws != "" {
		ws := "/" + strings.Trim(c.ws, "/")
		if c.hub == nil {
			c.hub = newHub(os.Stderr)
		}
		mux.HandleFunc("GET "+ws, c.hub.serve)
		mux.HandleFunc("POST /hogorun-ws", c.hub.push)
		serve("/hogorun-ws.js", "text/javascript", []byte(wsJS))
	}
	if c.index != "" {
		index := filepath.Join(c.static, filepath.FromSlash(c.index))
		mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if c.ws == "" {
				http.ServeFile(w, r, index)
				return
			}
			b, err := os.ReadFile(index)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			w.Write(withScript(b))
		})
	} else if c.ws != "" {
		serve("/{$}", "text/html", withScript([]byte(page)))
	} else {
		serve("/{$}", "text/html", []byte(page))
	}
	serve("/main.js", "text/javascript", []byte(mainJS))
	serve("/wasm_exec.js", "text/javascript", wasmExec)
	serve("/hogosuru.js", "text/javascript", glue.JS)
	serve("/hogosuru-worker.js", "text/javascript", glue.WorkerJS)
	serve("/hogosuru-sw.js", "text/javascript", glue.ServiceWorkerJS)
	serve("/hogosuru-brotli.wasm", "application/wasm", glue.BrotliWASM)
	// Answers too late, to test time limits, and repeats what it receives.
	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	})
	mux.HandleFunc("GET /echo", echo)
	// Receives slowly, and answers with what it got.
	mux.HandleFunc("POST /upload", func(w http.ResponseWriter, r *http.Request) {
		n, buf := 0, make([]byte, 1<<20)
		for {
			m, err := io.ReadFull(r.Body, buf)
			n += m
			if err != nil {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		w.Header().Set("X-Got", r.Header.Get("X-Test")+r.Header.Get("Content-Type"))
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, "%d bytes é", n)
	})
	// The test data of the current package.
	mux.Handle("GET /testdata/", http.StripPrefix("/testdata/", http.FileServer(http.Dir("testdata"))))
	serve("/args", "application/json", argsJSON)
	program := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/wasm")
		http.ServeFile(w, r, prog)
	}
	mux.HandleFunc("GET /prog.wasm", program)
	if c.as != "" {
		mux.HandleFunc("GET /"+strings.TrimPrefix(c.as, "/"), program)
	}
	mux.HandleFunc("POST /out", func(w http.ResponseWriter, r *http.Request) { io.Copy(os.Stdout, r.Body) })
	mux.HandleFunc("POST /exit", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		code, err := strconv.Atoi(string(b))
		if err != nil {
			code = 2
		}
		select {
		case exit <- code:
		default:
		}
	})
	// The other addresses, whatever the method, are the files of the folder.
	if c.static != "" {
		root, err := filepath.Abs(c.static)
		if err != nil {
			return nil, err
		}
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				fmt.Fprintln(os.Stderr, "hogorun:", r.Method, r.URL.Path)
			}
			http.ServeFile(w, r, filepath.Join(root, filepath.FromSlash(path.Clean("/"+r.URL.Path))))
		})
	}
	return mux, nil
}

func run(prog string, args []string, c config) (int, error) {
	wasmExec, err := readWasmExec(c.wasmExec)
	if err != nil {
		return 0, err
	}
	chrome, err := findChrome()
	if err != nil {
		return 0, err
	}
	argv := []string{prog}
	for _, a := range args {
		// go test asks for a log of the opened files: there is no file here.
		if !strings.HasPrefix(a, "-test.testlogfile=") {
			argv = append(argv, a)
		}
	}

	exit := make(chan int, 1)
	handler, err := newHandler(prog, argv, c, wasmExec, exit)
	if err != nil {
		return 0, err
	}
	l, err := net.Listen("tcp", c.addr)
	if err != nil {
		return 0, err
	}
	defer l.Close()
	go http.Serve(l, handler)
	url := "http://" + l.Addr().String() + "/"

	profile, err := os.MkdirTemp("", "hogorun")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(profile)
	flags := []string{"--no-first-run", "--no-default-browser-check", "--user-data-dir=" + profile}
	if c.headless {
		flags = append(flags, "--headless=new", "--disable-gpu")
	} else {
		fmt.Fprintln(os.Stderr, "hogorun:", url)
	}
	flags = append(flags, strings.Fields(os.Getenv("HOGORUN_CHROME_FLAGS"))...)
	cmd := exec.Command(chrome, append(flags, url)...)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	died := make(chan error, 1)
	go func() { died <- cmd.Wait() }()

	quit := func() {
		cmd.Process.Signal(os.Interrupt)
		select {
		case <-died:
		case <-time.After(5 * time.Second):
			cmd.Process.Kill()
			<-died
		}
	}
	select {
	case code := <-exit:
		quit()
		return code, nil
	case s := <-stop:
		quit()
		if !c.headless {
			return 0, nil
		}
		return 0, fmt.Errorf("stopped by signal: %v", s)
	case err := <-died:
		// The window of the browser was closed.
		if !c.headless {
			return 0, nil
		}
		return 0, fmt.Errorf("the browser stopped: %v", err)
	}
}

func readWasmExec(path string) ([]byte, error) {
	if path != "" {
		return os.ReadFile(path)
	}
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(strings.TrimSpace(string(root)), "lib", "wasm", "wasm_exec.js"))
}

func findChrome() (string, error) {
	if c := os.Getenv("CHROME"); c != "" {
		return c, nil
	}
	for _, c := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"} {
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", errors.New("no Chrome found, set CHROME")
}
