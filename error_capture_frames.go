package custd

import (
	"net/url"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
)

// ErrorCaptureFrame is one code location: a file, never an absolute path, with its line and function.
type ErrorCaptureFrame struct {
	Filename string `json:"filename"`
	Lineno   int64  `json:"lineno"`
	Colno    *int64 `json:"colno,omitempty"`
	// Function is the function with its receiver, such as (*Store).Pay, without its package.
	Function string `json:"function,omitempty"`
	// InApp is true for the application's own code and false for its dependencies and the runtime. It is nil when the
	// sender cannot tell.
	InApp *bool `json:"in_app,omitempty"`
}

func newErrorCaptureFrame(frame *runtime.Frame, paths framePaths, build buildModules) ErrorCaptureFrame {
	packagePath, function := splitFunction(frame.Function)
	if !captureFunctionPattern.MatchString(function) {
		function = ""
	}
	return ErrorCaptureFrame{
		Filename: paths.name(frame.File), Lineno: int64(frame.Line), Function: function,
		InApp: build.ownsCode(packagePath, paths.contains(frame.File)),
	}
}

// splitFunction separates the package path from the name in a runtime function name. The runtime escapes a dot in the
// last part of a package path, so the first dot after the last slash ends the path.
func splitFunction(symbol string) (packagePath, function string) {
	start := strings.LastIndex(symbol, "/") + 1
	end := strings.Index(symbol[start:], ".")
	if end < 0 {
		return "", ""
	}
	packagePath, function = symbol[:start+end], symbol[start+end+1:]
	if unescaped, err := url.PathUnescape(packagePath); err == nil {
		packagePath = unescaped
	}
	return packagePath, function
}

// buildModules are the modules a program was built from. The value says whether a module is own code; nil means that
// it is a local module, which can be either.
type buildModules map[string]*bool

var readBuildModules = sync.OnceValue(func() buildModules {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil
	}
	return newBuildModules(info)
})

func newBuildModules(info *debug.BuildInfo) buildModules {
	modules := buildModules{"main": new(true)}
	if info.Main.Path != "" {
		modules[info.Main.Path] = new(true)
	}
	for _, dependency := range info.Deps {
		source := dependency
		if dependency.Replace != nil {
			source = dependency.Replace
		}
		modules[dependency.Path] = nil
		if source.Version != "" && source.Version != "(devel)" {
			modules[dependency.Path] = new(false)
		}
	}
	return modules
}

// ownsCode says whether a package is the application's own code, or nil when that is not known.
func (m buildModules) ownsCode(packagePath string, inRepository bool) *bool {
	if m == nil || packagePath == "" {
		return nil
	}
	for module := packagePath; module != ""; module = parentPath(module) {
		own, known := m[module]
		if !known {
			continue
		}
		if own == nil && inRepository {
			return new(true)
		}
		return own
	}
	if root, _, _ := strings.Cut(packagePath, "/"); strings.Contains(root, ".") {
		return nil
	}
	// Only the standard library has packages that belong to no module.
	return new(false)
}

func parentPath(path string) string {
	return path[:max(strings.LastIndex(path, "/"), 0)]
}
