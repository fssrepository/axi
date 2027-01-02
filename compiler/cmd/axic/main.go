package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	axi "github.com/fssrepository/axi/compiler"
	"github.com/fssrepository/axi/compiler/aim"
	nativeProgram "github.com/fssrepository/axi/compiler/program"
)

func load(path string, value any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return fmt.Errorf("unexpected content after JSON record")
	}
	return nil
}

func compile() (string, error) {
	emit := flag.String("emit", "asm", "asm, aim, proof, query, contract, explain, impact, interface, deps, affected, rewrite, axi, rust or verilog")
	library := flag.String("module", "", "changed library for an affected query against previous AIM records")
	port := flag.Int("port", -1, "graph port for an impact query")
	cpu := flag.String("cpu", "", "program CPU extension, avx2 requires a compatible host")
	recipe := flag.String("recipe", "", "force core-N or core-N-runs-LEVELS for programs, or scalar, sse2-tail, sse2-mask, sse2-negate or sse2-exact")
	snapshot := flag.String("snapshot", "", "read measured candidates from a frozen JSON snapshot")
	usage := flag.String("usage", "", "project total cost for a workload plan")
	scope := flag.String("scope", "", "required host and workload identifier for a snapshot")
	jobs := flag.Int("j", runtime.GOMAXPROCS(0), "maximum concurrent input files")
	dir := flag.String("out-dir", "", "write each output to its own file")
	out := flag.String("o", "", "write a standalone Linux x86-64 executable")
	flag.Parse()
	if *out != "" {
		if flag.NArg() != 1 || *dir != "" || *emit != "asm" || *scope != "" || *snapshot != "" || *usage != "" || *library != "" || *port >= 0 {
			return "", fmt.Errorf("-o requires one program, optionally -recipe and -cpu")
		}
		return "", buildExecutable(flag.Arg(0), *out, *recipe, *cpu)
	}
	if flag.NArg() == 0 || *jobs < 1 {
		return "", fmt.Errorf("expected input files and a positive job count")
	}
	if (*emit == "impact") != (*port >= 0) {
		return "", fmt.Errorf("impact requires -port and only impact accepts a port")
	}
	if (*emit == "affected") != (*library != "") {
		return "", fmt.Errorf("affected requires -module and only affected accepts a module")
	}
	if *emit == "affected" {
		if *recipe != "" || *scope != "" || *snapshot != "" || *usage != "" {
			return "", fmt.Errorf("affected reads previous descriptors without build settings")
		}
		exports, err := axi.InterfaceFile(*library)
		if err != nil {
			return "", err
		}
		return batch(flag.Args(), *jobs, *dir, *emit, func(path string) (string, error) {
			prev, err := axi.Inspect(path)
			if err != nil {
				return "", err
			}
			review, err := prev.Affected(exports)
			if err != nil {
				return "", err
			}
			return encode(review)
		})
	}
	var evidence *axi.Snapshot
	if *snapshot != "" {
		selected, err := aim.ReadSnapshot(*snapshot, *cpu)
		if err != nil {
			return "", err
		}
		evidence = &selected
	}
	if *usage != "" {
		if evidence == nil {
			return "", fmt.Errorf("usage requires a snapshot")
		}
		var u axi.Usage
		if err := load(*usage, &u); err != nil {
			return "", err
		}
		planned, err := evidence.WithUsage(u)
		if err != nil {
			return "", err
		}
		evidence = &planned
	}
	return batch(flag.Args(), *jobs, *dir, *emit, func(path string) (string, error) {
		return compileFileForCPU(path, *emit, *port, *recipe, *scope, evidence, *cpu)
	})
}

// Keep result order and the first diagnostic independent of worker scheduling.
func batch(paths []string, jobs int, dir, emit string, build func(string) (string, error)) (string, error) {
	ext := map[string]string{"asm": "s", "axi": "axi", "rust": "rs", "verilog": "v"}[emit]
	if ext != "" && len(paths) > 1 && dir == "" {
		return "", fmt.Errorf("multiple code outputs require -out-dir")
	}
	if ext == "" {
		ext = emit + ".json"
	}
	files := make([]string, len(paths))
	seen := map[string]bool{}
	if dir != "" {
		for i, path := range paths {
			files[i] = filepath.Join(dir, filepath.Base(path)+"."+ext)
			if seen[files[i]] {
				return "", fmt.Errorf("duplicate destination %s", files[i])
			}
			seen[files[i]] = true
		}
	}
	outputs, errs := make([]string, len(paths)), make([]error, len(paths))
	queue := make(chan int)
	var group sync.WaitGroup
	for range min(jobs, len(paths)) {
		group.Add(1)
		go func() {
			defer group.Done()
			for i := range queue {
				outputs[i], errs[i] = build(paths[i])
			}
		}()
	}
	for i := range paths {
		queue <- i
	}
	close(queue)
	group.Wait()
	for i, err := range errs {
		if err != nil {
			return "", fmt.Errorf("%s: %w", paths[i], err)
		}
	}
	if dir == "" {
		return strings.Join(outputs, ""), nil
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	for i, file := range files {
		// Avoid triggering downstream assemblers for unaffected maps.
		if info, err := os.Lstat(file); err == nil {
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("expected a regular output file at %s", file)
			}
			if info.Size() == int64(len(outputs[i])) {
				if current, err := os.ReadFile(file); err == nil && string(current) == outputs[i] {
					continue
				}
			}
		}
		if err := os.WriteFile(file, []byte(outputs[i]), 0644); err != nil {
			return "", err
		}
	}
	return "", nil
}

