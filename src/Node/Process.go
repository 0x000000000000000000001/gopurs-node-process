package process

// Uses gopurs_runtime for Foreign.Object environment maps, EventEmitter payloads, and nextTick/IPC callbacks.
import (
	"errors"
	"fmt"
	"gopurs/output/gopurs_runtime"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

var (
	startTime = time.Now()

	exitCodeMu  sync.Mutex
	exitCodeSet bool
	exitCodeVal int64
	exitEmitted atomic.Bool

	titleMu      sync.Mutex
	processTitle string
	titleSet     bool

	uncaughtMu sync.Mutex
	uncaughtCb *gopurs_runtime.Value
)

type processObserver struct {
	emitter *EventEmitter
	mu      sync.Mutex
	signals map[string]chan os.Signal
}

func (o *processObserver) OnListenerAdded(eventName string) {
	sig, ok := lookupSignal(eventName)
	if !ok {
		return
	}
	o.mu.Lock()
	if _, exists := o.signals[eventName]; exists {
		o.mu.Unlock()
		return
	}
	ch := make(chan os.Signal, 4)
	o.signals[eventName] = ch
	o.mu.Unlock()

	signal.Notify(ch, sig)
	go func(name string, c <-chan os.Signal) {
		for range c {
			o.emitter.Emit(name)
		}
	}(eventName, ch)
}

func newProcess() *EventEmitter {
	ee := Node_EventEmitter_NewImpl(nil).(*EventEmitter)
	ee.Any = &processObserver{
		emitter: ee,
		signals: make(map[string]chan os.Signal),
	}
	return ee
}

func newStdWritable(f *os.File) *EventEmitter {
	ee := Node_EventEmitter_NewImpl(nil).(*EventEmitter)
	ee.Any = f
	return ee
}

var Process = newProcess()

var AbortImpl = gopurs_runtime.Func(func(_ gopurs_runtime.Value) gopurs_runtime.Value {
	_ = syscall.Kill(os.Getpid(), syscall.SIGABRT)
	os.Exit(134)
	return gopurs_runtime.Value{}
})

func Argv() []string {
	out := make([]string, len(os.Args))
	copy(out, os.Args)
	return out
}

func Argv0() string {
	if len(os.Args) > 0 {
		return os.Args[0]
	}
	return ""
}

var (
	ChannelRefImpl   any = nil
	ChannelUnrefImpl any = nil
	DisconnectImpl   any = nil
)

func ChdirImpl(dir string) {
	if err := os.Chdir(dir); err != nil {
		panic(err)
	}
}

func Config() map[string]any {
	return map[string]any{}
}

func Connected() bool {
	return false
}

func currentCpuUsage() (int64, int64) {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0, 0
	}
	user := int64(ru.Utime.Sec)*1_000_000 + int64(ru.Utime.Usec)
	sys := int64(ru.Stime.Sec)*1_000_000 + int64(ru.Stime.Usec)
	return user, sys
}

func CpuUsage() gopurs_runtime.Value {
	user, sys := currentCpuUsage()
	return gopurs_runtime.Record(map[string]gopurs_runtime.Value{
		"user":   gopurs_runtime.Int(user),
		"system": gopurs_runtime.Int(sys),
	})
}

func CpuUsageDiffImpl(prev gopurs_runtime.Value) gopurs_runtime.Value {
	user, sys := currentCpuUsage()
	prevUser := gopurs_runtime.RecordGet(prev, "user").IntVal
	prevSys := gopurs_runtime.RecordGet(prev, "system").IntVal
	return gopurs_runtime.Record(map[string]gopurs_runtime.Value{
		"user":   gopurs_runtime.Int(user - prevUser),
		"system": gopurs_runtime.Int(sys - prevSys),
	})
}

func Cwd() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return dir
}

var DebugPort int64 = 9229

func GetEnv() gopurs_runtime.Value {
	environ := os.Environ()
	env := make(map[string]gopurs_runtime.Value, len(environ))
	for _, entry := range environ {
		if k, v, ok := strings.Cut(entry, "="); ok {
			env[k] = gopurs_runtime.Str(v)
		}
	}
	return gopurs_runtime.ObjectMap(env)
}

func UnsafeGetEnv() gopurs_runtime.Value {
	return GetEnv()
}

func SetEnvImpl(key string, val string) {
	if err := os.Setenv(key, val); err != nil {
		panic(err)
	}
}

func UnsetEnvImpl(key string) {
	if err := os.Unsetenv(key); err != nil {
		panic(err)
	}
}

// ExecArgv reports Node engine options, which do not exist in a native Go
// executable. Application arguments remain available through Argv.
func ExecArgv() []string {
	return []string{}
}

func ExecPath() string {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return exe
}

func emitExit(code int64) {
	if exitEmitted.CompareAndSwap(false, true) {
		Process.Emit("exit", gopurs_runtime.Int(code))
	}
}

func Exit() gopurs_runtime.Value {
	exitCodeMu.Lock()
	code := exitCodeVal
	exitCodeMu.Unlock()
	emitExit(code)
	os.Exit(int(code))
	return gopurs_runtime.Value{}
}

func ExitImpl(code int64) gopurs_runtime.Value {
	emitExit(code)
	os.Exit(int(code))
	return gopurs_runtime.Value{}
}

func SetExitCodeImpl(code int64) {
	exitCodeMu.Lock()
	exitCodeVal = code
	exitCodeSet = true
	exitCodeMu.Unlock()
}

func GetExitCodeImpl() any {
	exitCodeMu.Lock()
	defer exitCodeMu.Unlock()
	if !exitCodeSet {
		return nil
	}
	return exitCodeVal
}

func GetGidImpl() any {
	gid := os.Getgid()
	if gid < 0 {
		return nil
	}
	return int64(gid)
}

func GetUidImpl() any {
	uid := os.Getuid()
	if uid < 0 {
		return nil
	}
	return int64(uid)
}

func HasUncaughtExceptionCaptureCallback() bool {
	uncaughtMu.Lock()
	defer uncaughtMu.Unlock()
	return uncaughtCb != nil
}

func lookupSignal(name string) (syscall.Signal, bool) {
	switch strings.ToUpper(name) {
	case "SIGABRT":
		return syscall.SIGABRT, true
	case "SIGALRM":
		return syscall.SIGALRM, true
	case "SIGBUS":
		return syscall.SIGBUS, true
	case "SIGCHLD":
		return syscall.SIGCHLD, true
	case "SIGCONT":
		return syscall.SIGCONT, true
	case "SIGFPE":
		return syscall.SIGFPE, true
	case "SIGHUP":
		return syscall.SIGHUP, true
	case "SIGILL":
		return syscall.SIGILL, true
	case "SIGINT":
		return syscall.SIGINT, true
	case "SIGIO":
		return syscall.SIGIO, true
	case "SIGKILL":
		return syscall.SIGKILL, true
	case "SIGPIPE":
		return syscall.SIGPIPE, true
	case "SIGPROF":
		return syscall.SIGPROF, true
	case "SIGQUIT":
		return syscall.SIGQUIT, true
	case "SIGSEGV":
		return syscall.SIGSEGV, true
	case "SIGSTOP":
		return syscall.SIGSTOP, true
	case "SIGSYS":
		return syscall.SIGSYS, true
	case "SIGTERM":
		return syscall.SIGTERM, true
	case "SIGTRAP":
		return syscall.SIGTRAP, true
	case "SIGTSTP":
		return syscall.SIGTSTP, true
	case "SIGTTIN":
		return syscall.SIGTTIN, true
	case "SIGTTOU":
		return syscall.SIGTTOU, true
	case "SIGURG":
		return syscall.SIGURG, true
	case "SIGUSR1":
		return syscall.SIGUSR1, true
	case "SIGUSR2":
		return syscall.SIGUSR2, true
	case "SIGVTALRM":
		return syscall.SIGVTALRM, true
	case "SIGWINCH":
		return syscall.SIGWINCH, true
	case "SIGXCPU":
		return syscall.SIGXCPU, true
	case "SIGXFSZ":
		return syscall.SIGXFSZ, true
	default:
		return 0, false
	}
}

func KillImpl(pid int64) {
	if err := syscall.Kill(int(pid), syscall.SIGTERM); err != nil {
		panic(err)
	}
}

func KillStrImpl(pid int64, sigName string) {
	var sig syscall.Signal
	if sigName == "" || sigName == "0" {
		sig = syscall.Signal(0)
	} else {
		var ok bool
		sig, ok = lookupSignal(sigName)
		if !ok {
			panic(fmt.Errorf("Unknown signal: %s", sigName))
		}
	}
	if err := syscall.Kill(int(pid), sig); err != nil {
		panic(err)
	}
}

func KillIntImpl(pid int64, sigNum int64) {
	if err := syscall.Kill(int(pid), syscall.Signal(sigNum)); err != nil {
		panic(err)
	}
}

type MemoryUsageRecord struct {
	Rss          int64
	HeapTotal    int64
	HeapUsed     int64
	External     int64
	ArrayBuffers int64
}

func MemoryUsage() MemoryUsageRecord {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return MemoryUsageRecord{
		Rss:          int64(ms.Sys),
		HeapTotal:    int64(ms.HeapSys),
		HeapUsed:     int64(ms.HeapAlloc),
		External:     0,
		ArrayBuffers: 0,
	}
}