func compileFile(path, emit string, port int, recipe, scope string, evidence *axi.Snapshot) (string, error) {
	return compileFileForCPU(path, emit, port, recipe, scope, evidence, "")
}

func compileFileForCPU(path, emit string, port int, recipe, scope string, evidence *axi.Snapshot, cpu string) (string, error) {
	if cpu != "" && (!strings.HasSuffix(path, ".axi") || emit == "interface") {
		return "", fmt.Errorf("-cpu requires a program source")
	}
	var a axi.Artifact
	var err error
	if strings.HasSuffix(path, ".o") || strings.HasSuffix(path, ".aim.json") || axi.IsELF(path) {
		if recipe != "" || scope != "" || evidence != nil || emit == "explain" {
			return "", fmt.Errorf("recorded descriptors are read-only, use the source and snapshot to rank candidates")
		}
		raw, errRead := axi.ReadAIM(path)
		if errRead != nil {
			return "", errRead
		}
		var header struct {
			Schema string `json:"schema"`
		}
		if err := json.Unmarshal(raw, &header); err != nil {
			return "", err
		}
		if header.Schema == axi.ProgramSchema {
			var p axi.ProgramArtifact
			if err := json.Unmarshal(raw, &p); err != nil {
				return "", err
			}
			if p.GraphID == "" || p.Implementation == "" || p.Target == "" || p.Name == "" || len(p.Functions) == 0 {
				return "", fmt.Errorf("incomplete program descriptor")
			}
			if emit == "proof" {
				return encode(p.Proof())
			}
			if emit == "aim" {
				return encode(p)
			}
			if emit == "query" {
				return encode(p.Selection)
			}
			return "", fmt.Errorf("use aim, proof or query for a program record")
		}
		a, err = axi.DecodeMap(raw)
	} else if strings.HasSuffix(path, ".region.json") {
		if recipe != "" {
			return "", fmt.Errorf("external regions require evidence to change the fallback")
		}
		var r axi.Region
		if err := load(path, &r); err != nil {
			return "", err
		}
		a, err = r.Describe(scope, evidence)
	} else {
		if emit == "interface" {
			if recipe != "" || scope != "" || evidence != nil {
				return "", fmt.Errorf("native settings cannot modify an interface")
			}
			exports, err := axi.InterfaceFile(path)
			if err != nil {
				return "", err
			}
			return encode(exports)
		}
		raw, errRead := os.ReadFile(path)
		if errRead != nil {
			return "", errRead
		}
		var k axi.Kernel
		if strings.HasSuffix(path, ".rs") {
			k, err = axi.ImportRust(string(raw))
		} else if expanded, isProgram, readErr := axi.ProgramSource(path, raw); isProgram {
			if readErr != nil {
				return "", readErr
			}
			program, err := nativeProgram.BuildFile(path, expanded, recipe, scope, evidence, cpu)
			if err != nil {
				return "", err
			}
			switch emit {
			case "asm":
				return program.Assembly(), nil
			case "proof":
				return encode(program.Proof())
			case "aim":
				return encode(program)
			case "query":
				return encode(program.Selection)
			case "explain":
				return encode(struct {
					axi.ProgramArtifact
					Candidates []axi.Assessment `json:"candidates"`
				}{program, program.Candidates})
			default:
				return "", fmt.Errorf("programs support asm, aim, proof, query and explain output")
			}
		} else {
			if cpu != "" {
				return "", fmt.Errorf("-cpu requires a program source")
			}
			k, err = axi.ParseFile(path)
		}
		if err != nil {
			return "", err
		}
		if emit == "rust" || emit == "verilog" || emit == "axi" || emit == "deps" {
			if recipe != "" || scope != "" || evidence != nil {
				return "", fmt.Errorf("native settings cannot modify a projection")
			}
			switch emit {
			case "deps":
				return encode(k.Dependencies())
			case "rust":
				return k.Rust()
			case "verilog":
				return k.Verilog()
			default:
				return k.Source(), nil
			}
		}
		a, err = k.Build(recipe, scope, evidence)
		if err == nil && emit == "asm" {
			return a.Assembly(), nil
		}
	}
	if err != nil {
		return "", err
	}
	var data any
	switch emit {
	case "contract":
		data = struct {
			GraphID  string `json:"graph_id"`
			Contract string `json:"contract"`
			Element  string `json:"element"`
			Length   string `json:"length"`
			axi.Descriptor
		}{a.GraphID, a.Graph.Contract, a.Graph.Element, a.Graph.Length, a.Descriptor}
	case "deps":
		data = a.Dependencies()
	case "query":
		data = a.Selection
	case "explain":
		data = struct {
			axi.Selection
			axi.Decision
			Candidates []axi.Assessment `json:"candidates"`
		}{a.Selection, a.Decision, a.Decision.Candidates}
	case "rewrite":
		data, err = a.ZeroProducts()
		if err != nil {
			return "", err
		}
	case "impact":
		data, err = a.Impact(port)
		if err != nil {
			return "", err
		}
	case "aim":
		data = a
	default:
		return "", fmt.Errorf("unsupported output format %q for %s", emit, path)
	}
	return encode(data)
}

func encode(data any) (string, error) {
	encoded, err := json.Marshal(data)
	return string(encoded) + "\n", err
}

func main() {
	output, err := compile()
	if err != nil {
		message := map[string]string{"error": err.Error()}
		if flag.NArg() == 1 {
			message["source"] = flag.Arg(0)
		}
		diagnostic, _ := json.Marshal(message)
		fmt.Fprintln(os.Stderr, string(diagnostic))
		os.Exit(1)
	}
	fmt.Print(output)
}