func MemoryUsageRss() int64 {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return int64(ms.Sys)
}

func NextTickImpl(cb gopurs_runtime.Value) {
	gopurs_runtime.Retain()
	go func() {
		defer gopurs_runtime.Release()
		gopurs_runtime.Apply(cb, gopurs_runtime.Value{})
	}()
}

func NextTickCbImpl(cb gopurs_runtime.Value, args gopurs_runtime.Value) {
	gopurs_runtime.Retain()
	go func() {
		defer gopurs_runtime.Release()
		gopurs_runtime.Apply(cb, args)
	}()
}

func nodePlatform(goos string) string {
	switch goos {
	case "windows":
		return "win32"
	case "solaris":
		return "sunos"
	default:
		return goos
	}
}

var (
	Pid         = int64(os.Getpid())
	PlatformStr = nodePlatform(runtime.GOOS)
	Ppid        = int64(os.Getppid())
)

type ResourceUsageRecord struct {
	UserCPUTime                int64
	SystemCPUTime              int64
	MaxRSS                     int64
	SharedMemorySize           int64
	UnsharedDataSize           int64
	UnsharedStackSize          int64
	MinorPageFault             int64
	MajorPageFault             int64
	SwappedOut                 int64
	FsRead                     int64
	FsWrite                    int64
	IpcSent                    int64
	IpcReceived                int64
	SignalsCount               int64
	VoluntaryContextSwitches   int64
	InvoluntaryContextSwitches int64
}

func ResourceUsage() ResourceUsageRecord {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return ResourceUsageRecord{}
	}
	return ResourceUsageRecord{
		UserCPUTime:                int64(ru.Utime.Sec)*1_000_000 + int64(ru.Utime.Usec),
		SystemCPUTime:              int64(ru.Stime.Sec)*1_000_000 + int64(ru.Stime.Usec),
		MaxRSS:                     int64(ru.Maxrss),
		SharedMemorySize:           int64(ru.Ixrss),
		UnsharedDataSize:           int64(ru.Idrss),
		UnsharedStackSize:          int64(ru.Isrss),
		MinorPageFault:             int64(ru.Minflt),
		MajorPageFault:             int64(ru.Majflt),
		SwappedOut:                 int64(ru.Nswap),
		FsRead:                     int64(ru.Inblock),
		FsWrite:                    int64(ru.Oublock),
		IpcSent:                    int64(ru.Msgsnd),
		IpcReceived:                int64(ru.Msgrcv),
		SignalsCount:               int64(ru.Nsignals),
		VoluntaryContextSwitches:   int64(ru.Nvcsw),
		InvoluntaryContextSwitches: int64(ru.Nivcsw),
	}
}

func SendImpl(_ any, _ any) bool {
	return false
}

func SendOptsImpl(_ any, _ any, _ any) bool {
	return false
}

func SendCbImpl(_ any, _ any, cb gopurs_runtime.Value) bool {
	gopurs_runtime.Apply(cb, gopurs_runtime.Box(errors.New("IPC channel is not connected")))
	return false
}

func SendOptsCbImpl(_ any, _ any, _ any, cb gopurs_runtime.Value) bool {
	gopurs_runtime.Apply(cb, gopurs_runtime.Box(errors.New("IPC channel is not connected")))
	return false
}

func SetUncaughtExceptionCaptureCallbackImpl(cb gopurs_runtime.Value) {
	uncaughtMu.Lock()
	c := cb
	uncaughtCb = &c
	uncaughtMu.Unlock()
}

func ClearUncaughtExceptionCaptureCallback() {
	uncaughtMu.Lock()
	uncaughtCb = nil
	uncaughtMu.Unlock()
}

func isTTY(f *os.File) bool {
	stat, err := f.Stat()
	if err != nil {
		return false
	}
	return (stat.Mode() & os.ModeCharDevice) != 0
}

var (
	Stdin       = Node_Stream_CreateNativeReadable(io.NopCloser(os.Stdin), nil)
	Stdout      = newStdWritable(os.Stdout)
	Stderr      = newStdWritable(os.Stderr)
	StdinIsTTY  = isTTY(os.Stdin)
	StdoutIsTTY = isTTY(os.Stdout)
	StderrIsTTY = isTTY(os.Stderr)
)

func GetTitle() string {
	titleMu.Lock()
	defer titleMu.Unlock()
	if titleSet {
		return processTitle
	}
	if len(os.Args) > 0 {
		return os.Args[0]
	}
	return ""
}

func SetTitleImpl(title string) {
	titleMu.Lock()
	processTitle = title
	titleSet = true
	titleMu.Unlock()
}

func Uptime() float64 {
	return time.Since(startTime).Seconds()
}

var Version = runtime.Version()
